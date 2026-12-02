package main

// Game HUD drawn over the full-screen board:
//
//	top left      hero card (portrait, hearts, mind, move / action / gold)
//	              and the party portraits (click: look at that hero)
//	top centre    quest goal
//	top right     view buttons (centre, turn, walls, light, Zargon view, log, menu)
//	bottom centre action bar with icon buttons; spells, searches and potions
//	              are collected under one button each that opens a popup
//	bottom left   short quest log (J expands it)
//
// Every button has a tooltip and a hotkey. The text command box of the old
// layout is still there: Tab or Enter opens it above the action bar.

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	rl "github.com/gen2brain/raylib-go/raylib"

	"dungeonrules/ctrl"
	"dungeonrules/dungeon"
	"dungeonrules/rules"
	"dungeonrules/tiles"
)

const (
	slotSize = 54
	slotGap  = 6
	sysSize  = 38
)

var (
	colGlass   = color.RGBA{16, 14, 20, 215}
	colEdge    = color.RGBA{110, 88, 52, 255}
	colEdgeHi  = color.RGBA{235, 195, 105, 255}
	colSlot    = color.RGBA{46, 42, 54, 240}
	colSlotHov = color.RGBA{78, 70, 92, 250}
	colSlotAct = color.RGBA{150, 105, 30, 255}
	colSlotOff = color.RGBA{28, 26, 32, 220}
	colIcon    = color.RGBA{238, 228, 205, 255}
	colIconOff = color.RGBA{90, 88, 96, 255}
	colGold    = color.RGBA{242, 200, 64, 255}
	colBody    = color.RGBA{225, 60, 60, 255}
	colBodyOff = color.RGBA{70, 34, 38, 255}
	colMind    = color.RGBA{90, 150, 250, 255}
	colMindOff = color.RGBA{34, 44, 72, 255}
	colGood    = color.RGBA{120, 230, 120, 255}
	colZargon  = color.RGBA{255, 90, 90, 255}
)

// hudState is the per-frame state of the HUD widgets.
type hudState struct {
	hot, prev  []rl.Rectangle // areas that catch the mouse (this / last frame)
	click      bool           // left click this frame, not yet used
	boardClick bool           // the click of this frame went to the board
	tip        string         // tooltip of the widget under the mouse
	popup      string         // open group popup ("spells", "search", "potions")
	showLog    bool           // expanded log
	msg        string         // last feedback message and when it changed
	msgT       float64
}

func text(s string, x, y, size int32, c color.RGBA) { draw(Body, s, x, y, size, c) }

func title(s string, x, y, size int32, c color.RGBA) { draw(Display, s, x, y, size, c) }

// shadowed draws text with a dark drop shadow, readable over the board.
func shadowed(f face, s string, x, y, size int32, c color.RGBA) {
	draw(f, s, x+1, y+2, size, color.RGBA{0, 0, 0, c.A})
	draw(f, s, x, y, size, c)
}

func (a *app) overHUD(m rl.Vector2) bool {
	for _, r := range a.h.prev {
		if rl.CheckCollisionPointRec(m, r) {
			return true
		}
	}
	return false
}

// panel draws a framed glass panel that catches the mouse.
func (a *app) panel(r rl.Rectangle) {
	rl.DrawRectangleRounded(r, 0.12, 8, colGlass)
	rl.DrawRectangleRoundedLinesEx(r, 0.12, 8, 1.5, colEdge)
	a.h.hot = append(a.h.hot, r)
}

// iconButton draws a square icon button and reports a click on it.
func (a *app) iconButton(r rl.Rectangle, icon string, tint color.RGBA, enabled, active bool, tip string) bool {
	hover := rl.CheckCollisionPointRec(rl.GetMousePosition(), r)
	bg := colSlot
	switch {
	case !enabled:
		bg = colSlotOff
	case active:
		bg = colSlotAct
	case hover:
		bg = colSlotHov
	}
	edge := colEdge
	if (hover && enabled) || active {
		edge = colEdgeHi
	}
	rl.DrawRectangleRounded(r, 0.22, 8, bg)
	rl.DrawRectangleRoundedLinesEx(r, 0.22, 8, 1.5, edge)
	fg := colIcon
	if tint.A != 0 {
		fg = tint
	}
	if !enabled {
		fg = colIconOff
	}
	c := rl.NewVector2(r.X+r.Width/2, r.Y+r.Height/2)
	drawIcon(icon, c, r.Width*0.3, fg, bg)
	a.h.hot = append(a.h.hot, r)
	if hover {
		a.h.tip = tip
		if !enabled && tip != "" {
			a.h.tip = tip + "  - not possible now"
		}
	}
	if hover && a.h.click {
		a.h.click = false
		return enabled
	}
	return false
}

