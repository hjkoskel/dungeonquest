package main

import (
	"fmt"
	"image/color"
	"math"
	"sort"

	"dungeonrules/dungeon"
	"dungeonrules/render"
	"dungeonrules/rules"
	"dungeonrules/tiles"
)

// The scene is built from the game state every frame as plain data: a list
// of textured quads in (unzoomed) screen pixels. Building it needs no
// graphics library, so it is unit tested; draw.go hands the quads to rlgl.
//
// Drawing order (painter's algorithm, idea from isoengine/render.go):
//   1. ground: floors, floor decals (stairs, traps, rubble), highlights,
//      figure shadows - all flat, they never cover anything standing;
//   2. items sorted back to front by depth: rock blocks, wall slabs, doors,
//      figures, chests. Every item fits inside one square, so the depth of
//      its centre is a valid sort key.

// quad is one textured quadrilateral; vertices go round the outline.
type quad struct {
	tex string
	p   [4]vec
	uv  [4]vec
	col [4]color.RGBA
}

type item struct {
	depth float64
	layer int // tie breaker: walls before figures
	quads []quad
	hit   *hit
}

// hit is the clickable screen area of a figure.
type hit struct {
	pos            dungeon.Pos
	x0, y0, x1, y1 float64
}

type scene struct {
	ground []quad
	items  []item
	hits   []hit // in drawing order: the last one is on top
}

type sceneInput struct {
	g       *rules.Game
	v       view
	showAll bool
	hl      []render.Highlight
	light   *lightMap
	anim    *animator
	texSize func(name string) (w, h float64) // pixel size of a texture
	has     func(name string) bool           // texture exists
	topOf   func(name string) float64        // first opaque row of a sprite
	fade    []vec                            // squares (centres) whose front walls turn see-through
}

type builder struct {
	in      sceneInput
	g       *rules.Game
	d       *dungeon.Dungeon
	v       view
	s       *scene
	decals  []quad
	hls     []quad
	shadows []quad
}

const (
	wallThick  = 0.16 // wall slab thickness (squares)
	doorFrac   = 0.78 // door height / wall height
	footPad    = 5.0  // figures stand slightly in front of the square centre
	itemWall   = 0
	itemFigure = 1
)

var (
	white     = color.RGBA{255, 255, 255, 255}
	hlColors  = map[render.HighlightKind]color.RGBA{render.HLReach: {80, 150, 255, 90}, render.HLPath: {255, 220, 80, 150}, render.HLTarget: {255, 60, 50, 255}, render.HLSelected: {255, 150, 30, 255}, render.HLHover: {255, 255, 255, 230}}
	hlTexture = map[render.HighlightKind]string{render.HLReach: "hl_fill", render.HLPath: "hl_fill", render.HLTarget: "hl_frame", render.HLSelected: "hl_frame", render.HLHover: "hl_frame"}
)

func buildScene(in sceneInput) *scene {
	b := &builder{in: in, g: in.g, d: in.g.Dungeon, v: in.v, s: &scene{}}
	b.floors()
	b.features()
	b.walls()
	b.figures()
	for _, h := range in.hl {
		// The hover frame also shows over unexplored (black) squares, so a
		// click into the dark can be aimed; it reveals nothing.
		if !b.walkVisible(h.Pos) && !(h.Kind == render.HLHover && b.d.In(h.Pos)) {
			continue
		}
		q := b.flat(hlTexture[h.Kind], float64(h.Pos.X), float64(h.Pos.Y), 1, 0.02)
		q.col = [4]color.RGBA{hlColors[h.Kind], hlColors[h.Kind], hlColors[h.Kind], hlColors[h.Kind]}
		b.hls = append(b.hls, q)
	}
	b.s.ground = append(append(append(b.s.ground, b.decals...), b.hls...), b.shadows...)
	sort.SliceStable(b.s.items, func(i, j int) bool {
		a, c := b.s.items[i], b.s.items[j]
		if a.depth != c.depth {
			return a.depth < c.depth
		}
		return a.layer < c.layer
	})
	for _, it := range b.s.items {
		if it.hit != nil {
			b.s.hits = append(b.s.hits, *it.hit)
		}
	}
	return b.s
}

