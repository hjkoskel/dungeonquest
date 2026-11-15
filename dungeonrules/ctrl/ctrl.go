// Package ctrl is the user-interface logic of the graphical game, kept free
// of any graphics library so it can be unit tested. A front end (cmd/dqgui)
// only draws Buttons(), Highlights() and the scene, and forwards mouse
// clicks (Click), button presses (Press) and typed commands (Command).
//
// Every user intent becomes an ordinary rules.Action, so games played in the
// GUI are replayable like any other.
package ctrl

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"dungeonrules/bot"
	"dungeonrules/dungeon"
	"dungeonrules/render"
	"dungeonrules/rules"
)

type Pos = dungeon.Pos

// Mode is the current click mode.
type Mode string

const (
	ModeNormal Mode = "normal" // click: attack monster / open door / move
	ModeAttack Mode = "attack" // click a monster
	ModeCast   Mode = "cast"   // click the spell target
	ModeDisarm Mode = "disarm" // click a trap or chest
	ModePass   Mode = "pass"   // click a hero to pass Item to
)

// Button is a command button shown in the side panel.
type Button struct {
	ID      string
	Label   string
	Enabled bool
	Active  bool // e.g. the current mode
}

// Controller holds the game and the UI state.
type Controller struct {
	G       *rules.Game
	Mode    Mode
	Spell   string // ModeCast
	Item    string // ModePass
	Hover   *Pos
	ShowAll bool   // Zargon view (all secrets visible)
	Msg     string // last feedback line
	Sel     int    // selected monster (human Zargon), -1 none

	// Embedded mode (campaign / menu front end): when set, the quest ends
	// with a "Continue" button (Finished) and offers "Save & menu"
	// (MenuRequested) instead of starting a new quest itself.
	Embedded      bool
	Finished      bool
	MenuRequested bool

	bot *bot.Bot
}

// Wrap creates a controller for an existing game (e.g. a campaign quest).
func Wrap(g *rules.Game) *Controller {
	return &Controller{G: g, Mode: ModeNormal, Sel: -1, bot: bot.New(), Embedded: true, Msg: g.Log[len(g.Log)-1].Msg}
}

// New starts a new game.
func New(cfg rules.GameConfig) (*Controller, error) {
	g, err := rules.NewGame(cfg)
	if err != nil {
		return nil, err
	}
	c := &Controller{G: g, Mode: ModeNormal, Sel: -1, bot: bot.New()}
	c.Msg = g.Log[0].Msg
	return c, nil
}

// HumanZargonTurn reports whether a person must act for Zargon now.
func (c *Controller) HumanZargonTurn() bool {
	g := c.G
	return g.Config.HumanZargon && (g.Phase == rules.PhaseZargon || g.Phase == rules.PhaseRest)
}

// apply sends an action, then lets the AI Zargon play if it is his turn.
func (c *Controller) apply(a rules.Action) error {
	evs, err := c.G.Apply(a)
	if err != nil {
		c.Msg = "Not possible: " + err.Error()
		return err
	}
	if len(evs) > 0 {
		c.Msg = evs[len(evs)-1].Msg
	}
	c.Mode = ModeNormal
	return c.afterAction()
}

func (c *Controller) afterAction() error {
	if ran, err := c.G.RunAI(); err != nil {
		c.Msg = "AI error: " + err.Error()
		return err
	} else if ran && len(c.G.Log) > 0 {
		c.Msg = "Zargon has moved. " + c.heroTurnText()
	}
	if c.G.Phase == rules.PhaseOver {
		c.Msg = "Quest over: " + string(c.G.Outcome)
	}
	return nil
}

func (c *Controller) heroTurnText() string {
	if h := c.G.CurrentHero(); h != nil {
		return h.Name + "'s turn."
	}
	return ""
}

func (c *Controller) heroAction(t rules.ActionType) rules.Action {
	a := rules.Action{Type: t}
	if h := c.G.CurrentHero(); h != nil {
		a.Actor = h.ID
	}
	return a
}

// ---------------------------------------------------------------- buttons