// ------------------------------------------------------------ action slots

// slot is one button of the action bar: a controller button, or a group of
// them (spells, searches, potions) that opens a popup.
type slot struct {
	id, icon, tip, key string
	tint               color.RGBA
	enabled, active    bool
	badge              string
	kids               []ctrl.Button
	sep                bool // small gap before the slot
}

type btnInfo struct {
	icon, key, tip string
	tint           color.RGBA
}

var btnInfos = map[string]btnInfo{
	"roll":            {"dice", "R", "Roll for movement", color.RGBA{}},
	"attack":          {"sword", "T", "Attack - then click a monster", color.RGBA{}},
	"search_treasure": {"chest", "", "Search the room for treasure", colGold},
	"search_traps":    {"trap", "", "Search for traps", color.RGBA{}},
	"search_secret":   {"secret", "", "Search for secret doors", color.RGBA{}},
	"disarm":          {"disarm", "", "Disarm a trap - then click it", color.RGBA{}},
	"rest":            {"moon", "Z", "Rest", color.RGBA{180, 200, 255, 255}},
	"defend":          {"shield", "D", "Defend: +1 defence die until your next turn", color.RGBA{}},
	"open":            {"door", "O", "Open the door", color.RGBA{}},
	"pick_up":         {"bag", "G", "Pick up", colGold},
	"leave":           {"exit", "X", "Leave the dungeon", colGood},
	"auto":            {"gear", "A", "Let the bot play this turn", color.RGBA{}},
	"end_turn":        {"hourglass", "E", "End turn", color.RGBA{}},
	"end_rest":        {"hourglass", "E", "End the rest window", color.RGBA{}},
	"zargon_ai":       {"gear", "A", "Let the AI finish Zargon's turn", color.RGBA{}},
	"end_zargon":      {"hourglass", "E", "End Zargon's turn", colZargon},
	"new":             {"plus", "N", "New quest", colGold},
	"finish":          {"next", "N", "Continue", colGold},
	"grp:spells":      {"spells", "S", "Spells", color.RGBA{200, 170, 255, 255}},
	"grp:search":      {"search", "F", "Search", color.RGBA{}},
	"grp:potions":     {"potion", "P", "Potions", colBody},
}

var potionTints = map[string]color.RGBA{
	"potion_healing":  colBody,
	"potion_strength": {250, 150, 50, 255},
	"potion_defense":  colMind,
}

// info returns how to show a controller button.
func info(b ctrl.Button) btnInfo {
	switch {
	case strings.HasPrefix(b.ID, "cast:"):
		el := rules.Spells[strings.TrimPrefix(b.ID, "cast:")].Group
		return btnInfo{el, "", strings.TrimPrefix(b.Label, "Cast "), elementColors[el]}
	case strings.HasPrefix(b.ID, "drink:"):
		it := strings.TrimPrefix(b.ID, "drink:")
		return btnInfo{"potion", "", "Drink " + strings.ReplaceAll(it, "_", " of "), potionTints[it]}
	}
	if i, ok := btnInfos[b.ID]; ok {
		return i
	}
	return btnInfo{"", "", b.Label, color.RGBA{}}
}

// slots arranges the controller buttons into the action bar.
func (a *app) slots() []slot {
	var out []slot
	idx := map[string]int{}
	for _, b := range a.c.Buttons() {
		grp := ""
		switch {
		case b.ID == "view", b.ID == "menu": // in the view bar
			continue
		case strings.HasPrefix(b.ID, "cast:"):
			grp = "grp:spells"
		case strings.HasPrefix(b.ID, "search_"), b.ID == "disarm":
			grp = "grp:search"
		case strings.HasPrefix(b.ID, "drink:"):
			grp = "grp:potions"
		case (b.ID == "open" || b.ID == "pick_up" || b.ID == "leave") && !b.Enabled:
			continue // only shown when they can be used
		}
		if grp != "" {
			i, ok := idx[grp]
			if !ok {
				in := btnInfos[grp]
				out = append(out, slot{id: grp, icon: in.icon, tip: in.tip, key: in.key, tint: in.tint})
				i = len(out) - 1
				idx[grp] = i
			}
			s := &out[i]
			s.kids = append(s.kids, b)
			s.enabled = s.enabled || b.Enabled
			s.active = s.active || b.Active
			continue
		}
		in := info(b)
		out = append(out, slot{id: b.ID, icon: in.icon, tip: in.tip, key: in.key, tint: in.tint,
			enabled: b.Enabled, active: b.Active, sep: b.ID == "auto"})
	}
	h := a.c.G.CurrentHero()
	for i := range out {
		s := &out[i]
		switch s.id {
		case "grp:spells":
			s.badge = fmt.Sprint(len(s.kids))
		case "grp:potions":
			if h != nil {
				n := 0
				for _, k := range s.kids {
					n += h.Items[strings.TrimPrefix(k.ID, "drink:")]
				}
				s.badge = fmt.Sprint(n)
			}
		}
		if s.icon == "" { // unknown button: fall back to a text label
			s.icon = "default"
		}
		if s.key != "" {
			s.tip += "  [" + s.key + "]"
		}
	}
	return out
}