// pick returns the figure under screen point pt (topmost first).
func (s *scene) pick(pt vec) (dungeon.Pos, bool) {
	for i := len(s.hits) - 1; i >= 0; i-- {
		h := s.hits[i]
		if pt.X >= h.x0 && pt.X <= h.x1 && pt.Y >= h.y0 && pt.Y <= h.y1 {
			return h.pos, true
		}
	}
	return dungeon.Pos{}, false
}

// ------------------------------------------------------------- visibility

func (b *builder) visible(p dungeon.Pos) bool {
	return b.in.showAll || (b.d.In(p) && b.g.Revealed[b.d.Idx(p)])
}

func (b *builder) walkVisible(p dungeon.Pos) bool {
	return b.d.In(p) && b.d.At(p).Kind != dungeon.Solid && b.visible(p)
}

// rockShown: rock that borders a visible floor square (also diagonally) is
// drawn as a block; deeper rock and the unexplored map stay black.
func (b *builder) rockShown(p dungeon.Pos) bool {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if b.walkVisible(dungeon.Pos{X: p.X + dx, Y: p.Y + dy}) {
				return true
			}
		}
	}
	return false
}

func (b *builder) lightAt(p dungeon.Pos) rgb {
	l, _ := b.in.light.at(p)
	return l
}

// cornerLight smooths floor lighting: the light at a square corner is the
// average of the squares of the same region touching it.
func (b *builder) cornerLight(p dungeon.Pos, cx, cy int) rgb {
	reg := b.d.At(p).Region
	var sum rgb
	n := 0.0
	for _, q := range [4]dungeon.Pos{{X: cx - 1, Y: cy - 1}, {X: cx, Y: cy - 1}, {X: cx - 1, Y: cy}, {X: cx, Y: cy}} {
		if q == p || (b.walkVisible(q) && b.d.At(q).Region == reg) {
			sum = sum.add(b.lightAt(q), 1)
			n++
		}
	}
	return sum.scale(1 / n)
}

func tint(l rgb, shade, alpha float64) color.RGBA {
	c := func(f float64) uint8 { return uint8(math.Max(0, math.Min(255, f*shade*255))) }
	return color.RGBA{c(l.R), c(l.G), c(l.B), uint8(math.Max(0, math.Min(255, alpha*255)))}
}

// --------------------------------------------------------------- ground

// flat returns a quad lying on the floor covering [x, x+size]^2 (world),
// raised by z pixels. Vertex colours are left white.
func (b *builder) flat(tex string, x, y, size, z float64) quad {
	q := quad{tex: tex}
	pts := [4]vec{{x, y}, {x + size, y}, {x + size, y + size}, {x, y + size}}
	uvs := [4]vec{{0, 0}, {1, 0}, {1, 1}, {0, 1}}
	for i, pt := range pts {
		q.p[i] = b.v.project(pt.X, pt.Y, z)
		q.uv[i] = uvs[i]
		q.col[i] = white
	}
	return q
}

func (b *builder) floors() {
	for i, sq := range b.d.Squares {
		p := b.d.PosOf(i)
		if sq.Kind == dungeon.Solid || !b.visible(p) {
			continue
		}
		tex := "floor_room"
		if sq.Kind == dungeon.Corridor {
			tex = "floor_corridor"
		}
		q := b.flat(tex, float64(p.X), float64(p.Y), 1, 0)
		// World-aligned texture coordinates so the texture turns with the view.
		corners := [4][2]int{{p.X, p.Y}, {p.X + 1, p.Y}, {p.X + 1, p.Y + 1}, {p.X, p.Y + 1}}
		for k, c := range corners {
			q.uv[k] = vec{float64(c[0]) * 0.5, float64(c[1]) * 0.5}
			q.col[k] = tint(b.cornerLight(p, c[0], c[1]), 1, 1)
		}
		b.s.ground = append(b.s.ground, q)
	}
}

func (b *builder) decal(tex string, p dungeon.Pos) {
	q := b.flat(tex, float64(p.X), float64(p.Y), 1, 0.01)
	c := tint(b.lightAt(p), 1, 1)
	q.col = [4]color.RGBA{c, c, c, c}
	b.decals = append(b.decals, q)
}