// Buttons lists the commands available now.
func (c *Controller) Buttons() []Button {
	g := c.G
	var bs []Button
	add := func(id, label string, en bool) { bs = append(bs, Button{ID: id, Label: label, Enabled: en}) }
	switch {
	case g.Phase == rules.PhaseOver && c.Embedded:
		add("finish", "Continue", true)
	case g.Phase == rules.PhaseOver:
		add("new", "New quest", true)
	case c.HumanZargonTurn():
		if g.Phase == rules.PhaseRest {
			add("end_rest", "End rest window", true)
		} else {
			add("zargon_ai", "Let AI finish turn", true)
			add("end_zargon", "End Zargon turn", true)
		}
	case g.Phase == rules.PhaseHeroes:
		h := g.CurrentHero()
		t := g.Turn
		free := !t.Ended
		act := free && !t.ActionDone
		add("roll", "Roll move", free && t.Move == rules.MoveNotStarted)
		add("attack", "Attack", act && c.anyAttackable())
		for _, s := range h.Spells {
			add("cast:"+s, "Cast "+rules.Spells[s].Name, act)
		}
		add("search_treasure", "Search treasure", act)
		add("search_traps", "Search traps", act)
		add("search_secret", "Search secret doors", act)
		add("disarm", "Disarm trap", act && g.CanDisarm(h))
		add("rest", "Rest", act && g.Config.Rules.Rest)
		add("defend", "Defend (+1 die)", act && g.Config.Rules.Brace)
		add("open", "Open door", free && c.adjacentDoor() != nil)
		add("pick_up", "Pick up", free && c.lootNear())
		for _, it := range []string{"potion_healing", "potion_strength", "potion_defense"} {
			if h.Items[it] > 0 {
				add("drink:"+it, fmt.Sprintf("Drink %s (%d)", strings.TrimPrefix(it, "potion_"), h.Items[it]), true)
			}
		}
		add("leave", "Leave dungeon", free && c.canLeave())
		add("auto", "Auto (bot plays turn)", true)
		add("end_turn", "End turn", true)
	}
	add("view", map[bool]string{true: "View: Zargon", false: "View: heroes"}[c.ShowAll], true)
	if c.Embedded {
		add("menu", "Save & menu", true)
	}
	for i := range bs {
		switch {
		case bs[i].ID == "attack" && c.Mode == ModeAttack,
			bs[i].ID == "disarm" && c.Mode == ModeDisarm,
			bs[i].ID == "cast:"+c.Spell && c.Mode == ModeCast:
			bs[i].Active = true
		}
	}
	return bs
}

// Press executes a button.
func (c *Controller) Press(id string) error {
	g := c.G
	h := g.CurrentHero()
	switch {
	case id == "view":
		c.ShowAll = !c.ShowAll
		return nil
	case id == "finish":
		c.Finished = true
		return nil
	case id == "menu":
		c.MenuRequested = true
		return nil
	case id == "new":
		cfg := g.Config
		cfg.Seed++
		return c.restart(cfg)
	case id == "end_rest":
		return c.apply(rules.Action{Type: rules.ActEndRest})
	case id == "end_zargon":
		c.Sel = -1
		return c.apply(rules.Action{Type: rules.ActEndZargonTurn})
	case id == "zargon_ai":
		c.Sel = -1
		if err := g.PlayZargonTurn(); err != nil {
			c.Msg = err.Error()
			return err
		}
		c.Msg = "AI finished Zargon's turn."
		return nil
	case h == nil:
		return errors.New("no hero to act")
	case id == "roll":
		return c.apply(c.heroAction(rules.ActRollMove))
	case id == "attack":
		c.Mode = ModeAttack
		c.Msg = "Click the monster to attack."
		return nil
	case strings.HasPrefix(id, "cast:"):
		c.Spell = strings.TrimPrefix(id, "cast:")
		c.Mode = ModeCast
		c.Msg = "Click the target of " + rules.Spells[c.Spell].Name + "."
		return nil
	case id == "disarm":
		c.Mode = ModeDisarm
		c.Msg = "Click the trap or chest to disarm."
		return nil
	case id == "search_treasure", id == "search_traps", id == "search_secret", id == "rest", id == "defend",
		id == "pick_up", id == "leave", id == "end_turn":
		return c.apply(c.heroAction(rules.ActionType(id)))
	case id == "open":
		a := c.heroAction(rules.ActOpenDoor)
		if d := c.adjacentDoor(); d != nil {
			a.Target = *d
		}
		return c.apply(a)
	case strings.HasPrefix(id, "drink:"):
		a := c.heroAction(rules.ActDrink)
		a.Item = strings.TrimPrefix(id, "drink:")
		return c.apply(a)
	case id == "auto":
		if err := c.bot.PlayHeroTurn(g); err != nil {
			c.Msg = err.Error()
			return err
		}
		c.Msg = h.Name + " played by the bot."
		return c.afterAction()
	}
	return fmt.Errorf("unknown button %q", id)
}

func (c *Controller) restart(cfg rules.GameConfig) error {
	n, err := New(cfg)
	if err != nil {
		c.Msg = err.Error()
		return err
	}
	n.ShowAll = c.ShowAll
	*c = *n
	return nil
}

