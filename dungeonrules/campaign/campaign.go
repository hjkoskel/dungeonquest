// Package campaign strings quests together: the party carries over between
// quests, buys equipment, replaces fallen heroes and advances through a
// series of quests of rising difficulty.
//
// Progression rules:
//   - victory: the next quest; difficulty rises over the campaign;
//   - retreat (left without completing the quest): the same quest is tried
//     again, in a new dungeon (the booklet: unfinished quests are modified
//     before they are replayed);
//   - defeat (whole party dead): new heroes must be recruited, then the same
//     quest is tried again;
//   - fallen heroes are listed in the hall of the fallen and can be replaced
//     by a new hero of the same class (one hero per class).
//
// Everything is deterministic from the campaign seed: quest q, attempt a is
// generated from seed DeriveSeed(campaignSeed, "quest/q/a").
package campaign

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"

	"dungeonrules/dungeon"
	"dungeonrules/rng"
	"dungeonrules/rules"
)

// DefaultQuests is the length of the original campaign.
const DefaultQuests = 14

// HeroGold is the gold a hero gained in one quest.
type HeroGold struct {
	Name   string `json:"name"`
	Gained int    `json:"gained"`
	Fallen bool   `json:"fallen"`
}

// Record summarises one played quest.
type Record struct {
	Quest   int           `json:"quest"` // 0-based
	Attempt int           `json:"attempt"`
	Seed    uint64        `json:"seed,string"`
	Goal    string        `json:"goal"`
	Outcome rules.Outcome `json:"outcome"`
	Rounds  int           `json:"rounds"`
	Reward  int           `json:"reward"`
	Kills   int           `json:"kills"`
	Heroes  []HeroGold    `json:"heroes"`
}

// Fallen is a dead hero.
type Fallen struct {
	Name  string `json:"name"`
	Class string `json:"class"`
	Quest int    `json:"quest"`
}

// Campaign is the persistent state between quests.
type Campaign struct {
	Version     int            `json:"version"`
	Seed        uint64         `json:"seed,string"`
	Quests      int            `json:"quests"`
	Quest       int            `json:"quest"`   // next quest, 0-based
	Attempt     int            `json:"attempt"` // retries of this quest
	Party       []*rules.Hero  `json:"party"`
	Fallen      []Fallen       `json:"fallen"`
	Records     []Record       `json:"records"`
	Rules       rules.RuleSet  `json:"rules"`
	Dungeon     dungeon.Config `json:"dungeon"`
	HumanZargon bool           `json:"human_zargon"`
	Complete    bool           `json:"complete"`
	Current     *rules.Game    `json:"current,omitempty"` // quest in progress
}

// New starts a campaign with the four classic heroes.
func New(seed uint64, quests int, humanZargon bool) (*Campaign, error) {
	if quests <= 0 {
		quests = DefaultQuests
	}
	c := &Campaign{Version: 1, Seed: seed, Quests: quests, Rules: rules.DefaultRules(),
		Dungeon: dungeon.DefaultConfig(), HumanZargon: humanZargon}
	for i, s := range rules.DefaultParty() {
		h, err := rules.NewHero(i, s)
		if err != nil {
			return nil, err
		}
		c.Party = append(c.Party, h)
	}
	return c, nil
}

// Difficulty of the next quest: 1 for the first third, then 2, then 3.
func (c *Campaign) Difficulty() int { return 1 + c.Quest*3/max(1, c.Quests) }

// QuestSeed is the dungeon seed of the next quest (attempt included).
func (c *Campaign) QuestSeed() uint64 {
	return rng.DeriveSeed(c.Seed, fmt.Sprintf("quest/%d/%d", c.Quest, c.Attempt))
}

// QuestConfig builds the game configuration of the next quest.
func (c *Campaign) QuestConfig() rules.GameConfig {
	dc := c.Dungeon
	dc.Difficulty = c.Difficulty()
	return rules.GameConfig{Seed: c.QuestSeed(), Dungeon: dc, Rules: c.Rules,
		HumanZargon: c.HumanZargon, Party: c.Party}
}

// Preview generates the next dungeon (for the briefing screen).
func (c *Campaign) Preview() (*dungeon.Dungeon, error) {
	cfg := c.QuestConfig()
	return dungeon.Generate(cfg.Seed, cfg.Dungeon)
}