// activate runs a slot: press its button or toggle its popup.
func (a *app) activate(s slot) {
	if !s.enabled {
		return
	}
	if len(s.kids) > 0 {
		name := strings.TrimPrefix(s.id, "grp:")
		if a.h.popup == name {
			a.h.popup = ""
		} else {
			a.h.popup = name
		}
		return
	}
	a.press(s.id)
}

func (a *app) press(id string) {
	a.h.popup = ""
	_ = a.c.Press(id)
	if id == "new" {
		a.resetQuestView()
	}
}

// --------------------------------------------------------------------- HUD

func (a *app) drawHUD() {
	a.h.hot = a.h.hot[:0]
	a.h.tip = ""
	a.h.click = rl.IsMouseButtonPressed(rl.MouseButtonLeft) && !a.h.boardClick
	a.h.boardClick = false

	rl.DisableBackfaceCulling()
	a.drawHeroCard()
	a.drawGoal()
	a.drawViewBar()
	bar := a.drawActionBar()
	a.drawLog(bar)
	a.drawMessage(bar)
	a.drawOver()
	if a.h.tip == "" && !a.overHUD(rl.GetMousePosition()) {
		a.drawFigureTip()
	}
	a.drawTip()
	rl.DrawRenderBatchActive()
	rl.EnableBackfaceCulling()

	if a.h.click && a.h.popup != "" { // click on the HUD, outside any button
		a.h.popup = ""
	}
	a.h.prev = append(a.h.prev[:0], a.h.hot...)
}

// portrait draws the head of a figure sprite into r.
func (a *app) portrait(tex string, r rl.Rectangle, tint color.RGBA) {
	t, ok := a.ts.t[tex]
	if !ok {
		return
	}
	top := float32(a.ts.topOf(tex))
	w := float32(t.Width) * 0.8
	src := rl.NewRectangle((float32(t.Width)-w)/2, top, w, w)
	rl.DrawTexturePro(t, src, rl.NewRectangle(r.X+2, r.Y+2, r.Width-4, r.Height-4), rl.Vector2{}, 0, tint)
}

// pips draws n icons of which the first full ones are lit.
func pips(icon string, x, y float32, n, full int, on, off color.RGBA, s, step float32) {
	for i := 0; i < n; i++ {
		col := off
		if i < full {
			col = on
		}
		drawIcon(icon, rl.NewVector2(x+float32(i)*step, y), s, col, colGlass)
	}
}