// ---------------------------------------------------------------- clicks

// Click handles a left click on board square p.
func (c *Controller) Click(p Pos) error {
	g := c.G
	if !g.Dungeon.In(p) {
		return nil
	}
	if c.HumanZargonTurn() {
		return c.zargonClick(p)
	}
	h := g.CurrentHero()
	if h == nil {
		return nil
	}
	switch c.Mode {
	case ModeAttack:
		if m := g.MonsterAt(p); m != nil {
			a := c.heroAction(rules.ActAttack)
			a.Target = m.ID
			return c.apply(a)
		}
		c.Mode = ModeNormal
		return nil
	case ModeCast:
		a := c.heroAction(rules.ActCast)
		a.Spell = c.Spell
		if o := g.HeroAt(p); o != nil {
			a.Target, a.TargetHero = o.ID, true
		} else if m := g.MonsterAt(p); m != nil {
			a.Target = m.ID
		} else {
			c.Mode = ModeNormal
			c.Msg = "Cancelled."
			return nil
		}
		return c.apply(a)
	case ModeDisarm:
		a := c.heroAction(rules.ActDisarm)
		if ci := g.ChestAt(p); ci >= 0 {
			a.Target, a.Chest = ci, true
		} else if ti := g.KnownTrapAt(p); ti >= 0 {
			a.Target = ti
		} else {
			c.Mode = ModeNormal
			c.Msg = "No known trap there."
			return nil
		}
		return c.apply(a)
	}

	// Normal mode: the click does the obvious thing.
	if m := g.MonsterAt(p); m != nil && m.Revealed && g.CanAttack(h, m) && !g.Turn.ActionDone {
		a := c.heroAction(rules.ActAttack)
		a.Target = m.ID
		return c.apply(a)
	}
	if di := g.Dungeon.DoorBetween(h.Pos, p); di >= 0 && g.DoorKnown(di) && !g.Doors[di].Open {
		a := c.heroAction(rules.ActOpenDoor)
		a.Target = di
		return c.apply(a)
	}
	if p == h.Pos {
		if p == g.Dungeon.Exit.Pos && g.ExitKnown() && !g.ExitOpen {
			a := c.heroAction(rules.ActOpenDoor)
			a.Target = rules.ExitDoor
			return c.apply(a)
		}
		return nil
	}
	return c.moveTo(p)
}

func (c *Controller) moveTo(p Pos) error {
	g := c.G
	if g.Turn.Move == rules.MoveDone || g.Turn.Ended {
		c.Msg = "No movement left this turn."
		return nil
	}
	path, door := c.plan(p)
	if path == nil {
		c.Msg = "No known way there."
		return nil
	}
	if g.Turn.Move == rules.MoveNotStarted {
		if err := c.apply(c.heroAction(rules.ActRollMove)); err != nil {
			return err
		}
	}
	if len(path) > g.Turn.MoveLeft {
		c.Msg = fmt.Sprintf("Too far: %d squares, %d left.", len(path), g.Turn.MoveLeft)
		return nil
	}
	h := g.CurrentHero()
	// Each round walks over known squares; a click into the unexplored
	// area ends at a known door, which is opened, and the route is planned
	// again with what the door revealed.
	for round := 0; ; round++ {
		if ok, err := c.walk(h, path); err != nil || !ok {
			return err
		}
		if door < 0 {
			return nil
		}
		a := c.heroAction(rules.ActOpenDoor)
		a.Target = door
		if err := c.apply(a); err != nil {
			return err
		}
		if round >= 8 || g.Turn.Move != rules.MoveInProgress || g.Turn.MoveLeft == 0 || g.CurrentHero() != h {
			return nil
		}
		path, door = c.plan(p)
		if path == nil || len(path) > g.Turn.MoveLeft {
			return nil // the door is open; the rest is up to the player
		}
	}
}

// walk moves h along a path over known squares, opening known closed doors
// on the way (a free action). ok is false when the hero was stopped (a
// monster, a trap, a blocked doorway or the end of the turn).
func (c *Controller) walk(h *rules.Hero, path []Pos) (bool, error) {
	g := c.G
	for len(path) > 0 {
		door, i := -1, len(path)
		prev := h.Pos
		for k, q := range path {
			if di := g.Dungeon.DoorBetween(prev, q); di >= 0 && !g.Doors[di].Open {
				door, i = di, k
				break
			}
			prev = q
		}
		if i > 0 {
			a := c.heroAction(rules.ActMove)
			a.Path = path[:i]
			if err := c.apply(a); err != nil {
				return false, err
			}
			if h.Pos != path[i-1] || g.CurrentHero() != h {
				return false, nil
			}
		}
		if door < 0 {
			return true, nil
		}
		a := c.heroAction(rules.ActOpenDoor)
		a.Target = door
		if err := c.apply(a); err != nil {
			return false, err
		}
		path = path[i:]
		if g.Turn.Move != rules.MoveInProgress || g.Turn.MoveLeft == 0 {
			return false, nil
		}
		if m := g.MonsterAt(path[0]); m != nil && m.Revealed {
			c.Msg = fmt.Sprintf("A %s blocks the doorway.", m.Type)
			return false, nil
		}
	}
	return true, nil
}