// features: stairs, traps, rubble, the exit marker (same rules as the 2D
// renderer in package render).
func (b *builder) features() {
	g, d := b.g, b.d
	for _, p := range d.Stairs {
		if b.visible(p) {
			b.decal("stairs", p)
		}
	}
	for i, t := range d.Traps {
		st := g.Traps[i]
		if st.Disarmed || !b.visible(t.Pos) {
			continue
		}
		switch {
		case g.Fallen[d.Idx(t.Pos)]:
			b.decal("rubble", t.Pos)
		case st.Sprung && t.Kind == dungeon.TrapPit:
			b.decal("trap_pit", t.Pos)
		case st.Sprung:
		case st.Discovered:
			b.decal("trap_"+string(t.Kind), t.Pos)
		case b.in.showAll:
			b.decal("trap_hidden", t.Pos)
		}
	}
	if b.in.showAll || g.ExitKnown() {
		b.decal("exit_mark", d.Exit.Pos)
	}
}

// ---------------------------------------------------------------- walls

// box is an axis aligned block in world space.
type box struct {
	x0, y0, x1, y1 float64
	z0, z1         float64
	side, top      string
	texTop, texH   float64 // side texture: v = (texTop - z) / texH
	uFit           bool    // stretch the side texture once across each face
	fallback       rgb     // light when the face looks at no visible floor
	alpha          float64
}

func (b *builder) addBox(bx box, layer int) {
	v := b.v
	it := item{depth: v.depth((bx.x0+bx.x1)/2, (bx.y0+bx.y1)/2), layer: layer}
	if bx.alpha == 0 {
		bx.alpha = 1
	}
	if bx.texH == 0 {
		bx.texTop, bx.texH = wallFull, wallFull
	}
	if b.v.wallH >= wallFull {
		bx.alpha = math.Min(bx.alpha, b.fadeAlpha((bx.x0+bx.x1)/2, (bx.y0+bx.y1)/2))
	}
	type face struct {
		ax, ay, bx, by, nx, ny float64
	}
	faces := [4]face{
		{bx.x0, bx.y0, bx.x1, bx.y0, 0, -1},
		{bx.x1, bx.y0, bx.x1, bx.y1, 1, 0},
		{bx.x1, bx.y1, bx.x0, bx.y1, 0, 1},
		{bx.x0, bx.y1, bx.x0, bx.y0, -1, 0},
	}
	vz := func(z float64) float64 { return (bx.texTop - z) / bx.texH }
	for _, f := range faces {
		shade := v.faceShade(f.nx, f.ny)
		if shade == 0 {
			continue
		}
		// Light of the floor square the face looks at.
		mx, my := (f.ax+f.bx)/2+f.nx*0.3, (f.ay+f.by)/2+f.ny*0.3
		fp := dungeon.Pos{X: floorDiv(mx), Y: floorDiv(my)}
		l := bx.fallback
		if b.walkVisible(fp) {
			l = b.lightAt(fp)
		}
		c := tint(l, shade, bx.alpha)
		ua, ub := f.ax, f.bx
		if f.nx != 0 {
			ua, ub = f.ay, f.by
		}
		if bx.uFit {
			ua, ub = 0, 1
		}
		it.quads = append(it.quads, quad{
			tex: bx.side,
			p:   [4]vec{v.project(f.ax, f.ay, bx.z1), v.project(f.bx, f.by, bx.z1), v.project(f.bx, f.by, bx.z0), v.project(f.ax, f.ay, bx.z0)},
			uv:  [4]vec{{ua, vz(bx.z1)}, {ub, vz(bx.z1)}, {ub, vz(bx.z0)}, {ua, vz(bx.z0)}},
			col: [4]color.RGBA{c, c, c, c},
		})
	}
	c := tint(bx.fallback, 0.95, bx.alpha)
	it.quads = append(it.quads, quad{
		tex: bx.top,
		p:   [4]vec{v.project(bx.x0, bx.y0, bx.z1), v.project(bx.x1, bx.y0, bx.z1), v.project(bx.x1, bx.y1, bx.z1), v.project(bx.x0, bx.y1, bx.z1)},
		uv:  [4]vec{{bx.x0, bx.y0}, {bx.x1, bx.y0}, {bx.x1, bx.y1}, {bx.x0, bx.y1}},
		col: [4]color.RGBA{c, c, c, c},
	})
	b.s.items = append(b.s.items, it)
}

