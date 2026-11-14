// Package bot contains a simple deterministic hero AI. It exists to exercise
// the rule engine in simulations and tests, and as a reference for how a
// client drives the engine through rules.Action values.
//
// The bot only uses information the heroes legitimately have: revealed
// squares, revealed monsters, known doors and discovered traps.
package bot

import (
	"errors"

	"dungeonrules/dungeon"
	"dungeonrules/rules"
)

type Pos = dungeon.Pos

// Bot remembers which searches the party already made.
type Bot struct {
	trapSearched   map[int]bool // room id
	secretSearched map[Pos]bool // hero position when searching
	secretRoom     map[int]bool // rooms searched for secret doors
	targets        map[int]target
}

// target is a destination a hero keeps until reached, so that the bot does
// not flip between two equally attractive goals every turn.
type target struct {
	kind string
	pos  Pos
}

// sticky turns a goal predicate into "the square chosen earlier for this
// kind of goal" while that square is still valid and reachable.
func (b *Bot) sticky(g *rules.Game, h *rules.Hero, kind string, pred func(Pos) bool) func(Pos) bool {
	if t, ok := b.targets[h.ID]; ok && t.kind == kind && t.pos != h.Pos && pred(t.pos) {
		at := func(p Pos) bool { return p == t.pos }
		if len(b.path(g, h, at)) > 0 {
			return at
		}
	}
	path := b.path(g, h, pred)
	if len(path) == 0 {
		delete(b.targets, h.ID)
		return pred
	}
	t := target{kind: kind, pos: path[len(path)-1]}
	b.targets[h.ID] = t
	return func(p Pos) bool { return p == t.pos }
}

// New creates a bot.
func New() *Bot {
	return &Bot{trapSearched: map[int]bool{}, secretSearched: map[Pos]bool{}, secretRoom: map[int]bool{}, targets: map[int]target{}}
}

// Play runs the game to the end using the bot for heroes and the built-in
// Zargon AI. maxSteps bounds the number of hero turns (safety net).
func (b *Bot) Play(g *rules.Game, maxTurns int) error { return b.PlayObserved(g, maxTurns, nil) }

// PlayObserved is Play with a callback after every hero turn and every
// Zargon turn (used to record one video frame per turn).
func (b *Bot) PlayObserved(g *rules.Game, maxTurns int, onTurn func(g *rules.Game) error) error {
	for turns := 0; g.Phase != rules.PhaseOver; turns++ {
		if onTurn != nil && turns > 0 {
			if err := onTurn(g); err != nil {
				return err
			}
		}
		if turns > maxTurns {
			return errors.New("bot: turn limit reached")
		}
		switch g.Phase {
		case rules.PhaseHeroes:
			if err := b.PlayHeroTurn(g); err != nil {
				return err
			}
		case rules.PhaseZargon:
			if err := g.PlayZargonTurn(); err != nil {
				return err
			}
		}
	}
	if onTurn != nil {
		return onTurn(g)
	}
	return nil
}

// PlayHeroTurn plays the current hero's whole turn, ending with end_turn.
func (b *Bot) PlayHeroTurn(g *rules.Game) error {
	h := g.CurrentHero()
	if h == nil {
		return errors.New("bot: no active hero")
	}
	id := h.ID
	apply := func(a rules.Action) error {
		a.Actor = id
		_, err := g.Apply(a)
		return err
	}
	stillMine := func() bool { return g.CurrentHero() == h && !g.Turn.Ended }

	if err := b.turn(g, h, apply, stillMine); err != nil {
		return err
	}
	if g.Phase == rules.PhaseHeroes && g.CurrentHero() == h {
		return apply(rules.Action{Type: rules.ActEndTurn})
	}
	return nil
}

