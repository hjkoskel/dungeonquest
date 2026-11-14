package dungeon

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func fingerprint(t *testing.T, d *Dungeon) string {
	t.Helper()
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

// Golden fingerprints: the same seed must give the same dungeon forever.
// If generation is changed on purpose, bump a generator version and update.
var golden = map[uint64]string{
	1:  goldenSeed1,
	42: goldenSeed42,
}

func TestGolden(t *testing.T) {
	for seed, want := range golden {
		d, err := Generate(seed, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		if got := fingerprint(t, d); got != want {
			t.Errorf("seed %d fingerprint %s, want %s", seed, got, want)
		}
	}
}

func TestSameSeedSameDungeon(t *testing.T) {
	for seed := uint64(100); seed < 120; seed++ {
		a, err := Generate(seed, DefaultConfig())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Generate(seed, DefaultConfig())
		if fingerprint(t, a) != fingerprint(t, b) {
			t.Fatalf("seed %d not reproducible", seed)
		}
	}
	a, _ := Generate(1, DefaultConfig())
	b, _ := Generate(2, DefaultConfig())
	if fingerprint(t, a) == fingerprint(t, b) {
		t.Fatal("different seeds gave identical dungeons")
	}
}

func TestInvariants(t *testing.T) {
	cfg := DefaultConfig()
	kinds := map[string]int{}
	defer func() {
		for _, k := range []string{GoalKillBoss, GoalArtifact, GoalBoth} {
			if kinds[k] < 50 {
				t.Errorf("goal kind %s chosen only %d times in 300 seeds", k, kinds[k])
			}
		}
	}()
	for seed := uint64(0); seed < 300; seed++ {
		d, err := Generate(seed, cfg)
		if err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if len(d.Rooms) < cfg.MinRooms {
			t.Fatalf("seed %d: only %d rooms", seed, len(d.Rooms))
		}
		blocked := map[Pos]bool{}
		for _, c := range d.Chests {
			blocked[c.Pos] = true
		}
		// Every floor square reachable from the stairs (doors open).
		dist := d.Distances(d.Stairs, func(p Pos) bool { return blocked[p] })
		for i, s := range d.Squares {
			if s.Kind != Solid && !blocked[d.PosOf(i)] && dist[i] < 0 {
				t.Fatalf("seed %d: square %v unreachable", seed, d.PosOf(i))
			}
		}
		for _, s := range d.Stairs {
			if d.At(s).Region != d.StartRoom {
				t.Fatalf("seed %d: stairs outside start room", seed)
			}
		}
		used := map[Pos]string{}
		claim := func(p Pos, what string) {
			if d.At(p).Kind == Solid {
				t.Fatalf("seed %d: %s on rock at %v", seed, what, p)
			}
			if prev, ok := used[p]; ok {
				t.Fatalf("seed %d: %s and %s share %v", seed, prev, what, p)
			}
			used[p] = what
		}
		for _, m := range d.Monsters {
			claim(m.Pos, "monster")
		}
		for _, tr := range d.Traps {
			claim(tr.Pos, "trap")
		}
		for _, c := range d.Chests {
			claim(c.Pos, "chest")
		}
		for _, dr := range d.Doors {
			if !dr.A.Adjacent(dr.B) || d.At(dr.A).Region == d.At(dr.B).Region {
				t.Fatalf("seed %d: bad door %+v", seed, dr)
			}
		}
		if !d.Monsters[d.Goal.MonsterID].Boss {
			t.Fatalf("seed %d: goal monster is not the boss", seed)
		}
		// Exit door: on a room square at the map edge, reachable, not the start room.
		ex := d.Exit
		if d.At(ex.Pos).Region != ex.Room || ex.Room == d.StartRoom || d.In(ex.Outside()) {
			t.Fatalf("seed %d: bad exit %+v", seed, ex)
		}
		if dist[d.Idx(ex.Pos)] < 0 {
			t.Fatalf("seed %d: exit unreachable", seed)
		}
		claim(ex.Pos, "exit")
		if d.Goal.NeedsArtifact() != (d.Goal.Artifact != "") {
			t.Fatalf("seed %d: artifact/goal mismatch %+v", seed, d.Goal)
		}
		kinds[d.Goal.Kind]++
	}
}

func TestJSONRoundTrip(t *testing.T) {
	d, _ := Generate(9, DefaultConfig())
	b, _ := json.Marshal(d)
	var d2 Dungeon
	if err := json.Unmarshal(b, &d2); err != nil {
		t.Fatal(err)
	}
	for _, dr := range d.Doors {
		if d2.DoorBetween(dr.A, dr.B) != dr.ID {
			t.Fatal("door index not rebuilt after unmarshal")
		}
	}
	if fingerprint(t, d) != fingerprint(t, &d2) {
		t.Fatal("round trip changed dungeon")
	}
}