// fadeAlpha makes walls see-through when they stand in front of (nearer to
// the viewer than) a hero or the hovered square (idea from isoengine).
func (b *builder) fadeAlpha(cx, cy float64) float64 {
	d := b.v.depth(cx, cy)
	s := b.v.project(cx, cy, 0)
	for _, f := range b.in.fade {
		dd := d - b.v.depth(f.X, f.Y)
		if dd <= 0 || dd > 3.2 {
			continue
		}
		if math.Abs(s.X-b.v.project(f.X, f.Y, 0).X) < TileW*1.25 {
			return 0.3
		}
	}
	return 1
}

// edge is a square edge: vertical edges run along x = X from y = Y to Y+1,
// horizontal ones along y = Y from x = X to X+1.
type edge struct {
	x, y int
	vert bool
}

func edgeOf(p dungeon.Pos, dir int) edge {
	switch dir {
	case 0:
		return edge{p.X, p.Y, false}
	case 1:
		return edge{p.X + 1, p.Y, true}
	case 2:
		return edge{p.X, p.Y + 1, false}
	}
	return edge{p.X, p.Y, true}
}

// slab is a box along part [s0, s1] of an edge.
func slab(e edge, s0, s1, thick, z0, z1 float64) box {
	if e.vert {
		x := float64(e.x)
		return box{x0: x - thick/2, x1: x + thick/2, y0: float64(e.y) + s0, y1: float64(e.y) + s1, z0: z0, z1: z1}
	}
	y := float64(e.y)
	return box{x0: float64(e.x) + s0, x1: float64(e.x) + s1, y0: y - thick/2, y1: y + thick/2, z0: z0, z1: z1}
}

func (b *builder) walls() {
	g, d := b.g, b.d
	H := b.v.wallH
	done := map[edge]bool{}
	for i, sq := range d.Squares {
		p := d.PosOf(i)
		if sq.Kind == dungeon.Solid {
			if b.rockShown(p) {
				b.rock(p)
			}
			continue
		}
		if !b.visible(p) {
			continue
		}
		for dir, off := range dungeon.Dirs {
			q := p.Add(off)
			if d.In(q) && d.At(q).Kind == dungeon.Solid {
				continue // the rock block is the wall
			}
			e := edgeOf(p, dir)
			if done[e] {
				continue
			}
			done[e] = true
			fb := b.lightAt(p)
			if b.walkVisible(q) {
				if l := b.lightAt(q); l.max() > fb.max() {
					fb = l
				}
			}
			if p == d.Exit.Pos && dir == d.Exit.Dir {
				if b.in.showAll || g.ExitKnown() {
					tex := "exit_door"
					b.door(e, tex, g.ExitOpen, H, fb)
				} else {
					b.wall(e, H, fb)
				}
				continue
			}
			if !d.In(q) {
				b.wall(e, H, fb)
				continue
			}
			k, di := d.Edge(p, q)
			switch k {
			case dungeon.EdgeOpen:
			case dungeon.EdgeDoor:
				dr := d.Doors[di]
				if dr.Kind == dungeon.DoorSecret && !g.Doors[di].Discovered && !b.in.showAll {
					b.wall(e, H, fb)
					continue
				}
				tex := "door_wood"
				if dr.Kind == dungeon.DoorSecret {
					tex = "door_secret"
				}
				b.door(e, tex, g.Doors[di].Open, H, fb)
			default:
				b.wall(e, H, fb)
			}
		}
	}
}

func (b *builder) wall(e edge, H float64, fb rgb) {
	bx := slab(e, -wallThick/2, 1+wallThick/2, wallThick, 0, H)
	bx.side, bx.top, bx.fallback = "wall_face", "wall_top", fb
	b.addBox(bx, itemWall)
}

