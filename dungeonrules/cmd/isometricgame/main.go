// Command isometricgame is an isometric, textured Dungeon Quest client
// (raylib). It plays exactly like cmd/dqgui - same menus, campaign, rule
// engine (package rules), quest controller (package ctrl) and screens
// (package ui) - only the board is drawn in isometric 3D-looking view:
// textured floors, wall slabs, rock blocks and doors, upright figures,
// torch lighting, see-through walls in front of the heroes, smooth movement
// and a view that can be turned in quarter steps.
//
//	go run ./cmd/isometricgame              # main menu
//	go run ./cmd/isometricgame -quick -seed 42
//
// Textures are PNG files in assets/iso (flag -assets). Missing ones are
// generated as placeholders on start; replace any file with real artwork of
// the same name. -regen rewrites all placeholders.
//
// Mouse: left click on the map acts (move / attack / open door / spell
// target), wheel zooms, right- or middle-drag pans. Keys (when the command
// box is not focused): R roll, E end turn, A auto, V Zargon view, Q/W turn
// the view, H low walls, L lighting, C/F centre on the hero, Esc cancel,
// Tab/Enter command box.
package main

import (
	"flag"
	"fmt"
	"image/color"
	"math"
	"os"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"dungeonrules/ctrl"
	"dungeonrules/dungeon"
	"dungeonrules/rules"
	"dungeonrules/ui"
)

const (
	panelW  = 340
	bottomH = 200
	btnH    = 22
)

var (
	colBG     = color.RGBA{8, 8, 12, 255}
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
	u  *ui.App
	c  *ctrl.Controller
	ts *textures

	v       view
	zoom    float64
	tx, ty  float64 // camera target in world (square) coordinates
	follow  bool    // camera follows the active figure
	anim    *animator
	noLight bool
	sc      *scene
	hero    int // id of the hero whose turn it was last frame

	cmd      string
	cmdFocus bool
	history  []string
}

