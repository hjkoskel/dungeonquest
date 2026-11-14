package rules

import (
	"fmt"

	"dungeonrules/dice"
	"dungeonrules/dungeon"
	"dungeonrules/rng"
)

// DefaultParty returns the four classic heroes with the booklet's suggested
// spell split (Elf: earth, Wizard: fire, air, water).
func DefaultParty() []HeroSetup {
	return []HeroSetup{
		{Class: "Barbarian", Name: "Barbarian"},
		{Class: "Dwarf", Name: "Dwarf"},
		{Class: "Elf", Name: "Elf", SpellGroups: []string{"earth"}},
		{Class: "Wizard", Name: "Wizard", SpellGroups: []string{"fire", "air", "water"}},
	}
}

// NewHero creates a fresh level-1 hero.
func NewHero(id int, s HeroSetup) (*Hero, error) {
	c, ok := Classes[s.Class]
	if !ok {
		return nil, fmt.Errorf("unknown hero class %q", s.Class)
	}
	if len(s.SpellGroups) != c.SpellGroups {
		return nil, fmt.Errorf("%s must choose %d spell group(s), got %d", s.Class, c.SpellGroups, len(s.SpellGroups))
	}
	for _, gname := range s.SpellGroups {
		if _, ok := SpellGroups[gname]; !ok {
			return nil, fmt.Errorf("unknown spell group %q", gname)
		}
	}
	name := s.Name
	if name == "" {
		name = s.Class
	}
	h := &Hero{
		ID: id, Name: name, Class: s.Class,
		Body: c.Body, MaxBody: c.Body, Mind: c.Mind, MaxMind: c.Mind,
		Weapon: c.Weapon, Items: map[string]int{},
		SpellGroups: append([]string(nil), s.SpellGroups...),
	}
	h.resetSpells()
	return h, nil
}

func (h *Hero) resetSpells() {
	h.Spells = nil
	for _, gname := range GroupOrder {
		if indexOf(h.SpellGroups, gname) >= 0 {
			h.Spells = append(h.Spells, SpellGroups[gname]...)
		}
	}
}

// NewGame generates the dungeon for cfg.Seed and sets up the quest.
func NewGame(cfg GameConfig) (*Game, error) {
	d, err := dungeon.Generate(cfg.Seed, cfg.Dungeon)
	if err != nil {
		return nil, err
	}
	g := &Game{
		Config:  cfg,
		Dungeon: d,
		RNG:     rng.Derive(cfg.Seed, "game"),
		Phase:   PhaseHeroes,
		Round:   1,
	}

	// Heroes.
	if len(cfg.Party) > 0 {
		for i, ph := range cfg.Party {
			h := *ph // copy: the caller's campaign state is not mutated
			h.ID = i
			h.Items = copyItems(ph.Items)
			h.Armour = append([]string(nil), ph.Armour...)
			h.SpellGroups = append([]string(nil), ph.SpellGroups...)
			h.Artifacts = append([]string(nil), ph.Artifacts...)
			h.Escaped, h.InPit, h.Searched, h.LeftBy = false, false, nil, ""
			h.Effects = HeroEffects{}
			h.resetSpells()
			if h.Dead {
				return nil, fmt.Errorf("hero %s is dead", h.Name)
			}
			g.Heroes = append(g.Heroes, &h)
		}
	} else {
		setups := cfg.Heroes
		if len(setups) == 0 {
			setups = DefaultParty()
		}
		for i, s := range setups {
			h, err := NewHero(i, s)
			if err != nil {
				return nil, err
			}
			g.Heroes = append(g.Heroes, h)
		}
	}
	if len(g.Heroes) == 0 || len(g.Heroes) > 4 {
		return nil, fmt.Errorf("party must have 1-4 heroes, got %d", len(g.Heroes))
	}
	seenGroup := map[string]string{}
	for _, h := range g.Heroes {
		for _, gname := range h.SpellGroups {
			if other, dup := seenGroup[gname]; dup {
				return nil, fmt.Errorf("spell group %q taken by both %s and %s", gname, other, h.Name)
			}
			seenGroup[gname] = h.Name
		}
	}
	// Everyone starts on the stairway (sharing stairs squares is allowed).
	for i, h := range g.Heroes {
		h.Pos = d.Stairs[i%len(d.Stairs)]
	}

	// Monsters.
	for _, sp := range d.Monsters {
		def, ok := MonsterDefs[sp.Type]
		if !ok {
			return nil, fmt.Errorf("unknown monster type %q", sp.Type)
		}
		g.Monsters = append(g.Monsters, newMonster(sp.ID, def, sp.Pos, sp.Boss))
	}

	g.Doors = make([]DoorState, len(d.Doors))
	g.Traps = make([]TrapState, len(d.Traps))
	g.Chests = make([]ChestState, len(d.Chests))
	g.Revealed = make([]bool, len(d.Squares))
	g.Fallen = make([]bool, len(d.Squares))
	for i := range TreasureDeck {
		g.Deck = append(g.Deck, i)
	}

	g.log("quest_start", "", "", "Quest begins (seed %d). %s Then leave through the wooden exit door.", cfg.Seed, g.goalText())
	g.revealRoom(d.StartRoom)
	for _, h := range g.Heroes {
		g.revealFrom(h)
	}
	g.startHeroTurn(0)
	return g, nil
}