// plan returns the route for a click on p. For an explored square it is
// PathTo(p) and door is -1. For an unexplored square it is the route to the
// front of the known, closed door that leads into the unexplored area
// nearest to p, and door is that door's id (to be opened on arrival). Only
// what the heroes know is used: explored squares and known doors, so a
// click never reveals the hidden layout, secret doors or chests.
func (c *Controller) plan(p Pos) ([]Pos, int) {
	g := c.G
	h := g.CurrentHero()
	d := g.Dungeon
	if h == nil || !d.In(p) {
		return nil, -1
	}
	if g.Revealed[d.Idx(p)] || h.Effects.PassRock {
		return c.PathTo(p), -1
	}
	var best []Pos
	bestDoor, bestDist := -1, 0
	for di, dr := range d.Doors {
		if g.Doors[di].Open || !g.DoorKnown(di) {
			continue
		}
		front, behind := dr.A, dr.B
		if !g.Revealed[d.Idx(front)] {
			front, behind = behind, front
		}
		if !g.Revealed[d.Idx(front)] || g.Revealed[d.Idx(behind)] {
			continue
		}
		path := []Pos{}
		if front != h.Pos {
			if path = c.PathTo(front); path == nil {
				continue
			}
		}
		dx, dy := behind.X-p.X, behind.Y-p.Y
		dist := dx*dx + dy*dy
		if bestDoor < 0 || dist < bestDist || (dist == bestDist && len(path) < len(best)) {
			best, bestDoor, bestDist = path, di, dist
		}
	}
	return best, bestDoor
}

// PathTo finds the active hero's route to p over explored squares, avoiding
// known traps if possible (otherwise jumping them). Known closed doors
// between explored squares count as passable (moveTo opens them).
func (c *Controller) PathTo(p Pos) []Pos {
	g := c.G
	h := g.CurrentHero()
	if h == nil || !g.Dungeon.In(p) {
		return nil
	}
	d := g.Dungeon
	if !g.Revealed[d.Idx(p)] && !h.Effects.PassRock {
		return nil
	}
	mk := func(traps, doors bool) func(a, b Pos) bool {
		return func(a, b Pos) bool {
			if !g.Revealed[d.Idx(b)] && !h.Effects.PassRock {
				return false
			}
			if !g.HeroCanStep(a, b, h.Effects.PassRock) {
				di := d.DoorBetween(a, b)
				if !doors || di < 0 || !g.DoorKnown(di) || g.SquareBlocked(b) {
					return false
				}
			}
			if m := g.MonsterAt(b); m != nil && m.Revealed && !h.Effects.VeilOfMist {
				return false
			}
			return traps || b == p || g.KnownTrapAt(b) < 0
		}
	}
	goal := func(q Pos) bool { return q == p }
	for _, opt := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		if path := g.FindPath(h.Pos, goal, mk(opt[0], opt[1])); path != nil {
			return path
		}
	}
	return nil
}

func (c *Controller) zargonClick(p Pos) error {
	g := c.G
	if m := g.MonsterAt(p); m != nil {
		c.Sel = m.ID
		c.Msg = fmt.Sprintf("%s#%d selected (move %d). Click a square to move, a hero to attack.", m.Type, m.ID, c.monsterMoveLimit(m))
		return nil
	}
	m := g.MonsterByID(c.Sel)
	if m == nil || m.Dead {
		c.Msg = "Select a monster first."
		return nil
	}
	if h := g.HeroAt(p); h != nil {
		return c.apply(rules.Action{Type: rules.ActMonsterAttack, Actor: m.ID, Target: h.ID})
	}
	path := g.FindPath(m.Pos, func(q Pos) bool { return q == p }, func(a, b Pos) bool {
		return g.EdgePassable(a, b) && !g.SquareBlocked(b) && g.HeroAt(b) == nil
	})
	if path == nil {
		c.Msg = "The monster cannot get there."
		return nil
	}
	return c.apply(rules.Action{Type: rules.ActMonsterMove, Actor: m.ID, Path: path})
}