// door: posts and lintel of wall, and a door leaf when closed.
func (b *builder) door(e edge, tex string, open bool, H float64, fb rgb) {
	dh := H * doorFrac
	const post = 0.1
	for _, part := range []box{
		slab(e, -wallThick/2, post, wallThick, 0, dh),
		slab(e, 1-post, 1+wallThick/2, wallThick, 0, dh),
		slab(e, -wallThick/2, 1+wallThick/2, wallThick, dh, H),
	} {
		part.side, part.top, part.fallback = "wall_face", "wall_top", fb
		b.addBox(part, itemWall)
	}
	if open {
		return
	}
	leaf := slab(e, post, 1-post, wallThick*0.6, 0, dh)
	leaf.side, leaf.top, leaf.fallback = tex, tex, fb
	leaf.texTop, leaf.texH, leaf.uFit = dh, dh, true
	b.addBox(leaf, itemWall)
}

func (b *builder) rock(p dungeon.Pos) {
	fb := ambientHero
	for _, o := range dungeon.Dirs {
		if q := p.Add(o); b.walkVisible(q) {
			if l := b.lightAt(q); l.max() > fb.max() {
				fb = l
			}
		}
	}
	x, y := float64(p.X), float64(p.Y)
	b.addBox(box{x0: x, y0: y, x1: x + 1, y1: y + 1, z0: 0, z1: b.v.wallH, side: "rock_face", top: "rock_top", fallback: fb.scale(0.8)}, itemWall)
}

// -------------------------------------------------------------- figures

// sprite adds an upright billboard standing at world point (wx, wy).
func (b *builder) sprite(it *item, tex string, wx, wy, lift float64, l rgb) (x0, y0, x1, y1 float64) {
	w, h := b.in.texSize(tex)
	foot := b.v.project(wx, wy, 0)
	x0, x1 = foot.X-w/2, foot.X+w/2
	y1 = foot.Y + footPad - lift
	y0 = y1 - h
	// Figures stay readable in the dark.
	l = rgb{math.Max(l.R, 0.5), math.Max(l.G, 0.5), math.Max(l.B, 0.55)}
	c := tint(l, 1, 1)
	it.quads = append(it.quads, quad{
		tex: tex,
		p:   [4]vec{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}},
		uv:  [4]vec{{0, 0}, {1, 0}, {1, 1}, {0, 1}},
		col: [4]color.RGBA{c, c, c, c},
	})
	return
}

