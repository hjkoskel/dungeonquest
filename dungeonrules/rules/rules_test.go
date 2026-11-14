package rules

import (
	"encoding/json"
	"testing"

	"dungeonrules/dungeon"
)

func newTestGame(t *testing.T, seed uint64) *Game {
	t.Helper()
	g, err := NewGame(GameConfig{Seed: seed, Dungeon: dungeon.DefaultConfig(), Rules: DefaultRules()})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func snapshot(t *testing.T, g *Game) string {
	t.Helper()
	b, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// freeNeighbour finds a walkable empty square next to p inside the start room.
func freeNeighbour(g *Game, p Pos) (Pos, bool) {
	for _, o := range dungeon.Dirs {
		q := p.Add(o)
		if g.HeroCanStep(p, q, false) && !g.figureAt(q) && !g.Dungeon.IsStairs(q) && g.TrapAt(q) < 0 {
			return q, true
		}
	}
	return Pos{}, false
}

func TestNewGameSetup(t *testing.T) {
	g := newTestGame(t, 5)
	if len(g.Heroes) != 4 || g.Phase != PhaseHeroes || g.CurrentHero().Class != "Barbarian" {
		t.Fatalf("unexpected setup: %d heroes, phase %s", len(g.Heroes), g.Phase)
	}
	for _, h := range g.Heroes {
		if !g.Dungeon.IsStairs(h.Pos) {
			t.Fatalf("%s does not start on the stairs", h.Name)
		}
	}
	if n := len(g.HeroByID(3).Spells); n != 9 {
		t.Fatalf("wizard should have 9 spells, has %d", n)
	}
	if n := len(g.HeroByID(2).Spells); n != 3 {
		t.Fatalf("elf should have 3 spells, has %d", n)
	}
}

func TestDuplicateSpellGroupsRejected(t *testing.T) {
	_, err := NewGame(GameConfig{Seed: 1, Dungeon: dungeon.DefaultConfig(), Heroes: []HeroSetup{
		{Class: "Elf", SpellGroups: []string{"fire"}},
		{Class: "Wizard", SpellGroups: []string{"fire", "air", "water"}},
	}})
	if err == nil {
		t.Fatal("expected error for shared spell group")
	}
}

func TestRejectedActionsDoNotChangeState(t *testing.T) {
	g := newTestGame(t, 11)
	before := snapshot(t, g)
	bad := []Action{
		{Type: ActMove, Actor: 0, Path: []Pos{{X: 0, Y: 0}}}, // no roll yet
		{Type: ActEndTurn, Actor: 2},                         // not Elf's turn
		{Type: ActAttack, Actor: 0, Target: 0},               // boss not adjacent
		{Type: ActCast, Actor: 0, Spell: "genie", Target: 0}, // barbarian has no spells
		{Type: ActLeave + "x", Actor: 0},                     // unknown
		{Type: ActMonsterMove, Actor: 0},                     // wrong phase
		{Type: ActOpenDoor, Actor: 0, Target: 9999},          // no door
		{Type: ActSearchTreasure, Actor: 0},                  // fine? start room: allowed; keep last
	}
	for _, a := range bad[:len(bad)-1] {
		if _, err := g.Apply(a); err == nil {
			t.Fatalf("action %+v should fail", a)
		}
		if snapshot(t, g) != before {
			t.Fatalf("rejected action %+v changed the state", a)
		}
	}
}

func TestMoveActThenNoMoreMovement(t *testing.T) {
	g := newTestGame(t, 21)
	h := g.CurrentHero()
	if _, err := g.Apply(Action{Type: ActRollMove, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	q, ok := freeNeighbour(g, h.Pos)
	if !ok {
		t.Skip("no free neighbour")
	}
	if _, err := g.Apply(Action{Type: ActMove, Actor: h.ID, Path: []Pos{q}}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Apply(Action{Type: ActSearchTraps, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	if g.Turn.Move != MoveDone {
		t.Fatal("acting after moving must end movement")
	}
	r, _ := freeNeighbour(g, h.Pos)
	if _, err := g.Apply(Action{Type: ActMove, Actor: h.ID, Path: []Pos{r}}); err == nil {
		t.Fatal("moving after the action should be rejected")
	}
	if _, err := g.Apply(Action{Type: ActSearchSecret, Actor: h.ID}); err != ErrActionUsed {
		t.Fatalf("second action: got %v, want ErrActionUsed", err)
	}
}

func addTrap(g *Game, p Pos, kind dungeon.TrapKind, discovered bool) int {
	id := len(g.Dungeon.Traps)
	g.Dungeon.Traps = append(g.Dungeon.Traps, dungeon.Trap{ID: id, Pos: p, Kind: kind, Detectable: true})
	g.Traps = append(g.Traps, TrapState{Discovered: discovered})
	return id
}

func TestPitTrapEndsTurn(t *testing.T) {
	g := newTestGame(t, 33)
	h := g.CurrentHero()
	q, ok := freeNeighbour(g, h.Pos)
	if !ok {
		t.Skip("no free neighbour")
	}
	addTrap(g, q, dungeon.TrapPit, false)
	g.Apply(Action{Type: ActRollMove, Actor: h.ID})
	if _, err := g.Apply(Action{Type: ActMove, Actor: h.ID, Path: []Pos{q}}); err != nil {
		t.Fatal(err)
	}
	if h.Pos != q || !h.InPit || h.Body != h.MaxBody-1 || !g.Turn.Ended {
		t.Fatalf("pit not sprung correctly: pos %v pit %v body %d ended %v", h.Pos, h.InPit, h.Body, g.Turn.Ended)
	}
	if _, err := g.Apply(Action{Type: ActSearchTraps, Actor: h.ID}); err != ErrTurnEnded {
		t.Fatalf("got %v, want ErrTurnEnded", err)
	}
	if g.AttackDice(h) != (BaseAttack+Weapons[h.Weapon].Bonus)-1 {
		t.Fatal("pit should cost one attack die")
	}
}

func TestCannotStopOnKnownTrap(t *testing.T) {
	g := newTestGame(t, 34)
	h := g.CurrentHero()
	q, ok := freeNeighbour(g, h.Pos)
	if !ok {
		t.Skip("no free neighbour")
	}
	addTrap(g, q, dungeon.TrapSpear, true)
	g.Apply(Action{Type: ActRollMove, Actor: h.ID})
	if _, err := g.Apply(Action{Type: ActMove, Actor: h.ID, Path: []Pos{q}}); err == nil {
		t.Fatal("stopping on a known trap must be rejected")
	}
}

func TestDoorBlocksSight(t *testing.T) {
	for seed := uint64(1); seed < 20; seed++ {
		g := newTestGame(t, seed)
		for i, dr := range g.Dungeon.Doors {
			if dr.Kind != dungeon.DoorNormal {
				continue
			}
			if g.figureAt(dr.A) || g.figureAt(dr.B) {
				continue
			}
			if g.LOS(dr.A, dr.B) {
				t.Fatalf("seed %d: closed door %d does not block sight", seed, i)
			}
			g.Doors[i].Open = true
			if !g.LOS(dr.A, dr.B) {
				t.Fatalf("seed %d: open door %d blocks sight", seed, i)
			}
			return
		}
	}
}

func TestAttackDamageMatchesDice(t *testing.T) {
	g := newTestGame(t, 44)
	h := g.CurrentHero()
	q, ok := freeNeighbour(g, h.Pos)
	if !ok {
		t.Skip("no free neighbour")
	}
	m := newMonster(len(g.Monsters), MonsterDefs["Orc"], q, false)
	m.Body, m.MaxBody = 10, 10
	m.Revealed = true
	g.Monsters = append(g.Monsters, m)
	ev, err := g.Apply(Action{Type: ActAttack, Actor: h.ID, Target: m.ID})
	if err != nil {
		t.Fatal(err)
	}
	var atk *Event
	for i := range ev {
		if ev[i].Kind == "attack" {
			atk = &ev[i]
		}
	}
	if atk == nil || len(atk.Combat) != (BaseAttack+Weapons[h.Weapon].Bonus) {
		t.Fatalf("attack event missing or wrong dice count: %+v", atk)
	}
	if m.Body != 10-atk.Amount {
		t.Fatalf("monster body %d, expected %d", m.Body, 10-atk.Amount)
	}
}

func TestRevisedMovementRoll(t *testing.T) {
	for seed := uint64(1); seed < 30; seed++ {
		g := newTestGame(t, seed)
		h := g.CurrentHero()
		g.Apply(Action{Type: ActRollMove, Actor: h.ID})
		want := min(MaxMovement, max(BaseMovement, g.Turn.MoveRoll[0]+g.Turn.MoveRoll[1]))
		if g.Turn.MoveLeft != want {
			t.Fatalf("seed %d: move %d, want %d", seed, g.Turn.MoveLeft, want)
		}
	}
	g, _ := NewGame(GameConfig{Seed: 1, Dungeon: dungeon.DefaultConfig(), Rules: OriginalRules()})
	h := g.CurrentHero()
	g.Apply(Action{Type: ActRollMove, Actor: h.ID})
	if g.Turn.MoveLeft != g.Turn.MoveRoll[0]+g.Turn.MoveRoll[1] {
		t.Fatal("original rules: movement must equal the roll")
	}
}

func TestMonsterMovementRolledWithinLimits(t *testing.T) {
	g := newTestGame(t, 8)
	for _, m := range g.Monsters {
		m.Revealed = true
	}
	g.startZargonTurn()
	for _, m := range g.Monsters {
		if !m.Disabled && (m.MoveLeft < m.MinMove || m.MoveLeft > m.Move) {
			t.Fatalf("%s move %d outside [%d,%d]", m.label(), m.MoveLeft, m.MinMove, m.Move)
		}
	}
}

func TestComatoseCannotDefendAndBraceAddsDie(t *testing.T) {
	g := newTestGame(t, 3)
	h := g.CurrentHero()
	base := g.DefendDice(h)
	if _, err := g.Apply(Action{Type: ActDefend, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	if g.DefendDice(h) != base+1 {
		t.Fatal("brace should add one defend die")
	}
	h.Mind = 0
	if g.DefendDice(h) != 0 {
		t.Fatal("comatose hero must not defend (revised rules)")
	}
	g.Config.Rules.RevisedComatose = false
	if g.DefendDice(h) != 3 { // original shock: 2 dice (+1 brace)
		t.Fatalf("original shock defend dice = %d", g.DefendDice(h))
	}
}

func TestRestHealsOrAmbushes(t *testing.T) {
	g := newTestGame(t, 12)
	h := g.CurrentHero()
	h.Body = 2
	monsters := len(g.Monsters)
	if _, err := g.Apply(Action{Type: ActRest, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	if h.Body != h.MaxBody && len(g.Monsters) == monsters && !hasEvent(g, "Monsters surprise") {
		t.Fatal("rest must heal, bring wandering monsters or be surprised")
	}
}

func hasEvent(g *Game, prefix string) bool {
	for _, e := range g.Log {
		if len(e.Msg) >= len(prefix) && e.Msg[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

func TestRestNoiseDrawsMonsters(t *testing.T) {
	g := newTestGame(t, 12)
	h := g.CurrentHero()
	// Open every door so monsters can hear and walk to the stairs.
	for i := range g.Doors {
		g.Doors[i].Open = true
	}
	// Put an orc at walking distance 3 from the hero, out of sight if possible.
	path := g.FindPath(h.Pos, func(p Pos) bool { return h.Pos.Manhattan(p) >= 3 && !g.figureAt(p) }, func(p, q Pos) bool { return g.monsterCanStep(p, q) })
	if path == nil {
		t.Skip("no square at distance 3")
	}
	m := newMonster(len(g.Monsters), MonsterDefs["Orc"], path[len(path)-1], false)
	g.Monsters = append(g.Monsters, m)
	if g.anyMonsterInSight() {
		m.Revealed = false // unrevealed monsters do not block resting
	}
	if _, err := g.Apply(Action{Type: ActRest, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	if !hasEvent(g, "Monsters surprise") {
		t.Fatal("a nearby orc should surprise the resting party")
	}
}

func TestExitDoorAndStairsOutcomes(t *testing.T) {
	// Leaving by the stairs without the goal is a retreat.
	g := newTestGame(t, 2)
	for g.Phase == PhaseHeroes {
		h := g.CurrentHero()
		if _, err := g.Apply(Action{Type: ActLeave, Actor: h.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if g.Outcome != OutcomeRetreat {
		t.Fatalf("outcome %s, want retreat", g.Outcome)
	}

	// Objectives achieved and everyone out of the exit door: victory.
	g = newTestGame(t, 2)
	d := g.Dungeon
	g.BossKilled = true
	g.Monsters[d.Goal.MonsterID].Dead = true
	if d.Goal.NeedsArtifact() {
		g.Heroes[0].Artifacts = []string{d.Goal.Artifact}
		g.ArtifactFound = true
	}
	g.updateGoal()
	if !g.GoalDone {
		t.Fatal("goal should be done")
	}
	for g.Phase == PhaseHeroes {
		h := g.CurrentHero()
		h.Pos = d.Exit.Pos
		g.Revealed[d.Idx(d.Exit.Pos)] = true
		if !g.ExitOpen {
			if _, err := g.Apply(Action{Type: ActOpenDoor, Actor: h.ID, Target: ExitDoor}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := g.Apply(Action{Type: ActLeave, Actor: h.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if g.Outcome != OutcomeVictory {
		t.Fatalf("outcome %s, want victory", g.Outcome)
	}
}

func TestArtifactDroppedOrLost(t *testing.T) {
	g := newTestGame(t, 4)
	a, b := g.Heroes[0], g.Heroes[1]
	a.Artifacts = []string{"Spirit Blade"}
	g.killHero(a, "test") // b is in the same room (stairs)
	if len(g.Loot) != 1 || g.Loot[0].Items["broadsword"] != 1 {
		t.Fatalf("all possessions should be dropped: %+v", g.Loot)
	}
	// Even with nobody around, possessions stay on the floor.
	for _, o := range g.Heroes[2:] {
		o.Escaped = true
	}
	b.Gold = 40
	bpos := b.Pos
	g.killHero(b, "test")
	if len(g.Loot) != 2 || g.Loot[1].Gold != 40 || g.Loot[1].Pos != bpos || g.ArtifactLost {
		t.Fatalf("second hero's possessions not dropped: %+v", g.Loot)
	}
	c := g.Heroes[2]
	c.Escaped = false
	c.Pos = g.Loot[0].Pos
	if err := g.pickUp(c); err != nil || !c.HasArtifact("Spirit Blade") || c.Items["broadsword"] != 1 {
		t.Fatalf("pick up failed: %v %+v", err, c)
	}
	if err := Equip(c, "broadsword"); err != nil || c.Weapon != "broadsword" {
		t.Fatalf("equip failed: %v", err)
	}
}

func TestHumanZargonIsNotAutoPlayed(t *testing.T) {
	g, _ := NewGame(GameConfig{Seed: 5, Dungeon: dungeon.DefaultConfig(), Rules: DefaultRules(), HumanZargon: true})
	for g.Phase == PhaseHeroes {
		g.Apply(Action{Type: ActEndTurn, Actor: g.CurrentHero().ID})
	}
	if ran, _ := g.RunAI(); ran || g.Phase != PhaseZargon {
		t.Fatal("RunAI must not play a human Zargon")
	}
	if _, err := g.Apply(Action{Type: ActEndZargonTurn}); err != nil || g.Phase != PhaseHeroes {
		t.Fatal("human Zargon ends the turn with an action")
	}
}

func TestHumanZargonMovesDuringRest(t *testing.T) {
	g, err := NewGame(GameConfig{Seed: 12, Dungeon: dungeon.DefaultConfig(), Rules: DefaultRules(), HumanZargon: true})
	if err != nil {
		t.Fatal(err)
	}
	h := g.CurrentHero()
	for i := range g.Doors {
		g.Doors[i].Open = true
	}
	path := g.FindPath(h.Pos, func(p Pos) bool { return h.Pos.Manhattan(p) >= 3 && !g.figureAt(p) }, func(p, q Pos) bool { return g.monsterCanStep(p, q) })
	if path == nil {
		t.Skip("no square at distance 3")
	}
	m := newMonster(len(g.Monsters), MonsterDefs["Orc"], path[len(path)-1], false)
	g.Monsters = append(g.Monsters, m)
	body := h.Body
	if _, err := g.Apply(Action{Type: ActRest, Actor: h.ID}); err != nil {
		t.Fatal(err)
	}
	if g.Phase != PhaseRest || !containsInt(g.Rest.Listeners, m.ID) {
		t.Fatalf("expected an open rest window with the orc listening, phase %s", g.Phase)
	}
	if _, err := g.Apply(Action{Type: ActEndTurn, Actor: h.ID}); err == nil {
		t.Fatal("heroes must wait while Zargon resolves the rest")
	}
	// Zargon walks the orc next to the hero and attacks.
	toHero := g.FindPath(m.Pos, func(p Pos) bool { return p.Adjacent(h.Pos) && g.EdgePassable(p, h.Pos) && !g.figureAt(p) },
		func(p, q Pos) bool { return g.monsterCanStep(p, q) && g.HeroAt(q) == nil })
	if len(toHero) > 0 {
		if _, err := g.Apply(Action{Type: ActMonsterMove, Actor: m.ID, Path: toHero}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.Apply(Action{Type: ActMonsterAttack, Actor: m.ID, Target: h.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Apply(Action{Type: ActEndRest}); err != nil {
		t.Fatal(err)
	}
	if g.Phase != PhaseHeroes || g.Rest != nil || h.Body > body || !hasEvent(g, "Monsters surprise") {
		t.Fatalf("surprised rest must not heal: phase %s body %d->%d", g.Phase, body, h.Body)
	}
	if m.Moved || m.Acted {
		t.Fatal("rest movement must not use up the monster's next Zargon turn")
	}
}

func TestMonsterMinimumMoveIsZero(t *testing.T) {
	for name, d := range MonsterDefs {
		if d.MinMove != 0 {
			t.Fatalf("%s MinMove = %d, want 0", name, d.MinMove)
		}
	}
}
