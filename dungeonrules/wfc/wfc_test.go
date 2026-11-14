package wfc

import (
	"testing"

	"dungeonrules/rng"
)

// Three "colour" tiles; neighbours may differ by at most 1.
func testModel() *Model {
	return NewModel([]int{3, 2, 1}, func(a, b int, d Dir) bool {
		return a-b <= 1 && b-a <= 1
	})
}

func TestSolveRespectsAdjacency(t *testing.T) {
	m := testModel()
	for seed := uint64(0); seed < 50; seed++ {
		out, err := m.Solve(12, 9, rng.New(seed), nil)
		if err != nil {
			continue
		}
		for y := 0; y < 9; y++ {
			for x := 0; x < 12; x++ {
				a := out[y*12+x]
				if x+1 < 12 {
					if b := out[y*12+x+1]; a-b > 1 || b-a > 1 {
						t.Fatalf("seed %d: bad horizontal pair %d,%d", seed, a, b)
					}
				}
				if y+1 < 9 {
					if b := out[(y+1)*12+x]; a-b > 1 || b-a > 1 {
						t.Fatalf("seed %d: bad vertical pair %d,%d", seed, a, b)
					}
				}
			}
		}
	}
}

func TestSolveDeterministic(t *testing.T) {
	m := testModel()
	a, errA := m.Solve(10, 10, rng.New(5), nil)
	b, errB := m.Solve(10, 10, rng.New(5), nil)
	if (errA == nil) != (errB == nil) {
		t.Fatal("error status differs")
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("same seed produced different grids")
		}
	}
}

func TestConstraint(t *testing.T) {
	m := testModel()
	out, err := m.Solve(5, 5, rng.New(1), func(x, y, tile int) bool { return x != 0 || tile == 2 })
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 5; y++ {
		if out[y*5] != 2 {
			t.Fatalf("column 0 must be tile 2, got %d", out[y*5])
		}
	}
	if _, err := m.Solve(3, 3, rng.New(1), func(x, y, tile int) bool { return false }); err != ErrContradiction {
		t.Fatalf("want contradiction, got %v", err)
	}
}
