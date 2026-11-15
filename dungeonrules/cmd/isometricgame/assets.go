package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Placeholder textures, drawn in code and written as PNG files to the asset
// directory (default assets/iso). The game only loads the PNG files, so any
// of them can be replaced by real artwork with the same name; sizes are free
// (surfaces are mapped onto the geometry, figures keep their pixel size and
// stand with their bottom centre on the square).
//
// Kinds of texture:
//   - surfaces (seamless, repeat): floors (one texture spans 2x2 squares),
//     wall/rock faces and tops (one texture width per square, texture height
//     = full wall height), door leaves (stretched once over the leaf);
//   - decals (square, alpha): mapped onto one floor diamond - stairs, traps,
//     rubble, exit marker, shadow, active ring, highlights;
//   - sprites (alpha): upright figures, chests, loot, small icons.

type texSpec struct {
	w, h int
	draw func(c *cv)
}

var assetSpecs = map[string]texSpec{
	// Surfaces.
	"floor_room":     {128, 128, drawFlagstones},
	"floor_corridor": {128, 128, drawCobbles},
	"wall_face":      {64, 64, drawBricks(color.RGBA{128, 112, 96, 255})},
	"wall_top":       {64, 64, drawNoiseFill(color.RGBA{86, 78, 70, 255}, 16)},
	"rock_face":      {64, 64, drawRock(color.RGBA{82, 72, 64, 255})},
	"rock_top":       {64, 64, drawNoiseFill(color.RGBA{48, 43, 40, 255}, 14)},
	"door_wood":      {64, 64, drawDoor(color.RGBA{132, 84, 40, 255}, color.RGBA{60, 60, 66, 255})},
	"door_secret":    {64, 64, drawSecretDoor},
	"exit_door":      {64, 64, drawDoor(color.RGBA{60, 120, 60, 255}, color.RGBA{200, 170, 60, 255})},
	"white":          {4, 4, func(c *cv) { c.fill(white) }},
	// Decals.
	"stairs":                 {64, 64, drawStairs},
	"trap_pit":               {64, 64, drawPit},
	"trap_spear":             {64, 64, drawSpears},
	"trap_falling_block":     {64, 64, drawFallingBlock},
	"trap_wandering_monster": {64, 64, drawRune(color.RGBA{190, 70, 210, 255})},
	"trap_hidden":            {64, 64, drawRune(color.RGBA{255, 120, 40, 120})},
	"rubble":                 {64, 64, drawRubble},
	"exit_mark":              {64, 64, drawExitMark},
	"shadow":                 {64, 64, drawShadow},
	"ring":                   {64, 64, drawRing},
	"hl_fill":                {64, 64, drawHLFill},
	"hl_frame":               {64, 64, drawHLFrame},
	// Sprites.
	"chest":      {64, 64, drawChest(false)},
	"chest_open": {64, 64, drawChest(true)},
	"loot":       {32, 32, drawLoot},
	"boss_crown": {24, 16, drawCrown},
	"artifact":   {16, 16, drawGem},
}

func init() {
	for name, f := range figureSpecs {
		assetSpecs[name] = texSpec{64, 96, drawFigure(f)}
	}
}

func assetNames() []string {
	var out []string
	for n := range assetSpecs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ensureAssets writes every missing placeholder PNG to dir (all of them when
// force is set) and returns how many were written.
func ensureAssets(dir string, force bool) (int, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	n := 0
	for _, name := range assetNames() {
		path := filepath.Join(dir, name+".png")
		if _, err := os.Stat(path); err == nil && !force {
			continue
		}
		if err := writePNG(path, makeTexture(name)); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func makeTexture(name string) *image.RGBA {
	s := assetSpecs[name]
	c := newCV(s.w, s.h)
	s.draw(c)
	return c.img
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return fmt.Errorf("%s: %w", path, err)
	}
	return f.Close()
}

// ------------------------------------------------------------------ canvas

type cv struct {
	img  *image.RGBA
	w, h int
}

func newCV(w, h int) *cv { return &cv{image.NewRGBA(image.Rect(0, 0, w, h)), w, h} }

func (c *cv) get(x, y int) color.RGBA { return c.img.RGBAAt(x, y) }

// blend draws col over pixel (x, y) with coverage a (0..1).
func (c *cv) blend(x, y int, col color.RGBA, a float64) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h || a <= 0 {
		return
	}
	a *= float64(col.A) / 255
	d := c.img.RGBAAt(x, y)
	da := float64(d.A) / 255
	oa := a + da*(1-a)
	if oa <= 0 {
		return
	}
	mix := func(s, t uint8) uint8 {
		return uint8(math.Round((float64(s)*a + float64(t)*da*(1-a)) / oa))
	}
	c.img.SetRGBA(x, y, color.RGBA{mix(col.R, d.R), mix(col.G, d.G), mix(col.B, d.B), uint8(math.Round(oa * 255))})
}

func (c *cv) fill(col color.RGBA) {
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			c.img.SetRGBA(x, y, col)
		}
	}
}

