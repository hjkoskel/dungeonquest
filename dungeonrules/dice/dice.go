// Package dice models the two kinds of dice used by the game.
//
//   - Combat dice (white): six faces, 3 skulls, 2 white shields, 1 black shield.
//     Skulls are hits. Heroes block with white shields, monsters with black.
//   - Red dice: ordinary d6, used for movement and saving rolls.
package dice

import "dungeonrules/rng"

// Face is the result of one combat die.
type Face uint8

const (
	Skull Face = iota
	WhiteShield
	BlackShield
)

func (f Face) String() string {
	switch f {
	case Skull:
		return "skull"
	case WhiteShield:
		return "white-shield"
	case BlackShield:
		return "black-shield"
	}
	return "?"
}

// MarshalText makes faces readable in JSON event logs.
func (f Face) MarshalText() ([]byte, error) { return []byte(f.String()), nil }

// UnmarshalText parses the names produced by MarshalText.
func (f *Face) UnmarshalText(b []byte) error {
	switch string(b) {
	case "skull":
		*f = Skull
	case "white-shield":
		*f = WhiteShield
	default:
		*f = BlackShield
	}
	return nil
}

// RollFace rolls a single combat die.
func RollFace(r *rng.Rand) Face {
	switch v := r.IntN(6); {
	case v < 3:
		return Skull
	case v < 5:
		return WhiteShield
	default:
		return BlackShield
	}
}

// Combat rolls n combat dice. n <= 0 rolls nothing.
func Combat(r *rng.Rand, n int) []Face {
	if n <= 0 {
		return nil
	}
	out := make([]Face, n)
	for i := range out {
		out[i] = RollFace(r)
	}
	return out
}

// Count counts faces equal to f.
func Count(fs []Face, f Face) int {
	n := 0
	for _, x := range fs {
		if x == f {
			n++
		}
	}
	return n
}

// Red rolls n six-sided red dice.
func Red(r *rng.Rand, n int) []int {
	if n <= 0 {
		return nil
	}
	out := make([]int, n)
	for i := range out {
		out[i] = r.IntN(6) + 1
	}
	return out
}

// Sum adds red dice results.
func Sum(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

// CountAtLeast counts red dice showing v or more.
func CountAtLeast(xs []int, v int) int {
	n := 0
	for _, x := range xs {
		if x >= v {
			n++
		}
	}
	return n
}