func newMonster(id int, def MonsterDef, p Pos, boss bool) *Monster {
	return &Monster{
		ID: id, Type: def.Name, Pos: p,
		Body: def.Body, MaxBody: def.Body, Mind: def.Mind,
		Attack: def.Attack, Defend: def.Defend, Move: def.Move, MinMove: def.MinMove, MoveLeft: def.Move,
		Undead: def.Undead, Boss: boss,
	}
}

func copyItems(m map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// CurrentHero returns the active hero during PhaseHeroes, else nil.
func (g *Game) CurrentHero() *Hero {
	if g.Phase != PhaseHeroes || g.Turn.Hero < 0 || g.Turn.Hero >= len(g.Heroes) {
		return nil
	}
	return g.Heroes[g.Turn.Hero]
}

// HeroByID returns a hero or nil.
func (g *Game) HeroByID(id int) *Hero {
	if id < 0 || id >= len(g.Heroes) {
		return nil
	}
	return g.Heroes[id]
}

// MonsterByID returns a monster or nil.
func (g *Game) MonsterByID(id int) *Monster {
	if id < 0 || id >= len(g.Monsters) {
		return nil
	}
	return g.Monsters[id]
}

// startHeroTurn activates the first hero at index >= i that is on the board,
// or begins Zargon's turn when none is left.
func (g *Game) startHeroTurn(i int) {
	for ; i < len(g.Heroes); i++ {
		if h := g.Heroes[i]; h.OnBoard() {
			g.Phase = PhaseHeroes
			g.Turn = TurnState{Hero: i}
			h.Effects.Brace = false
			if g.Config.Rules.RevisedComatose && h.Mind == 0 && !g.anyMonsterInSight() {
				h.Mind = 1
				g.log("recover", h.Name, "", "%s recovers from the coma (1 Mind)", h.Name)
			}
			return
		}
	}
	g.startZargonTurn()
}

func (g *Game) nextHero() {
	g.endMovement()
	g.startHeroTurn(g.Turn.Hero + 1)
}

func (g *Game) startZargonTurn() {
	g.Phase = PhaseZargon
	g.Turn = TurnState{Hero: -1}
	g.log("zargon_turn", "Zargon", "", "Round %d: Zargon's turn", g.Round)
	g.explodeFirebursts()
	for _, m := range g.Monsters {
		m.Moved, m.Acted, m.Disabled = false, false, false
		if m.Dead {
			continue
		}
		if m.Effects.Asleep {
			roll := dice.Red(g.RNG, max(1, m.Mind))
			if dice.CountAtLeast(roll, 6) > 0 {
				m.Effects.Asleep = false
				g.logRed("wake", m.label(), "", roll, "%s wakes up", m.label())
			} else {
				m.Disabled = true
			}
		}
		if m.Effects.SkipTurns > 0 {
			m.Effects.SkipTurns--
			m.Disabled = true
		}
		m.MoveLeft = m.Move
		if g.Config.Rules.RevisedMonsterMovement && m.Revealed && !m.Disabled {
			roll := dice.Red(g.RNG, 2)
			m.MoveLeft = min(m.Move, max(m.MinMove, dice.Sum(roll)))
			g.logRed("monster_roll", m.label(), "", roll, "%s may move %d", m.label(), m.MoveLeft)
		}
	}
}

// ZargonIsAI reports whether the built-in AI plays Zargon.
func (g *Game) ZargonIsAI() bool { return !g.Config.HumanZargon }

// RunAI plays Zargon's turn when it is Zargon's turn and Zargon is the AI.
// It returns false when nothing was done (heroes' turn, human Zargon, game
// over), so a client loop can call it after every hero action.
func (g *Game) RunAI() (bool, error) {
	if g.Phase != PhaseZargon || !g.ZargonIsAI() {
		return false, nil
	}
	return true, g.PlayZargonTurn()
}

// anyMonsterInSight reports whether any hero sees a revealed monster
// (i.e. a combat encounter is going on).
func (g *Game) anyMonsterInSight() bool {
	for _, h := range g.Heroes {
		if h.OnBoard() && len(g.VisibleMonsters(h)) > 0 {
			return true
		}
	}
	return false
}

func (g *Game) goalText() string {
	d := g.Dungeon
	boss := d.Monsters[d.Goal.MonsterID].Type
	switch d.Goal.Kind {
	case dungeon.GoalArtifact:
		return fmt.Sprintf("Recover the %s guarded by the %s.", d.Goal.Artifact, boss)
	case dungeon.GoalBoth:
		return fmt.Sprintf("Slay the %s and recover the %s.", boss, d.Goal.Artifact)
	}
	return fmt.Sprintf("Slay the %s.", boss)
}

// updateGoal recomputes whether the objectives are achieved (boss dead and/or
// artifact in the hands of a hero still in the dungeon or already out).
func (g *Game) updateGoal() {
	goal := g.Dungeon.Goal
	done := !goal.NeedsBoss() || g.BossKilled
	if goal.NeedsArtifact() {
		held := g.ArtifactOut
		for _, h := range g.Heroes {
			if h.OnBoard() && h.HasArtifact(goal.Artifact) {
				held = true
			}
		}
		done = done && held
	}
	if done && !g.GoalDone {
		g.log("goal", "", "", "Quest objectives achieved! Find the wooden exit door.")
	}
	g.GoalDone = done
}

// questComplete: objectives achieved and the party left via the exit door
// (with the artifact, when one is required).
func (g *Game) questComplete() bool {
	goal := g.Dungeon.Goal
	if goal.NeedsBoss() && !g.BossKilled {
		return false
	}
	if goal.NeedsArtifact() && !g.ArtifactOut {
		return false
	}
	for _, h := range g.Heroes {
		if h.LeftBy == "exit" {
			return true
		}
	}
	return false
}

func (g *Game) endZargonTurn() {
	g.Round++
	if g.Config.Rules.MaxRounds > 0 && g.Round > g.Config.Rules.MaxRounds {
		g.finish(OutcomeTimeout)
		return
	}
	g.startHeroTurn(0)
}

func (g *Game) finish(o Outcome) {
	if g.Phase == PhaseOver {
		return
	}
	g.Phase = PhaseOver
	g.Outcome = o
	g.log("quest_end", "", "", "Quest over: %s", o)
}

// checkOutcome ends the quest when no hero remains on the board.
func (g *Game) checkOutcome() {
	if g.Phase == PhaseOver {
		return
	}
	alive, escaped := 0, 0
	for _, h := range g.Heroes {
		if !h.Dead {
			alive++
			if h.Escaped {
				escaped++
			}
		}
	}
	switch {
	case alive == 0:
		g.finish(OutcomeDefeat)
	case escaped == alive:
		if g.questComplete() {
			g.finish(OutcomeVictory)
		} else {
			g.finish(OutcomeRetreat)
		}
	default:
		// The active hero may have died or left during their own turn.
		if g.Phase == PhaseHeroes {
			if h := g.CurrentHero(); h != nil && !h.OnBoard() {
				g.nextHero()
			}
		}
	}
}

func (m *Monster) label() string { return fmt.Sprintf("%s#%d", m.Type, m.ID) }

func (g *Game) log(kind, actor, target, format string, args ...any) {
	g.Log = append(g.Log, Event{Round: g.Round, Kind: kind, Actor: actor, Target: target, Msg: fmt.Sprintf(format, args...)})
}

func (g *Game) logRed(kind, actor, target string, red []int, format string, args ...any) {
	g.log(kind, actor, target, format, args...)
	g.Log[len(g.Log)-1].Red = red
}
