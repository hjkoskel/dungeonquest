package campaign

import (
	"path/filepath"
	"testing"

	"dungeonrules/bot"
	"dungeonrules/rules"
)

func playQuest(t *testing.T, c *Campaign) Record {
	t.Helper()
	g, err := c.Start()
	if err != nil {
		t.Fatal(err)
	}
	g.Config.Rules.MaxRounds = 150
	if err := bot.New().Play(g, 100000); err != nil {
		t.Fatal(err)
	}
	rec, err := c.Finish(g)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestCampaignProgression(t *testing.T) {
	c, err := New(99, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint64]bool{}
	for i := 0; i < 20 && !c.Complete; i++ {
		if len(c.Party) == 0 {
			for _, cl := range c.MissingClasses() {
				if err := c.Recruit(cl); err != nil {
					t.Fatal(err)
				}
			}
		}
		q, a := c.Quest, c.Attempt
		seed := c.QuestSeed()
		if seen[seed] {
			t.Fatal("quest seeds must differ between quests and attempts")
		}
		seen[seed] = true
		rec := playQuest(t, c)
		if rec.Outcome == rules.OutcomeVictory {
			if c.Quest != q+1 || c.Attempt != 0 {
				t.Fatal("victory must advance to the next quest")
			}
		} else if c.Quest != q || c.Attempt != a+1 {
			t.Fatal("a failed quest must be retried")
		}
	}
	if !c.Complete {
		t.Fatalf("campaign of 3 quests not completed in 20 tries (quest %d)", c.Quest)
	}
	if c.Difficulty() < 1 {
		t.Fatal("difficulty")
	}
}

func TestShopRecruitSaveLoad(t *testing.T) {
	c, _ := New(5, 0, true)
	if c.Quests != DefaultQuests {
		t.Fatal("default campaign length")
	}
	b := c.Party[0] // Barbarian
	b.Gold = 600
	if err := Check(b, func(h *rules.Hero) error { return rules.Buy(h, "helmet") }); err != nil || b.Gold != 600 {
		t.Fatalf("check must not change the hero: %v gold %d", err, b.Gold)
	}
	if err := rules.Buy(b, "helmet"); err != nil {
		t.Fatal(err)
	}
	if err := rules.Unequip(b, "broadsword"); err != nil || b.Weapon != "" || b.Items["broadsword"] != 1 {
		t.Fatal("unequip weapon")
	}
	if err := rules.Equip(b, "broadsword"); err != nil || b.Weapon != "broadsword" {
		t.Fatal("equip weapon")
	}
	if err := c.Recruit("Barbarian"); err == nil {
		t.Fatal("only one hero per class")
	}
	c.Fallen = append(c.Fallen, Fallen{Name: "Elf", Class: "Elf"})
	c.Party = c.Party[:2]
	if err := c.Recruit("Wizard"); err != nil {
		t.Fatal(err)
	}
	if err := c.Recruit("Elf"); err != nil || c.Party[2].Name != "Elf 2" || c.Party[3].Class != "Wizard" {
		t.Fatalf("recruit naming/order wrong: %v", err)
	}
	g, _ := c.Start()
	path := filepath.Join(t.TempDir(), "camp.json")
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	l, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if l.Current == nil || l.Current.Config.Seed != g.Config.Seed || !l.HumanZargon || l.Party[0].Armour[0] != "helmet" {
		t.Fatal("save/load lost data")
	}
}
