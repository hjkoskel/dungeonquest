// Command dqgui is the graphical Dungeon Quest client (raylib): main menu,
// campaign camp (equipment, armory, alchemist, recruiting, chronicle),
// briefing, the quest itself, debrief and end screens.
//
//	go run ./cmd/dqicons            # once: generate the placeholder tiles
//	go run ./cmd/dqgui              # main menu
//	go run ./cmd/dqgui -quick -seed 42
//
// Mouse: left click on the map acts (move / attack / open door / spell
// target), wheel zooms, right-drag pans. Buttons on the right select
// actions. Keys (when the command box is not focused): R roll, E end turn,
// A auto (bot plays the hero), V toggle view, Esc cancel, Tab/Enter focus
// the command box (type "help").
package main

import (
	"flag"
	"fmt"
	"image/color"
	"os"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"dungeonrules/ctrl"
	"dungeonrules/dungeon"
	"dungeonrules/render"
	"dungeonrules/rules"
	"dungeonrules/tiles"
	"dungeonrules/ui"
)

const (
	panelW  = 340
	bottomH = 200
	btnH    = 22
)

var (
	colBG     = color.RGBA{14, 14, 20, 255}
	colPanel  = color.RGBA{28, 28, 38, 255}
	colText   = color.RGBA{230, 230, 230, 255}
	colDim    = color.RGBA{150, 150, 160, 255}
	colBtn    = color.RGBA{60, 64, 90, 255}
	colBtnHov = color.RGBA{90, 96, 140, 255}
	colBtnAct = color.RGBA{150, 110, 30, 255}
	colBtnOff = color.RGBA{40, 40, 48, 255}
	colWarn   = color.RGBA{255, 200, 90, 255}
)

type app struct {
	u        *ui.App
	c        *ctrl.Controller
	tex      map[string]rl.Texture2D
	cam      rl.Camera2D
	cmd      string
	cmdFocus bool
	history  []string
}

func main() {
	seed := flag.Uint64("seed", 1, "seed for a new campaign / quick quest")
	human := flag.Bool("human-zargon", false, "new campaigns and quick quests: Zargon is played by a person (default: AI)")
	assets := flag.String("assets", "assets/tiles", "tile PNG directory (generate with dqicons)")
	fontDir := flag.String("fonts", "assets/fonts", "TTF font directory (Cinzel-Bold.ttf, Alegreya-Medium.ttf)")
	savePath := flag.String("save", "dungeonquest_campaign.json", "campaign save file")
	quick := flag.Bool("quick", false, "skip the menu and start a quick quest")
	width := flag.Int("w", 1400, "window width")
	height := flag.Int("h", 920, "window height")
	press := flag.String("press", "", "menu buttons to press at start, separated by ';' (smoke tests)")
	execCmds := flag.String("exec", "", "quest commands to run at start, separated by ';' (e.g. \"auto;auto;roll\")")
	shot := flag.String("shot", "", "save a screenshot (PNG) after a few frames and exit (smoke test)")
	hover := flag.String("hover", "", "with -shot: pretend the mouse hovers square X,Y")
	flag.Parse()

	if _, err := os.Stat(tiles.Path(*assets, "rock")); err != nil {
		fmt.Fprintf(os.Stderr, "tiles not found in %s - generate them first: go run ./cmd/dqicons -out %s\n", *assets, *assets)
		os.Exit(1)
	}
	u := ui.NewApp(*savePath, *seed, *human)
	if *quick {
		_ = u.Press("quick")
	}
	for _, id := range strings.Split(*press, ";") {
		if strings.TrimSpace(id) != "" {
			if err := u.Press(strings.TrimSpace(id)); err != nil {
				fmt.Fprintln(os.Stderr, "press", id+":", err)
			}
		}
	}

	rl.SetConfigFlags(rl.FlagWindowResizable | rl.FlagMsaa4xHint)
	rl.InitWindow(int32(*width), int32(*height), "Dungeon Quest")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)
	rl.SetExitKey(0) // Esc cancels modes instead of quitting

	loadFonts(*fontDir)
	defer unloadFonts()
	a := &app{u: u, tex: map[string]rl.Texture2D{}}
	for _, n := range tiles.Names() {
		a.tex[n] = rl.LoadTexture(tiles.Path(*assets, n))
	}
	defer func() {
		for _, t := range a.tex {
			rl.UnloadTexture(t)
		}
	}()
	a.syncQuest()
	if a.c != nil {
		for _, cmd := range strings.Split(*execCmds, ";") {
			if strings.TrimSpace(cmd) != "" {
				_ = a.c.Command(cmd)
			}
		}
	}
	var fakeHover *dungeon.Pos
	if *hover != "" {
		var p dungeon.Pos
		fmt.Sscanf(*hover, "%d,%d", &p.X, &p.Y)
		fakeHover = &p
	}

	for frame := 0; !rl.WindowShouldClose() && !u.Quit; frame++ {
		if *shot != "" {
			if frame == 10 {
				rl.TakeScreenshot(*shot)
			}
			if frame > 10 {
				break
			}
		}
		u.Update()
		a.syncQuest()
		rl.BeginDrawing()
		rl.ClearBackground(colBG)
		if u.Screen == ui.ScreenQuest && a.c != nil {
			a.input()
			if fakeHover != nil {
				a.c.Hover = fakeHover
			}
			a.drawBoard()
			a.drawPanel()
			a.drawBottom()
		} else {
			a.menu(u.View())
		}
		rl.EndDrawing()
	}
	if err := u.Save(); err != nil {
		fmt.Fprintln(os.Stderr, "save:", err)
	}
}

