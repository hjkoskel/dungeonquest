// Package render turns a game state into a backend-independent Scene: a
// list of tile sprites, filled rectangles (walls) and texts in pixel
// coordinates. The same Scene is drawn by
//
//   - the raylib GUI (cmd/dqgui), with textures loaded from the tile PNGs,
//   - the pure Go compositor in this package (Compose), used by dqsim to
//     render video frames without a window.
//
// Both backends therefore show exactly the same picture.
package render

import (
	"image/color"

	"dungeonrules/dungeon"
	"dungeonrules/rules"
	"dungeonrules/tiles"
)

// Sprite draws tile Name with its top-left corner at (X, Y).
type Sprite struct {
	Name string
	X, Y int
}

// Rect is a filled rectangle.
type Rect struct {
	X, Y, W, H int
	Color      color.RGBA
}

// Text is a line of text; Size is a hint (raylib font size).
type Text struct {
	X, Y  int
	Size  int
	Str   string
	Color color.RGBA
}

// Scene is everything to draw, in drawing order: Sprites, then Rects, then
// Overlays (sprites above walls), then Texts.
type Scene struct {
	W, H     int
	Sprites  []Sprite
	Rects    []Rect
	Overlays []Sprite
	Texts    []Text
}

// HighlightKind names a highlight tile.
type HighlightKind string

const (
	HLReach    HighlightKind = "hl_reach"
	HLPath     HighlightKind = "hl_path"
	HLTarget   HighlightKind = "hl_target"
	HLSelected HighlightKind = "hl_selected"
	HLHover    HighlightKind = "hl_hover"
)

// Highlight marks a square.
type Highlight struct {
	Pos  dungeon.Pos
	Kind HighlightKind
}

// Options control what is shown.
type Options struct {
	// ShowAll reveals everything (Zargon's view). Otherwise the heroes'
	// view: unexplored squares are fog, undiscovered traps, secret doors and
	// unrevealed monsters are hidden.
	ShowAll    bool
	Highlights []Highlight
	OffsetX    int // pixel offset of the board
	OffsetY    int
}

// BoardSize returns the board size in pixels.
func BoardSize(d *dungeon.Dungeon) (int, int) { return d.Width * tiles.Size, d.Height * tiles.Size }

