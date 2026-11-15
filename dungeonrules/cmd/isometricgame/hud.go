package main

// Side panel, log, command box and hover info - the same layout as
// cmd/dqgui, plus the isometric view keys.

import (
	"fmt"
	"image/color"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"dungeonrules/dungeon"
	"dungeonrules/rules"
)

func (a *app) btnRect(i int) rl.Rectangle {
	x := float32(rl.GetScreenWidth() - panelW + 10)
	return rl.NewRectangle(x, float32(150+i*(btnH+3)), panelW-20, btnH)
}

func (a *app) cmdRect() rl.Rectangle {
	return rl.NewRectangle(8, float32(rl.GetScreenHeight()-34), float32(rl.GetScreenWidth()-16), 26)
}

func text(s string, x, y, size int32, c color.RGBA) { draw(Body, s, x, y, size, c) }

func title(s string, x, y, size int32, c color.RGBA) { draw(Display, s, x, y, size, c) }

func (a *app) drawPanel() {
	g := a.c.G
	x0 := int32(rl.GetScreenWidth() - panelW)
	ph := int32(rl.GetScreenHeight() - bottomH)
	rl.DrawRectangle(x0, 0, panelW, ph, colPanel)
	x := x0 + 10
	title(fmt.Sprintf("Dungeon Quest  seed %d", g.Config.Seed), x, 6, 18, colText)
	for i, l := range wrap(questText(g), 40) {
		text(l, x, 28+int32(i)*15, 13, colWarn)
	}
	y := int32(60)
	switch {
	case g.Phase == rules.PhaseOver:
		title("QUEST OVER: "+strings.ToUpper(string(g.Outcome)), x, y, 18, colWarn)
	case a.c.HumanZargonTurn():
		title("ZARGON (you)", x, y, 18, color.RGBA{255, 90, 90, 255})
		text("click monster, then square / hero", x, y+22, 14, colDim)
	case g.CurrentHero() != nil:
		h := g.CurrentHero()
		text(fmt.Sprintf("%s  Body %d/%d  Mind %d/%d", h.Name, h.Body, h.MaxBody, h.Mind, h.MaxMind), x, y, 16, colText)
		t := g.Turn
		mv := "move: roll first"
		switch t.Move {
		case rules.MoveInProgress:
			mv = fmt.Sprintf("move left: %d", t.MoveLeft)
		case rules.MoveDone:
			mv = "move: done"
		}
		act := "action: ready"
		if t.ActionDone {
			act = "action: used"
		}
		text(fmt.Sprintf("%s   %s   gold %d", mv, act, h.Gold), x, y+20, 14, colDim)
		inv := h.Weapon
		if len(h.Armour) > 0 {
			inv += ", " + strings.Join(h.Armour, ", ")
		}
		if len(h.Artifacts) > 0 {
			inv += "  [" + strings.Join(h.Artifacts, ", ") + "]"
		}
		text(inv, x, y+38, 13, colDim)
	default:
		text("Zargon is moving...", x, y, 16, colDim)
	}
	text("mode: "+string(a.c.Mode), x, 132, 12, colDim)

	mouse := rl.GetMousePosition()
	btns := a.c.Buttons()
	for i, b := range btns {
		r := a.btnRect(i)
		col := colBtn
		switch {
		case !b.Enabled:
			col = colBtnOff
		case b.Active:
			col = colBtnAct
		case rl.CheckCollisionPointRec(mouse, r):
			col = colBtnHov
		}
		rl.DrawRectangleRec(r, col)
		tc := colText
		if !b.Enabled {
			tc = colDim
		}
		title(b.Label, int32(r.X)+8, int32(r.Y)+5, 14, tc)
	}

	// View keys, at the bottom of the panel when there is room.
	walls := "full"
	if a.v.wallH != wallFull {
		walls = "low"
	}
	lights := "on"
	if a.noLight {
		lights = "off"
	}
	help := []string{
		fmt.Sprintf("view: turn %d (Q/W)  walls %s (H)  light %s (L)", a.v.rot*90, walls, lights),
		"wheel zoom, right-drag pan, C centre on hero",
	}
	hy := ph - int32(len(help))*16 - 6
	if hy > int32(a.btnRect(len(btns)).Y) {
		for i, l := range help {
			text(l, x, hy+int32(i)*16, 12, colDim)
		}
	}
}