func (a *app) drawHeroCard() {
	g := a.c.G
	x, y := float32(12), float32(12)
	card := rl.NewRectangle(x, y, 330, 108)
	a.panel(card)
	pr := rl.NewRectangle(x+12, y+16, 76, 76)
	rl.DrawRectangleRounded(pr, 0.2, 8, color.RGBA{40, 36, 46, 255})
	h := g.CurrentHero()
	switch {
	case g.Phase == rules.PhaseOver || h == nil:
		col := colDim
		label, sub := "Zargon", "is moving..."
		if a.c.HumanZargonTurn() {
			col, sub = colZargon, "select a monster, then its target"
		}
		if g.Phase == rules.PhaseOver {
			label, sub = "Quest over", string(g.Outcome)
		}
		drawIcon("skull", rl.NewVector2(pr.X+pr.Width/2, pr.Y+pr.Height/2), 26, col, color.RGBA{40, 36, 46, 255})
		rl.DrawRectangleRoundedLinesEx(pr, 0.2, 8, 2, colEdge)
		title(label, int32(x+102), int32(y+18), 20, col)
		text(sub, int32(x+102), int32(y+48), 14, colDim)
	default:
		a.portrait(tiles.HeroTile(h.Class), pr, rl.White)
		rl.DrawRectangleRoundedLinesEx(pr, 0.2, 8, 2, colEdgeHi)
		if rl.CheckCollisionPointRec(rl.GetMousePosition(), pr) {
			a.h.tip = heroDetails(h)
		}
		title(h.Name, int32(x+102), int32(y+10), 18, colText)
		step := float32(19)
		if h.MaxBody > 11 {
			step = 210 / float32(h.MaxBody)
		}
		pips("heart", x+111, y+44, h.MaxBody, h.Body, colBody, colBodyOff, 8, step)
		pips("orb", x+111, y+64, h.MaxMind, h.Mind, colMind, colMindOff, 7, step)
		// Move, action, gold.
		t := g.Turn
		sy := y + 88
		mv, mvCol := "roll", colText
		switch t.Move {
		case rules.MoveInProgress:
			mv = fmt.Sprint(t.MoveLeft)
		case rules.MoveDone:
			mv, mvCol = "done", colDim
		}
		drawIcon("boot", rl.NewVector2(x+110, sy), 8, mvCol, colGlass)
		text(mv, int32(x+122), int32(sy-9), 14, mvCol)
		act, actCol := "ready", colGold
		if t.ActionDone || t.Ended {
			act, actCol = "used", colDim
		}
		drawIcon("bolt", rl.NewVector2(x+175, sy), 8, actCol, colGlass)
		text(act, int32(x+187), int32(sy-9), 14, actCol)
		drawIcon("coin", rl.NewVector2(x+245, sy), 8, colGold, colGlass)
		text(fmt.Sprint(h.Gold), int32(x+257), int32(sy-9), 14, colGold)
		hot := []struct {
			r   rl.Rectangle
			tip string
		}{
			{rl.NewRectangle(x+100, y+34, 220, 20), fmt.Sprintf("Body points %d / %d", h.Body, h.MaxBody)},
			{rl.NewRectangle(x+100, y+55, 220, 18), fmt.Sprintf("Mind points %d / %d", h.Mind, h.MaxMind)},
			{rl.NewRectangle(x+100, sy-10, 64, 20), "Movement: " + map[string]string{"roll": "roll the dice first", "done": "finished"}[mv] + moveLeft(mv)},
			{rl.NewRectangle(x+166, sy-10, 70, 20), "Action this turn: " + act},
			{rl.NewRectangle(x+236, sy-10, 80, 20), fmt.Sprintf("Gold: %d", h.Gold)},
		}
		for _, hs := range hot {
			if rl.CheckCollisionPointRec(rl.GetMousePosition(), hs.r) {
				a.h.tip = hs.tip
			}
		}
	}

	// Party portraits.
	py := y + card.Height + 8
	for i, hero := range g.Heroes {
		r := rl.NewRectangle(x+float32(i)*54, py, 48, 48)
		current := h != nil && hero.ID == h.ID
		edge := colEdge
		if current {
			edge = colEdgeHi
		}
		rl.DrawRectangleRounded(r, 0.2, 8, colGlass)
		tint := rl.White
		if !hero.OnBoard() {
			tint = color.RGBA{90, 90, 90, 255}
		}
		a.portrait(tiles.HeroTile(hero.Class), r, tint)
		switch {
		case hero.Dead:
			drawIcon("skull", rl.NewVector2(r.X+r.Width/2, r.Y+r.Height/2), 12, colIcon, colGlass)
		case hero.Escaped:
			drawIcon("exit", rl.NewVector2(r.X+r.Width/2, r.Y+r.Height/2), 12, colGood, colGlass)
		}
		rl.DrawRectangleRoundedLinesEx(r, 0.2, 8, 1.5, edge)
		// Body bar.
		if hero.MaxBody > 0 {
			f := float32(max(hero.Body, 0)) / float32(hero.MaxBody)
			rl.DrawRectangleRec(rl.NewRectangle(r.X+4, r.Y+r.Height-7, r.Width-8, 4), colBodyOff)
			rl.DrawRectangleRec(rl.NewRectangle(r.X+4, r.Y+r.Height-7, (r.Width-8)*f, 4), colBody)
		}
		a.h.hot = append(a.h.hot, r)
		if rl.CheckCollisionPointRec(rl.GetMousePosition(), r) {
			st := fmt.Sprintf("%s  Body %d/%d  Mind %d/%d", hero.Name, hero.Body, hero.MaxBody, hero.Mind, hero.MaxMind)
			switch {
			case hero.Dead:
				st = hero.Name + " - dead"
			case hero.Escaped:
				st = hero.Name + " - left the dungeon"
			default:
				st += "  (click: look)"
			}
			a.h.tip = st
			if a.h.click && hero.OnBoard() {
				a.h.click = false
				a.follow = false
				a.tx, a.ty = float64(hero.Pos.X)+0.5, float64(hero.Pos.Y)+0.5
			}
		}
	}
}

