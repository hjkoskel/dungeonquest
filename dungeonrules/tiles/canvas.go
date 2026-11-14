package tiles

import (
	"image"
	"image/color"
	"image/draw"
)

// canvas is a tiny integer-only raster helper for the placeholder icons.
type canvas struct {
	img *image.RGBA
}

func newCanvas(w, h int) *canvas {
	return &canvas{img: image.NewRGBA(image.Rect(0, 0, w, h))}
}

func (c *canvas) set(x, y int, col color.RGBA) {
	if image.Pt(x, y).In(c.img.Rect) {
		// Blend so translucent shapes can be layered.
		draw.Draw(c.img, image.Rect(x, y, x+1, y+1), image.NewUniform(col), image.Point{}, draw.Over)
	}
}

func (c *canvas) fill(col color.RGBA) { c.rect(0, 0, c.img.Rect.Dx(), c.img.Rect.Dy(), col) }

func (c *canvas) rect(x, y, w, h int, col color.RGBA) {
	draw.Draw(c.img, image.Rect(x, y, x+w, y+h).Intersect(c.img.Rect), image.NewUniform(col), image.Point{}, draw.Over)
}

func (c *canvas) rectLine(x, y, w, h, t int, col color.RGBA) {
	c.rect(x, y, w, t, col)
	c.rect(x, y+h-t, w, t, col)
	c.rect(x, y, t, h, col)
	c.rect(x+w-t, y, t, h, col)
}

func (c *canvas) circle(cx, cy, r int, col color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				c.set(cx+x, cy+y, col)
			}
		}
	}
}

func (c *canvas) ring(cx, cy, r, t int, col color.RGBA) {
	in := (r - t) * (r - t)
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			d := x*x + y*y
			if d <= r*r && d > in {
				c.set(cx+x, cy+y, col)
			}
		}
	}
}

// tri fills a triangle (edge-function test, integer only).
func (c *canvas) tri(x0, y0, x1, y1, x2, y2 int, col color.RGBA) {
	minX, maxX := min(x0, x1, x2), max(x0, x1, x2)
	minY, maxY := min(y0, y1, y2), max(y0, y1, y2)
	edge := func(ax, ay, bx, by, px, py int) int { return (bx-ax)*(py-ay) - (by-ay)*(px-ax) }
	area := edge(x0, y0, x1, y1, x2, y2)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			w0 := edge(x1, y1, x2, y2, x, y)
			w1 := edge(x2, y2, x0, y0, x, y)
			w2 := edge(x0, y0, x1, y1, x, y)
			if (area >= 0 && w0 >= 0 && w1 >= 0 && w2 >= 0) || (area < 0 && w0 <= 0 && w1 <= 0 && w2 <= 0) {
				c.set(x, y, col)
			}
		}
	}
}

// font5x7 holds the few capital letters the icons need.
var font5x7 = map[byte][7]string{
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".###."},
	'M': {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "##.##", "#...#"},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
}

// letter draws a 5x7 glyph scaled by s with its top-left corner at (x, y).
func (c *canvas) letter(ch byte, x, y, s int, col color.RGBA) {
	g, ok := font5x7[ch]
	if !ok {
		return
	}
	for row, line := range g {
		for colIdx := 0; colIdx < len(line); colIdx++ {
			if line[colIdx] == '#' {
				c.rect(x+colIdx*s, y+row*s, s, s, col)
			}
		}
	}
}

func shade(c color.RGBA, d int) color.RGBA {
	clamp := func(v int) uint8 { return uint8(max(0, min(255, v))) }
	return color.RGBA{clamp(int(c.R) + d), clamp(int(c.G) + d), clamp(int(c.B) + d), c.A}
}

func luminance(c color.RGBA) int { return (299*int(c.R) + 587*int(c.G) + 114*int(c.B)) / 1000 }