// Build creates the scene of the board.
func Build(g *rules.Game, o Options) Scene {
	d := g.Dungeon
	T := tiles.Size
	w, h := BoardSize(d)
	s := Scene{W: w + o.OffsetX, H: h + o.OffsetY}
	px := func(p dungeon.Pos) (int, int) { return o.OffsetX + p.X*T, o.OffsetY + p.Y*T }
	visible := func(p dungeon.Pos) bool {
		return o.ShowAll || (d.In(p) && g.Revealed[d.Idx(p)])
	}
	add := func(name string, p dungeon.Pos) {
		x, y := px(p)
		s.Sprites = append(s.Sprites, Sprite{name, x, y})
	}
	over := func(name string, p dungeon.Pos) {
		x, y := px(p)
		s.Overlays = append(s.Overlays, Sprite{name, x, y})
	}

	// knownRock: rock next to an explored square (heroes see the walls of
	// what they explored; everything else is fog so the layout does not leak).
	knownRock := func(p dungeon.Pos) bool {
		if o.ShowAll {
			return true
		}
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				q := dungeon.Pos{X: p.X + dx, Y: p.Y + dy}
				if d.In(q) && g.Revealed[d.Idx(q)] && d.At(q).Kind != dungeon.Solid {
					return true
				}
			}
		}
		return false
	}

	// Floors.
	for i, sq := range d.Squares {
		p := d.PosOf(i)
		switch {
		case sq.Kind == dungeon.Solid && knownRock(p):
			add("rock", p)
		case sq.Kind == dungeon.Solid:
			add("fog", p)
		case !visible(p):
			add("fog", p)
		case sq.Kind == dungeon.Corridor:
			add("floor_corridor", p)
		default:
			add("floor_room", p)
		}
	}
	// Stairs, traps, rubble, chests, loot.
	for _, p := range d.Stairs {
		if visible(p) {
			add("stairs", p)
		}
	}
	for i, t := range d.Traps {
		st := g.Traps[i]
		if st.Disarmed || !visible(t.Pos) {
			continue
		}
		switch {
		case g.Fallen[d.Idx(t.Pos)]:
			add("rubble", t.Pos)
		case st.Sprung && t.Kind == dungeon.TrapPit:
			add("trap_pit", t.Pos)
		case st.Sprung:
		case st.Discovered:
			add("trap_"+string(t.Kind), t.Pos)
		case o.ShowAll:
			add("trap_hidden", t.Pos)
		}
	}
	for i, c := range d.Chests {
		if visible(c.Pos) {
			if g.Chests[i].Looted {
				add("chest_open", c.Pos)
			} else {
				add("chest", c.Pos)
			}
		}
	}
	for _, l := range g.Loot {
		if visible(l.Pos) {
			add("loot", l.Pos)
		}
	}

	// Walls: on each side of a visible walkable square facing a wall or rock.
	wt := tiles.WallThick
	for i, sq := range d.Squares {
		p := d.PosOf(i)
		if sq.Kind == dungeon.Solid || !visible(p) {
			continue
		}
		x, y := px(p)
		for dir, off := range dungeon.Dirs {
			q := p.Add(off)
			k, di := d.Edge(p, q)
			wall := k == dungeon.EdgeWall || k == dungeon.EdgeBlocked
			if k == dungeon.EdgeDoor && d.Doors[di].Kind == dungeon.DoorSecret && !g.Doors[di].Discovered && !o.ShowAll {
				wall = true // undiscovered secret door looks like a wall
			}
			if !wall {
				continue
			}
			switch dir {
			case 0:
				s.Rects = append(s.Rects, Rect{x, y, T, wt / 2, tiles.WallColor})
			case 1:
				s.Rects = append(s.Rects, Rect{x + T - wt/2, y, wt / 2, T, tiles.WallColor})
			case 2:
				s.Rects = append(s.Rects, Rect{x, y + T - wt/2, T, wt / 2, tiles.WallColor})
			case 3:
				s.Rects = append(s.Rects, Rect{x, y, wt / 2, T, tiles.WallColor})
			}
		}
	}

	// Doors (sprites centred on the edge, drawn above walls).
	edgeSprite := func(base string, a, b dungeon.Pos) {
		ax, ay := px(a)
		bx, by := px(b)
		// Keep sprites on the board (the exit door sits on the outer edge).
		clamp := func(v, lo, hi int) int { return max(lo, min(hi, v)) }
		if a.Y == b.Y { // vertical edge
			x := clamp(max(ax, bx)-tiles.DoorThick/2, o.OffsetX, o.OffsetX+w-tiles.DoorThick)
			s.Overlays = append(s.Overlays, Sprite{base + "_v", x, ay})
		} else {
			y := clamp(max(ay, by)-tiles.DoorThick/2, o.OffsetY, o.OffsetY+h-tiles.DoorThick)
			s.Overlays = append(s.Overlays, Sprite{base + "_h", ax, y})
		}
	}
	for i, dr := range d.Doors {
		st := g.Doors[i]
		if !o.ShowAll && !g.DoorKnown(i) {
			continue
		}
		name := "door_closed"
		switch {
		case st.Open:
			name = "door_open"
		case dr.Kind == dungeon.DoorSecret:
			name = "door_secret"
		}
		edgeSprite(name, dr.A, dr.B)
	}
	if o.ShowAll || g.ExitKnown() {
		name := "exit_closed"
		if g.ExitOpen {
			name = "exit_open"
		}
		edgeSprite(name, d.Exit.Pos, d.Exit.Outside())
	}

	// Figures.
	for _, m := range g.Monsters {
		if m.Dead || (!m.Revealed && !o.ShowAll) {
			continue
		}
		over(tiles.MonsterTile(m.Type), m.Pos)
		if m.Boss {
			over("boss_crown", m.Pos)
		}
	}
	// Heroes sharing a square (stairs, pits) are drawn slightly apart.
	shared := map[dungeon.Pos]int{}
	for _, hr := range g.Heroes {
		if hr.OnBoard() {
			shared[hr.Pos]++
		}
	}
	seen := map[dungeon.Pos]int{}
	for _, hr := range g.Heroes {
		if !hr.OnBoard() {
			continue
		}
		x, y := px(hr.Pos)
		if shared[hr.Pos] > 1 {
			k := seen[hr.Pos]
			seen[hr.Pos]++
			x += (k%2)*10 - 5
			y += (k/2)*10 - 5
		}
		s.Overlays = append(s.Overlays, Sprite{tiles.HeroTile(hr.Class), x, y})
		if len(hr.Artifacts) > 0 {
			s.Overlays = append(s.Overlays, Sprite{"artifact", x, y})
		}
		if hr == g.CurrentHero() {
			s.Overlays = append(s.Overlays, Sprite{"hl_active", x, y})
		}
	}
	for _, hl := range o.Highlights {
		over(string(hl.Kind), hl.Pos)
	}
	return s
}
