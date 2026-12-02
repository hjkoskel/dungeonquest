package main

// Vector icons for the HUD, drawn with raylib primitives so they stay sharp
// at any size and need no extra font or image files. Every icon is drawn in
// a square of half-size s around a centre point, using coordinates in
// [-1, 1] (y down). fg is the icon colour, bg the colour behind it (used to
// cut holes, e.g. the moon's crescent or the dice pips).

import (
	"image/color"
	"math"

	rl "github.com/gen2brain/raylib-go/raylib"
)

type pen struct {
	c      rl.Vector2
	s      float32
	fg, bg color.RGBA
}

func (p pen) at(x, y float32) rl.Vector2 { return rl.NewVector2(p.c.X+x*p.s, p.c.Y+y*p.s) }

func (p pen) line(x0, y0, x1, y1, thick float32, col color.RGBA) {
	rl.DrawLineEx(p.at(x0, y0), p.at(x1, y1), thick*p.s, col)
}

func (p pen) circle(x, y, r float32, col color.RGBA) { rl.DrawCircleV(p.at(x, y), r*p.s, col) }

func (p pen) ring(x, y, r, thick float32, col color.RGBA) {
	rl.DrawRing(p.at(x, y), (r-thick/2)*p.s, (r+thick/2)*p.s, 0, 360, 36, col)
}

func (p pen) rect(x0, y0, x1, y1 float32, col color.RGBA) {
	a := p.at(x0, y0)
	rl.DrawRectangleRec(rl.NewRectangle(a.X, a.Y, (x1-x0)*p.s, (y1-y0)*p.s), col)
}

func (p pen) frame(x0, y0, x1, y1, thick float32, col color.RGBA) {
	a := p.at(x0, y0)
	rl.DrawRectangleLinesEx(rl.NewRectangle(a.X, a.Y, (x1-x0)*p.s, (y1-y0)*p.s), thick*p.s, col)
}

// tri fills a triangle in either winding order.
func (p pen) tri(x0, y0, x1, y1, x2, y2 float32, col color.RGBA) {
	a, b, c := p.at(x0, y0), p.at(x1, y1), p.at(x2, y2)
	if (b.X-a.X)*(c.Y-a.Y)-(b.Y-a.Y)*(c.X-a.X) > 0 {
		b, c = c, b
	}
	rl.DrawTriangle(a, b, c, col)
}

// poly fills a convex polygon.
func (p pen) poly(col color.RGBA, xy ...float32) {
	for i := 2; i+3 < len(xy); i += 2 {
		p.tri(xy[0], xy[1], xy[i], xy[i+1], xy[i+2], xy[i+3], col)
	}
}

// arc draws a thick circular arc; angles in degrees, 0 = right, clockwise.
func (p pen) arc(x, y, r, thick, a0, a1 float32, col color.RGBA) {
	rl.DrawRing(p.at(x, y), (r-thick/2)*p.s, (r+thick/2)*p.s, a0, a1, 24, col)
}

// arrowArc is a rotation arrow, clockwise (cw) or not.
func (p pen) arrowArc(cw bool) {
	const r = 0.58
	a0, a1 := float32(-200), float32(40)
	if !cw {
		a0, a1 = 140, 380
	}
	p.arc(0, 0, r, 0.2, a0, a1, p.fg)
	e := float64(a1)
	dir := float32(1)
	if !cw {
		e = float64(a0)
		dir = -1
	}
	ex, ey := float32(math.Cos(e*math.Pi/180)), float32(math.Sin(e*math.Pi/180))
	tx, ty := -ey*dir, ex*dir // tangent in the direction of travel
	px, py := ex*r, ey*r
	p.tri(px+tx*0.42, py+ty*0.42, px+ex*0.3, py+ey*0.3, px-ex*0.3, py-ey*0.3, p.fg)
}

func (p pen) heart(col color.RGBA) {
	p.circle(-0.38, -0.25, 0.42, col)
	p.circle(0.38, -0.25, 0.42, col)
	p.poly(col, -0.78, -0.12, 0.78, -0.12, 0, 0.85)
}