// shape fills every pixel whose centre satisfies in (anti-aliased by 4x4
// supersampling).
func (c *cv) shape(x0, y0, x1, y1 float64, col color.RGBA, in func(x, y float64) bool) {
	for py := max(0, int(y0)-1); py <= min(c.h-1, int(y1)+1); py++ {
		for px := max(0, int(x0)-1); px <= min(c.w-1, int(x1)+1); px++ {
			n := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					if in(float64(px)+(float64(sx)+0.5)/4, float64(py)+(float64(sy)+0.5)/4) {
						n++
					}
				}
			}
			c.blend(px, py, col, float64(n)/16)
		}
	}
}

func (c *cv) rect(x0, y0, x1, y1 float64, col color.RGBA) {
	c.shape(x0, y0, x1, y1, col, func(x, y float64) bool { return x >= x0 && x < x1 && y >= y0 && y < y1 })
}

func (c *cv) ellipse(cx, cy, rx, ry float64, col color.RGBA) {
	c.shape(cx-rx, cy-ry, cx+rx, cy+ry, col, func(x, y float64) bool {
		dx, dy := (x-cx)/rx, (y-cy)/ry
		return dx*dx+dy*dy <= 1
	})
}

func (c *cv) circle(cx, cy, r float64, col color.RGBA) { c.ellipse(cx, cy, r, r, col) }

func (c *cv) ring(cx, cy, r, t float64, col color.RGBA) {
	c.shape(cx-r, cy-r, cx+r, cy+r, col, func(x, y float64) bool {
		d := math.Hypot(x-cx, y-cy)
		return d <= r && d >= r-t
	})
}

// poly fills a polygon (even-odd rule).
func (c *cv) poly(col color.RGBA, pts ...float64) {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := 0; i < len(pts); i += 2 {
		x0, x1 = math.Min(x0, pts[i]), math.Max(x1, pts[i])
		y0, y1 = math.Min(y0, pts[i+1]), math.Max(y1, pts[i+1])
	}
	n := len(pts) / 2
	c.shape(x0, y0, x1, y1, col, func(x, y float64) bool {
		in := false
		for i, j := 0, n-1; i < n; j, i = i, i+1 {
			xi, yi, xj, yj := pts[2*i], pts[2*i+1], pts[2*j], pts[2*j+1]
			if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
				in = !in
			}
		}
		return in
	})
}

// line draws a thick segment.
func (c *cv) line(ax, ay, bx, by, t float64, col color.RGBA) {
	c.shape(math.Min(ax, bx)-t, math.Min(ay, by)-t, math.Max(ax, bx)+t, math.Max(ay, by)+t, col, func(x, y float64) bool {
		dx, dy := bx-ax, by-ay
		l2 := dx*dx + dy*dy
		u := 0.0
		if l2 > 0 {
			u = math.Max(0, math.Min(1, ((x-ax)*dx+(y-ay)*dy)/l2))
		}
		return math.Hypot(x-ax-u*dx, y-ay-u*dy) <= t/2
	})
}

func (c *cv) text(s string, x, y int, col color.RGBA) {
	d := font.Drawer{Dst: c.img, Src: image.NewUniform(col), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
	d.DrawString(s)
}

// outline darkens transparent pixels next to opaque ones (sprite contour).
func (c *cv) outline(col color.RGBA) {
	src := image.NewRGBA(c.img.Rect)
	copy(src.Pix, c.img.Pix)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			if src.RGBAAt(x, y).A > 100 {
				continue
			}
			best := uint8(0)
			for _, o := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if a := src.RGBAAt(x+o[0], y+o[1]).A; a > best {
					best = a
				}
			}
			if best > 100 {
				c.blend(x, y, col, float64(best)/255)
			}
		}
	}
}

