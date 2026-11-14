// Package wfc is a small, deterministic implementation of the "simple tiled"
// Wave Function Collapse algorithm.
//
// A Model holds N tile types, integer weights and an adjacency table that says
// which tile may sit next to which in each of the four directions. Solve fills
// a W x H grid so that every pair of neighbours is compatible.
//
// Determinism rules:
//   - all randomness comes from the supplied *rng.Rand,
//   - cells and tiles are always iterated in ascending index order,
//   - entropy is measured as the number of remaining options (an integer),
//     ties are broken with the RNG, so no floating point is involved.
package wfc

import (
	"errors"
	"math/bits"

	"dungeonrules/rng"
)

// Dir is a grid direction. The order N, E, S, W is part of the format.
type Dir int

const (
	North Dir = iota
	East
	South
	West
)

// DX and DY give the grid offset of each direction (Y grows downwards).
var (
	DX = [4]int{0, 1, 0, -1}
	DY = [4]int{-1, 0, 1, 0}
)

// Opposite returns the reverse direction.
func (d Dir) Opposite() Dir { return (d + 2) % 4 }

// ErrContradiction is returned when some cell ends up with no valid tile.
var ErrContradiction = errors.New("wfc: contradiction")

// Bitset is a fixed size set of tile indices.
type Bitset []uint64

// NewBitset allocates a set able to hold n elements.
func NewBitset(n int) Bitset { return make(Bitset, (n+63)/64) }

func (b Bitset) Set(i int)      { b[i>>6] |= 1 << (uint(i) & 63) }
func (b Bitset) Clear(i int)    { b[i>>6] &^= 1 << (uint(i) & 63) }
func (b Bitset) Has(i int) bool { return b[i>>6]&(1<<(uint(i)&63)) != 0 }

// Count returns the number of members.
func (b Bitset) Count() int {
	n := 0
	for _, w := range b {
		n += bits.OnesCount64(w)
	}
	return n
}

// Each calls f for every member in ascending order.
func (b Bitset) Each(f func(i int)) {
	for wi, w := range b {
		for w != 0 {
			t := bits.TrailingZeros64(w)
			f(wi*64 + t)
			w &= w - 1
		}
	}
}

// First returns the smallest member or -1.
func (b Bitset) First() int {
	for wi, w := range b {
		if w != 0 {
			return wi*64 + bits.TrailingZeros64(w)
		}
	}
	return -1
}

// Model is an immutable tile set with adjacency rules.
type Model struct {
	n       int
	weights []int
	// allowed[d][a] = tiles b that may be placed at direction d of tile a.
	allowed [4][]Bitset
}

// NewModel builds a model. compatible(a, b, d) must report whether tile b may
// be the neighbour of tile a in direction d. It must be symmetric:
// compatible(a,b,d) == compatible(b,a,d.Opposite()).
func NewModel(weights []int, compatible func(a, b int, d Dir) bool) *Model {
	n := len(weights)
	m := &Model{n: n, weights: append([]int(nil), weights...)}
	for d := Dir(0); d < 4; d++ {
		m.allowed[d] = make([]Bitset, n)
		for a := 0; a < n; a++ {
			bs := NewBitset(n)
			for b := 0; b < n; b++ {
				if compatible(a, b, d) {
					bs.Set(b)
				}
			}
			m.allowed[d][a] = bs
		}
	}
	return m
}

// NumTiles returns the number of tile types.
func (m *Model) NumTiles() int { return m.n }

// Constraint can forbid tiles in particular cells before solving (for example
// map borders). Return true to allow tile t at (x, y).
type Constraint func(x, y, t int) bool

// Solve collapses a w x h grid. The result holds one tile index per cell in
// row-major order. On ErrContradiction the caller should retry with a fresh
// (deterministically derived) RNG.
func (m *Model) Solve(w, h int, r *rng.Rand, allow Constraint) ([]int, error) {
	cells := w * h
	dom := make([]Bitset, cells)
	for i := 0; i < cells; i++ {
		x, y := i%w, i/w
		bs := NewBitset(m.n)
		for t := 0; t < m.n; t++ {
			if m.weights[t] > 0 && (allow == nil || allow(x, y, t)) {
				bs.Set(t)
			}
		}
		if bs.Count() == 0 {
			return nil, ErrContradiction
		}
		dom[i] = bs
	}
	s := &solver{m: m, w: w, h: h, dom: dom, inQ: make([]bool, cells), scratch: NewBitset(m.n)}
	for i := 0; i < cells; i++ {
		s.push(i)
	}
	if err := s.propagate(); err != nil {
		return nil, err
	}

	ties := make([]int, 0, cells)
	for {
		// Observe: find the undecided cells with the fewest options.
		best := 1 << 30
		ties = ties[:0]
		for i := 0; i < cells; i++ {
			c := dom[i].Count()
			if c <= 1 {
				continue
			}
			if c < best {
				best = c
				ties = ties[:0]
			}
			if c == best {
				ties = append(ties, i)
			}
		}
		if len(ties) == 0 {
			break
		}
		cell := ties[r.IntN(len(ties))]

		// Collapse with weighted choice.
		opts := make([]int, 0, best)
		ws := make([]int, 0, best)
		dom[cell].Each(func(t int) {
			opts = append(opts, t)
			ws = append(ws, m.weights[t])
		})
		pick := opts[r.Weighted(ws)]
		nb := NewBitset(m.n)
		nb.Set(pick)
		dom[cell] = nb
		s.push(cell)
		if err := s.propagate(); err != nil {
			return nil, err
		}
	}

	out := make([]int, cells)
	for i := range out {
		out[i] = dom[i].First()
	}
	return out, nil
}

type solver struct {
	m       *Model
	w, h    int
	dom     []Bitset
	queue   []int
	inQ     []bool
	scratch Bitset
}

func (s *solver) push(i int) {
	if !s.inQ[i] {
		s.inQ[i] = true
		s.queue = append(s.queue, i)
	}
}

func (s *solver) propagate() error {
	for len(s.queue) > 0 {
		c := s.queue[0]
		s.queue = s.queue[1:]
		s.inQ[c] = false
		x, y := c%s.w, c/s.w
		for d := Dir(0); d < 4; d++ {
			nx, ny := x+DX[d], y+DY[d]
			if nx < 0 || ny < 0 || nx >= s.w || ny >= s.h {
				continue
			}
			for k := range s.scratch {
				s.scratch[k] = 0
			}
			allowed := s.m.allowed[d]
			s.dom[c].Each(func(a int) {
				for k, v := range allowed[a] {
					s.scratch[k] |= v
				}
			})
			ni := ny*s.w + nx
			changed := false
			nd := s.dom[ni]
			for k := range nd {
				v := nd[k] & s.scratch[k]
				if v != nd[k] {
					nd[k] = v
					changed = true
				}
			}
			if changed {
				if nd.Count() == 0 {
					return ErrContradiction
				}
				s.push(ni)
			}
		}
	}
	return nil
}
