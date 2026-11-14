package rng

import (
	"encoding/json"
	"testing"
)

// Golden values: if these change, every seed in the world produces a
// different dungeon. Never update them casually.
func TestGoldenSequence(t *testing.T) {
	r := New(42)
	got := []uint64{r.Uint64(), r.Uint64(), r.Uint64()}
	want := goldenUint64
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Uint64 #%d = %#x, want %#x", i, got[i], want[i])
		}
	}
	r = New(42)
	var ints []int
	for i := 0; i < 10; i++ {
		ints = append(ints, r.IntN(6))
	}
	for i := range goldenIntN {
		if ints[i] != goldenIntN[i] {
			t.Fatalf("IntN sequence = %v, want %v", ints, goldenIntN)
		}
	}
	if s := DeriveSeed(42, "layout/0"); s != goldenDerive {
		t.Fatalf("DeriveSeed = %#x, want %#x", s, goldenDerive)
	}
}

func TestDeterministicAndIndependent(t *testing.T) {
	a, b := New(7), New(7)
	for i := 0; i < 1000; i++ {
		if a.Uint64() != b.Uint64() {
			t.Fatal("same seed diverged")
		}
	}
	if Derive(7, "a").Uint64() == Derive(7, "b").Uint64() {
		t.Fatal("derived streams should differ")
	}
}

func TestIntNRange(t *testing.T) {
	r := New(1)
	counts := make([]int, 6)
	for i := 0; i < 60000; i++ {
		v := r.IntN(6)
		if v < 0 || v >= 6 {
			t.Fatalf("out of range %d", v)
		}
		counts[v]++
	}
	for i, c := range counts {
		if c < 9000 || c > 11000 {
			t.Fatalf("face %d count %d looks biased", i, c)
		}
	}
}

func TestWeighted(t *testing.T) {
	r := New(3)
	if r.Weighted([]int{0, 0}) != -1 {
		t.Fatal("zero weights must return -1")
	}
	for i := 0; i < 100; i++ {
		if r.Weighted([]int{0, 5, 0}) != 1 {
			t.Fatal("only index 1 has weight")
		}
	}
}

func TestJSONRoundTrip(t *testing.T) {
	r := New(99)
	r.Uint64()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var r2 Rand
	if err := json.Unmarshal(b, &r2); err != nil {
		t.Fatal(err)
	}
	if r.Uint64() != r2.Uint64() {
		t.Fatal("restored generator diverged")
	}
}
