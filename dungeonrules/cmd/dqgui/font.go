package main

import (
	"image/color"
	"math"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// Two typefaces (SIL Open Font License, files in assets/fonts):
//
//	Display - Cinzel Bold: inscription capitals for titles, headers, buttons
//	Body    - Alegreya Medium: calligraphic book serif for running text
//
// Every pixel size is rasterised separately (LoadFontEx at that exact size)
// and drawn at whole pixel positions, so glyphs are never scaled and stay
// sharp. If the font files are missing raylib's built-in font is used.
type face int

const (
	Display face = iota
	Body
)

var fontFiles = [...]string{Display: "Cinzel-Bold.ttf", Body: "Alegreya-Medium.ttf"}

// sizeBoost enlarges a requested size per face: the size numbers in the
// layout code were chosen for raylib's default pixel font, and the TTF
// faces have smaller letters at the same nominal size.
var sizeBoost = [...]int32{Display: 2, Body: 4}

type fontKey struct {
	f    face
	size int32
}

type fonts struct {
	dir    string
	ok     [2]bool
	loaded map[fontKey]rl.Font
}

var fnt = &fonts{loaded: map[fontKey]rl.Font{}}

// loadFonts must be called after InitWindow.
func loadFonts(dir string) {
	fnt.dir = dir
	for f, name := range fontFiles {
		_, err := os.Stat(filepath.Join(dir, name))
		fnt.ok[f] = err == nil
	}
}

func unloadFonts() {
	for _, f := range fnt.loaded {
		rl.UnloadFont(f)
	}
	fnt.loaded = map[fontKey]rl.Font{}
}

// latin1 covers ASCII and Western European letters (å, ä, ö, é ...).
var latin1 = func() []rune {
	var r []rune
	for c := rune(32); c < 256; c++ {
		if c < 127 || c >= 160 {
			r = append(r, c)
		}
	}
	return r
}()

func (fs *fonts) get(f face, size int32) (rl.Font, float32, bool) {
	if !fs.ok[f] {
		return rl.Font{}, float32(size), false
	}
	px := size + sizeBoost[f]
	k := fontKey{f, px}
	font, ok := fs.loaded[k]
	if !ok {
		font = rl.LoadFontEx(filepath.Join(fs.dir, fontFiles[f]), px, latin1)
		rl.SetTextureFilter(font.Texture, rl.FilterBilinear)
		fs.loaded[k] = font
	}
	return font, float32(px), true
}

// draw writes s with its top-left corner at x, y.
func draw(f face, s string, x, y, size int32, c color.RGBA) {
	font, px, ok := fnt.get(f, size)
	if !ok {
		rl.DrawText(s, x, y, size, c)
		return
	}
	// The TTF line box is taller than the default font's; centre it on the
	// old one so existing layouts keep their alignment.
	dy := (size - int32(px)) / 2
	rl.DrawTextEx(font, s, rl.NewVector2(float32(x), float32(y+dy)), px, 0, c)
}

// measure returns the width of s in pixels.
func measure(f face, s string, size int32) int32 {
	font, px, ok := fnt.get(f, size)
	if !ok {
		return rl.MeasureText(s, size)
	}
	return int32(math.Ceil(float64(rl.MeasureTextEx(font, s, px, 0).X)))
}