// CanStart reports whether a quest can begin.
func (c *Campaign) CanStart() error {
	switch {
	case c.Complete:
		return errors.New("the campaign is complete")
	case len(c.Party) == 0:
		return errors.New("recruit heroes first")
	case c.Current != nil:
		return errors.New("a quest is already in progress")
	}
	return nil
}

// Start creates the next quest.
func (c *Campaign) Start() (*rules.Game, error) {
	if err := c.CanStart(); err != nil {
		return nil, err
	}
	g, err := rules.NewGame(c.QuestConfig())
	if err != nil {
		return nil, err
	}
	c.Current = g
	return g, nil
}

// Finish records a finished quest and advances the campaign.
func (c *Campaign) Finish(g *rules.Game) (Record, error) {
	if g.Phase != rules.PhaseOver {
		return Record{}, errors.New("quest is not over")
	}
	survivors, err := rules.EndQuest(g)
	if err != nil {
		return Record{}, err
	}
	rec := Record{Quest: c.Quest, Attempt: c.Attempt, Seed: g.Config.Seed, Goal: g.Dungeon.Goal.Kind,
		Outcome: g.Outcome, Rounds: g.Round}
	if g.Outcome == rules.OutcomeVictory {
		rec.Reward = g.Dungeon.Goal.RewardGold
	}
	for _, m := range g.Monsters {
		if m.Dead {
			rec.Kills++
		}
	}
	before := map[string]int{}
	for _, h := range g.Config.Party {
		before[h.Name] = h.Gold
	}
	byName := map[string]*rules.Hero{}
	for _, h := range survivors {
		byName[h.Name] = h
	}
	for _, h := range g.Heroes {
		hg := HeroGold{Name: h.Name}
		if s, ok := byName[h.Name]; ok {
			hg.Gained = s.Gold - before[h.Name]
		} else {
			hg.Fallen = true
			c.Fallen = append(c.Fallen, Fallen{Name: h.Name, Class: h.Class, Quest: c.Quest})
		}
		rec.Heroes = append(rec.Heroes, hg)
	}
	c.Party = survivors
	c.Records = append(c.Records, rec)
	c.Current = nil
	if g.Outcome == rules.OutcomeVictory {
		c.Quest++
		c.Attempt = 0
		if c.Quest >= c.Quests {
			c.Complete = true
		}
	} else {
		c.Attempt++
	}
	return rec, nil
}

// MissingClasses lists the classes that can be recruited (one hero each).
func (c *Campaign) MissingClasses() []string {
	var out []string
	for _, cl := range rules.HeroOrder {
		found := false
		for _, h := range c.Party {
			if h.Class == cl {
				found = true
			}
		}
		if !found {
			out = append(out, cl)
		}
	}
	return out
}

// Recruit adds a new level-1 hero of the class. Recruits are named after the
// class plus a number when the class has fallen before.
func (c *Campaign) Recruit(class string) error {
	ok := false
	for _, m := range c.MissingClasses() {
		if m == class {
			ok = true
		}
	}
	if !ok {
		return fmt.Errorf("the party already has a %s", class)
	}
	if c.Current != nil {
		return errors.New("cannot recruit during a quest")
	}
	var setup rules.HeroSetup
	for _, s := range rules.DefaultParty() {
		if s.Class == class {
			setup = s
		}
	}
	n := 1
	for _, f := range c.Fallen {
		if f.Class == class {
			n++
		}
	}
	if n > 1 {
		setup.Name = fmt.Sprintf("%s %d", class, n)
	}
	h, err := rules.NewHero(0, setup)
	if err != nil {
		return err
	}
	c.Party = append(c.Party, h)
	// Keep the classic seating order.
	order := map[string]int{}
	for i, cl := range rules.HeroOrder {
		order[cl] = i
	}
	sort.SliceStable(c.Party, func(i, j int) bool { return order[c.Party[i].Class] < order[c.Party[j].Class] })
	return nil
}

// Check runs a shop/equipment operation on a copy of the hero and reports
// whether it would succeed (for enabling buttons).
func Check(h *rules.Hero, op func(*rules.Hero) error) error { return op(rules.CloneHero(h)) }

// Save writes the campaign (including a quest in progress) as JSON.
func (c *Campaign) Save(path string) error {
	b, err := json.MarshalIndent(c, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a campaign written by Save.
func Load(path string) (*Campaign, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Campaign
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// TotalGold of the party.
func (c *Campaign) TotalGold() int {
	t := 0
	for _, h := range c.Party {
		t += h.Gold
	}
	return t
}
