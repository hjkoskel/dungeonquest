package rules_test

import (
	"encoding/json"
	"testing"

	"dungeonrules/bot"
	"dungeonrules/dungeon"
	"dungeonrules/rules"
)

func play(t *testing.T, seed uint64) *rules.Game {
	t.Helper()
	cfg := rules.GameConfig{Seed: seed, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()}
	cfg.Rules.MaxRounds = 150
	g, err := rules.NewGame(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := bot.New().Play(g, 100000); err != nil {
		t.Fatalf("seed %d: %v", seed, err)
	}
	return g
}

func js(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Whole games are reproducible, and replaying the action history on a fresh
// game from the same config gives an identical final state.
func TestFullGamesDeterministicAndReplayable(t *testing.T) {
	for seed := uint64(1); seed <= 15; seed++ {
		a := play(t, seed)
		b := play(t, seed)
		if js(t, a) != js(t, b) {
			t.Fatalf("seed %d: two runs differ", seed)
		}
		if a.Phase != rules.PhaseOver {
			t.Fatalf("seed %d: game not finished", seed)
		}
		r, err := rules.NewGame(a.Config)
		if err != nil {
			t.Fatal(err)
		}
		for i, act := range a.History {
			if _, err := r.Apply(act); err != nil {
				t.Fatalf("seed %d: replay action %d (%+v) failed: %v", seed, i, act, err)
			}
		}
		if js(t, r) != js(t, a) {
			t.Fatalf("seed %d: replay differs from original", seed)
		}
	}
}

// A saved game (JSON) continues exactly like the original.
func TestSaveLoadContinues(t *testing.T) {
	cfg := rules.GameConfig{Seed: 77, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()}
	cfg.Rules.MaxRounds = 150
	g, _ := rules.NewGame(cfg)
	b := bot.New()
	for i := 0; i < 20 && g.Phase != rules.PhaseOver; i++ {
		if g.Phase == rules.PhaseZargon {
			g.PlayZargonTurn()
		} else {
			b.PlayHeroTurn(g)
		}
	}
	data := js(t, g)
	var loaded rules.Game
	if err := json.Unmarshal([]byte(data), &loaded); err != nil {
		t.Fatal(err)
	}
	if js(t, &loaded) != data {
		t.Fatal("JSON round trip changed the game")
	}
	// Continue both with Zargon/end turns only (bot memory is not saved).
	for i := 0; i < 5; i++ {
		for _, x := range []*rules.Game{g, &loaded} {
			if x.Phase == rules.PhaseZargon {
				x.PlayZargonTurn()
			} else if x.Phase == rules.PhaseHeroes {
				x.Apply(rules.Action{Type: rules.ActEndTurn, Actor: x.CurrentHero().ID})
			}
		}
	}
	if js(t, g) != js(t, &loaded) {
		t.Fatal("loaded game diverged from original")
	}
}

func TestBotsFinishMostQuests(t *testing.T) {
	won := 0
	for seed := uint64(100); seed < 130; seed++ {
		if play(t, seed).Outcome == rules.OutcomeVictory {
			won++
		}
	}
	if won < 15 {
		t.Fatalf("bots won only %d/30 quests; engine or bot regression?", won)
	}
}

func TestCampaignCarriesHeroes(t *testing.T) {
	var g *rules.Game
	for seed := uint64(1); ; seed++ {
		if seed > 50 {
			t.Fatal("no victory in 50 quests")
		}
		g = play(t, seed)
		if g.Outcome == rules.OutcomeVictory {
			break
		}
	}
	party, err := rules.EndQuest(g)
	if err != nil || len(party) == 0 {
		t.Fatalf("EndQuest: %v (%d heroes)", err, len(party))
	}
	for _, h := range party {
		if h.Body != h.MaxBody || h.QuestsDone != 1 {
			t.Fatalf("%s not restored/credited", h.Name)
		}
		h.Gold += 1000
		if h.Class != "Wizard" {
			if err := rules.Buy(h, "helmet"); err != nil {
				t.Fatal(err)
			}
		} else if err := rules.Buy(h, "helmet"); err == nil {
			t.Fatal("wizard must not wear a helmet")
		}
	}
	cfg := g.Config
	cfg.Seed++
	cfg.Party = party
	next, err := rules.NewGame(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Heroes) != len(party) {
		t.Fatal("party not carried over")
	}
}