// lightSide shades opaque pixels left-bright / right-dark, so flat shapes
// read as round figures lit from the upper left.
func (c *cv) lightSide() {
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			p := c.get(x, y)
			if p.A == 0 {
				continue
			}
			f := 1.18 - 0.45*float64(x)/float64(c.w) - 0.1*float64(y)/float64(c.h)
			c.img.SetRGBA(x, y, scaleCol(p, f))
		}
	}
}

func scaleCol(p color.RGBA, f float64) color.RGBA {
	s := func(v uint8) uint8 { return uint8(math.Max(0, math.Min(255, float64(v)*f))) }
	return color.RGBA{s(p.R), s(p.G), s(p.B), p.A}
}

// hash01 is a deterministic pseudo random number in [0, 1).
func hash01(x, y, seed int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + uint32(seed)*2246822519
	h = (h ^ (h >> 13)) * 1274126177
	h ^= h >> 16
	return float64(h&0xffffff) / float64(0x1000000)
}

// noise is tileable value noise with the given lattice period.
func noise(x, y float64, period, seed int) float64 {
	ix, iy := int(math.Floor(x)), int(math.Floor(y))
	fx, fy := x-float64(ix), y-float64(iy)
	sm := func(t float64) float64 { return t * t * (3 - 2*t) }
	w := func(i int) int { return ((i % period) + period) % period }
	a := hash01(w(ix), w(iy), seed)
	b := hash01(w(ix+1), w(iy), seed)
	cc := hash01(w(ix), w(iy+1), seed)
	d := hash01(w(ix+1), w(iy+1), seed)
	u, v := sm(fx), sm(fy)
	return a*(1-u)*(1-v) + b*u*(1-v) + cc*(1-u)*v + d*u*v
}

// fbm: two octaves of tileable noise over a texture of size n.
func fbm(x, y, n int, seed int) float64 {
	f1 := noise(float64(x)*8/float64(n), float64(y)*8/float64(n), 8, seed)
	f2 := noise(float64(x)*16/float64(n), float64(y)*16/float64(n), 16, seed+7)
	return f1*0.65 + f2*0.35
}

// ----------------------------------------------------------------- surfaces

func drawNoiseFill(base color.RGBA, amp float64) func(c *cv) {
	return func(c *cv) {
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				n := fbm(x, y, c.w, 3) - 0.5
				c.img.SetRGBA(x, y, scaleCol(base, 1+n*amp/50))
			}
		}
	}
}

// stones fills c with a grid of irregular stones; cells x rows per texture.
func stones(c *cv, cols, rows int, base, mortar color.RGBA, offsetRows bool, seed int) {
	cw, ch := float64(c.w)/float64(cols), float64(c.h)/float64(rows)
	for y := 0; y < c.h; y++ {
		for x := 0; x < c.w; x++ {
			row := int(float64(y) / ch)
			sx := float64(x)
			if offsetRows && row%2 == 1 {
				sx = math.Mod(sx+cw/2, float64(c.w))
			}
			col := int(sx / cw)
			lx, ly := sx-float64(col)*cw, float64(y)-float64(row)*ch
			edge := math.Min(math.Min(lx, cw-lx), math.Min(ly, ch-ly))
			n := fbm(x, y, c.w, seed) - 0.5
			stoneShade := 0.82 + 0.3*hash01(col%cols, row, seed)
			p := scaleCol(base, stoneShade+n*0.35)
			switch {
			case edge < 1.5+n*1.5:
				p = scaleCol(mortar, 1+n*0.3)
			case edge < 3:
				p = scaleCol(p, 0.88) // bevel
			}
			c.img.SetRGBA(x, y, p)
		}
	}
}

func drawFlagstones(c *cv) {
	stones(c, 3, 3, color.RGBA{170, 156, 128, 255}, color.RGBA{70, 62, 52, 255}, true, 11)
}

func drawCobbles(c *cv) {
	stones(c, 6, 6, color.RGBA{128, 126, 122, 255}, color.RGBA{52, 50, 48, 255}, true, 23)
}

func drawBricks(base color.RGBA) func(c *cv) {
	return func(c *cv) { stones(c, 2, 4, base, color.RGBA{58, 50, 44, 255}, true, 5) }
}