func moveLeft(mv string) string {
	if mv == "roll" || mv == "done" {
		return ""
	}
	return mv + " squares left"
}

func heroDetails(h *rules.Hero) string {
	s := h.Class + " - " + h.Weapon
	if len(h.Armour) > 0 {
		s += ", " + strings.Join(h.Armour, ", ")
	}
	if len(h.Artifacts) > 0 {
		s += "  [" + strings.Join(h.Artifacts, ", ") + "]"
	}
	var fx []string
	e := h.Effects
	if e.AttackBonusNext > 0 {
		fx = append(fx, fmt.Sprintf("+%d attack", e.AttackBonusNext))
	}
	if e.DefendBonusNext > 0 {
		fx = append(fx, fmt.Sprintf("+%d defend", e.DefendBonusNext))
	}
	for _, f := range []struct {
		on   bool
		name string
	}{{e.RockSkin, "rock skin"}, {e.SwiftWind, "swift wind"}, {e.VeilOfMist, "veil of mist"}, {e.PassRock, "pass through rock"}, {e.Brace, "defending"}, {h.InPit, "in a pit"}} {
		if f.on {
			fx = append(fx, f.name)
		}
	}
	if len(fx) > 0 {
		s += "\n" + strings.Join(fx, ", ")
	}
	return s
}

func goalText(g *rules.Game) string {
	d := g.Dungeon
	goal := "Kill the " + d.Monsters[d.Goal.MonsterID].Type
	switch d.Goal.Kind {
	case dungeon.GoalArtifact:
		goal = "Recover the " + d.Goal.Artifact
	case dungeon.GoalBoth:
		goal = "Kill the " + d.Monsters[d.Goal.MonsterID].Type + " and recover the " + d.Goal.Artifact
	}
	if g.GoalDone {
		return "Goal done - find the exit!"
	}
	return goal + ", then find the exit"
}

func (a *app) drawGoal() {
	g := a.c.G
	s := goalText(g)
	col := colWarn
	if g.GoalDone {
		col = colGood
	}
	sw := float32(rl.GetScreenWidth())
	w := float32(measure(Body, s, 15)) + 50
	// Keep clear of the hero card and the view bar.
	left, right := float32(360), sw-8*(sysSize+6)-20
	x := sw/2 - w/2
	x = max(left, min(x, right-w))
	r := rl.NewRectangle(x, 12, w, 32)
	a.panel(r)
	drawIcon("target", rl.NewVector2(r.X+18, r.Y+16), 8, col, colGlass)
	text(s, int32(r.X+34), int32(r.Y+7), 15, col)
	if rl.CheckCollisionPointRec(rl.GetMousePosition(), r) {
		a.h.tip = fmt.Sprintf("Quest goal  (seed %d, round %d)", g.Config.Seed, g.Round)
	}
}

func (a *app) drawViewBar() {
	type vb struct {
		id, icon string
		active   bool
		tip      string
		tint     color.RGBA
	}
	walls, light := "full", "on"
	if a.v.wallH != wallFull {
		walls = "low"
	}
	if a.noLight {
		light = "off"
	}
	bs := []vb{
		{"center", "center", a.follow, "Follow the hero  [C]", color.RGBA{}},
		{"rot_left", "rot_left", false, "Turn view left  [Q]", color.RGBA{}},
		{"rot_right", "rot_right", false, "Turn view right  [W]", color.RGBA{}},
		{"walls", "walls", a.v.wallH == wallFull, "Walls: " + walls + "  [H]", color.RGBA{}},
		{"light", "light", !a.noLight, "Torch light: " + light + "  [L]", colGold},
		{"view", "eye", a.c.ShowAll, map[bool]string{true: "Zargon's view (all revealed)", false: "Heroes' view"}[a.c.ShowAll] + "  [V]", color.RGBA{}},
		{"log", "log", a.h.showLog, "Quest log  [J]   -   Tab: type a command", color.RGBA{}},
	}
	for _, b := range a.c.Buttons() {
		if b.ID == "menu" {
			bs = append(bs, vb{"menu", "menu", false, "Save and return to the menu", color.RGBA{}})
		}
	}
	sw := float32(rl.GetScreenWidth())
	x := sw - 12 - float32(len(bs))*(sysSize+6) + 6
	for i, b := range bs {
		r := rl.NewRectangle(x+float32(i)*(sysSize+6), 12, sysSize, sysSize)
		if a.iconButton(r, b.icon, b.tint, true, b.active, b.tip) {
			a.viewAction(b.id)
		}
	}
}

