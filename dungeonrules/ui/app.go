// Package ui is the screen flow of the game (menus, camp, briefing, quest,
// debrief, end screens) without any graphics library. Each screen is
// described as a View of labels and buttons in columns; a front end draws
// the view and calls Press with the id of the clicked button. The quest
// screen itself is handled by package ctrl (App.Quest).
package ui

import (
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"dungeonrules/campaign"
	"dungeonrules/ctrl"
	"dungeonrules/dungeon"
	"dungeonrules/rules"
)

// Screen identifies the active screen.
type Screen string

const (
	ScreenMain        Screen = "main"
	ScreenNewCampaign Screen = "new_campaign"
	ScreenCamp        Screen = "camp"
	ScreenBriefing    Screen = "briefing"
	ScreenQuest       Screen = "quest"
	ScreenDebrief     Screen = "debrief"
	ScreenEnd         Screen = "end"
)

// Label styles.
const (
	StyleTitle  = "title"
	StyleHeader = "header"
	StyleText   = "text"
	StyleDim    = "dim"
	StyleGood   = "good"
	StyleBad    = "bad"
	StyleGold   = "gold"
	StyleGap    = "gap"
)

// Widget is a label (ID == "") or a button.
type Widget struct {
	ID      string
	Text    string
	Style   string
	Enabled bool
	Active  bool // selected tab / hero
}

// View is one menu screen.
type View struct {
	Title    string
	Subtitle string
	Columns  [][]Widget
	Msg      string
}

// Camp tabs.
const (
	TabParty     = "party"
	TabArmory    = "armory"
	TabAlchemist = "alchemist"
	TabRecruit   = "recruit"
	TabHistory   = "history"
)

// App is the whole front-end state.
type App struct {
	Screen   Screen
	SavePath string
	Camp     *campaign.Campaign
	Quest    *ctrl.Controller
	Quick    bool // quick quest (no campaign)
	Tab      string
	Sel      int // selected hero in camp
	Msg      string
	Last     *campaign.Record
	Quit     bool

	// New campaign options.
	NewSeed   uint64
	NewQuests int
	NewHuman  bool

	// RandomSeed supplies a seed for "random" (injectable for tests).
	RandomSeed func() uint64
}

// NewApp opens the main menu; an existing campaign save is loaded.
func NewApp(savePath string, seed uint64, human bool) *App {
	a := &App{Screen: ScreenMain, SavePath: savePath, Tab: TabParty,
		NewSeed: seed, NewQuests: campaign.DefaultQuests, NewHuman: human,
		RandomSeed: func() uint64 { return uint64(os.Getpid())*2654435761 + seed }}
	if c, err := campaign.Load(savePath); err == nil {
		a.Camp = c
	}
	return a
}

// Save writes the campaign (with the quest in progress, if any).
func (a *App) Save() error {
	if a.Camp == nil || a.SavePath == "" {
		return nil
	}
	if a.Quest != nil && !a.Quick && a.Quest.G.Phase != rules.PhaseOver {
		a.Camp.Current = a.Quest.G
	}
	return a.Camp.Save(a.SavePath)
}

// Update is called every frame: it notices the end of a quest or a request
// to return to the menu from the quest screen.
func (a *App) Update() {
	if a.Screen != ScreenQuest || a.Quest == nil {
		return
	}
	q := a.Quest
	switch {
	case q.MenuRequested:
		q.MenuRequested = false
		if err := a.Save(); err != nil {
			a.Msg = "Save failed: " + err.Error()
		} else if !a.Quick {
			a.Msg = "Campaign saved."
		}
		a.Quest = nil
		a.Screen = ScreenMain
	case q.Finished:
		a.finishQuest()
	}
}

func (a *App) finishQuest() {
	g := a.Quest.G
	a.Quest = nil
	if a.Quick {
		a.Last = &campaign.Record{Outcome: g.Outcome, Rounds: g.Round, Seed: g.Config.Seed, Goal: g.Dungeon.Goal.Kind}
		a.Screen = ScreenDebrief
		return
	}
	rec, err := a.Camp.Finish(g)
	if err != nil {
		a.Msg = err.Error()
		a.Screen = ScreenCamp
		return
	}
	a.Last = &rec
	if err := a.Save(); err != nil {
		a.Msg = "Save failed: " + err.Error()
	}
	a.Screen = ScreenDebrief
}

