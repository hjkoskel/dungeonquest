package dice

import (
	"testing"

	"dungeonrules/rng"
)

func TestCombatFaceDistribution(t *testing.T) {
	r := rng.New(1)
	fs := Combat(r, 60000)
	s, w, b := Count(fs, Skull), Count(fs, WhiteShield), Count(fs, BlackShield)
	// Expected 3/6, 2/6, 1/6.
	if s < 29000 || s > 31000 || w < 19000 || w > 21000 || b < 9000 || b > 11000 {
		t.Fatalf("unexpected distribution skull=%d white=%d black=%d", s, w, b)
	}
}

func TestRedRange(t *testing.T) {
	r := rng.New(2)
	for _, v := range Red(r, 1000) {
		if v < 1 || v > 6 {
			t.Fatalf("red die out of range: %d", v)
		}
	}
	if Combat(r, 0) != nil || Red(r, -1) != nil {
		t.Fatal("non-positive counts must roll nothing")
	}
}