func main() {
	seed := flag.Uint64("seed", 1, "seed for a new campaign / quick quest")
	human := flag.Bool("human-zargon", false, "new campaigns and quick quests: Zargon is played by a person (default: AI)")
	assets := flag.String("assets", "assets/iso", "texture PNG directory (missing placeholders are generated)")
	regen := flag.Bool("regen", false, "rewrite all placeholder textures and exit")
	fontDir := flag.String("fonts", "assets/fonts", "TTF font directory (Cinzel-Bold.ttf, Alegreya-Medium.ttf)")
	savePath := flag.String("save", "dungeonquest_campaign.json", "campaign save file")
	quick := flag.Bool("quick", false, "skip the menu and start a quick quest")
	width := flag.Int("w", 1400, "window width")
	height := flag.Int("h", 920, "window height")
	rot := flag.Int("rot", 0, "initial view rotation (quarter turns)")
	low := flag.Bool("low", false, "start with low (cut-away) walls")
	zargonView := flag.Bool("zargon-view", false, "start in Zargon's view (everything revealed)")
	press := flag.String("press", "", "menu buttons to press at start, separated by ';' (smoke tests)")
	execCmds := flag.String("exec", "", "quest commands to run at start, separated by ';' (e.g. \"auto;auto;roll\")")
	shot := flag.String("shot", "", "save a screenshot (PNG) after a few frames and exit (smoke test)")
	hover := flag.String("hover", "", "with -shot: pretend the mouse hovers square X,Y")
	flag.Parse()

	if *regen {
		n, err := ensureAssets(*assets, true)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("wrote %d textures to %s\n", n, *assets)
		return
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
	rl.InitWindow(int32(*width), int32(*height), "Dungeon Quest - isometric")
	defer rl.CloseWindow()
	rl.SetTargetFPS(60)
	rl.SetExitKey(0) // Esc cancels modes instead of quitting

	loadFonts(*fontDir)
	defer unloadFonts()
	ts, err := loadTextures(*assets)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer ts.unload()

	a := &app{u: u, ts: ts, zoom: 1.2, anim: newAnimator()}
	a.syncQuest()
	if a.c != nil {
		for _, cmd := range strings.Split(*execCmds, ";") {
			if strings.TrimSpace(cmd) != "" {
				_ = a.c.Command(cmd)
			}
		}
		a.c.ShowAll = a.c.ShowAll || *zargonView
	}
	a.v.rot = *rot & 3
	if *low {
		a.v.wallH = wallLow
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
		dt := float64(rl.GetFrameTime())
		u.Update()
		a.syncQuest()
		rl.BeginDrawing()
		rl.ClearBackground(colBG)
		if u.Screen == ui.ScreenQuest && a.c != nil {
			a.input()
			if fakeHover != nil {
				a.c.Hover = fakeHover
			}
			a.anim.step(dt)
			a.updateCamera(dt)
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
	if a.u.Quest == a.c {
		return
	}
	a.c = a.u.Quest
	if a.c == nil {
		return
	}
	d := a.c.G.Dungeon
	rot, wh := a.v.rot, a.v.wallH
	a.v = newView(d.Width, d.Height)
	a.v.rot = rot
	if wh != 0 {
		a.v.wallH = wh
	}
	a.anim = newAnimator()
	a.sc = nil
	a.hero = -1
	a.follow = true
	if p, ok := a.focus(); ok {
		a.tx, a.ty = p.X, p.Y
	} else {
		a.tx, a.ty = a.v.cx, a.v.cy
	}
}

// ------------------------------------------------------------------ camera

func (a *app) boardView() rl.Rectangle {
	return rl.NewRectangle(0, 0, float32(rl.GetScreenWidth()-panelW), float32(rl.GetScreenHeight()-bottomH))
}

func (a *app) camera() rl.Camera2D {
	v := a.boardView()
	t := a.v.project(a.tx, a.ty, 0)
	return rl.Camera2D{
		Offset: rl.NewVector2(v.X+v.Width/2, v.Y+v.Height/2),
		Target: rl.NewVector2(float32(t.X), float32(t.Y)),
		Zoom:   float32(a.zoom),
	}
}

// screenToWorld returns the floor point (world) under a screen point.
func (a *app) screenToWorld(s rl.Vector2) (float64, float64) {
	w := rl.GetScreenToWorld2D(s, a.camera())
	return a.v.unproject(vec{float64(w.X), float64(w.Y)})
}

// focus is the point the camera follows: the hero whose turn it is, or the
// monster selected by a human Zargon.
func (a *app) focus() (vec, bool) {
	g := a.c.G
	key, pos := "", dungeon.Pos{}
	if h := g.CurrentHero(); h != nil && h.OnBoard() {
		key, pos = fmt.Sprintf("h%d", h.ID), h.Pos
	} else if m := g.MonsterByID(a.c.Sel); m != nil && !m.Dead && a.c.HumanZargonTurn() {
		key, pos = fmt.Sprintf("m%d", m.ID), m.Pos
	} else {
		return vec{}, false
	}
	if f := a.anim.figs[key]; f != nil {
		return vec{f.fx + 0.5, f.fy + 0.5}, true
	}
	return vec{float64(pos.X) + 0.5, float64(pos.Y) + 0.5}, true
}

func (a *app) updateCamera(dt float64) {
	if h := a.c.G.CurrentHero(); h != nil && h.ID != a.hero {
		a.hero = h.ID
		a.follow = true // a new turn: look at the hero
	}
	if !a.follow {
		return
	}
	if p, ok := a.focus(); ok {
		k := math.Min(1, dt*5)
		a.tx += (p.X - a.tx) * k
		a.ty += (p.Y - a.ty) * k
	}
}

// ------------------------------------------------------------------ input

func (a *app) input() {
	mouse := rl.GetMousePosition()
	view := a.boardView()
	onBoard := rl.CheckCollisionPointRec(mouse, view)

	// Zoom about the mouse, pan by dragging.
	if wheel := rl.GetMouseWheelMove(); wheel != 0 && onBoard {
		bx, by := a.screenToWorld(mouse)
		a.zoom = math.Max(0.35, math.Min(3.5, a.zoom*(1+0.12*float64(wheel))))
		ax, ay := a.screenToWorld(mouse)
		a.tx += bx - ax
		a.ty += by - ay
	}
	if onBoard && (rl.IsMouseButtonDown(rl.MouseButtonRight) || rl.IsMouseButtonDown(rl.MouseButtonMiddle)) {
		if d := rl.GetMouseDelta(); d.X != 0 || d.Y != 0 {
			dx, dy := a.v.unprojectDelta(vec{-float64(d.X) / a.zoom, -float64(d.Y) / a.zoom})
			a.tx += dx
			a.ty += dy
			a.follow = false
		}
	}

	// Hover square: a figure under the mouse wins, else the floor.
	a.c.Hover = nil
	if onBoard {
		w := rl.GetScreenToWorld2D(mouse, a.camera())
		if a.sc != nil {
			if p, ok := a.sc.pick(vec{float64(w.X), float64(w.Y)}); ok {
				a.c.Hover = &p
			}
		}
		if a.c.Hover == nil {
			wx, wy := a.v.unproject(vec{float64(w.X), float64(w.Y)})
			p := dungeon.Pos{X: floorDiv(wx), Y: floorDiv(wy)}
			if a.c.G.Dungeon.In(p) {
				a.c.Hover = &p
			}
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
						a.resetQuestView()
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
				if t := strings.TrimSpace(a.cmd); strings.HasPrefix(t, "new") || strings.HasPrefix(t, "load") {
					a.resetQuestView()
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
	case rl.IsKeyPressed(rl.KeyQ):
		a.v.rot = (a.v.rot + 3) & 3
	case rl.IsKeyPressed(rl.KeyW):
		a.v.rot = (a.v.rot + 1) & 3
	case rl.IsKeyPressed(rl.KeyH):
		if a.v.wallH == wallFull {
			a.v.wallH = wallLow
		} else {
			a.v.wallH = wallFull
		}
	case rl.IsKeyPressed(rl.KeyL):
		a.noLight = !a.noLight
	case rl.IsKeyPressed(rl.KeyC), rl.IsKeyPressed(rl.KeyF):
		a.follow = true
	}
}

// resetQuestView: the controller replaced its game (new / load command).
func (a *app) resetQuestView() {
	a.c = nil
	a.syncQuest()
}

func (a *app) pressIfEnabled(id string) {
	for _, b := range a.c.Buttons() {
		if b.ID == id && b.Enabled {
			_ = a.c.Press(id)
		}
	}
}

// ------------------------------------------------------------------ board

// fadePoints: walls in front of these squares become see-through.
func (a *app) fadePoints() []vec {
	var out []vec
	g := a.c.G
	add := func(key string, p dungeon.Pos) {
		if f := a.anim.figs[key]; f != nil {
			out = append(out, vec{f.fx + 0.5, f.fy + 0.5})
			return
		}
		out = append(out, vec{float64(p.X) + 0.5, float64(p.Y) + 0.5})
	}
	for _, h := range g.Heroes {
		if h.OnBoard() {
			add(fmt.Sprintf("h%d", h.ID), h.Pos)
		}
	}
	if a.c.Hover != nil {
		out = append(out, vec{float64(a.c.Hover.X) + 0.5, float64(a.c.Hover.Y) + 0.5})
	}
	return out
}

func (a *app) drawBoard() {
	v := a.boardView()
	g := a.c.G
	a.anim.begin()
	a.sc = buildScene(sceneInput{
		g:       g,
		v:       a.v,
		showAll: a.c.ShowAll,
		hl:      a.c.Highlights(),
		light:   computeLight(g, a.c.ShowAll, a.noLight),
		anim:    a.anim,
		texSize: a.ts.size,
		has:     a.ts.has,
		topOf:   a.ts.topOf,
		fade:    a.fadePoints(),
	})
	a.anim.prune()
	rl.BeginScissorMode(int32(v.X), int32(v.Y), int32(v.Width), int32(v.Height))
	rl.BeginMode2D(a.camera())
	a.ts.drawScene(a.sc)
	rl.EndMode2D()
	rl.EndScissorMode()
	if g.Phase == rules.PhaseOver {
		title("QUEST OVER: "+strings.ToUpper(string(g.Outcome)), 20, 16, 26, colWarn)
	}
}
