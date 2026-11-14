// Command dqicons generates the placeholder tile PNGs used by dqgui and the
// dqsim video renderer. Replace the files with real artwork later (keep the
// names and pixel sizes).
//
//	go run ./cmd/dqicons -out assets/tiles
package main

import (
	"flag"
	"fmt"
	"os"

	"dungeonrules/tiles"
)

func main() {
	out := flag.String("out", "assets/tiles", "output directory")
	flag.Parse()
	if err := tiles.Generate(*out); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %d tiles (%dx%d px) to %s\n", len(tiles.Names()), tiles.Size, tiles.Size, *out)
}
