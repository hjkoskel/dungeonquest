// Command dqsim plays complete quests with the bot heroes and the built-in
// Zargon AI. Useful for balancing, as a smoke test of the rule engine, and to
// produce a video of a quest (one frame per turn).
//
//	dqsim -seed 7 -v                   play one quest and print the log
//	dqsim -seed 1 -n 200               outcome statistics over seeds 1..200
//	dqsim -seed 7 -video quest7.mp4    render the quest as a video
package main

import (
	"flag"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"

	"dungeonrules/bot"
	"dungeonrules/dungeon"
	"dungeonrules/render"
	"dungeonrules/rules"
	"dungeonrules/tiles"
)

func main() {
	seed := flag.Uint64("seed", 1, "first seed")
	n := flag.Int("n", 1, "number of quests (consecutive seeds)")
	verbose := flag.Bool("v", false, "print the event log and final map")
	maxRounds := flag.Int("rounds", 150, "round limit (timeout)")
	diff := flag.Int("difficulty", 1, "difficulty")
	videoOut := flag.String("video", "", "write a video (MP4) of each quest; with -n > 1 the seed is appended to the name")
	fps := flag.Int("fps", 4, "video frames (turns) per second")
	view := flag.String("view", "all", "video view: all (Zargon sees everything) or heroes (fog of war)")
	assets := flag.String("assets", "assets/tiles", "tile PNG directory (generate with dqicons)")
	keep := flag.Bool("keep-frames", false, "keep the PNG frames next to the video")
	fontPath := flag.String("font", "assets/fonts/Alegreya-Medium.ttf", "TTF font for video text (falls back to a bitmap font if missing)")
	flag.Parse()

	if *videoOut != "" {
		if err := render.LoadFont(*fontPath); err != nil {
			fmt.Fprintln(os.Stderr, "warning:", err, "- using the built-in bitmap font")
		}
	}

	var imgs = loadTiles(*videoOut, *assets)
	outcomes := map[rules.Outcome]int{}
	totalRounds := 0
	for i := 0; i < *n; i++ {
		cfg := rules.GameConfig{Seed: *seed + uint64(i), Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()}
		cfg.Dungeon.Difficulty = *diff
		cfg.Rules.MaxRounds = *maxRounds
		g, err := rules.NewGame(cfg)
		if err != nil {
			fail(err)
		}
		var rec *render.Recorder
		var hook func(*rules.Game) error
		out := *videoOut
		if out != "" {
			if *n > 1 {
				ext := filepath.Ext(out)
				out = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(out, ext), cfg.Seed, ext)
			}
			rec = &render.Recorder{Dir: out + ".frames", Imgs: imgs, ShowAll: *view != "heroes"}
			caption := fmt.Sprintf("seed %d", cfg.Seed)
			hook = func(g *rules.Game) error { return rec.Frame(g, caption) }
			if err := hook(g); err != nil { // initial frame
				fail(err)
			}
		}
		if err := bot.New().PlayObserved(g, 100000, hook); err != nil {
			fail(fmt.Errorf("seed %d: %w", cfg.Seed, err))
		}
		if rec != nil {
			if err := rec.Encode(out, *fps); err != nil {
				fmt.Fprintln(os.Stderr, "video:", err)
			} else {
				fmt.Printf("seed %d: wrote %s (%d frames)\n", cfg.Seed, out, rec.Frames())
				if !*keep {
					os.RemoveAll(rec.Dir)
				}
			}
		}
		outcomes[g.Outcome]++
		totalRounds += g.Round
		if *verbose {
			for _, e := range g.Log {
				fmt.Printf("[%3d] %-16s %s\n", e.Round, e.Kind, e.Msg)
			}
			fmt.Print(g.Dungeon.RenderASCII(func(p dungeon.Pos) byte {
				if h := g.HeroAt(p); h != nil {
					return h.Class[0]
				}
				return 0
			}))
		}
		if *n == 1 || *verbose {
			fmt.Printf("seed %d: %s after %d rounds (goal %s)\n", cfg.Seed, g.Outcome, g.Round, g.Dungeon.Goal.Kind)
			for _, h := range g.Heroes {
				fmt.Printf("  %-9s body %d/%d mind %d/%d gold %d dead=%v left=%s\n", h.Name, h.Body, h.MaxBody, h.Mind, h.MaxMind, h.Gold, h.Dead, h.LeftBy)
			}
		}
	}
	if *n > 1 {
		fmt.Printf("quests=%d victory=%d retreat=%d defeat=%d timeout=%d avg rounds=%.1f\n",
			*n, outcomes[rules.OutcomeVictory], outcomes[rules.OutcomeRetreat], outcomes[rules.OutcomeDefeat],
			outcomes[rules.OutcomeTimeout], float64(totalRounds)/float64(*n))
	}
}

func loadTiles(video, dir string) map[string]image.Image {
	if video == "" {
		return nil
	}
	imgs, err := tiles.Load(dir)
	if err != nil {
		fail(err)
	}
	return imgs
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