// Press handles a button.
func (a *App) Press(id string) error {
	a.Msg = ""
	verb, arg, _ := strings.Cut(id, ":")
	switch verb {
	// Main menu.
	case "continue_campaign":
		if a.Camp == nil {
			return errors.New("no campaign")
		}
		if a.Camp.Complete {
			a.Screen = ScreenEnd
			return nil
		}
		if a.Camp.Current != nil {
			a.enterQuest(ctrl.Wrap(a.Camp.Current), false)
			return nil
		}
		a.Screen = ScreenCamp
	case "new_campaign":
		a.Screen = ScreenNewCampaign
	case "quick":
		cfg := rules.GameConfig{Seed: a.NewSeed, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules(), HumanZargon: a.NewHuman}
		g, err := rules.NewGame(cfg)
		if err != nil {
			return a.fail(err)
		}
		a.NewSeed++
		a.enterQuest(ctrl.Wrap(g), true)
	case "quit":
		_ = a.Save()
		a.Quit = true
	case "main":
		a.Screen = ScreenMain

	// New campaign options.
	case "seed":
		switch arg {
		case "random":
			a.NewSeed = a.RandomSeed() % 1000000
		default:
			var d int
			fmt.Sscanf(arg, "%d", &d)
			a.NewSeed = uint64(max(0, int(a.NewSeed)+d))
		}
	case "quests":
		fmt.Sscanf(arg, "%d", &a.NewQuests)
	case "zargon":
		a.NewHuman = !a.NewHuman
	case "start_campaign":
		c, err := campaign.New(a.NewSeed, a.NewQuests, a.NewHuman)
		if err != nil {
			return a.fail(err)
		}
		a.Camp, a.Sel, a.Tab = c, 0, TabParty
		if err := a.Save(); err != nil {
			a.Msg = "Save failed: " + err.Error()
		}
		a.Screen = ScreenCamp

	// Camp.
	case "tab":
		a.Tab = arg
	case "hero":
		fmt.Sscanf(arg, "%d", &a.Sel)
	case "buy", "sell", "equip", "unequip":
		h := a.hero()
		if h == nil {
			return a.fail(errors.New("no hero selected"))
		}
		var err error
		switch verb {
		case "buy":
			err = rules.Buy(h, arg)
		case "sell":
			err = rules.Sell(h, arg)
		case "equip":
			err = rules.Equip(h, arg)
		case "unequip":
			err = rules.Unequip(h, arg)
		}
		if err != nil {
			return a.fail(err)
		}
		a.Msg = fmt.Sprintf("%s: %s %s.", h.Name, verb, itemName(arg))
		_ = a.Save()
	case "recruit":
		if err := a.Camp.Recruit(arg); err != nil {
			return a.fail(err)
		}
		a.Msg = arg + " joins the party."
		_ = a.Save()
	case "briefing":
		if err := a.Camp.CanStart(); err != nil {
			return a.fail(err)
		}
		a.Screen = ScreenBriefing
	case "camp":
		a.Screen = ScreenCamp
	case "begin":
		g, err := a.Camp.Start()
		if err != nil {
			return a.fail(err)
		}
		_ = a.Save()
		a.enterQuest(ctrl.Wrap(g), false)

	// After a quest.
	case "debrief_continue":
		switch {
		case a.Quick:
			a.Quick = false
			a.Screen = ScreenMain
		case a.Camp.Complete:
			a.Screen = ScreenEnd
		default:
			if len(a.Camp.Party) == 0 {
				a.Tab = TabRecruit
			}
			a.Sel = 0
			a.Screen = ScreenCamp
		}
	default:
		return a.fail(fmt.Errorf("unknown button %q", id))
	}
	return nil
}

func (a *App) enterQuest(q *ctrl.Controller, quick bool) {
	a.Quest = q
	a.Quick = quick
	a.Screen = ScreenQuest
}

func (a *App) fail(err error) error {
	a.Msg = err.Error()
	return err
}

func (a *App) hero() *rules.Hero {
	if a.Camp == nil || a.Sel < 0 || a.Sel >= len(a.Camp.Party) {
		return nil
	}
	return a.Camp.Party[a.Sel]
}

// ------------------------------------------------------------------ views