func (b *Bot) turn(g *rules.Game, h *rules.Hero, apply func(rules.Action) error, mine func() bool) error {
	d := g.Dungeon

	// Drink a healing potion when badly hurt.
	if h.Body <= 2 && h.Items["potion_healing"] > 0 {
		if err := apply(rules.Action{Type: rules.ActDrink, Item: "potion_healing"}); err != nil {
			return err
		}
	}

	// 1. Fight whatever is in reach.
	if m := b.attackable(g, h); m != nil {
		return apply(rules.Action{Type: rules.ActAttack, Target: m.ID})
	}
	visible := g.VisibleMonsters(h)

	// 2. Casters use offensive spells on visible monsters.
	if len(visible) > 0 {
		for _, s := range []string{"ball_of_flame", "genie", "fire_of_wrath", "sleep", "tempest"} {
			if !h.HasSpell(s) {
				continue
			}
			for _, m := range visible {
				if s == "sleep" && m.Undead {
					continue
				}
				return apply(rules.Action{Type: rules.ActCast, Spell: s, Target: m.ID})
			}
		}
	}
	// Heal self when hurt.
	if h.Body*2 <= h.MaxBody {
		for _, s := range []string{"water_of_healing", "heal_body"} {
			if h.HasSpell(s) {
				return apply(rules.Action{Type: rules.ActCast, Spell: s, Target: h.ID, TargetHero: true})
			}
		}
	}

	// 3. Close in on visible monsters.
	if len(visible) > 0 {
		goal := func(p Pos) bool {
			for _, m := range visible {
				if p.Adjacent(m.Pos) && g.EdgePassable(p, m.Pos) {
					return true
				}
			}
			return false
		}
		if err := b.walk(g, h, goal, apply, mine); err != nil {
			return err
		}
		if mine() && !g.Turn.ActionDone {
			if m := b.attackable(g, h); m != nil {
				return apply(rules.Action{Type: rules.ActAttack, Target: m.ID})
			}
		}
		return nil
	}

	// 4a. Pick up loot (e.g. the artifact of a fallen companion).
	if len(g.Loot) > 0 {
		if _, err := g.Apply(rules.Action{Type: rules.ActPickUp, Actor: h.ID}); err == nil {
			return nil // free action; continue next turn
		}
		near := func(p Pos) bool {
			for _, l := range g.Loot {
				if l.Pos == p || l.Pos.Adjacent(p) {
					return true
				}
			}
			return false
		}
		if len(b.path(g, h, near)) > 0 {
			return b.walk(g, h, near, apply, mine)
		}
	}

	// 4b. Objectives achieved: leave through the exit door once it is known.
	exitPos := d.Exit.Pos
	leaveExit := func() error {
		if !g.ExitOpen {
			if err := apply(rules.Action{Type: rules.ActOpenDoor, Target: rules.ExitDoor}); err != nil {
				return err
			}
		}
		return apply(rules.Action{Type: rules.ActLeave})
	}
	if g.GoalDone && g.ExitKnown() {
		if h.Pos == exitPos {
			return leaveExit()
		}
		atExit := func(p Pos) bool { return p == exitPos }
		if len(b.path(g, h, atExit)) > 0 {
			if err := b.walk(g, h, atExit, apply, mine); err != nil {
				return err
			}
			if mine() && h.Pos == exitPos {
				return leaveExit()
			}
			return nil
		}
	}
	// The artifact is lost: the quest cannot be completed, retreat.
	if g.ArtifactLost {
		if d.IsStairs(h.Pos) {
			return apply(rules.Action{Type: rules.ActLeave})
		}
		return b.walk(g, h, d.IsStairs, apply, mine)
	}

	// 4c. Rest when badly hurt and no enemy is around.
	if g.Config.Rules.Rest && h.Body*2 <= h.MaxBody {
		if _, err := g.Apply(rules.Action{Type: rules.ActRest, Actor: h.ID}); err == nil {
			return nil
		}
	}

	// 5. Clear room: search traps once, then treasure.
	room := d.At(h.Pos).Region
	if room > 0 && !h.InPit && !b.monsterInRoom(g, room) {
		if !b.trapSearched[room] {
			b.trapSearched[room] = true
			return apply(rules.Action{Type: rules.ActSearchTraps})
		}
		// Disarm a known chest trap when standing next to it.
		if g.CanDisarm(h) {
			for i, c := range d.Chests {
				if c.Room == room && c.Pos.Adjacent(h.Pos) && g.Chests[i].TrapDiscovered && !g.Chests[i].TrapGone {
					return apply(rules.Action{Type: rules.ActDisarm, Target: i, Chest: true})
				}
			}
		}
		// Searching is safe once the chest trap is known (the chest stays shut).
		if !contains(h.Searched, room) {
			return apply(rules.Action{Type: rules.ActSearchTreasure})
		}
	}

	// 5b. Unfinished artifact quest: visit revealed rooms nobody searched yet.
	if d.Goal.NeedsArtifact() && !g.ArtifactFound {
		unsearched := func(p Pos) bool {
			r := d.At(p).Region
			if r <= 0 || !g.Revealed[d.Idx(p)] || b.monsterInRoom(g, r) {
				return false
			}
			for _, o := range g.Heroes {
				if contains(o.Searched, r) {
					return false
				}
			}
			return true
		}
		if len(b.path(g, h, unsearched)) > 0 {
			return b.walk(g, h, b.sticky(g, h, "room", unsearched), apply, mine)
		}
	}

	// 5c. Objectives not done: hunt revealed monsters that are out of sight
	// (typically the boss guarding the goal room).
	if !g.GoalDone {
		hunt := func(p Pos) bool {
			for _, m := range g.Monsters {
				if !m.Dead && m.Revealed && p.Adjacent(m.Pos) && g.EdgePassable(p, m.Pos) {
					return true
				}
			}
			return false
		}
		if len(b.path(g, h, hunt)) > 0 {
			return b.walk(g, h, hunt, apply, mine)
		}
	}

	// 6. Explore: nearest closed door or unexplored frontier.
	if opened, err := b.openAdjacentDoor(g, h, apply); opened || err != nil {
		return err
	}
	explore := func(p Pos) bool { return b.doorNextTo(g, p) >= 0 || b.frontier(g, p) }
	if path := b.path(g, h, explore); len(path) > 0 {
		if err := b.walk(g, h, b.sticky(g, h, "explore", explore), apply, mine); err != nil {
			return err
		}
		if mine() {
			_, err := b.openAdjacentDoor(g, h, apply)
			return err
		}
		return nil
	}

	// 7. Stuck: look for secret doors, then wander toward rooms not visited.
	// A room is searched once as a whole; corridors square by square.
	searchedHere := func(p Pos) bool {
		if r := d.At(p).Region; r > 0 {
			return b.secretRoom[r]
		}
		return b.secretSearched[p]
	}
	if !searchedHere(h.Pos) && len(g.VisibleMonsters(h)) == 0 {
		if r := d.At(h.Pos).Region; r > 0 {
			b.secretRoom[r] = true
		}
		b.secretSearched[h.Pos] = true
		return apply(rules.Action{Type: rules.ActSearchSecret})
	}
	return b.walk(g, h, b.sticky(g, h, "wander", func(p Pos) bool { return !searchedHere(p) }), apply, mine)
}