func drawRock(base color.RGBA) func(c *cv) {
	return func(c *cv) {
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				n := fbm(x, y, c.w, 41)
				p := scaleCol(base, 0.7+n*0.6)
				if math.Abs(n-0.5) < 0.02 {
					p = scaleCol(base, 0.45) // cracks
				}
				c.img.SetRGBA(x, y, p)
			}
		}
	}
}

func drawDoor(wood, metal color.RGBA) func(c *cv) {
	return func(c *cv) {
		planks := 4
		pw := float64(c.w) / float64(planks)
		for y := 0; y < c.h; y++ {
			for x := 0; x < c.w; x++ {
				k := int(float64(x) / pw)
				lx := float64(x) - float64(k)*pw
				grain := noise(float64(x)*0.5, float64(y)*0.08, 64, 9+k)
				p := scaleCol(wood, 0.8+0.25*hash01(k, 0, 3)+0.25*(grain-0.5))
				if lx < 1.5 {
					p = scaleCol(wood, 0.45)
				}
				c.img.SetRGBA(x, y, p)
			}
		}
		for _, by := range []float64{0.18, 0.78} {
			c.rect(0, by*float64(c.h), float64(c.w), by*float64(c.h)+5, metal)
			for x := 6.0; x < float64(c.w); x += 14 {
				c.circle(x, by*float64(c.h)+2.5, 1.5, scaleCol(metal, 1.4))
			}
		}
		c.ring(float64(c.w)*0.72, float64(c.h)*0.52, 5, 2, metal)
	}
}

func drawSecretDoor(c *cv) {
	drawBricks(color.RGBA{128, 112, 96, 255})(c)
	gold := color.RGBA{230, 190, 80, 200}
	c.rect(4, 4, 6, 64, gold)
	c.rect(58, 4, 60, 64, gold)
	c.rect(4, 4, 60, 6, gold)
}

// ------------------------------------------------------------------ decals

func drawStairs(c *cv) {
	for i := 0; i < 6; i++ {
		f := float64(i) * 5
		col := scaleCol(color.RGBA{150, 130, 100, 255}, 1-float64(i)*0.13)
		c.rect(4+f, 4+f, 60-f, 60-f, col)
		c.rect(4+f, 4+f, 60-f, 5+f, scaleCol(col, 1.25))
	}
	c.rect(34, 34, 30, 30, color.RGBA{10, 8, 6, 255})
}

func drawPit(c *cv) {
	c.circle(32, 32, 26, color.RGBA{230, 120, 30, 255})
	c.circle(32, 32, 23, color.RGBA{40, 30, 24, 255})
	c.circle(32, 32, 16, color.RGBA{10, 8, 6, 255})
}

func drawSpears(c *cv) {
	c.ring(32, 32, 28, 3, color.RGBA{230, 120, 30, 255})
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			x, y := 18+float64(i)*14, 18+float64(j)*14
			c.circle(x, y, 4, color.RGBA{30, 26, 24, 255})
			c.circle(x, y, 2, color.RGBA{210, 210, 220, 255})
		}
	}
}

func drawFallingBlock(c *cv) {
	c.rect(10, 10, 54, 54, color.RGBA{230, 120, 30, 255})
	c.rect(14, 14, 50, 50, color.RGBA{110, 100, 90, 255})
	for i := 0.0; i < 4; i++ {
		c.line(14+i*10, 50, 24+i*10, 14, 3, color.RGBA{230, 200, 40, 255})
	}
}

func drawRune(col color.RGBA) func(c *cv) {
	return func(c *cv) {
		c.ring(32, 32, 26, 3, col)
		c.ring(32, 32, 16, 2, col)
		for a := 0.0; a < 5; a++ {
			t := a * 2 * math.Pi / 5
			c.line(32+16*math.Cos(t), 32+16*math.Sin(t), 32+26*math.Cos(t+0.6), 32+26*math.Sin(t+0.6), 2, col)
		}
	}
}

func drawRubble(c *cv) {
	for i := 0; i < 9; i++ {
		x, y := 12+hash01(i, 1, 77)*40, 12+hash01(i, 2, 77)*40
		r := 6 + hash01(i, 3, 77)*7
		col := scaleCol(color.RGBA{120, 108, 96, 255}, 0.7+hash01(i, 4, 77)*0.5)
		c.circle(x, y, r, col)
		c.circle(x-r/3, y-r/3, r/3, scaleCol(col, 1.25))
	}
}

