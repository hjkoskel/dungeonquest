package main

import (
	"math"

	"dungeonrules/dungeon"
	"dungeonrules/rules"
)

// rgb is a light colour multiplier (1 = unchanged texture colour).
type rgb struct{ R, G, B float64 }

func (c rgb) add(o rgb, f float64) rgb { return rgb{c.R + o.R*f, c.G + o.G*f, c.B + o.B*f} }
func (c rgb) scale(f float64) rgb      { return rgb{c.R * f, c.G * f, c.B * f} }
func (c rgb) max() float64             { return math.Max(c.R, math.Max(c.G, c.B)) }

var (
	ambientHero  = rgb{0.30, 0.31, 0.40} // explored, out of the torches' reach
	ambientAll   = rgb{0.80, 0.80, 0.85} // Zargon's view
	torchColor   = rgb{1.00, 0.80, 0.52}
	torchRadius  = 7
	lightCeiling = 1.45
)

// lightMap is the light per board square (idea from isoengine/engine/light.go:
// ambient plus light sources that walls block). Each hero carries a torch;
// its light floods through open edges and open doors only, so closed doors
// and walls cast darkness, and fades quadratically with distance.
type lightMap struct {
	w, h int
	l    []rgb
}

func computeLight(g *rules.Game, showAll, flat bool) *lightMap {
	d := g.Dungeon
	lm := &lightMap{w: d.Width, h: d.Height, l: make([]rgb, len(d.Squares))}
	if flat {
		for i := range lm.l {
			lm.l[i] = rgb{1, 1, 1}
		}
		return lm
	}
	amb := ambientHero
	if showAll {
		amb = ambientAll
	}
	for i := range lm.l {
		lm.l[i] = amb
	}
	dist := make([]int, len(d.Squares))
	for _, h := range g.Heroes {
		if !h.OnBoard() {
			continue
		}
		for i := range dist {
			dist[i] = -1
		}
		dist[d.Idx(h.Pos)] = 0
		q := []dungeon.Pos{h.Pos}
		for qi := 0; qi < len(q); qi++ {
			p := q[qi]
			dx, dy := float64(p.X-h.Pos.X), float64(p.Y-h.Pos.Y)
			t := 1 - math.Hypot(dx, dy)/float64(torchRadius+1)
			if t > 0 {
				lm.l[d.Idx(p)] = lm.l[d.Idx(p)].add(torchColor, 1.15*t*t)
			}
			if dist[d.Idx(p)] >= torchRadius {
				continue
			}
			for _, o := range dungeon.Dirs {
				n := p.Add(o)
				if !d.In(n) || dist[d.Idx(n)] >= 0 || !g.EdgePassable(p, n) {
					continue
				}
				dist[d.Idx(n)] = dist[d.Idx(p)] + 1
				q = append(q, n)
			}
		}
	}
	for i, c := range lm.l {
		if m := c.max(); m > lightCeiling {
			lm.l[i] = c.scale(lightCeiling / m)
		}
	}
	return lm
}

// at returns the light of square p (ok=false off the board).
func (lm *lightMap) at(p dungeon.Pos) (rgb, bool) {
	if p.X < 0 || p.Y < 0 || p.X >= lm.w || p.Y >= lm.h {
		return rgb{}, false
	}
	return lm.l[p.Y*lm.w+p.X], true
}
