package main

import (
	"math"
	"path/filepath"
	"testing"

	"dungeonrules/dungeon"
	"dungeonrules/ui"
)

func TestProjectRoundTrip(t *testing.T) {
	for rot := 0; rot < 4; rot++ {
		v := newView(30, 20)
		v.rot = rot
		for _, p := range []vec{{0, 0}, {3.25, 7.5}, {29.9, 19.1}, {-2, 4}} {
			s := v.project(p.X, p.Y, 0)
			x, y := v.unproject(s)
			if math.Abs(x-p.X) > 1e-9 || math.Abs(y-p.Y) > 1e-9 {
				t.Fatalf("rot %d: %v -> %v -> (%v,%v)", rot, p, s, x, y)
			}
			dx, dy := v.unprojectDelta(vec{s.X - v.project(0, 0, 0).X, s.Y - v.project(0, 0, 0).Y})
			if math.Abs(dx-p.X) > 1e-9 || math.Abs(dy-p.Y) > 1e-9 {
				t.Fatalf("rot %d delta: %v -> (%v,%v)", rot, p, dx, dy)
			}
		}
	}
}

// Exactly two side faces of a block face the viewer in every rotation, and
// the nearer square always has the larger depth.
func TestFacesAndDepth(t *testing.T) {
	for rot := 0; rot < 4; rot++ {
		v := newView(10, 10)
		v.rot = rot
		n := 0
		for _, d := range dungeon.Dirs {
			if v.faceShade(float64(d.X), float64(d.Y)) > 0 {
				n++
				// A visible face points to a neighbour drawn later.
				if v.depth(5.5+float64(d.X), 5.5+float64(d.Y)) <= v.depth(5.5, 5.5) {
					t.Fatalf("rot %d: visible face %v points away", rot, d)
				}
			}
		}
		if n != 2 {
			t.Fatalf("rot %d: %d visible faces", rot, n)
		}
	}
}

func quickGame(t *testing.T) *ui.App {
	t.Helper()
	u := ui.NewApp(filepath.Join(t.TempDir(), "c.json"), 42, false)
	if err := u.Press("quick"); err != nil {
		t.Fatal(err)
	}
	if u.Quest == nil {
		t.Fatal("no quest")
	}
	return u
}

func testInput(u *ui.App, rot int, showAll bool) sceneInput {
	g := u.Quest.G
	v := newView(g.Dungeon.Width, g.Dungeon.Height)
	v.rot = rot
	return sceneInput{
		g: g, v: v, showAll: showAll,
		hl:      u.Quest.Highlights(),
		light:   computeLight(g, showAll, false),
		anim:    newAnimator(),
		texSize: func(string) (float64, float64) { return 64, 96 },
		has:     func(n string) bool { _, ok := assetSpecs[n]; return ok },
	}
}

func TestBuildScene(t *testing.T) {
	u := quickGame(t)
	g := u.Quest.G
	for rot := 0; rot < 4; rot++ {
		for _, all := range []bool{false, true} {
			s := buildScene(testInput(u, rot, all))
			if len(s.ground) == 0 || len(s.items) == 0 {
				t.Fatalf("rot %d all %v: empty scene", rot, all)
			}
			for i := 1; i < len(s.items); i++ {
				if s.items[i].depth < s.items[i-1].depth {
					t.Fatal("items not sorted back to front")
				}
			}
			for _, q := range s.ground {
				if _, ok := assetSpecs[q.tex]; !ok {
					t.Fatalf("unknown texture %q", q.tex)
				}
			}
			for _, it := range s.items {
				for _, q := range it.quads {
					if _, ok := assetSpecs[q.tex]; !ok {
						t.Fatalf("unknown texture %q", q.tex)
					}
				}
			}
			// Every hero on the board can be clicked at its sprite.
			for _, h := range g.Heroes {
				if !h.OnBoard() {
					continue
				}
				found := false
				for _, hh := range s.hits {
					if hh.pos == h.Pos {
						c := vec{(hh.x0 + hh.x1) / 2, (hh.y0 + hh.y1) / 2}
						if p, ok := s.pick(c); ok && p == h.Pos {
							found = true
						} else if ok && g.HeroAt(p) != nil {
							found = true // another hero sharing / in front
						}
					}
				}
				if !found {
					t.Fatalf("hero %s not pickable", h.Name)
				}
			}
		}
	}
	// The heroes' view hides unexplored floor; Zargon's view shows more.
	a := buildScene(testInput(u, 0, false))
	b := buildScene(testInput(u, 0, true))
	if len(a.ground) >= len(b.ground) {
		t.Fatalf("fog of war: hero view %d ground quads, Zargon view %d", len(a.ground), len(b.ground))
	}
}

func TestLightWalls(t *testing.T) {
	u := quickGame(t)
	g := u.Quest.G
	lm := computeLight(g, false, false)
	h := g.CurrentHero()
	l, _ := lm.at(h.Pos)
	if l.max() <= ambientHero.max() {
		t.Fatalf("hero square not lit: %v", l)
	}
	// Squares far away stay at ambient.
	d := g.Dungeon
	for i := range d.Squares {
		p := d.PosOf(i)
		if p.Manhattan(h.Pos) > 3*torchRadius && lm.l[i] != ambientHero {
			t.Fatalf("far square %v lit", p)
		}
	}
}

func TestAnimatorWalksAndSnaps(t *testing.T) {
	u := quickGame(t)
	d := u.Quest.G.Dungeon
	h := u.Quest.G.CurrentHero()
	a := newAnimator()
	a.pos("h", h.Pos, d)
	// Find a square two steps away along open floor.
	dist := d.Distances([]dungeon.Pos{h.Pos}, nil)
	var target dungeon.Pos
	for i, v := range dist {
		if v == 2 {
			target = d.PosOf(i)
			break
		}
	}
	a.pos("h", target, d)
	if !a.busy() {
		t.Fatal("expected walking animation")
	}
	for i := 0; i < 100; i++ {
		a.step(1.0 / 60)
	}
	fx, fy := a.pos("h", target, d)
	if a.busy() || fx != float64(target.X) || fy != float64(target.Y) {
		t.Fatalf("animation did not arrive: %v,%v want %v", fx, fy, target)
	}
}

func TestAssetsGenerate(t *testing.T) {
	dir := t.TempDir()
	n, err := ensureAssets(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	if n != len(assetSpecs) {
		t.Fatalf("wrote %d of %d", n, len(assetSpecs))
	}
	if n, _ := ensureAssets(dir, false); n != 0 {
		t.Fatalf("existing files rewritten: %d", n)
	}
	// Figures have transparent corners and an opaque body.
	img := makeTexture("hero_wizard")
	if img.RGBAAt(0, 0).A != 0 || img.RGBAAt(32, 70).A != 255 {
		t.Fatal("figure sprite alpha looks wrong")
	}
}