// wrap splits s into lines of at most n characters at spaces.
func wrap(s string, n int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len(line)+1+len(w) > n {
			out = append(out, line)
			line = w
			continue
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(out, line)
}

func questText(g *rules.Game) string {
	d := g.Dungeon
	goal := "kill the " + d.Monsters[d.Goal.MonsterID].Type
	switch d.Goal.Kind {
	case dungeon.GoalArtifact:
		goal = "recover the " + d.Goal.Artifact
	case dungeon.GoalBoth:
		goal = "kill the " + d.Monsters[d.Goal.MonsterID].Type + " + " + d.Goal.Artifact
	}
	st := "then find the exit"
	if g.GoalDone {
		st = "DONE - go to the exit!"
	}
	return "Goal: " + goal + ", " + st
}

// drawHover shows details of the square under the mouse in the bottom bar,
// right of the log.
func (a *app) drawHover() {
	g := a.c.G
	x := int32(rl.GetScreenWidth()-panelW) + 10
	p := a.c.Hover
	if p == nil {
		return
	}
	hy := int32(rl.GetScreenHeight()-bottomH) + 8
	info := fmt.Sprintf("square %d,%d", p.X, p.Y)
	if m := g.MonsterAt(*p); m != nil && (m.Revealed || a.c.ShowAll) {
		info += fmt.Sprintf("  %s#%d  B%d/%d A%d D%d M%d move %d", m.Type, m.ID, m.Body, m.MaxBody, m.Attack, m.Defend, m.Mind, m.Move)
	} else if h := g.HeroAt(*p); h != nil {
		info += fmt.Sprintf("  %s  B%d/%d M%d", h.Name, h.Body, h.MaxBody, h.Mind)
	}
	text(info, x, hy, 12, colText)
	var hs []string
	for _, h := range g.Heroes {
		st := fmt.Sprintf("%s %d", h.Name[:1], h.Body)
		if h.Dead {
			st = h.Name[:1] + " x"
		} else if h.Escaped {
			st = h.Name[:1] + " out"
		}
		hs = append(hs, st)
	}
	text("party: "+strings.Join(hs, "  "), x, hy+18, 12, colDim)
}

func (a *app) drawBottom() {
	g := a.c.G
	sw, sh := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	y0 := sh - bottomH
	rl.DrawRectangle(0, y0, sw, bottomH, colPanel)
	// Log (newest last).
	var lines []string
	for i := len(g.Log) - 1; i >= 0 && len(lines) < 8; i-- {
		e := g.Log[i]
		switch e.Kind {
		case "end_turn", "zargon_turn", "end_zargon_turn", "monster_roll":
			continue
		}
		lines = append(lines, fmt.Sprintf("[%d] %s", e.Round, e.Msg))
	}
	for i := range lines {
		text(lines[len(lines)-1-i], 10, y0+6+int32(i)*16, 14, colDim)
	}
	// Feedback message.
	for i, l := range strings.Split(a.c.Msg, "\n") {
		text(l, 10, y0+136-int32(16*strings.Count(a.c.Msg, "\n"))+int32(i)*16, 14, colWarn)
	}
	// Command box.
	r := a.cmdRect()
	col := colBtnOff
	if a.cmdFocus {
		col = colBtn
	}
	rl.DrawRectangleRec(r, col)
	prompt := "> " + a.cmd
	if a.cmdFocus && (rl.GetTime()*2-float64(int(rl.GetTime()*2))) < 0.5 {
		prompt += "_"
	}
	if !a.cmdFocus && a.cmd == "" {
		prompt = "> (Tab / click to type a command, 'help' for the list)"
	}
	text(prompt, int32(r.X)+6, int32(r.Y)+6, 14, colText)
	a.drawHover()
}