// syncQuest follows the quest controller of the ui app.
func (a *app) syncQuest() {
	if a.u.Quest != a.c {
		a.c = a.u.Quest
		if a.c != nil {
			a.fitBoard()
		}
	}
}

func (a *app) boardView() rl.Rectangle {
	return rl.NewRectangle(0, 0, float32(rl.GetScreenWidth()-panelW), float32(rl.GetScreenHeight()-bottomH))
}

func (a *app) fitBoard() {
	v := a.boardView()
	w, h := render.BoardSize(a.c.G.Dungeon)
	z := min(v.Width/float32(w), v.Height/float32(h))
	a.cam = rl.Camera2D{Zoom: z, Offset: rl.NewVector2((v.Width-float32(w)*z)/2, (v.Height-float32(h)*z)/2)}
}

// ------------------------------------------------------------------ input

func (a *app) input() {
	mouse := rl.GetMousePosition()
	view := a.boardView()
	onBoard := rl.CheckCollisionPointRec(mouse, view)

	// Zoom and pan.
	if wheel := rl.GetMouseWheelMove(); wheel != 0 && onBoard {
		before := rl.GetScreenToWorld2D(mouse, a.cam)
		a.cam.Zoom = max(0.3, min(3, a.cam.Zoom*(1+0.1*wheel)))
		after := rl.GetScreenToWorld2D(mouse, a.cam)
		a.cam.Offset.X += (after.X - before.X) * a.cam.Zoom
		a.cam.Offset.Y += (after.Y - before.Y) * a.cam.Zoom
	}
	if rl.IsMouseButtonDown(rl.MouseButtonRight) && onBoard {
		d := rl.GetMouseDelta()
		a.cam.Offset.X += d.X
		a.cam.Offset.Y += d.Y
	}

	// Hover square.
	a.c.Hover = nil
	if onBoard {
		w := rl.GetScreenToWorld2D(mouse, a.cam)
		p := dungeon.Pos{X: int(w.X) / tiles.Size, Y: int(w.Y) / tiles.Size}
		if w.X >= 0 && w.Y >= 0 && a.c.G.Dungeon.In(p) {
			a.c.Hover = &p
		}
	}

	if rl.IsMouseButtonPressed(rl.MouseButtonLeft) {
		switch {
		case onBoard && a.c.Hover != nil:
			a.cmdFocus = false
			_ = a.c.Click(*a.c.Hover)
		case rl.CheckCollisionPointRec(mouse, a.cmdRect()):
			a.cmdFocus = true
		default:
			a.cmdFocus = false
			for i, b := range a.c.Buttons() {
				if b.Enabled && rl.CheckCollisionPointRec(mouse, a.btnRect(i)) {
					_ = a.c.Press(b.ID)
					if b.ID == "new" {
						a.fitBoard()
					}
				}
			}
		}
	}

	// Keyboard.
	if a.cmdFocus {
		for ch := rl.GetCharPressed(); ch > 0; ch = rl.GetCharPressed() {
			if ch >= 32 && ch < 127 {
				a.cmd += string(rune(ch))
			}
		}
		if rl.IsKeyPressed(rl.KeyBackspace) && len(a.cmd) > 0 {
			a.cmd = a.cmd[:len(a.cmd)-1]
		}
		if rl.IsKeyPressed(rl.KeyEnter) {
			if strings.TrimSpace(a.cmd) != "" {
				a.history = append(a.history, a.cmd)
				_ = a.c.Command(a.cmd)
				if strings.HasPrefix(strings.TrimSpace(a.cmd), "new") || strings.HasPrefix(strings.TrimSpace(a.cmd), "load") {
					a.fitBoard()
				}
			}
			a.cmd = ""
		}
		if rl.IsKeyPressed(rl.KeyUp) && len(a.history) > 0 {
			a.cmd = a.history[len(a.history)-1]
		}
		if rl.IsKeyPressed(rl.KeyEscape) {
			a.cmdFocus = false
		}
		return
	}
	for rl.GetCharPressed() > 0 { // drain
	}
	switch {
	case rl.IsKeyPressed(rl.KeyTab), rl.IsKeyPressed(rl.KeyEnter):
		a.cmdFocus = true
	case rl.IsKeyPressed(rl.KeyEscape):
		a.c.Mode = ctrl.ModeNormal
		a.c.Msg = "Cancelled."
	case rl.IsKeyPressed(rl.KeyR):
		a.pressIfEnabled("roll")
	case rl.IsKeyPressed(rl.KeyE):
		a.pressIfEnabled("end_turn")
	case rl.IsKeyPressed(rl.KeyA):
		a.pressIfEnabled("auto")
	case rl.IsKeyPressed(rl.KeyV):
		a.pressIfEnabled("view")
	case rl.IsKeyPressed(rl.KeyF):
		a.fitBoard()
	}
}