func (a *app) viewAction(id string) {
	switch id {
	case "center":
		a.follow = true
	case "rot_left":
		a.v.rot = (a.v.rot + 3) & 3
	case "rot_right":
		a.v.rot = (a.v.rot + 1) & 3
	case "walls":
		if a.v.wallH == wallFull {
			a.v.wallH = wallLow
		} else {
			a.v.wallH = wallFull
		}
	case "light":
		a.noLight = !a.noLight
	case "log":
		a.h.showLog = !a.h.showLog
	case "view", "menu":
		a.press(id)
	}
}

// drawActionBar draws the action bar and its popup; it returns the bar.
func (a *app) drawActionBar() rl.Rectangle {
	ss := a.slots()
	if len(ss) == 0 {
		return rl.Rectangle{}
	}
	const pad = 8
	w := float32(pad*2 - slotGap)
	for _, s := range ss {
		w += slotSize + slotGap
		if s.sep {
			w += 14
		}
	}
	sw, sh := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	bar := rl.NewRectangle(sw/2-w/2, sh-slotSize-2*pad-12, w, slotSize+2*pad)
	a.panel(bar)
	x := bar.X + pad
	var anchor rl.Rectangle
	var open *slot
	for i := range ss {
		s := ss[i]
		if s.sep {
			rl.DrawLineEx(rl.NewVector2(x+3, bar.Y+14), rl.NewVector2(x+3, bar.Y+bar.Height-14), 1.5, colEdge)
			x += 14
		}
		r := rl.NewRectangle(x, bar.Y+pad, slotSize, slotSize)
		active := s.active || (len(s.kids) > 0 && a.h.popup == strings.TrimPrefix(s.id, "grp:"))
		if a.iconButton(r, s.icon, s.tint, s.enabled, active, s.tip) {
			a.activate(s)
		}
		if s.icon == "default" {
			l := strings.ToUpper(s.id[:1])
			title(l, int32(r.X+r.Width/2)-measure(Display, l, 18)/2, int32(r.Y+16), 18, colIcon)
		}
		if s.key != "" {
			text(s.key, int32(r.X+5), int32(r.Y+2), 11, colDim)
		}
		if s.badge != "" && s.enabled {
			bc := rl.NewVector2(r.X+r.Width-8, r.Y+r.Height-8)
			rl.DrawCircleV(bc, 9, colEdgeHi)
			bw := measure(Body, s.badge, 11)
			draw(Body, s.badge, int32(bc.X)-bw/2, int32(bc.Y)-8, 11, color.RGBA{30, 20, 10, 255})
		}
		if len(s.kids) > 0 && a.h.popup == strings.TrimPrefix(s.id, "grp:") {
			anchor, open = r, &ss[i]
		}
		x += slotSize + slotGap
	}
	if open != nil && open.enabled {
		a.drawPopup(*open, anchor)
	} else if open != nil {
		a.h.popup = ""
	}
	return bar
}

// popupItems returns the selectable buttons of a group slot.
func popupItems(s slot) []ctrl.Button { return s.kids }

