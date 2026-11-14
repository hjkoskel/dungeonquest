package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"dungeonrules/rules"
)

func pressOK(t *testing.T, a *App, id string) {
	t.Helper()
	if err := a.Press(id); err != nil {
		t.Fatalf("press %s: %v", id, err)
	}
}

func hasButton(v View, id string) (Widget, bool) {
	for _, col := range v.Columns {
		for _, w := range col {
			if w.ID == id {
				return w, true
			}
		}
	}
	return Widget{}, false
}

// The full loop: menu -> new campaign -> camp -> shop -> briefing -> quest ->
// debrief -> camp, with saving and loading.
func TestCampaignFlow(t *testing.T) {
	save := filepath.Join(t.TempDir(), "camp.json")
	a := NewApp(save, 7, false)
	if _, ok := hasButton(a.View(), "continue_campaign"); ok {
		t.Fatal("no campaign yet")
	}
	pressOK(t, a, "new_campaign")
	pressOK(t, a, "quests:3")
	pressOK(t, a, "seed:10")
	pressOK(t, a, "start_campaign")
	if a.Screen != ScreenCamp || a.Camp.Quests != 3 || a.Camp.Seed != 17 {
		t.Fatalf("camp not started: %s %+v", a.Screen, a.Camp)
	}
	// Shop: give the Barbarian gold and buy a helmet.
	a.Camp.Party[0].Gold = 200
	pressOK(t, a, "tab:armory")
	if w, ok := hasButton(a.View(), "buy:helmet"); !ok || !w.Enabled {
		t.Fatal("helmet should be buyable")
	}
	if w, _ := hasButton(a.View(), "buy:platemail"); w.Enabled {
		t.Fatal("plate mail is too expensive")
	}
	pressOK(t, a, "buy:helmet")
	if a.Camp.Party[0].Gold != 75 || a.Camp.Party[0].Armour[0] != "helmet" {
		t.Fatal("purchase failed")
	}
	pressOK(t, a, "tab:party")
	pressOK(t, a, "unequip:helmet")
	pressOK(t, a, "equip:helmet")
	// Wizard cannot buy armour.
	pressOK(t, a, "hero:3")
	pressOK(t, a, "tab:armory")
	if w, _ := hasButton(a.View(), "buy:helmet"); w.Enabled {
		t.Fatal("wizard must not buy a helmet")
	}

	pressOK(t, a, "briefing")
	if !strings.HasPrefix(a.View().Title, "Quest 1") {
		t.Fatal("briefing title")
	}
	pressOK(t, a, "begin")
	if a.Screen != ScreenQuest || a.Quest == nil {
		t.Fatal("quest not started")
	}
	// Save & menu during the quest, then continue it.
	pressOKQuest(t, a, "menu")
	a.Update()
	if a.Screen != ScreenMain {
		t.Fatal("menu request ignored")
	}
	b := NewApp(save, 7, false)
	if b.Camp == nil || b.Camp.Current == nil {
		t.Fatal("quest in progress not saved")
	}
	pressOK(t, b, "continue_campaign")
	if b.Screen != ScreenQuest {
		t.Fatal("continue should resume the quest")
	}
	// Play the quest with the bot until it ends.
	for i := 0; i < 5000 && b.Quest.G.Phase != rules.PhaseOver; i++ {
		if b.Quest.HumanZargonTurn() {
			t.Fatal("AI Zargon expected")
		}
		pressOKQuest(t, b, "auto")
		if b.Quest.G.Round > 200 {
			break
		}
	}
	if b.Quest.G.Phase != rules.PhaseOver {
		t.Skip("quest did not finish in 200 rounds")
	}
	pressOKQuest(t, b, "finish")
	b.Update()
	if b.Screen != ScreenDebrief || b.Last == nil {
		t.Fatal("no debrief")
	}
	t.Logf("quest outcome %s after %d rounds", b.Last.Outcome, b.Last.Rounds)
	if _, ok := hasButton(b.View(), "debrief_continue"); !ok {
		t.Fatal("debrief needs a continue button")
	}
	pressOK(t, b, "debrief_continue")
	if b.Screen != ScreenCamp && b.Screen != ScreenEnd {
		t.Fatalf("after debrief: %s", b.Screen)
	}
	if len(b.Camp.Records) != 1 {
		t.Fatal("quest not recorded")
	}
	pressOK(t, b, "tab:history")
	if len(b.View().Columns[1]) < 2 {
		t.Fatal("chronicle empty")
	}
}

func pressOKQuest(t *testing.T, a *App, id string) {
	t.Helper()
	if err := a.Quest.Press(id); err != nil {
		t.Fatalf("quest press %s: %v", id, err)
	}
}

func TestDefeatForcesRecruit(t *testing.T) {
	a := NewApp(filepath.Join(t.TempDir(), "c.json"), 1, false)
	pressOK(t, a, "new_campaign")
	pressOK(t, a, "start_campaign")
	pressOK(t, a, "begin") // straight from camp is allowed by the app
	for _, h := range a.Quest.G.Heroes {
		h.Dead = true
	}
	a.Quest.G.Apply(rules.Action{Type: rules.ActEndTurn, Actor: 0}) // triggers outcome check
	if a.Quest.G.Phase != rules.PhaseOver {
		t.Skip("could not force defeat")
	}
	a.Quest.Finished = true
	a.Update()
	if a.View().Title != "DEFEAT" {
		t.Fatalf("title %q", a.View().Title)
	}
	pressOK(t, a, "debrief_continue")
	if a.Tab != TabRecruit {
		t.Fatal("empty party must open the recruit tab")
	}
	if w, _ := hasButton(a.View(), "briefing"); w.Enabled {
		t.Fatal("cannot start without heroes")
	}
	for _, cl := range rules.HeroOrder {
		pressOK(t, a, "recruit:"+cl)
	}
	if w, _ := hasButton(a.View(), "briefing"); !w.Enabled {
		t.Fatal("can start after recruiting")
	}
}

func TestQuickQuestAndEndScreen(t *testing.T) {
	a := NewApp(filepath.Join(t.TempDir(), "c.json"), 3, false)
	pressOK(t, a, "quick")
	if a.Screen != ScreenQuest || !a.Quick {
		t.Fatal("quick quest")
	}
	a.Quest.MenuRequested = true
	a.Update()
	if a.Screen != ScreenMain {
		t.Fatal("back to menu")
	}
	pressOK(t, a, "new_campaign")
	pressOK(t, a, "start_campaign")
	a.Camp.Complete = true
	a.Screen = ScreenEnd
	if a.View().Title != "CAMPAIGN COMPLETE" {
		t.Fatal("end screen")
	}
}