func drawExitMark(c *cv) {
	for r := 30.0; r > 0; r-- {
		c.circle(32, 32, r, color.RGBA{80, 255, 120, 8})
	}
	c.ring(32, 32, 28, 2, color.RGBA{80, 255, 120, 200})
}

func drawShadow(c *cv) {
	for r := 30.0; r > 0; r -= 1 {
		c.circle(32, 32, r, color.RGBA{0, 0, 0, 14})
	}
}

func drawRing(c *cv) {
	c.ring(32, 32, 30, 4, color.RGBA{255, 210, 60, 255})
	c.ring(32, 32, 25, 1.5, color.RGBA{255, 240, 160, 180})
}

func drawHLFill(c *cv) {
	c.rect(3, 3, 61, 61, white)
}

func drawHLFrame(c *cv) {
	c.rect(2, 2, 62, 7, white)
	c.rect(2, 57, 62, 62, white)
	c.rect(2, 2, 7, 62, white)
	c.rect(57, 2, 62, 62, white)
}

// ----------------------------------------------------------------- sprites

func drawChest(open bool) func(c *cv) {
	return func(c *cv) {
		wood, dark, gold := color.RGBA{150, 95, 45, 255}, color.RGBA{90, 55, 25, 255}, color.RGBA{230, 190, 40, 255}
		// Pseudo isometric box: front, side, lid.
		c.poly(wood, 10, 34, 34, 46, 34, 62, 10, 50)                // left face
		c.poly(scaleCol(wood, 0.7), 34, 46, 56, 34, 56, 50, 34, 62) // right face
		if open {
			c.poly(color.RGBA{30, 20, 10, 255}, 10, 34, 32, 22, 56, 34, 34, 46)
			c.circle(33, 34, 6, gold)
			c.poly(dark, 10, 34, 32, 22, 32, 8, 10, 20) // lid standing up
		} else {
			c.poly(scaleCol(wood, 1.15), 10, 34, 32, 22, 56, 34, 34, 46)
			c.line(21, 40, 21, 56, 3, dark)
			c.rect(19, 42, 25, 48, gold)
		}
		c.outline(color.RGBA{20, 12, 6, 255})
	}
}

func drawLoot(c *cv) {
	c.ellipse(16, 21, 10, 9, color.RGBA{150, 110, 60, 255})
	c.rect(12, 8, 20, 14, color.RGBA{110, 80, 40, 255})
	c.circle(16, 22, 3, color.RGBA{240, 200, 60, 255})
	c.lightSide()
	c.outline(color.RGBA{20, 12, 6, 255})
}

func drawCrown(c *cv) {
	gold := color.RGBA{250, 205, 50, 255}
	c.poly(gold, 2, 14, 22, 14, 22, 3, 17, 9, 12, 2, 7, 9, 2, 3)
	c.circle(12, 11, 2, color.RGBA{220, 40, 40, 255})
	c.outline(color.RGBA{60, 40, 0, 255})
}

func drawGem(c *cv) {
	c.poly(color.RGBA{80, 230, 255, 255}, 8, 1, 15, 7, 8, 15, 1, 7)
	c.poly(color.RGBA{200, 250, 255, 255}, 8, 1, 11, 7, 8, 7, 5, 7)
	c.outline(color.RGBA{10, 40, 60, 255})
}

// figureSpec describes a placeholder figure.
type figureSpec struct {
	body, skin, accent color.RGBA
	scale, width       float64
	letter             string
	extra              string
}