func (a *app) drawPopup(s slot, anchor rl.Rectangle) {
	items := popupItems(s)
	const rowH, colW, pad = 42, 250, 8
	cols := 1
	if len(items) > 5 {
		cols = 2
	}
	rows := (len(items) + cols - 1) / cols
	w := float32(cols*colW + 2*pad)
	h := float32(rows*rowH + 2*pad + 26)
	sw := float32(rl.GetScreenWidth())
	x := anchor.X + anchor.Width/2 - w/2
	x = max(8, min(x, sw-w-8))
	r := rl.NewRectangle(x, anchor.Y-h-14, w, h)
	a.panel(r)
	title(strings.TrimSuffix(s.tip, "  ["+s.key+"]"), int32(r.X+pad+4), int32(r.Y+6), 15, colEdgeHi)
	mouse := rl.GetMousePosition()
	for i, b := range items {
		cx, cy := i/rows, i%rows
		ir := rl.NewRectangle(r.X+pad+float32(cx*colW), r.Y+pad+26+float32(cy*rowH), colW-6, rowH-4)
		hover := rl.CheckCollisionPointRec(mouse, ir)
		bg := colSlot
		switch {
		case !b.Enabled:
			bg = colSlotOff
		case b.Active:
			bg = colSlotAct
		case hover:
			bg = colSlotHov
		}
		rl.DrawRectangleRounded(ir, 0.25, 8, bg)
		if hover && b.Enabled {
			rl.DrawRectangleRoundedLinesEx(ir, 0.25, 8, 1.5, colEdgeHi)
		}
		in := info(b)
		fg, tc := in.tint, colText
		if fg.A == 0 {
			fg = colIcon
		}
		if !b.Enabled {
			fg, tc = colIconOff, colDim
		}
		drawIcon(in.icon, rl.NewVector2(ir.X+20, ir.Y+ir.Height/2), 12, fg, bg)
		label := in.tip
		if strings.HasPrefix(b.ID, "drink:") {
			label = b.Label[len("Drink "):]
			label = strings.ToUpper(label[:1]) + label[1:]
		}
		text(label, int32(ir.X+40), int32(ir.Y+10), 15, tc)
		if i < 9 {
			k := fmt.Sprint(i + 1)
			text(k, int32(ir.X+ir.Width)-16, int32(ir.Y+10), 13, colDim)
		}
		a.h.hot = append(a.h.hot, ir)
		if hover {
			a.h.tip = ""
			if a.h.click {
				a.h.click = false
				if b.Enabled {
					a.press(b.ID)
				}
			}
		}
	}
}

func (a *app) drawLog(bar rl.Rectangle) {
	g := a.c.G
	n := 3
	if a.h.showLog {
		n = 14
	}
	w := min(480, bar.X-24)
	if w < 180 {
		return
	}
	var lines []string
	for i := len(g.Log) - 1; i >= 0 && len(lines) < n; i-- {
		e := g.Log[i]
		switch e.Kind {
		case "end_turn", "zargon_turn", "end_zargon_turn", "monster_roll":
			continue
		}
		wl := wrapPx(Body, e.Msg, 13, int32(w-20))
		for j := len(wl) - 1; j >= 0 && len(lines) < n; j-- {
			lines = append(lines, wl[j])
		}
	}
	if len(lines) == 0 {
		return
	}
	sh := float32(rl.GetScreenHeight())
	h := float32(len(lines)*17 + 14)
	r := rl.NewRectangle(12, sh-h-12, w, h)
	if a.h.showLog {
		a.panel(r)
	} else {
		rl.DrawRectangleRounded(r, 0.12, 8, color.RGBA{16, 14, 20, 150})
	}
	for i, l := range lines {
		col := colDim
		if i == 0 {
			col = colText
		}
		text(l, int32(r.X+10), int32(r.Y+r.Height)-24-int32(i)*17, 13, col)
	}
}

// drawMessage shows the controller's feedback above the action bar (it
// fades after a few seconds unless a target must be chosen), or the command
// box while it is open.
func (a *app) drawMessage(bar rl.Rectangle) {
	sw := float32(rl.GetScreenWidth())
	y := bar.Y - 44
	if a.h.popup != "" {
		y = 58 // keep the popup readable: message below the goal
	}
	if a.cmdFocus {
		w := min(640, sw-40)
		r := rl.NewRectangle(sw/2-w/2, bar.Y-44, w, 32)
		a.panel(r)
		prompt := "> " + a.cmd
		if math.Mod(rl.GetTime(), 1) < 0.5 {
			prompt += "_"
		}
		text(prompt, int32(r.X+10), int32(r.Y+7), 15, colText)
		if a.cmd == "" {
			text("type a command ('help' lists them), Esc closes", int32(r.X+40), int32(r.Y+7), 14, colDim)
		}
		return
	}
	msg := strings.ReplaceAll(a.c.Msg, "\n", "  ")
	now := rl.GetTime()
	if msg != a.h.msg {
		a.h.msg, a.h.msgT = msg, now
	}
	if msg == "" {
		return
	}
	modal := a.c.Mode != ctrl.ModeNormal
	alpha := 1.0
	if age := now - a.h.msgT; !modal && age > 6 {
		alpha = math.Max(0, 1-(age-6)/1.5)
	}
	if alpha <= 0 {
		return
	}
	tw := float32(measure(Body, msg, 16))
	w := tw + 32
	if modal {
		w += 34
	}
	r := rl.NewRectangle(sw/2-w/2, y, w, 34)
	rl.DrawRectangleRounded(r, 0.4, 8, rl.Fade(colGlass, float32(alpha)))
	if modal {
		rl.DrawRectangleRoundedLinesEx(r, 0.4, 8, 1.5, colEdgeHi)
	}
	text(msg, int32(r.X+16), int32(r.Y+8), 16, rl.Fade(colWarn, float32(alpha)))
	if modal {
		cr := rl.NewRectangle(r.X+r.Width-34, r.Y+5, 24, 24)
		if a.iconButton(cr, "close", color.RGBA{}, true, false, "Cancel  [Esc]") {
			a.cancel()
		}
	}
}

