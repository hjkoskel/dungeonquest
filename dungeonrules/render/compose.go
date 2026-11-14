package render

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"

	"dungeonrules/rules"
)

// Compose draws a scene into an RGBA image with the given tile images
// (tiles.Load). This is the window-less backend used for video frames.
func Compose(s Scene, imgs map[string]image.Image, bg color.RGBA) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, s.W, s.H))
	draw.Draw(out, out.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
	blit := func(sp Sprite) {
		img, ok := imgs[sp.Name]
		if !ok {
			return
		}
		r := img.Bounds()
		draw.Draw(out, image.Rect(sp.X, sp.Y, sp.X+r.Dx(), sp.Y+r.Dy()), img, r.Min, draw.Over)
	}
	for _, sp := range s.Sprites {
		blit(sp)
	}
	for _, r := range s.Rects {
		draw.Draw(out, image.Rect(r.X, r.Y, r.X+r.W, r.Y+r.H), image.NewUniform(r.Color), image.Point{}, draw.Over)
	}
	for _, sp := range s.Overlays {
		blit(sp)
	}
	for _, t := range s.Texts {
		face := faceFor(t.Size)
		asc := face.Metrics().Ascent.Ceil()
		d := font.Drawer{Dst: out, Src: image.NewUniform(t.Color), Face: face,
			Dot: fixed.P(t.X, t.Y+asc)}
		d.DrawString(t.Str)
	}
	return out
}

// HUDHeight is the height of the status strip under the board in video
// frames.
const HUDHeight = 100

// AddHUD appends a status strip (round, heroes, last events) below the
// board. Used for video frames; the GUI draws its own side panel.
func AddHUD(s *Scene, g *rules.Game, caption string) {
	y0 := s.H
	s.H += HUDHeight
	s.Rects = append(s.Rects, Rect{0, y0, s.W, HUDHeight, color.RGBA{20, 20, 28, 255}})
	white := color.RGBA{235, 235, 235, 255}
	grey := color.RGBA{170, 170, 170, 255}
	line := func(i int, str string, c color.RGBA) {
		s.Texts = append(s.Texts, Text{X: 8, Y: y0 + 4 + i*15, Size: 13, Str: str, Color: c})
	}
	head := fmt.Sprintf("Round %d  %s  %s", g.Round, caption, phaseText(g))
	line(0, head, white)
	var hs []string
	for _, h := range g.Heroes {
		st := fmt.Sprintf("%s B%d/%d M%d", h.Name, h.Body, h.MaxBody, h.Mind)
		switch {
		case h.Dead:
			st = h.Name + " dead"
		case h.Escaped:
			st = h.Name + " left (" + h.LeftBy + ")"
		}
		hs = append(hs, st)
	}
	line(1, strings.Join(hs, "   "), white)
	n := 0
	for i := len(g.Log) - 1; i >= 0 && n < 4; i-- {
		e := g.Log[i]
		if e.Kind == "end_turn" || e.Kind == "zargon_turn" || e.Kind == "end_zargon_turn" || e.Kind == "monster_roll" {
			continue
		}
		line(5-n, e.Msg, grey)
		n++
	}
}

func phaseText(g *rules.Game) string {
	switch g.Phase {
	case rules.PhaseOver:
		return "QUEST OVER: " + strings.ToUpper(string(g.Outcome))
	case rules.PhaseZargon:
		return "Zargon's turn"
	case rules.PhaseRest:
		return "Heroes resting (Zargon moves)"
	}
	if h := g.CurrentHero(); h != nil {
		return h.Name + "'s turn"
	}
	return ""
}