var figureSpecs = map[string]figureSpec{
	"hero_barbarian":        {color.RGBA{190, 45, 40, 255}, color.RGBA{230, 180, 140, 255}, color.RGBA{170, 170, 180, 255}, 1.0, 1.15, "B", "horns"},
	"hero_dwarf":            {color.RGBA{200, 120, 30, 255}, color.RGBA{230, 175, 135, 255}, color.RGBA{150, 80, 30, 255}, 0.82, 1.25, "D", "beard"},
	"hero_elf":              {color.RGBA{40, 150, 60, 255}, color.RGBA{240, 200, 160, 255}, color.RGBA{120, 90, 40, 255}, 1.05, 0.85, "E", "hood"},
	"hero_wizard":           {color.RGBA{60, 80, 210, 255}, color.RGBA{235, 190, 150, 255}, color.RGBA{250, 240, 120, 255}, 1.0, 1.0, "W", "hat"},
	"monster_goblin":        {color.RGBA{100, 120, 50, 255}, color.RGBA{120, 180, 70, 255}, color.RGBA{180, 180, 190, 255}, 0.74, 0.95, "G", "ears"},
	"monster_orc":           {color.RGBA{90, 70, 50, 255}, color.RGBA{80, 140, 60, 255}, color.RGBA{240, 240, 220, 255}, 0.96, 1.25, "O", "tusks"},
	"monster_fimir":         {color.RGBA{110, 90, 140, 255}, color.RGBA{150, 130, 180, 255}, color.RGBA{255, 220, 60, 255}, 1.0, 1.2, "F", "eye"},
	"monster_skeleton":      {color.RGBA{215, 215, 200, 255}, color.RGBA{235, 235, 220, 255}, color.RGBA{30, 30, 30, 255}, 0.98, 0.75, "S", "skull"},
	"monster_zombie":        {color.RGBA{80, 90, 80, 255}, color.RGBA{130, 160, 130, 255}, color.RGBA{120, 40, 40, 255}, 0.98, 1.0, "Z", "arms"},
	"monster_mummy":         {color.RGBA{205, 195, 160, 255}, color.RGBA{215, 205, 170, 255}, color.RGBA{120, 110, 90, 255}, 1.0, 0.95, "M", "bandage"},
	"monster_chaos_warrior": {color.RGBA{55, 55, 65, 255}, color.RGBA{75, 75, 90, 255}, color.RGBA{220, 40, 30, 255}, 1.1, 1.3, "C", "chaos"},
	"monster_gargoyle":      {color.RGBA{110, 110, 120, 255}, color.RGBA{140, 140, 150, 255}, color.RGBA{230, 90, 40, 255}, 1.05, 1.2, "A", "wings"},
	"monster_unknown":       {color.RGBA{150, 60, 150, 255}, color.RGBA{190, 100, 190, 255}, color.RGBA{255, 255, 255, 255}, 1.0, 1.0, "?", ""},
}

