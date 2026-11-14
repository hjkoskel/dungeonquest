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