func rectQuad(x0, y0, x1, y1 float64, c color.RGBA) quad {
	return quad{tex: "white", p: [4]vec{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}, uv: [4]vec{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, col: [4]color.RGBA{c, c, c, c}}
}

// bar is a small health bar centred above x, at y.
func bar(it *item, cx, y float64, val, maxv int, c color.RGBA) {
	if maxv <= 0 {
		return
	}
	w := math.Min(40, 6*float64(maxv)+4)
	it.quads = append(it.quads, rectQuad(cx-w/2-1, y-1, cx+w/2+1, y+5, color.RGBA{0, 0, 0, 200}))
	f := float64(max(0, val)) / float64(maxv)
	it.quads = append(it.quads, rectQuad(cx-w/2, y, cx-w/2+w*f, y+4, c))
}

func (b *builder) figure(tex string, wx, wy, lift float64, p dungeon.Pos, val, maxv int, barCol color.RGBA, extra func(it *item, top, cx float64)) {
	it := item{depth: b.v.depth(wx, wy) + 0.01, layer: itemFigure}
	l := b.lightAt(p)
	x0, y0, x1, y1 := b.sprite(&it, tex, wx, wy, lift, l)
	cx := (x0 + x1) / 2
	// Clickable body: the middle part of the sprite.
	it.hit = &hit{pos: p, x0: cx - (x1-x0)*0.3, x1: cx + (x1-x0)*0.3, y0: y0 + (y1-y0)*0.15, y1: y1}
	top := y0
	if b.in.topOf != nil {
		top += b.in.topOf(tex)
	}
	bar(&it, cx, top-8, val, maxv, barCol)
	if extra != nil {
		extra(&it, top, cx)
	}
	b.s.items = append(b.s.items, it)
	sh := b.flat("shadow", wx-0.38, wy-0.38, 0.76, 0.02)
	b.shadows = append(b.shadows, sh)
}

func (b *builder) figures() {
	g, d := b.g, b.d
	for i, c := range d.Chests {
		if !b.visible(c.Pos) {
			continue
		}
		tex := "chest"
		if g.Chests[i].Looted {
			tex = "chest_open"
		}
		it := item{depth: b.v.depth(float64(c.Pos.X)+0.5, float64(c.Pos.Y)+0.5), layer: itemFigure}
		b.sprite(&it, tex, float64(c.Pos.X)+0.5, float64(c.Pos.Y)+0.5, 0, b.lightAt(c.Pos))
		b.s.items = append(b.s.items, it)
	}
	for _, l := range g.Loot {
		if !b.visible(l.Pos) {
			continue
		}
		it := item{depth: b.v.depth(float64(l.Pos.X)+0.5, float64(l.Pos.Y)+0.5), layer: itemFigure}
		b.sprite(&it, "loot", float64(l.Pos.X)+0.3, float64(l.Pos.Y)+0.7, 0, b.lightAt(l.Pos))
		b.s.items = append(b.s.items, it)
	}

	for _, m := range g.Monsters {
		if m.Dead || (!m.Revealed && !b.in.showAll) {
			continue
		}
		tex := tiles.MonsterTile(m.Type)
		if !b.in.has(tex) {
			tex = "monster_unknown"
		}
		fx, fy := b.in.anim.pos(fmt.Sprintf("m%d", m.ID), m.Pos, d)
		var extra func(it *item, top, cx float64)
		if m.Boss {
			extra = func(it *item, top, cx float64) {
				it.quads = append(it.quads, b.icon("boss_crown", cx, top-12))
			}
		}
		b.figure(tex, fx+0.5, fy+0.5, 0, m.Pos, m.Body, m.MaxBody, color.RGBA{220, 50, 40, 255}, extra)
	}

	// Heroes sharing a square (stairs, pits) stand slightly apart.
	shared := map[dungeon.Pos]int{}
	for _, h := range g.Heroes {
		if h.OnBoard() {
			shared[h.Pos]++
		}
	}
	seen := map[dungeon.Pos]int{}
	cur := g.CurrentHero()
	for _, h := range g.Heroes {
		if !h.OnBoard() {
			continue
		}
		fx, fy := b.in.anim.pos(fmt.Sprintf("h%d", h.ID), h.Pos, d)
		ox, oy := 0.5, 0.5
		if shared[h.Pos] > 1 {
			k := seen[h.Pos]
			seen[h.Pos]++
			ox += float64(k%2)*0.36 - 0.18
			oy += float64(k/2)*0.36 - 0.18
		}
		lift := 0.0
		if h.InPit {
			lift = -10
		}
		if h == cur {
			ring := b.flat("ring", fx+ox-0.5, fy+oy-0.5, 1, 0.03)
			b.shadows = append(b.shadows, ring)
		}
		var extra func(it *item, top, cx float64)
		if len(h.Artifacts) > 0 {
			extra = func(it *item, top, cx float64) {
				it.quads = append(it.quads, b.icon("artifact", cx+16, top-14))
			}
		}
		b.figure(tiles.HeroTile(h.Class), fx+ox, fy+oy, lift, h.Pos, h.Body, h.MaxBody, color.RGBA{60, 210, 80, 255}, extra)
	}
}

// icon is a small unlit sprite centred at (cx, cy) in screen pixels.
func (b *builder) icon(tex string, cx, cy float64) quad {
	w, h := b.in.texSize(tex)
	return quad{tex: tex, p: [4]vec{{cx - w/2, cy - h/2}, {cx + w/2, cy - h/2}, {cx + w/2, cy + h/2}, {cx - w/2, cy + h/2}}, uv: [4]vec{{0, 0}, {1, 0}, {1, 1}, {0, 1}}, col: [4]color.RGBA{white, white, white, white}}
}