func label(text, style string) Widget { return Widget{Text: text, Style: style} }
func button(id, text string, en bool) Widget {
	return Widget{ID: id, Text: text, Style: StyleText, Enabled: en}
}
func gap() Widget { return Widget{Style: StyleGap} }

// View describes the current menu screen (not used for ScreenQuest).
func (a *App) View() View {
	var v View
	switch a.Screen {
	case ScreenMain:
		v = a.mainView()
	case ScreenNewCampaign:
		v = a.newCampaignView()
	case ScreenCamp:
		v = a.campView()
	case ScreenBriefing:
		v = a.briefingView()
	case ScreenDebrief:
		v = a.debriefView()
	case ScreenEnd:
		v = a.endView()
	}
	v.Msg = a.Msg
	return v
}

func (a *App) mainView() View {
	col := []Widget{}
	if a.Camp != nil {
		c := a.Camp
		state := fmt.Sprintf("Quest %d of %d", c.Quest+1, c.Quests)
		switch {
		case c.Complete:
			state = "campaign complete"
		case c.Current != nil:
			state += " (in progress)"
		}
		col = append(col, button("continue_campaign", "Continue campaign", true),
			label(fmt.Sprintf("   seed %d, %s, party of %d", c.Seed, state, len(c.Party)), StyleDim))
	}
	col = append(col,
		button("new_campaign", "New campaign", true),
		button("quick", fmt.Sprintf("Quick quest (seed %d)", a.NewSeed), true),
		button("quit", "Quit", true))
	return View{Title: "DUNGEON QUEST", Subtitle: "A computerized dungeon crawl", Columns: [][]Widget{col}}
}

func (a *App) newCampaignView() View {
	zargon := "AI"
	if a.NewHuman {
		zargon = "human player"
	}
	opts := []Widget{
		label("Campaign seed", StyleHeader),
		label(fmt.Sprintf("%d", a.NewSeed), StyleGold),
		button("seed:-10", "-10", true), button("seed:-1", "-1", true),
		button("seed:1", "+1", true), button("seed:10", "+10", true),
		button("seed:random", "Random", true),
		gap(),
		label("The same seed always gives the same campaign.", StyleDim),
	}
	length := []Widget{label("Length", StyleHeader)}
	for _, n := range []int{3, 7, 14} {
		w := button(fmt.Sprintf("quests:%d", n), fmt.Sprintf("%d quests", n), true)
		w.Active = a.NewQuests == n
		length = append(length, w)
	}
	length = append(length, gap(), label("Zargon", StyleHeader),
		button("zargon", "Zargon: "+zargon, true))
	start := []Widget{
		label("Party", StyleHeader),
		label("Barbarian, Dwarf, Elf (earth spells), Wizard (fire, air, water)", StyleText),
		gap(),
		button("start_campaign", "Start campaign", true),
		button("main", "Back", true),
	}
	if a.Camp != nil {
		start = append(start, label("Starting a new campaign replaces the saved one.", StyleBad))
	}
	return View{Title: "New campaign", Columns: [][]Widget{opts, length, start}}
}

func (a *App) campView() View {
	c := a.Camp
	left := []Widget{label("Party", StyleHeader)}
	for i, h := range c.Party {
		w := button(fmt.Sprintf("hero:%d", i), fmt.Sprintf("%s  (%d gold)", h.Name, h.Gold), true)
		w.Active = i == a.Sel
		left = append(left, w)
	}
	if len(c.Party) == 0 {
		left = append(left, label("No heroes left - recruit!", StyleBad))
	}
	left = append(left, gap(), label("Camp", StyleHeader))
	for _, t := range []struct{ id, name string }{{TabParty, "Equipment"}, {TabArmory, "Armory"},
		{TabAlchemist, "Alchemist"}, {TabRecruit, "Recruit heroes"}, {TabHistory, "Chronicle"}} {
		w := button("tab:"+t.id, t.name, true)
		w.Active = a.Tab == t.id
		left = append(left, w)
	}
	canStart := c.CanStart() == nil
	left = append(left, gap(),
		button("briefing", fmt.Sprintf("Next: quest %d of %d", c.Quest+1, c.Quests), canStart),
		button("quit_to_main", "Save & main menu", true))
	// "quit_to_main" is handled like "main" after saving.
	left[len(left)-1].ID = "main"

	var mid []Widget
	h := a.hero()
	switch a.Tab {
	case TabParty:
		mid = a.equipmentColumn(h)
	case TabArmory:
		mid = a.shopColumn(h, armoryItems(), "Armory")
	case TabAlchemist:
		mid = a.shopColumn(h, []string{"potion_healing"}, "Alchemist")
	case TabRecruit:
		mid = []Widget{label("Recruit", StyleHeader),
			label("One hero of each class. New recruits start fresh.", StyleDim)}
		for _, cl := range c.MissingClasses() {
			mid = append(mid, button("recruit:"+cl, "Recruit "+cl, true))
		}
		if len(c.MissingClasses()) == 0 {
			mid = append(mid, label("The party is complete.", StyleText))
		}
	case TabHistory:
		mid = a.chronicle()
	}
	right := heroSheet(h)
	return View{
		Title:    "Camp",
		Subtitle: fmt.Sprintf("Between quests - next quest %d of %d, difficulty %d", c.Quest+1, c.Quests, c.Difficulty()),
		Columns:  [][]Widget{left, mid, right},
	}
}

