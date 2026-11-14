// Package tiles generates and loads the placeholder tile graphics.
//
// Every icon is drawn from simple coloured shapes and written as a PNG file
// (cmd/dqicons). The graphical game and the video renderer load the PNG files
// from disk, so the placeholders can later be replaced by real artwork with
// the same file names and sizes, without touching code.
package tiles

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sort"
)

// Size is the edge length of one board square in pixels.
const Size = 32

// DoorThick is the thickness of door sprites drawn on square edges.
const DoorThick = 8

// Wall colour and thickness (walls are drawn as rectangles, not tiles).
var (
	WallColor = color.RGBA{30, 24, 20, 255}
	WallThick = 4
)

// spec describes how one icon is drawn.
type spec struct {
	w, h int
	draw func(c *canvas)
}

var (
	cFloor    = color.RGBA{196, 182, 150, 255}
	cCorr     = color.RGBA{150, 150, 150, 255}
	cRock     = color.RGBA{52, 46, 42, 255}
	cFog      = color.RGBA{18, 18, 24, 255}
	cWood     = color.RGBA{140, 90, 40, 255}
	cWoodDark = color.RGBA{90, 55, 25, 255}
	cGold     = color.RGBA{230, 190, 40, 255}
	cBlack    = color.RGBA{0, 0, 0, 255}
	cWhite    = color.RGBA{255, 255, 255, 255}
)

// heroColors / monsterColors give every figure a distinct colour + letter.
var heroIcons = map[string]struct {
	col    color.RGBA
	letter byte
}{
	"hero_barbarian": {color.RGBA{200, 40, 40, 255}, 'B'},
	"hero_dwarf":     {color.RGBA{200, 120, 30, 255}, 'D'},
	"hero_elf":       {color.RGBA{40, 160, 60, 255}, 'E'},
	"hero_wizard":    {color.RGBA{60, 80, 220, 255}, 'W'},
}

var monsterIcons = map[string]struct {
	col    color.RGBA
	letter byte
}{
	"monster_goblin":        {color.RGBA{110, 160, 60, 255}, 'G'},
	"monster_orc":           {color.RGBA{70, 120, 50, 255}, 'O'},
	"monster_fimir":         {color.RGBA{120, 110, 160, 255}, 'F'},
	"monster_skeleton":      {color.RGBA{225, 225, 210, 255}, 'S'},
	"monster_zombie":        {color.RGBA{100, 140, 120, 255}, 'Z'},
	"monster_mummy":         {color.RGBA{200, 190, 150, 255}, 'M'},
	"monster_chaos_warrior": {color.RGBA{60, 60, 70, 255}, 'C'},
	"monster_gargoyle":      {color.RGBA{120, 120, 130, 255}, 'A'},
	"monster_unknown":       {color.RGBA{160, 60, 160, 255}, 'X'},
}