func (c *Controller) monsterMoveLimit(m *rules.Monster) int {
	if c.G.Phase == rules.PhaseRest {
		return m.Move
	}
	return m.MoveLeft
}

// ---------------------------------------------------------------- helpers

func (c *Controller) anyAttackable() bool {
	h := c.G.CurrentHero()
	for _, m := range c.G.Monsters {
		if c.G.CanAttack(h, m) {
			return true
		}
	}
	return false
}

func (c *Controller) adjacentDoor() *int {
	g := c.G
	h := g.CurrentHero()
	if h == nil {
		return nil
	}
	if h.Pos == g.Dungeon.Exit.Pos && g.ExitKnown() && !g.ExitOpen {
		v := rules.ExitDoor
		return &v
	}
	for i, dr := range g.Dungeon.Doors {
		if (dr.A == h.Pos || dr.B == h.Pos) && g.DoorKnown(i) && !g.Doors[i].Open {
			v := i
			return &v
		}
	}
	return nil
}

func (c *Controller) lootNear() bool {
	h := c.G.CurrentHero()
	for _, l := range c.G.Loot {
		if l.Pos == h.Pos || l.Pos.Adjacent(h.Pos) {
			return true
		}
	}
	return false
}

func (c *Controller) canLeave() bool {
	g := c.G
	h := g.CurrentHero()
	return g.Dungeon.IsStairs(h.Pos) || (h.Pos == g.Dungeon.Exit.Pos && g.ExitOpen)
}

// Highlights returns the squares to mark on the map.
func (c *Controller) Highlights() []render.Highlight {
	g := c.G
	var out []render.Highlight
	add := func(p Pos, k render.HighlightKind) { out = append(out, render.Highlight{Pos: p, Kind: k}) }
	if c.HumanZargonTurn() {
		if m := g.MonsterByID(c.Sel); m != nil && !m.Dead {
			add(m.Pos, render.HLSelected)
		}
		if c.Hover != nil {
			add(*c.Hover, render.HLHover)
		}
		return out
	}
	h := g.CurrentHero()
	if h == nil {
		return out
	}
	// Reachable squares this turn.
	if g.Turn.Move == rules.MoveInProgress && g.Turn.MoveLeft > 0 && c.Mode == ModeNormal {
		dist := c.reach(h)
		for i, v := range dist {
			if v > 0 && v <= g.Turn.MoveLeft {
				add(g.Dungeon.PosOf(i), render.HLReach)
			}
		}
	}
	for _, m := range g.Monsters {
		if !g.Turn.ActionDone && g.CanAttack(h, m) {
			add(m.Pos, render.HLTarget)
		}
	}
	if c.Hover != nil {
		if c.Mode == ModeNormal && g.Turn.Move != rules.MoveDone && !g.Turn.Ended {
			path, _ := c.plan(*c.Hover)
			// Only the part the hero can walk this turn (before the roll
			// the movement is not known yet).
			if g.Turn.Move == rules.MoveInProgress && len(path) > g.Turn.MoveLeft {
				path = path[:g.Turn.MoveLeft]
			}
			for _, p := range path {
				add(p, render.HLPath)
			}
		}
		add(*c.Hover, render.HLHover)
	}
	return out
}

// reach: BFS distances over known, safe squares from the hero.
func (c *Controller) reach(h *rules.Hero) []int {
	g := c.G
	d := g.Dungeon
	dist := make([]int, len(d.Squares))
	for i := range dist {
		dist[i] = -1
	}
	dist[d.Idx(h.Pos)] = 0
	q := []Pos{h.Pos}
	for i := 0; i < len(q); i++ {
		p := q[i]
		for _, o := range dungeon.Dirs {
			n := p.Add(o)
			if !d.In(n) || dist[d.Idx(n)] >= 0 || !g.Revealed[d.Idx(n)] || !g.HeroCanStep(p, n, false) || g.KnownTrapAt(n) >= 0 {
				continue
			}
			if m := g.MonsterAt(n); m != nil && m.Revealed {
				continue
			}
			dist[d.Idx(n)] = dist[d.Idx(p)] + 1
			q = append(q, n)
		}
	}
	return dist
}

// ---------------------------------------------------------------- save/load

// Save writes the game as JSON.
func (c *Controller) Save(path string) error {
	b, err := json.MarshalIndent(c.G, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Load reads a game written by Save.
func (c *Controller) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var g rules.Game
	if err := json.Unmarshal(b, &g); err != nil {
		return err
	}
	c.G, c.Mode, c.Sel = &g, ModeNormal, -1
	c.bot = bot.New()
	return nil
}
