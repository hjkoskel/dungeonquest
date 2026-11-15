package ctrl

import (
	"path/filepath"
	"testing"

	"dungeonrules/dungeon"
	"dungeonrules/render"
	"dungeonrules/rules"
	"dungeonrules/tiles"
)

func newCtrl(t *testing.T, human bool) *Controller {
	t.Helper()
	c, err := New(rules.GameConfig{Seed: 21, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules(), HumanZargon: human})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClickMovesHero(t *testing.T) {
	c := newCtrl(t, false)
	h := c.G.CurrentHero()
	// Any revealed free square two steps away inside the start room.
	var target *Pos
	for _, p := range c.G.Dungeon.Room(c.G.Dungeon.StartRoom).Squares {
		if p.Manhattan(h.Pos) == 2 && c.G.HeroAt(p) == nil && !c.G.Dungeon.IsStairs(p) && c.PathTo(p) != nil {
			q := p
			target = &q
			break
		}
	}
	if target == nil {
		t.Skip("no target square")
	}
	if err := c.Click(*target); err != nil {
		t.Fatal(err)
	}
	if h.Pos != *target {
		t.Fatalf("hero at %v, want %v (%s)", h.Pos, *target, c.Msg)
	}
	if c.G.Turn.Move != rules.MoveInProgress && c.G.Turn.Move != rules.MoveDone {
		t.Fatal("clicking should roll and move")
	}
}

func TestButtonsAndCommands(t *testing.T) {
	c := newCtrl(t, false)
	ids := map[string]bool{}
	for _, b := range c.Buttons() {
		ids[b.ID] = b.Enabled
	}
	for _, want := range []string{"roll", "search_treasure", "end_turn", "auto", "view"} {
		if !ids[want] {
			t.Fatalf("button %s missing or disabled", want)
		}
	}
	if err := c.Command("search traps"); err != nil {
		t.Fatal(err)
	}
	if err := c.Command("search treasure"); err == nil {
		t.Fatal("second action in the same turn must fail")
	}
	if err := c.Command("end"); err != nil {
		t.Fatal(err)
	}
	if c.G.CurrentHero().Class != "Dwarf" {
		t.Fatal("end should pass the turn")
	}
	if err := c.Command("nonsense"); err == nil {
		t.Fatal("unknown command must fail")
	}
	file := filepath.Join(t.TempDir(), "save.json")
	if err := c.Command("save " + file); err != nil {
		t.Fatal(err)
	}
	round := c.G.Round
	c.Command("end")
	if err := c.Command("load " + file); err != nil {
		t.Fatal(err)
	}
	if c.G.CurrentHero().Class != "Dwarf" || c.G.Round != round {
		t.Fatal("load did not restore the saved game")
	}
}

func TestAutoPlaysWholeRoundWithAIZargon(t *testing.T) {
	c := newCtrl(t, false)
	for i := 0; i < 4; i++ {
		if err := c.Press("auto"); err != nil {
			t.Fatal(err)
		}
	}
	if c.G.Round != 2 || c.G.Phase != rules.PhaseHeroes {
		t.Fatalf("after 4 auto turns the AI Zargon should have played: round %d phase %s", c.G.Round, c.G.Phase)
	}
}

func TestHumanZargonWaits(t *testing.T) {
	c := newCtrl(t, true)
	for c.G.Phase == rules.PhaseHeroes {
		c.Command("end")
	}
	if !c.HumanZargonTurn() {
		t.Fatal("human Zargon should be asked to act")
	}
	if err := c.Press("end_zargon"); err != nil {
		t.Fatal(err)
	}
	if c.G.Phase != rules.PhaseHeroes {
		t.Fatal("end_zargon should start the heroes' turn")
	}
}

// Every sprite a scene can use must exist as a tile, and composition works.
func TestSceneUsesKnownTiles(t *testing.T) {
	dir := t.TempDir()
	if err := tiles.Generate(dir); err != nil {
		t.Fatal(err)
	}
	imgs, err := tiles.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := newCtrl(t, false)
	for i := 0; i < 8; i++ {
		c.Press("auto")
	}
	p := c.G.CurrentHero().Pos
	c.Hover = &p
	for _, all := range []bool{false, true} {
		s := render.Build(c.G, render.Options{ShowAll: all, Highlights: c.Highlights()})
		for _, sp := range append(s.Sprites, s.Overlays...) {
			if _, ok := imgs[sp.Name]; !ok {
				t.Fatalf("scene uses unknown tile %q", sp.Name)
			}
		}
		render.AddHUD(&s, c.G, "test")
		img := render.Compose(s, imgs, render.Background)
		w, h := render.BoardSize(c.G.Dungeon)
		if img.Bounds().Dx() != w || img.Bounds().Dy() != h+render.HUDHeight {
			t.Fatalf("frame size %v", img.Bounds())
		}
	}
	for _, name := range tiles.Names() {
		if tiles.MonsterTile("Chaos Warrior") == "monster_unknown" || name == "" {
			t.Fatal("monster tile mapping broken")
		}
	}
}

// Clicking an unexplored square behind a closed door walks to the door,
// opens it and continues into the unexplored area.
func TestClickIntoUnexploredThroughDoor(t *testing.T) {
	for seed := uint64(1); seed <= 30; seed++ {
		c, err := New(rules.GameConfig{Seed: seed, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()})
		if err != nil {
			t.Fatal(err)
		}
		g, d := c.G, c.G.Dungeon
		h := g.CurrentHero()
		for di, dr := range d.Doors {
			if g.Doors[di].Open || !g.DoorKnown(di) {
				continue
			}
			inside, outside := dr.A, dr.B
			if !g.Revealed[d.Idx(inside)] {
				inside, outside = outside, inside
			}
			if !g.Revealed[d.Idx(inside)] || g.Revealed[d.Idx(outside)] {
				continue
			}
			// A target one more step beyond the door, still unexplored.
			var target *Pos
			for _, o := range dungeon.Dirs {
				q := outside.Add(o)
				if q != inside && d.In(q) && !g.Revealed[d.Idx(q)] && d.StaticWalkable(outside, q) && g.MonsterAt(q) == nil && g.TrapAt(q) < 0 && g.MonsterAt(outside) == nil && g.TrapAt(outside) < 0 {
					target = &q
					break
				}
			}
			if target == nil {
				continue
			}
			if path, door := c.plan(*target); path == nil || door != di {
				continue
			}
			if err := c.Press("roll"); err != nil {
				t.Fatal(err)
			}
			g.Turn.MoveLeft = 30 // enough to get anywhere in the start area
			if err := c.Click(*target); err != nil {
				t.Fatal(err)
			}
			if !g.Doors[di].Open {
				t.Fatalf("seed %d: door %d not opened (%s)", seed, di, c.Msg)
			}
			if h.Pos != *target && g.MonsterAt(*target) == nil {
				// A monster revealed behind the door may stop the hero.
				if m := g.MonsterAt(outside); m == nil {
					t.Fatalf("seed %d: hero at %v, want %v (%s)", seed, h.Pos, *target, c.Msg)
				}
			}
			return
		}
	}
	t.Skip("no suitable door found")
}

// A click into the unexplored area is planned from known facts only: the
// route uses explored squares and ends at a known, closed door; hidden
// squares and undiscovered secret doors are never used.
func TestPlanUsesOnlyKnownSquaresAndDoors(t *testing.T) {
	for seed := uint64(1); seed <= 10; seed++ {
		c, err := New(rules.GameConfig{Seed: seed, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()})
		if err != nil {
			t.Fatal(err)
		}
		g, d := c.G, c.G.Dungeon
		for i := range d.Squares {
			p := d.PosOf(i)
			if g.Revealed[i] {
				continue
			}
			path, door := c.plan(p)
			if path == nil {
				continue
			}
			for _, q := range path {
				if !g.Revealed[d.Idx(q)] {
					t.Fatalf("seed %d: plan to %v steps on unexplored %v", seed, p, q)
				}
			}
			if door < 0 || !g.DoorKnown(door) || g.Doors[door].Open {
				t.Fatalf("seed %d: plan to %v ends at door %d (known %v)", seed, p, door, door >= 0 && g.DoorKnown(door))
			}
			end := g.CurrentHero().Pos
			if len(path) > 0 {
				end = path[len(path)-1]
			}
			if dr := d.Doors[door]; end != dr.A && end != dr.B {
				t.Fatalf("seed %d: plan to %v does not end at door %d", seed, p, door)
			}
		}
	}
}

// The path preview stops where the hero's movement for this turn ends.
func TestPathHighlightLimitedToMoveLeft(t *testing.T) {
	c := newCtrl(t, false)
	g := c.G
	if err := c.Press("roll"); err != nil {
		t.Fatal(err)
	}
	h := g.CurrentHero()
	// The farthest explored square with a known route.
	var far Pos
	n := 0
	for i := range g.Dungeon.Squares {
		p := g.Dungeon.PosOf(i)
		if path, _ := c.plan(p); len(path) > n {
			far, n = p, len(path)
		}
	}
	if n < 3 {
		t.Skip("no long path")
	}
	g.Turn.MoveLeft = 2
	c.Hover = &far
	count := 0
	for _, hl := range c.Highlights() {
		if hl.Kind == render.HLPath {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("hero %s: %d path squares highlighted, want 2 (path %d)", h.Name, count, n)
	}
}
