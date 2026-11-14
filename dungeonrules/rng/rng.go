// Package rng implements a small, fully specified pseudo random number
// generator (xoshiro256** seeded with SplitMix64).
//
// The standard library generators are deliberately NOT used: their exact
// output sequence (especially of helper methods such as IntN or Shuffle) is not
// guaranteed to be stable across Go releases. Dungeon generation and dice must
// reproduce bit-for-bit from a seed forever, so every algorithm here is fixed
// and covered by golden tests.
//
// Only integer arithmetic is used. Floating point is avoided on purpose because
// the Go compiler may fuse multiply-add on some architectures, which could
// change results between platforms.
package rng

import (
	"encoding/json"
	"fmt"
	"math/bits"
	"strconv"
)

// State is the complete internal state of a generator. It can be stored in a
// save game and restored with FromState.
type State [4]uint64

// Rand is a deterministic xoshiro256** generator. It is not safe for
// concurrent use.
type Rand struct {
	s State
}

func splitmix64(x *uint64) uint64 {
	*x += 0x9e3779b97f4a7c15
	z := *x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// New creates a generator from a 64-bit seed.
func New(seed uint64) *Rand {
	r := &Rand{}
	x := seed
	for i := range r.s {
		r.s[i] = splitmix64(&x)
	}
	if r.s == (State{}) { // all-zero state is invalid for xoshiro
		r.s[0] = 1
	}
	return r
}

// DeriveSeed mixes a seed with a label into a new independent seed. It is used
// to give every subsystem (layout, content, game dice, ...) its own stream so
// that consuming random numbers in one subsystem never changes another.
func DeriveSeed(seed uint64, label string) uint64 {
	h := uint64(14695981039346656037) // FNV-1a 64
	for i := 0; i < len(label); i++ {
		h ^= uint64(label[i])
		h *= 1099511628211
	}
	x := seed ^ h
	splitmix64(&x)
	return splitmix64(&x)
}

// Derive is New(DeriveSeed(seed, label)).
func Derive(seed uint64, label string) *Rand { return New(DeriveSeed(seed, label)) }

// FromState restores a generator from a saved state.
func FromState(s State) *Rand {
	r := &Rand{s: s}
	if r.s == (State{}) {
		r.s[0] = 1
	}
	return r
}

// State returns a copy of the current internal state.
func (r *Rand) State() State { return r.s }

// Uint64 returns the next 64 random bits.
func (r *Rand) Uint64() uint64 {
	s := &r.s
	result := bits.RotateLeft64(s[1]*5, 7) * 9
	t := s[1] << 17
	s[2] ^= s[0]
	s[3] ^= s[1]
	s[1] ^= s[2]
	s[0] ^= s[3]
	s[2] ^= t
	s[3] = bits.RotateLeft64(s[3], 45)
	return result
}

// IntN returns a uniformly distributed integer in [0, n). It panics if n <= 0.
// Uses Lemire's multiply-shift method with rejection (unbiased).
func (r *Rand) IntN(n int) int {
	if n <= 0 {
		panic("rng: IntN called with n <= 0")
	}
	bound := uint64(n)
	hi, lo := bits.Mul64(r.Uint64(), bound)
	if lo < bound {
		thresh := -bound % bound
		for lo < thresh {
			hi, lo = bits.Mul64(r.Uint64(), bound)
		}
	}
	return int(hi)
}

// Chance returns true with probability percent/100.
func (r *Rand) Chance(percent int) bool {
	if percent <= 0 {
		return false
	}
	if percent >= 100 {
		return true
	}
	return r.IntN(100) < percent
}

// Shuffle performs a Fisher-Yates shuffle.
func (r *Rand) Shuffle(n int, swap func(i, j int)) {
	for i := n - 1; i > 0; i-- {
		swap(i, r.IntN(i+1))
	}
}

// Weighted returns an index chosen proportionally to the integer weights.
// Negative weights count as zero. Returns -1 when the total weight is zero.
func (r *Rand) Weighted(weights []int) int {
	total := 0
	for _, w := range weights {
		if w > 0 {
			total += w
		}
	}
	if total == 0 {
		return -1
	}
	pick := r.IntN(total)
	for i, w := range weights {
		if w <= 0 {
			continue
		}
		if pick < w {
			return i
		}
		pick -= w
	}
	return len(weights) - 1 // unreachable
}

// MarshalJSON stores the state as hex strings (safe for JavaScript clients).
func (r *Rand) MarshalJSON() ([]byte, error) {
	var out [4]string
	for i, v := range r.s {
		out[i] = strconv.FormatUint(v, 16)
	}
	return json.Marshal(out)
}

// UnmarshalJSON restores a state written by MarshalJSON.
func (r *Rand) UnmarshalJSON(b []byte) error {
	var in [4]string
	if err := json.Unmarshal(b, &in); err != nil {
		return err
	}
	for i, s := range in {
		v, err := strconv.ParseUint(s, 16, 64)
		if err != nil {
			return fmt.Errorf("rng: bad state word %q: %w", s, err)
		}
		r.s[i] = v
	}
	if r.s == (State{}) {
		r.s[0] = 1
	}
	return nil
}