func heroSheet(h *rules.Hero) []Widget {
	if h == nil {
		return nil
	}
	cls := rules.Classes[h.Class]
	w := []Widget{label(h.Name, StyleHeader),
		label(fmt.Sprintf("%s   quests completed: %d", h.Class, h.QuestsDone), StyleDim),
		label(fmt.Sprintf("Body %d   Mind %d   Gold %d", h.MaxBody, h.MaxMind, h.Gold), StyleText),
		label(fmt.Sprintf("Attack %d dice   Defend %d dice", attackDice(h), defendDice(h)), StyleText),
		label("Weapon: "+orNone(h.Weapon), StyleText),
		label("Armour: "+orNone(strings.Join(h.Armour, ", ")), StyleText)}
	if len(h.SpellGroups) > 0 {
		w = append(w, label("Spells: "+strings.Join(h.SpellGroups, ", "), StyleText))
	}
	if len(h.Artifacts) > 0 {
		w = append(w, label("Artifacts: "+strings.Join(h.Artifacts, ", "), StyleGold))
	}
	if cls.Disarm {
		w = append(w, label("Can disarm traps without a tool kit", StyleDim))
	}
	if cls.NoArmour {
		w = append(w, label("Cannot wear armour; dagger or staff only", StyleDim))
	}
	return w
}

func attackDice(h *rules.Hero) int { return rules.BaseAttack + rules.Weapons[h.Weapon].Bonus }

func defendDice(h *rules.Hero) int {
	n := 2
	for _, a := range h.Armour {
		ad := rules.Armour[a]
		if ad.Shield && rules.Weapons[h.Weapon].TwoHanded {
			continue
		}
		n += ad.Defend
	}
	return n
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (a *App) equipmentColumn(h *rules.Hero) []Widget {
	w := []Widget{label("Equipment", StyleHeader)}
	if h == nil {
		return w
	}
	w = append(w, label("Equipped", StyleDim))
	if h.Weapon != "" {
		w = append(w, button("unequip:"+h.Weapon, "Unequip "+itemName(h.Weapon), true))
	}
	for _, it := range h.Armour {
		w = append(w, button("unequip:"+it, "Unequip "+itemName(it), true))
		price, _ := rules.ItemPrice(it)
		w = append(w, button("sell:"+it, fmt.Sprintf("Sell %s (+%d gold)", itemName(it), price/2), true))
	}
	w = append(w, gap(), label("Backpack", StyleDim))
	keys := make([]string, 0, len(h.Items))
	for k := range h.Items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		w = append(w, label("(empty)", StyleDim))
	}
	for _, it := range keys {
		n := h.Items[it]
		_, isW := rules.Weapons[it]
		_, isA := rules.Armour[it]
		if isW || isA {
			err := campaign.Check(h, func(x *rules.Hero) error { return rules.Equip(x, it) })
			w = append(w, button("equip:"+it, fmt.Sprintf("Equip %s (%d)", itemName(it), n), err == nil))
		} else {
			w = append(w, label(fmt.Sprintf("%s x%d", itemName(it), n), StyleText))
		}
		if price, ok := rules.ItemPrice(it); ok {
			w = append(w, button("sell:"+it, fmt.Sprintf("Sell %s (+%d gold)", itemName(it), price/2), true))
		}
	}
	return w
}