func (p pen) spikes(col color.RGBA) {
	p.rect(-0.9, 0.55, 0.9, 0.8, col)
	p.tri(-0.85, 0.6, -0.25, 0.6, -0.55, -0.55, col)
	p.tri(-0.3, 0.6, 0.3, 0.6, 0, -0.85, col)
	p.tri(0.25, 0.6, 0.85, 0.6, 0.55, -0.55, col)
}

func (p pen) flame(col, inner color.RGBA) {
	p.circle(0, 0.3, 0.55, col)
	p.tri(-0.53, 0.18, 0.53, 0.18, 0.12, -0.95, col)
	p.circle(0, 0.45, 0.28, inner)
	p.tri(-0.27, 0.4, 0.27, 0.4, 0.05, -0.15, inner)
}

func (p pen) drop(col color.RGBA) {
	p.circle(0, 0.3, 0.58, col)
	p.tri(-0.53, 0.06, 0.53, 0.06, 0, -0.95, col)
}

// Element colours of the spell groups.
var elementColors = map[string]color.RGBA{
	"earth": {196, 150, 90, 255},
	"fire":  {250, 120, 50, 255},
	"air":   {170, 225, 245, 255},
	"water": {80, 150, 250, 255},
}

// drawIcon draws the named icon. Unknown names draw a plain dot.
func drawIcon(name string, c rl.Vector2, s float32, fg, bg color.RGBA) {
	p := pen{c, s, fg, bg}
	switch name {
	case "dice":
		rl.DrawRectangleRounded(rl.NewRectangle(c.X-0.8*s, c.Y-0.8*s, 1.6*s, 1.6*s), 0.3, 6, fg)
		for _, d := range [][2]float32{{-0.42, -0.42}, {0.42, -0.42}, {0, 0}, {-0.42, 0.42}, {0.42, 0.42}} {
			p.circle(d[0], d[1], 0.15, bg)
		}
	case "sword":
		p.line(-0.32, 0.32, 0.72, -0.72, 0.24, fg)
		p.tri(0.6, -0.84, 0.84, -0.6, 0.95, -0.95, fg)
		p.line(-0.62, 0.02, -0.02, 0.62, 0.18, fg)
		p.line(-0.3, 0.3, -0.66, 0.66, 0.16, fg)
		p.circle(-0.74, 0.74, 0.14, fg)
	case "spells": // sparkles
		p.rect(-0.2, -0.2, 0.2, 0.2, fg)
		p.tri(-0.2, -0.2, 0.2, -0.2, 0, -1, fg)
		p.tri(-0.2, 0.2, 0.2, 0.2, 0, 1, fg)
		p.tri(-0.2, -0.2, -0.2, 0.2, -1, 0, fg)
		p.tri(0.2, -0.2, 0.2, 0.2, 1, 0, fg)
		p.circle(0.62, -0.62, 0.13, fg)
		p.circle(-0.6, 0.65, 0.1, fg)
	case "search":
		p.ring(-0.18, -0.18, 0.5, 0.17, fg)
		p.line(0.18, 0.18, 0.82, 0.82, 0.24, fg)
	case "chest":
		rl.DrawRectangleRounded(rl.NewRectangle(c.X-0.85*s, c.Y-0.65*s, 1.7*s, 0.55*s), 0.5, 6, fg)
		p.rect(-0.85, -0.05, 0.85, 0.72, fg)
		p.rect(-0.85, -0.14, 0.85, -0.05, bg)
		p.rect(-0.14, -0.25, 0.14, 0.15, bg)
	case "trap":
		p.spikes(fg)
	case "secret":
		p.frame(-0.6, -0.85, 0.6, 0.85, 0.14, fg)
		p.arc(0, -0.25, 0.25, 0.14, -180, 90, fg)
		p.line(0, 0, 0, 0.25, 0.14, fg)
		p.circle(0, 0.5, 0.09, fg)
	case "disarm":
		p.spikes(fg)
		p.line(-0.9, -0.9, 0.9, 0.9, 0.36, bg)
		p.line(-0.9, -0.9, 0.9, 0.9, 0.18, fg)
	case "moon":
		p.circle(0, 0.05, 0.75, fg)
		p.circle(0.38, -0.25, 0.62, bg)
		p.circle(0.55, 0.45, 0.09, fg)
		p.circle(0.78, 0.1, 0.06, fg)
	case "shield":
		p.poly(fg, -0.72, -0.82, 0.72, -0.82, 0.72, 0.05, 0, 0.92, -0.72, 0.05)
		p.line(0, -0.6, 0, 0.55, 0.14, bg)
		p.line(-0.45, -0.2, 0.45, -0.2, 0.14, bg)
	case "door":
		p.frame(-0.6, -0.9, 0.6, 0.9, 0.12, fg)
		p.poly(fg, -0.6, -0.9, 0.2, -0.65, 0.2, 0.7, -0.6, 0.9)
		p.circle(0.03, 0.05, 0.08, bg)
	case "bag":
		p.circle(0, 0.3, 0.62, fg)
		p.poly(fg, -0.25, -0.35, 0.25, -0.35, 0.35, 0, -0.35, 0)
		p.tri(-0.5, -0.9, 0, -0.42, -0.08, -0.88, fg)
		p.tri(0.5, -0.9, 0, -0.42, 0.08, -0.88, fg)
		p.line(-0.32, -0.38, 0.32, -0.38, 0.12, bg)
	case "potion":
		p.circle(0, 0.32, 0.58, fg)
		p.rect(-0.2, -0.7, 0.2, 0, fg)
		p.line(-0.32, -0.74, 0.32, -0.74, 0.16, fg)
		p.circle(-0.2, 0.15, 0.13, bg)
	case "exit":
		p.line(0.2, -0.85, -0.75, -0.85, 0.14, fg)
		p.line(-0.75, -0.92, -0.75, 0.92, 0.14, fg)
		p.line(-0.75, 0.85, 0.2, 0.85, 0.14, fg)
		p.line(-0.3, 0, 0.6, 0, 0.2, fg)
		p.tri(0.95, 0, 0.5, -0.38, 0.5, 0.38, fg)
	case "gear":
		for i := 0; i < 8; i++ {
			a := float32(i) * 45
			rl.DrawRectanglePro(rl.NewRectangle(c.X, c.Y, 0.32*s, 1.7*s), rl.NewVector2(0.16*s, 0.85*s), a, fg)
		}
		p.circle(0, 0, 0.62, fg)
		p.circle(0, 0, 0.24, bg)
	case "hourglass":
		p.line(-0.65, -0.85, 0.65, -0.85, 0.15, fg)
		p.line(-0.65, 0.85, 0.65, 0.85, 0.15, fg)
		p.tri(-0.55, -0.8, 0.55, -0.8, 0, 0, fg)
		p.tri(0, 0, -0.55, 0.8, 0.55, 0.8, fg)
	case "eye":
		rl.DrawEllipse(int32(c.X), int32(c.Y), 0.95*s, 0.55*s, fg)
		p.circle(0, 0, 0.42, bg)
		p.circle(0, 0, 0.22, fg)
	case "rot_left":
		p.arrowArc(false)
	case "rot_right":
		p.arrowArc(true)
	case "walls":
		for row := 0; row < 3; row++ {
			y := -0.75 + float32(row)*0.55
			off := float32(row%2) * 0.45
			for x := -0.95 - off; x < 0.95; x += 0.9 {
				x0, x1 := max(x+0.05, -0.85), min(x+0.85, 0.85)
				if x1 > x0 {
					p.rect(x0, y, x1, y+0.45, fg)
				}
			}
		}
	case "light":
		p.circle(0, 0, 0.4, fg)
		for i := 0; i < 8; i++ {
			a := float64(i) * math.Pi / 4
			cx, cy := float32(math.Cos(a)), float32(math.Sin(a))
			p.line(cx*0.58, cy*0.58, cx*0.92, cy*0.92, 0.14, fg)
		}
	case "center":
		p.ring(0, 0, 0.55, 0.14, fg)
		p.line(0, -0.95, 0, -0.3, 0.14, fg)
		p.line(0, 0.3, 0, 0.95, 0.14, fg)
		p.line(-0.95, 0, -0.3, 0, 0.14, fg)
		p.line(0.3, 0, 0.95, 0, 0.14, fg)
		p.circle(0, 0, 0.12, fg)
	case "menu":
		for _, y := range []float32{-0.55, 0, 0.55} {
			p.line(-0.75, y, 0.75, y, 0.2, fg)
		}
	case "log":
		p.frame(-0.7, -0.85, 0.7, 0.85, 0.12, fg)
		for _, y := range []float32{-0.45, -0.1, 0.25, 0.55} {
			p.line(-0.42, y, 0.42, y, 0.1, fg)
		}
	case "plus":
		p.line(-0.75, 0, 0.75, 0, 0.26, fg)
		p.line(0, -0.75, 0, 0.75, 0.26, fg)
	case "next":
		p.tri(-0.7, -0.75, -0.7, 0.75, 0.15, 0, fg)
		p.tri(0, -0.75, 0, 0.75, 0.85, 0, fg)
	case "skull":
		p.circle(0, -0.2, 0.68, fg)
		p.rect(-0.38, 0.2, 0.38, 0.75, fg)
		p.circle(-0.27, -0.2, 0.18, bg)
		p.circle(0.27, -0.2, 0.18, bg)
		p.line(-0.13, 0.55, -0.13, 0.78, 0.08, bg)
		p.line(0.13, 0.55, 0.13, 0.78, 0.08, bg)
	case "heart":
		p.heart(fg)
	case "orb":
		p.circle(0, 0, 0.7, fg)
		p.circle(-0.22, -0.22, 0.2, color.RGBA{255, 255, 255, 120})
	case "coin":
		p.circle(0, 0, 0.8, fg)
		p.ring(0, 0, 0.55, 0.1, bg)
	case "boot":
		p.rect(-0.45, -0.9, 0.15, 0.4, fg)
		p.poly(fg, -0.45, 0.15, 0.4, 0.2, 0.85, 0.5, 0.85, 0.85, -0.45, 0.85)
	case "bolt": // action
		p.poly(fg, 0.15, -0.95, 0.45, -0.95, 0.1, -0.1, -0.45, -0.1)
		p.poly(fg, -0.1, -0.1, 0.5, -0.1, -0.2, 0.95)
	case "target":
		p.ring(0, 0, 0.75, 0.13, fg)
		p.ring(0, 0, 0.42, 0.13, fg)
		p.circle(0, 0, 0.14, fg)
	case "close":
		p.line(-0.6, -0.6, 0.6, 0.6, 0.2, fg)
		p.line(-0.6, 0.6, 0.6, -0.6, 0.2, fg)
	// Spell elements.
	case "earth":
		p.tri(-0.95, 0.75, 0.05, 0.75, -0.42, -0.25, fg)
		p.tri(-0.45, 0.75, 0.95, 0.75, 0.25, -0.8, fg)
		p.tri(0.08, -0.45, 0.42, -0.45, 0.25, -0.8, bg)
	case "fire":
		p.flame(fg, bg)
	case "air":
		p.arc(0.35, -0.25, 0.3, 0.13, 180, 450, fg)
		p.line(-0.9, -0.25, 0.35, -0.25, 0.13, fg)
		p.arc(0.0, 0.28, 0.25, 0.13, 180, 430, fg)
		p.line(-0.7, 0.28, 0.0, 0.28, 0.13, fg)
		p.line(-0.9, 0.7, 0.55, 0.7, 0.13, fg)
	case "water":
		p.drop(fg)
		p.circle(-0.2, 0.35, 0.13, bg)
	default:
		p.circle(0, 0, 0.35, fg)
	}
}
