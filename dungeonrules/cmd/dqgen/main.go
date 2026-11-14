// Command dqgen generates a dungeon from a seed and prints it.
//
//	dqgen -seed 42            ASCII map + summary
//	dqgen -seed 42 -json      full dungeon as JSON
//	dqgen -seed 1 -count 100  statistics over a seed range
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"dungeonrules/dungeon"
)

func main() {
	seed := flag.Uint64("seed", 1, "dungeon seed")
	asJSON := flag.Bool("json", false, "print JSON instead of ASCII")
	count := flag.Int("count", 0, "generate seeds [seed, seed+count) and print statistics")
	diff := flag.Int("difficulty", 1, "difficulty level")
	w := flag.Int("w", 0, "macro grid width (0 = default)")
	h := flag.Int("h", 0, "macro grid height (0 = default)")
	flag.Parse()

	cfg := dungeon.DefaultConfig()
	cfg.Difficulty = *diff
	if *w > 0 {
		cfg.MacroW = *w
	}
	if *h > 0 {
		cfg.MacroH = *h
	}

	if *count > 0 {
		stats(*seed, *count, cfg)
		return
	}
	d, err := dungeon.Generate(*seed, cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", " ")
		_ = enc.Encode(d)
		return
	}
	fmt.Print(d.RenderASCII(nil))
	secret := 0
	for _, dr := range d.Doors {
		if dr.Kind == dungeon.DoorSecret {
			secret++
		}
	}
	fmt.Printf("seed=%d size=%dx%d attempts=%d rooms=%d doors=%d (secret %d) traps=%d chests=%d monsters=%d\n",
		d.Seed, d.Width, d.Height, d.Attempts, len(d.Rooms), len(d.Doors), secret, len(d.Traps), len(d.Chests), len(d.Monsters))
	fmt.Printf("start room=%d goal=%s boss=%q artifact=%q goal room=%d exit=%v (room %d) reward=%d wandering=%s\n",
		d.StartRoom, d.Goal.Kind, d.Monsters[d.Goal.MonsterID].Type, d.Goal.Artifact, d.Goal.Room,
		d.Exit.Pos, d.Exit.Room, d.Goal.RewardGold, d.Wandering)
}

func stats(seed uint64, count int, cfg dungeon.Config) {
	fail, attempts, rooms, maxAtt := 0, 0, 0, 0
	for i := 0; i < count; i++ {
		d, err := dungeon.Generate(seed+uint64(i), cfg)
		if err != nil {
			fail++
			continue
		}
		attempts += d.Attempts
		rooms += len(d.Rooms)
		maxAtt = max(maxAtt, d.Attempts)
	}
	ok := count - fail
	if ok == 0 {
		fmt.Printf("all %d seeds failed\n", count)
		return
	}
	fmt.Printf("seeds=%d failed=%d avg attempts=%.2f max attempts=%d avg rooms=%.2f\n",
		count, fail, float64(attempts)/float64(ok), maxAtt, float64(rooms)/float64(ok))
}