func (a *app) cancel() {
	a.c.Mode = ctrl.ModeNormal
	a.c.Msg = "Cancelled."
}

func (a *app) drawOver() {
	g := a.c.G
	if g.Phase != rules.PhaseOver {
		return
	}
	sw, sh := int32(rl.GetScreenWidth()), int32(rl.GetScreenHeight())
	s := "Quest over"
	sub := strings.ToUpper(string(g.Outcome))
	col := colWarn
	if strings.Contains(strings.ToLower(sub), "win") || strings.Contains(strings.ToLower(sub), "success") {
		col = colGood
	}
	tw := measure(Display, s, 44)
	shadowed(Display, s, sw/2-tw/2, sh/3-40, 44, colEdgeHi)
	uw := measure(Display, sub, 26)
	shadowed(Display, sub, sw/2-uw/2, sh/3+16, 26, col)
}

// drawFigureTip describes the monster or hero under the mouse.
func (a *app) drawFigureTip() {
	g := a.c.G
	p := a.c.Hover
	if p == nil {
		return
	}
	var name, stats string
	var body, maxBody int
	col := colText
	if m := g.MonsterAt(*p); m != nil && (m.Revealed || a.c.ShowAll) {
		name, body, maxBody, col = m.Type, m.Body, m.MaxBody, colZargon
		if m.Boss {
			name += " (boss)"
		}
		stats = fmt.Sprintf("Attack %d   Defend %d   Mind %d   Move %d", m.Attack, m.Defend, m.Mind, m.Move)
		if m.Effects.Asleep {
			stats += "   asleep"
		}
	} else if h := g.HeroAt(*p); h != nil {
		name, body, maxBody, col = h.Name, h.Body, h.MaxBody, colGood
		stats = fmt.Sprintf("Mind %d/%d   %s", h.Mind, h.MaxMind, h.Weapon)
	} else {
		return
	}
	m := rl.GetMousePosition()
	w := float32(max(measure(Display, name, 16), measure(Body, stats, 13), int32(maxBody)*16)) + 24
	r := rl.NewRectangle(m.X+20, m.Y+20, w, 70)
	r.X = min(r.X, float32(rl.GetScreenWidth())-w-8)
	r.Y = min(r.Y, float32(rl.GetScreenHeight())-r.Height-8)
	rl.DrawRectangleRounded(r, 0.15, 8, colGlass)
	rl.DrawRectangleRoundedLinesEx(r, 0.15, 8, 1.5, colEdge)
	title(name, int32(r.X+12), int32(r.Y+6), 16, col)
	pips("heart", r.X+19, r.Y+36, maxBody, body, colBody, colBodyOff, 6, 16)
	text(stats, int32(r.X+12), int32(r.Y+46), 13, colDim)
}

func (a *app) drawTip() {
	if a.h.tip == "" {
		return
	}
	lines := strings.Split(a.h.tip, "\n")
	var w int32
	for _, l := range lines {
		w = max(w, measure(Body, l, 14))
	}
	m := rl.GetMousePosition()
	rw, rh := float32(w+20), float32(len(lines)*18+10)
	r := rl.NewRectangle(m.X+16, m.Y+20, rw, rh)
	sw, sh := float32(rl.GetScreenWidth()), float32(rl.GetScreenHeight())
	if r.X+rw > sw-8 {
		r.X = m.X - rw - 8
	}
	if r.Y+rh > sh-8 {
		r.Y = m.Y - rh - 10
	}
	r.X = max(r.X, 4)
	rl.DrawRectangleRounded(r, 0.2, 8, color.RGBA{10, 9, 12, 240})
	rl.DrawRectangleRoundedLinesEx(r, 0.2, 8, 1, colEdge)
	for i, l := range lines {
		text(l, int32(r.X+10), int32(r.Y+5)+int32(i)*18, 14, colText)
	}
}

// keyPressed maps a hotkey letter to the raylib key.
func keyPressed(k string) bool {
	return k != "" && rl.IsKeyPressed(int32(k[0]))
}
