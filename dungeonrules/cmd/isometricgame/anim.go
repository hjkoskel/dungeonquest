package main

import (
	"math"

	"dungeonrules/dungeon"
)

// animator smooths figure movement (idea from isoengine/entity.go): the rule
// engine moves figures instantly, the picture walks them along a path
// square by square.
type animator struct {
	figs map[string]*figAnim
	seen map[string]bool
}

type figAnim struct {
	fx, fy float64       // drawn position (square coordinates)
	target dungeon.Pos   // logical position last frame
	path   []dungeon.Pos // squares still to walk to
}

const (
	animSpeed   = 7.0 // squares per second
	animMaxPath = 16  // longer jumps (stairs, teleports) snap
)

func newAnimator() *animator { return &animator{figs: map[string]*figAnim{}} }

// begin starts a frame; figures not touched until prune are forgotten.
func (a *animator) begin() { a.seen = map[string]bool{} }

func (a *animator) prune() {
	for k := range a.figs {
		if !a.seen[k] {
			delete(a.figs, k)
		}
	}
}

// pos returns the drawn position of a figure standing logically on p.
func (a *animator) pos(key string, p dungeon.Pos, d *dungeon.Dungeon) (float64, float64) {
	if a.seen != nil {
		a.seen[key] = true
	}
	f := a.figs[key]
	if f == nil {
		f = &figAnim{fx: float64(p.X), fy: float64(p.Y), target: p}
		a.figs[key] = f
		return f.fx, f.fy
	}
	if f.target != p {
		f.path = walkPath(d, f.target, p)
		f.target = p
		if f.path == nil {
			f.fx, f.fy = float64(p.X), float64(p.Y)
		}
	}
	return f.fx, f.fy
}

// step advances every animation by dt seconds.
func (a *animator) step(dt float64) {
	for _, f := range a.figs {
		left := animSpeed * dt
		for left > 0 && len(f.path) > 0 {
			nx, ny := float64(f.path[0].X), float64(f.path[0].Y)
			dx, dy := nx-f.fx, ny-f.fy
			dist := math.Hypot(dx, dy)
			if dist <= left {
				f.fx, f.fy = nx, ny
				f.path = f.path[1:]
				left -= dist
				continue
			}
			f.fx += dx / dist * left
			f.fy += dy / dist * left
			left = 0
		}
	}
}

// busy reports whether any figure is still walking.
func (a *animator) busy() bool {
	for _, f := range a.figs {
		if len(f.path) > 0 {
			return true
		}
	}
	return false
}

// walkPath returns the squares from a (exclusive) to b (inclusive) along the
// static floor plan, or nil if there is no short path.
func walkPath(d *dungeon.Dungeon, a, b dungeon.Pos) []dungeon.Pos {
	if a.Adjacent(b) || a.Diagonal(b) {
		return []dungeon.Pos{b}
	}
	if !d.In(a) || !d.In(b) {
		return nil
	}
	dist := d.Distances([]dungeon.Pos{b}, nil)
	n := dist[d.Idx(a)]
	if n < 0 || n > animMaxPath {
		return nil
	}
	var out []dungeon.Pos
	p := a
	for p != b {
		moved := false
		for _, o := range dungeon.Dirs {
			q := p.Add(o)
			if d.In(q) && dist[d.Idx(q)] == dist[d.Idx(p)]-1 && d.StaticWalkable(p, q) {
				p = q
				out = append(out, q)
				moved = true
				break
			}
		}
		if !moved {
			return nil
		}
	}
	return out
}