func armoryItems() []string {
	return []string{"dagger", "staff", "shortsword", "broadsword", "longsword", "battleaxe", "bow", "crossbow",
		"helmet", "shield", "chainmail", "platemail", "toolkit"}
}

func describe(item string) string {
	if wd, ok := rules.Weapons[item]; ok {
		s := fmt.Sprintf("%d dice", rules.BaseAttack+wd.Bonus)
		if wd.Diagonal {
			s += ", diagonal"
		}
		if wd.Ranged {
			s += ", ranged"
		}
		if wd.TwoHanded {
			s += ", 2-handed"
		}
		return s
	}
	if ad, ok := rules.Armour[item]; ok {
		s := fmt.Sprintf("+%d defend", ad.Defend)
		if ad.MovePenalty > 0 {
			s += fmt.Sprintf(", -%d move", ad.MovePenalty)
		}
		return s
	}
	switch item {
	case "toolkit":
		return "disarm traps"
	case "potion_healing":
		return "restores 1 red die of Body"
	}
	return ""
}

func (a *App) shopColumn(h *rules.Hero, items []string, title string) []Widget {
	w := []Widget{label(title, StyleHeader)}
	if h == nil {
		return append(w, label("Select a hero.", StyleDim))
	}
	w = append(w, label(fmt.Sprintf("%s has %d gold", h.Name, h.Gold), StyleGold))
	for _, it := range items {
		price, _ := rules.ItemPrice(it)
		err := campaign.Check(h, func(x *rules.Hero) error { return rules.Buy(x, it) })
		w = append(w, button("buy:"+it, fmt.Sprintf("%-11s %4d g  %s", itemName(it), price, describe(it)), err == nil))
	}
	w = append(w, label("Greyed: too expensive, not allowed for this hero, or already owned.", StyleDim))
	return w
}

func itemName(it string) string {
	return strings.ReplaceAll(strings.TrimPrefix(it, "potion_"), "_", " ")
}

func (a *App) chronicle() []Widget {
	c := a.Camp
	w := []Widget{label("Chronicle", StyleHeader)}
	if len(c.Records) == 0 {
		w = append(w, label("No quests played yet.", StyleDim))
	}
	start := max(0, len(c.Records)-12)
	for _, r := range c.Records[start:] {
		st := StyleGood
		if r.Outcome != rules.OutcomeVictory {
			st = StyleBad
		}
		w = append(w, label(fmt.Sprintf("Quest %d.%d  %-8s %s  %d rounds", r.Quest+1, r.Attempt+1, r.Outcome, goalName(r.Goal), r.Rounds), st))
	}
	if len(c.Fallen) > 0 {
		w = append(w, gap(), label("Hall of the fallen", StyleHeader))
		for _, f := range c.Fallen {
			w = append(w, label(fmt.Sprintf("%s, fell in quest %d", f.Name, f.Quest+1), StyleDim))
		}
	}
	return w
}

func goalName(k string) string {
	switch k {
	case dungeon.GoalArtifact:
		return "artifact"
	case dungeon.GoalBoth:
		return "boss+artifact"
	}
	return "kill boss"
}