func specs() map[string]spec {
	sq := func(f func(c *canvas)) spec { return spec{Size, Size, f} }
	m := map[string]spec{
		// Floors.
		"floor_room": sq(func(c *canvas) {
			c.fill(cFloor)
			c.rect(0, 0, Size, 1, shade(cFloor, -12))
			c.rect(0, 0, 1, Size, shade(cFloor, -12))
		}),
		"floor_corridor": sq(func(c *canvas) {
			c.fill(cCorr)
			c.rect(0, 0, Size, 1, shade(cCorr, -15))
			c.rect(0, 0, 1, Size, shade(cCorr, -15))
		}),
		"rock": sq(func(c *canvas) {
			c.fill(cRock)
			for i := 0; i < 6; i++ {
				c.rect((i*11)%28, (i*7)%28, 3, 2, shade(cRock, 14))
			}
		}),
		"fog": sq(func(c *canvas) { c.fill(cFog) }),
		// Furniture & features.
		"stairs": sq(func(c *canvas) {
			c.fill(cFloor)
			for i := 0; i < 4; i++ {
				c.rect(4, 4+i*7, 24-i*4, 5, shade(cWood, -i*15))
			}
		}),
		"chest": sq(func(c *canvas) {
			c.rect(5, 9, 22, 16, cWood)
			c.rect(5, 9, 22, 4, cWoodDark)
			c.rect(14, 14, 4, 5, cGold)
		}),
		"chest_open": sq(func(c *canvas) {
			c.rect(5, 13, 22, 12, cWoodDark)
			c.rect(5, 6, 22, 5, cWood)
		}),
		"rubble": sq(func(c *canvas) {
			c.fill(cRock)
			c.circle(9, 10, 6, color.RGBA{110, 100, 90, 255})
			c.circle(22, 14, 7, color.RGBA{95, 85, 80, 255})
			c.circle(13, 23, 6, color.RGBA{125, 115, 100, 255})
		}),
		"loot": sq(func(c *canvas) {
			c.circle(16, 18, 9, cWood)
			c.rect(12, 8, 8, 5, cWoodDark)
			c.circle(16, 19, 3, cGold)
		}),
		// Traps.
		"trap_pit": sq(func(c *canvas) {
			c.circle(16, 16, 12, color.RGBA{20, 15, 10, 255})
			c.ring(16, 16, 12, 2, color.RGBA{230, 120, 20, 255})
		}),
		"trap_spear": sq(func(c *canvas) {
			for i := 0; i < 3; i++ {
				c.tri(6+i*9, 26, 10+i*9, 6, 14+i*9, 26, color.RGBA{200, 200, 210, 255})
			}
			c.ring(16, 16, 15, 2, color.RGBA{230, 120, 20, 255})
		}),
		"trap_falling_block": sq(func(c *canvas) {
			c.rect(7, 7, 18, 18, color.RGBA{110, 100, 90, 255})
			c.ring(16, 16, 15, 2, color.RGBA{230, 120, 20, 255})
		}),
		"trap_wandering_monster": sq(func(c *canvas) {
			c.circle(16, 16, 8, color.RGBA{160, 60, 160, 255})
			c.ring(16, 16, 15, 2, color.RGBA{230, 120, 20, 255})
		}),
		"trap_hidden": sq(func(c *canvas) { // only in the all-seeing (Zargon) view
			c.ring(16, 16, 12, 2, color.RGBA{230, 120, 20, 140})
			c.ring(16, 16, 5, 2, color.RGBA{230, 120, 20, 140})
		}),
		// Markers (translucent).
		"hl_reach":    sq(func(c *canvas) { c.fill(color.RGBA{80, 160, 255, 40}) }),
		"hl_path":     sq(func(c *canvas) { c.circle(16, 16, 6, color.RGBA{255, 255, 255, 200}) }),
		"hl_target":   sq(func(c *canvas) { c.ring(16, 16, 15, 3, color.RGBA{255, 40, 40, 230}) }),
		"hl_active":   sq(func(c *canvas) { c.ring(16, 16, 15, 3, color.RGBA{255, 230, 0, 255}) }),
		"hl_selected": sq(func(c *canvas) { c.ring(16, 16, 15, 3, color.RGBA{0, 255, 255, 255}) }),
		"hl_hover":    sq(func(c *canvas) { c.ring(16, 16, 15, 1, cWhite) }),
		"boss_crown": sq(func(c *canvas) {
			c.rect(9, 1, 14, 4, cGold)
			c.tri(9, 1, 11, -4, 13, 1, cGold)
			c.tri(14, 1, 16, -4, 18, 1, cGold)
			c.tri(19, 1, 21, -4, 23, 1, cGold)
		}),
		"artifact": sq(func(c *canvas) { // small gem shown on a carrier
			c.tri(24, 22, 28, 26, 24, 30, color.RGBA{0, 220, 255, 255})
			c.tri(24, 22, 20, 26, 24, 30, color.RGBA{0, 160, 220, 255})
		}),
	}
	// Doors on edges: horizontal (between a square and the one below) and
	// vertical (between a square and the one to the right).
	doors := map[string]color.RGBA{
		"door_closed": cWood,
		"door_open":   color.RGBA{230, 220, 190, 255},
		"door_secret": color.RGBA{150, 60, 160, 255},
		"exit_closed": color.RGBA{30, 150, 40, 255},
		"exit_open":   color.RGBA{120, 255, 120, 255},
	}
	for name, col := range doors {
		col := col
		open := name == "door_open" || name == "exit_open"
		m[name+"_h"] = spec{Size, DoorThick, func(c *canvas) { doorBar(c, Size, DoorThick, col, open) }}
		m[name+"_v"] = spec{DoorThick, Size, func(c *canvas) { doorBar(c, DoorThick, Size, col, open) }}
	}
	for name, ic := range heroIcons {
		ic := ic
		m[name] = sq(func(c *canvas) {
			c.circle(16, 16, 13, ic.col)
			c.ring(16, 16, 13, 2, cBlack)
			c.letter(ic.letter, 11, 9, 2, cWhite)
		})
	}
	for name, ic := range monsterIcons {
		ic := ic
		m[name] = sq(func(c *canvas) {
			c.rect(3, 3, 26, 26, ic.col)
			c.rectLine(3, 3, 26, 26, 2, cBlack)
			fg := cWhite
			if luminance(ic.col) > 150 {
				fg = cBlack
			}
			c.letter(ic.letter, 11, 9, 2, fg)
		})
	}
	return m
}

func doorBar(c *canvas, w, h int, col color.RGBA, open bool) {
	if open {
		c.rectLine(0, 0, w, h, 2, col)
		return
	}
	c.rect(0, 0, w, h, col)
	c.rectLine(0, 0, w, h, 1, cBlack)
}

// Names returns all tile names in sorted order.
func Names() []string {
	var out []string
	for n := range specs() {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// MonsterTile maps a monster type ("Chaos Warrior") to its tile name.
func MonsterTile(kind string) string {
	n := "monster_"
	for _, r := range kind {
		switch {
		case r >= 'A' && r <= 'Z':
			n += string(r + 32)
		case r == ' ':
			n += "_"
		default:
			n += string(r)
		}
	}
	if _, ok := monsterIcons[n]; !ok {
		return "monster_unknown"
	}
	return n
}

// HeroTile maps a hero class to its tile name.
func HeroTile(class string) string {
	n := "hero_"
	for _, r := range class {
		if r >= 'A' && r <= 'Z' {
			r += 32
		}
		n += string(r)
	}
	if _, ok := heroIcons[n]; !ok {
		return "hero_barbarian"
	}
	return n
}

// Generate draws every tile and writes <dir>/<name>.png.
func Generate(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	all := specs()
	for _, name := range Names() {
		sp := all[name]
		c := newCanvas(sp.w, sp.h)
		sp.draw(c)
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			return err
		}
		if err := png.Encode(f, c.img); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

// Load reads every tile PNG from dir.
func Load(dir string) (map[string]image.Image, error) {
	out := map[string]image.Image{}
	for _, name := range Names() {
		f, err := os.Open(filepath.Join(dir, name+".png"))
		if err != nil {
			return nil, fmt.Errorf("tiles: %w (generate them with: go run ./cmd/dqicons -out %s)", err, dir)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("tiles: %s: %w", name, err)
		}
		out[name] = img
	}
	return out, nil
}

// Path returns the file path of a tile.
func Path(dir, name string) string { return filepath.Join(dir, name+".png") }
