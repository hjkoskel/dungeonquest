package main

import (
	"image/color"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"dungeonrules/ui"
)

var styleColors = map[string]color.RGBA{
	ui.StyleTitle:  {255, 220, 120, 255},
	ui.StyleHeader: {255, 200, 90, 255},
	ui.StyleText:   {230, 230, 230, 255},
	ui.StyleDim:    {150, 150, 160, 255},
	ui.StyleGood:   {120, 230, 120, 255},
	ui.StyleBad:    {255, 110, 100, 255},
	ui.StyleGold:   {240, 200, 60, 255},
}

type placed struct {
	r rl.Rectangle
	w ui.Widget
}

// layout positions the widgets of a view in columns.
func layout(v ui.View, sw, sh int) []placed {
	var out []placed
	n := max(1, len(v.Columns))
	margin := 40
	colW := (sw - 2*margin) / n
	for ci, col := range v.Columns {
		x := float32(margin + ci*colW)
		y := float32(150)
		w := float32(colW - 30)
		for _, wd := range col {
			switch {
			case wd.Style == ui.StyleGap:
				y += 14
			case wd.ID != "":
				out = append(out, placed{rl.NewRectangle(x, y, w, 30), wd})
				y += 36
			default:
				size := fontSize(wd.Style)
				for _, line := range wrapPx(styleFace(wd.Style), wd.Text, size, int32(w)) {
					ww := wd
					ww.Text = line
					out = append(out, placed{rl.NewRectangle(x, y, w, float32(size+6)), ww})
					y += float32(size + 6)
				}
				if wd.Style == ui.StyleHeader {
					y += 4
				}
			}
		}
	}
	return out
}

// styleFace picks the typeface of a text style: headers and titles are
// carved capitals, everything else book text.
func styleFace(style string) face {
	if style == ui.StyleHeader || style == ui.StyleTitle {
		return Display
	}
	return Body
}

func fontSize(style string) int32 {
	switch style {
	case ui.StyleHeader:
		return 22
	case ui.StyleDim:
		return 15
	}
	return 17
}

// wrapPx splits text into lines that fit width pixels.
func wrapPx(f face, s string, size, width int32) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		try := w
		if line != "" {
			try = line + " " + w
		}
		if line != "" && measure(f, try, size) > width {
			out = append(out, line)
			line = w
			continue
		}
		line = try
	}
	return append(out, line)
}

// menu draws a menu view and handles its clicks.
func (a *app) menu(v ui.View) {
	sw, sh := rl.GetScreenWidth(), rl.GetScreenHeight()
	// Title.
	tw := measure(Display, v.Title, 48)
	draw(Display, v.Title, int32(sw)/2-tw/2, 36, 48, styleColors[ui.StyleTitle])
	if v.Subtitle != "" {
		st := measure(Body, v.Subtitle, 18)
		draw(Body, v.Subtitle, int32(sw)/2-st/2, 96, 18, styleColors[ui.StyleDim])
	}
	rl.DrawRectangle(40, 128, int32(sw-80), 2, color.RGBA{80, 70, 50, 255})

	mouse := rl.GetMousePosition()
	click := rl.IsMouseButtonPressed(rl.MouseButtonLeft)
	var pressed string
	for _, p := range layout(v, sw, sh) {
		if p.w.ID == "" {
			draw(styleFace(p.w.Style), p.w.Text, int32(p.r.X), int32(p.r.Y), fontSize(p.w.Style), styleColors[p.w.Style])
			continue
		}
		hover := rl.CheckCollisionPointRec(mouse, p.r)
		col := colBtn
		switch {
		case !p.w.Enabled:
			col = colBtnOff
		case p.w.Active:
			col = colBtnAct
		case hover:
			col = colBtnHov
		}
		rl.DrawRectangleRec(p.r, col)
		tc := colText
		if !p.w.Enabled {
			tc = colDim
		}
		draw(Display, p.w.Text, int32(p.r.X)+10, int32(p.r.Y)+7, 17, tc)
		if click && hover && p.w.Enabled {
			pressed = p.w.ID
		}
	}
	if v.Msg != "" {
		mw := measure(Body, v.Msg, 18)
		draw(Body, v.Msg, int32(sw)/2-mw/2, int32(sh-44), 18, colWarn)
	}
	if pressed != "" {
		_ = a.u.Press(pressed)
	}
}