func (a *app) pressIfEnabled(id string) {
	for _, b := range a.c.Buttons() {
		if b.ID == id && b.Enabled {
			_ = a.c.Press(id)
		}
	}
}

// ------------------------------------------------------------------ drawing

func (a *app) drawBoard() {
	v := a.boardView()
	s := render.Build(a.c.G, render.Options{ShowAll: a.c.ShowAll, Highlights: a.c.Highlights()})
	rl.BeginScissorMode(int32(v.X), int32(v.Y), int32(v.Width), int32(v.Height))
	rl.BeginMode2D(a.cam)
	for _, sp := range s.Sprites {
		rl.DrawTexture(a.tex[sp.Name], int32(sp.X), int32(sp.Y), rl.White)
	}
	for _, r := range s.Rects {
		rl.DrawRectangle(int32(r.X), int32(r.Y), int32(r.W), int32(r.H), r.Color)
	}
	for _, sp := range s.Overlays {
		rl.DrawTexture(a.tex[sp.Name], int32(sp.X), int32(sp.Y), rl.White)
	}
	rl.EndMode2D()
	rl.EndScissorMode()
}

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
	rl.DrawRectangle(x0, 0, panelW, int32(rl.GetScreenHeight()-bottomH), colPanel)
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
	for i, b := range a.c.Buttons() {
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
	if p := a.c.Hover; p != nil {
		// Shown in the bottom bar, right of the log, clear of the buttons.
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