func (b *Bot) attackable(g *rules.Game, h *rules.Hero) *rules.Monster {
	var best *rules.Monster
	for _, m := range g.Monsters {
		if g.CanAttack(h, m) && (best == nil || m.Body < best.Body) {
			best = m
		}
	}
	return best
}

func (b *Bot) monsterInRoom(g *rules.Game, room int) bool {
	for _, m := range g.Monsters {
		if !m.Dead && g.Dungeon.At(m.Pos).Region == room {
			return true
		}
	}
	return false
}

// doorNextTo returns a known closed door that p touches, or -1.
func (b *Bot) doorNextTo(g *rules.Game, p Pos) int {
	for i, dr := range g.Dungeon.Doors {
		if (dr.A == p || dr.B == p) && !g.Doors[i].Open && g.DoorKnown(i) {
			return i
		}
	}
	return -1
}

// openAdjacentDoor opens a known closed door the hero touches.
func (b *Bot) openAdjacentDoor(g *rules.Game, h *rules.Hero, apply func(rules.Action) error) (bool, error) {
	if i := b.doorNextTo(g, h.Pos); i >= 0 {
		return true, apply(rules.Action{Type: rules.ActOpenDoor, Target: i})
	}
	return false, nil
}

// frontier: a revealed square with an unrevealed walkable neighbour.
func (b *Bot) frontier(g *rules.Game, p Pos) bool {
	d := g.Dungeon
	if !g.Revealed[d.Idx(p)] {
		return false
	}
	for _, o := range dungeon.Dirs {
		q := p.Add(o)
		if d.In(q) && !g.Revealed[d.Idx(q)] && g.EdgePassable(p, q) {
			return true
		}
	}
	return false
}

// path finds a route through known squares, avoiding known traps when
// possible and otherwise planning to jump them.
func (b *Bot) path(g *rules.Game, h *rules.Hero, goal func(Pos) bool) []Pos {
	d := g.Dungeon
	mk := func(allowTraps bool) func(p, q Pos) bool {
		return func(p, q Pos) bool {
			if !g.Revealed[d.Idx(q)] || !g.HeroCanStep(p, q, false) {
				return false
			}
			if m := g.MonsterAt(q); m != nil && m.Revealed {
				return false
			}
			return allowTraps || g.KnownTrapAt(q) < 0
		}
	}
	// Only aim for squares the hero may end a move on.
	target := func(p Pos) bool {
		if g.KnownTrapAt(p) >= 0 {
			return false
		}
		if o := g.HeroAt(p); o != nil && o != h && !d.IsStairs(p) {
			return false
		}
		return goal(p)
	}
	if p := g.FindPath(h.Pos, target, mk(false)); p != nil {
		return p
	}
	return g.FindPath(h.Pos, target, mk(true))
}

// walk rolls for movement (if needed) and follows the path as far as the
// roll allows, stopping on a square where the hero may legally stand.
func (b *Bot) walk(g *rules.Game, h *rules.Hero, goal func(Pos) bool, apply func(rules.Action) error, mine func() bool) error {
	path := b.path(g, h, goal)
	if len(path) == 0 || !mine() || g.Turn.Move == rules.MoveDone {
		return nil
	}
	if g.Turn.Move == rules.MoveNotStarted {
		if err := apply(rules.Action{Type: rules.ActRollMove}); err != nil {
			return err
		}
	}
	if len(path) > g.Turn.MoveLeft {
		path = path[:g.Turn.MoveLeft]
	}
	// Never stop on another hero or on a known trap / open pit.
	for len(path) > 0 {
		end := path[len(path)-1]
		o := g.HeroAt(end)
		heroOK := o == nil || o == h || g.Dungeon.IsStairs(end)
		if heroOK && g.KnownTrapAt(end) < 0 {
			break
		}
		path = path[:len(path)-1]
	}
	if len(path) == 0 {
		return nil
	}
	return apply(rules.Action{Type: rules.ActMove, Path: path})
}

func contains(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