// drawFigure draws a pawn-like figure standing on (32, 92) of a 64x96 sprite.
func drawFigure(f figureSpec) func(c *cv) {
	return func(c *cv) {
		const fx, fy = 32.0, 92.0
		s := f.scale
		// T maps figure coordinates (origin at the feet, y up) to pixels.
		X := func(x float64) float64 { return fx + x*s }
		Y := func(y float64) float64 { return fy - y*s }
		w := f.width
		dark := scaleCol(f.body, 0.6)

		if f.extra == "wings" {
			c.poly(scaleCol(f.body, 0.75), X(-6), Y(50), X(-30), Y(66), X(-24), Y(38))
			c.poly(scaleCol(f.body, 0.75), X(6), Y(50), X(30), Y(66), X(24), Y(38))
		}
		// Robe / legs, shoulders, arms.
		c.poly(f.body, X(-15*w), Y(0), X(15*w), Y(0), X(11*w), Y(46), X(-11*w), Y(46))
		c.ellipse(X(0), Y(46), 14*w*s, 6*s, f.body)
		c.ellipse(X(-13*w), Y(32), 4*s, 12*s, dark)
		c.ellipse(X(13*w), Y(32), 4*s, 12*s, dark)
		c.rect(X(-15*w), Y(22), X(15*w), Y(19), dark) // belt
		// Head.
		hy := 58.0
		c.circle(X(0), Y(hy), 10*s, f.skin)

		switch f.extra {
		case "horns":
			c.ellipse(X(0), Y(hy+4), 11*s, 6*s, f.accent)
			c.poly(white, X(-9), Y(hy+5), X(-18), Y(hy+16), X(-12), Y(hy+4))
			c.poly(white, X(9), Y(hy+5), X(18), Y(hy+16), X(12), Y(hy+4))
			c.line(X(19), Y(8), X(19), Y(44), 3*s, f.accent) // sword
		case "beard":
			c.poly(f.accent, X(-9), Y(hy-2), X(9), Y(hy-2), X(0), Y(hy-20))
			c.ellipse(X(0), Y(hy+6), 10*s, 5*s, color.RGBA{150, 150, 160, 255})
			c.line(X(20), Y(10), X(20), Y(46), 3*s, color.RGBA{110, 70, 30, 255})
			c.poly(color.RGBA{170, 170, 180, 255}, X(20), Y(46), X(30), Y(50), X(30), Y(36))
		case "hood":
			c.poly(f.body, X(-11), Y(hy-4), X(0), Y(hy+16), X(11), Y(hy-4), X(0), Y(hy+4))
			c.poly(f.skin, X(-10), Y(hy+1), X(-16), Y(hy+6), X(-9), Y(hy-2))
			c.poly(f.skin, X(10), Y(hy+1), X(16), Y(hy+6), X(9), Y(hy-2))
			c.line(X(-19), Y(10), X(-19), Y(56), 2*s, f.accent) // bow
		case "hat":
			c.ellipse(X(0), Y(hy+6), 15*s, 4*s, scaleCol(f.body, 0.8))
			c.poly(f.body, X(-10), Y(hy+6), X(10), Y(hy+6), X(3), Y(hy+30))
			c.line(X(-19), Y(0), X(-19), Y(62), 3*s, color.RGBA{120, 80, 40, 255})
			c.circle(X(-19), Y(64), 4*s, f.accent)
		case "ears":
			c.poly(f.skin, X(-8), Y(hy+2), X(-20), Y(hy+8), X(-8), Y(hy-3))
			c.poly(f.skin, X(8), Y(hy+2), X(20), Y(hy+8), X(8), Y(hy-3))
			c.line(X(16), Y(14), X(18), Y(32), 3*s, f.accent)
		case "tusks":
			c.poly(f.accent, X(-5), Y(hy-5), X(-3), Y(hy+1), X(-7), Y(hy))
			c.poly(f.accent, X(5), Y(hy-5), X(3), Y(hy+1), X(7), Y(hy))
			c.line(X(20), Y(12), X(20), Y(46), 4*s, color.RGBA{150, 150, 160, 255})
		case "eye":
			c.circle(X(0), Y(hy+1), 5*s, f.accent)
			c.circle(X(0), Y(hy+1), 2*s, color.RGBA{0, 0, 0, 255})
			c.line(X(14), Y(6), X(26), Y(2), 4*s, f.body) // tail
		case "skull":
			c.circle(X(-4), Y(hy+1), 2.5*s, f.accent)
			c.circle(X(4), Y(hy+1), 2.5*s, f.accent)
			for i := 0.0; i < 4; i++ {
				c.rect(X(-8), Y(42-i*5), X(8), Y(41-i*5), f.accent)
			}
		case "arms":
			c.rect(X(-14), Y(38), X(4), Y(34), f.skin)
			c.rect(X(4), Y(38), X(18), Y(34), f.skin)
			c.rect(X(-6), Y(30), X(6), Y(26), f.accent)
		case "bandage":
			for i := 0.0; i < 9; i++ {
				c.line(X(-14), Y(4+i*7), X(14), Y(8+i*7), 1.5*s, f.accent)
			}
			c.line(X(-9), Y(hy+2), X(9), Y(hy+5), 1.5*s, f.accent)
		case "chaos":
			c.ellipse(X(0), Y(hy), 11*s, 11*s, f.skin)
			c.rect(X(-6), Y(hy+2), X(6), Y(hy), f.accent)
			c.poly(f.accent, X(-9), Y(hy+6), X(-20), Y(hy+20), X(-12), Y(hy+4))
			c.poly(f.accent, X(9), Y(hy+6), X(20), Y(hy+20), X(12), Y(hy+4))
			c.ellipse(X(-16), Y(46), 7*s, 5*s, f.skin)
			c.ellipse(X(16), Y(46), 7*s, 5*s, f.skin)
		case "wings":
			c.poly(f.accent, X(-7), Y(hy+6), X(-12), Y(hy+16), X(-4), Y(hy+8))
			c.poly(f.accent, X(7), Y(hy+6), X(12), Y(hy+16), X(4), Y(hy+8))
		}
		c.lightSide()
		// Identification letter on the chest.
		c.text(f.letter, int(X(0))-3, int(Y(26))+5, color.RGBA{255, 255, 255, 230})
		c.outline(color.RGBA{12, 10, 10, 255})
	}
}