func (a *App) briefingView() View {
	c := a.Camp
	d, err := c.Preview()
	if err != nil {
		return View{Title: "Briefing", Columns: [][]Widget{{label(err.Error(), StyleBad), button("camp", "Back", true)}}}
	}
	boss := d.Monsters[d.Goal.MonsterID].Type
	var goal string
	switch d.Goal.Kind {
	case dungeon.GoalArtifact:
		goal = fmt.Sprintf("Recover the %s, guarded by a %s.", d.Goal.Artifact, boss)
	case dungeon.GoalBoth:
		goal = fmt.Sprintf("Slay the %s and recover the %s.", boss, d.Goal.Artifact)
	default:
		goal = fmt.Sprintf("Seek out and destroy the %s.", boss)
	}
	text := []Widget{
		label("Mentor speaks", StyleHeader),
		label(goal, StyleGold),
		label("When it is done, leave through the wooden exit door.", StyleText),
		label("Return up the stairway only if all is lost: that is giving up.", StyleDim),
		gap(),
		label(fmt.Sprintf("Reward: %d gold, shared by the survivors.", d.Goal.RewardGold), StyleText),
		label(fmt.Sprintf("Difficulty %d.  Wandering monsters: %s.", c.Difficulty(), d.Wandering), StyleText),
	}
	if c.Attempt > 0 {
		text = append(text, label(fmt.Sprintf("Attempt %d - Zargon has rebuilt the dungeon.", c.Attempt+1), StyleBad))
	}
	party := []Widget{label("Your party", StyleHeader)}
	for _, h := range c.Party {
		party = append(party, label(fmt.Sprintf("%s  Body %d  Mind %d  %s", h.Name, h.MaxBody, h.MaxMind, orNone(h.Weapon)), StyleText))
	}
	party = append(party, gap(), button("begin", "Begin quest", true), button("camp", "Back to camp", true))
	return View{Title: fmt.Sprintf("Quest %d of %d", c.Quest+1, c.Quests),
		Subtitle: fmt.Sprintf("dungeon seed %d", d.Seed), Columns: [][]Widget{text, party}}
}

func (a *App) debriefView() View {
	r := a.Last
	if r == nil {
		return View{Title: "Quest over", Columns: [][]Widget{{button("debrief_continue", "Continue", true)}}}
	}
	title, style, line := "", StyleGood, ""
	switch r.Outcome {
	case rules.OutcomeVictory:
		title, line = "VICTORY", "The quest is complete!"
	case rules.OutcomeRetreat:
		title, style, line = "RETREAT", StyleBad, "The heroes gave up. The quest must be attempted again."
	case rules.OutcomeDefeat:
		title, style, line = "DEFEAT", StyleBad, "All heroes have fallen. New heroes must take up the quest."
	default:
		title, style, line = strings.ToUpper(string(r.Outcome)), StyleBad, ""
	}
	left := []Widget{label(line, style),
		label(fmt.Sprintf("Goal: %s   Rounds: %d   Monsters slain: %d", goalName(r.Goal), r.Rounds, r.Kills), StyleText)}
	if r.Reward > 0 {
		left = append(left, label(fmt.Sprintf("Quest reward: %d gold shared by the survivors", r.Reward), StyleGold))
	}
	left = append(left, gap(), label("Heroes", StyleHeader))
	for _, h := range r.Heroes {
		if h.Fallen {
			left = append(left, label(h.Name+" - fallen (possessions left in the dungeon)", StyleBad))
		} else {
			left = append(left, label(fmt.Sprintf("%s - survived, +%d gold", h.Name, h.Gained), StyleText))
		}
	}
	next := "Continue to camp"
	if !a.Quick && a.Camp != nil && a.Camp.Complete {
		next = "Continue"
	} else if a.Quick {
		next = "Main menu"
	}
	left = append(left, gap(), button("debrief_continue", next, true))
	sub := ""
	if !a.Quick && a.Camp != nil {
		sub = fmt.Sprintf("Quest %d, attempt %d", r.Quest+1, r.Attempt+1)
	}
	return View{Title: title, Subtitle: sub, Columns: [][]Widget{left}}
}

func (a *App) endView() View {
	c := a.Camp
	won, tries := 0, len(c.Records)
	for _, r := range c.Records {
		if r.Outcome == rules.OutcomeVictory {
			won++
		}
	}
	left := []Widget{label("Zargon's plans lie in ruins. The Empire is saved!", StyleGold),
		label(fmt.Sprintf("%d quests completed in %d attempts.", won, tries), StyleText),
		gap(), label("Champions", StyleHeader)}
	for _, h := range c.Party {
		left = append(left, label(fmt.Sprintf("%s - %d quests, %d gold", h.Name, h.QuestsDone, h.Gold), StyleText))
	}
	if len(c.Fallen) > 0 {
		left = append(left, gap(), label("Hall of the fallen", StyleHeader))
		for _, f := range c.Fallen {
			left = append(left, label(fmt.Sprintf("%s (quest %d)", f.Name, f.Quest+1), StyleDim))
		}
	}
	left = append(left, gap(), button("main", "Main menu", true))
	return View{Title: "CAMPAIGN COMPLETE", Subtitle: fmt.Sprintf("seed %d", c.Seed), Columns: [][]Widget{left}}
}
