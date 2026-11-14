package rules

import (
	"errors"
	"fmt"
)

// EndQuest returns the surviving heroes ready for the next quest: the quest
// reward is split among survivors on victory, Body/Mind are restored and
// spells return. Dead heroes are omitted (the player creates a new one).
// The returned heroes are copies; pass them as GameConfig.Party.
func EndQuest(g *Game) ([]*Hero, error) {
	if g.Phase != PhaseOver {
		return nil, errors.New("quest is not over")
	}
	var out []*Hero
	for _, h := range g.Heroes {
		if h.Dead {
			continue
		}
		c := *h
		c.Items = copyItems(h.Items)
		c.Armour = append([]string(nil), h.Armour...)
		c.SpellGroups = append([]string(nil), h.SpellGroups...)
		c.Artifacts = append([]string(nil), h.Artifacts...)
		out = append(out, &c)
	}
	if g.Outcome == OutcomeVictory && len(out) > 0 {
		share := g.Dungeon.Goal.RewardGold / len(out)
		for _, h := range out {
			h.Gold += share
			h.QuestsDone++
		}
	}
	for _, h := range out {
		h.Body, h.Mind = h.MaxBody, h.MaxMind
		h.Escaped, h.InPit, h.Searched, h.LeftBy = false, false, nil, ""
		h.Effects = HeroEffects{}
		h.resetSpells()
	}
	return out, nil
}

// itemCost returns the Armory price of any purchasable item.
func itemCost(item string) (int, string, bool) {
	if w, ok := Weapons[item]; ok {
		return w.Cost, "weapon", true
	}
	if a, ok := Armour[item]; ok {
		return a.Cost, "armour", true
	}
	if c, ok := ItemCosts[item]; ok {
		return c, "item", true
	}
	return 0, "", false
}

// Buy purchases an item from the Armory between quests.
func Buy(h *Hero, item string) error {
	cost, kind, ok := itemCost(item)
	if !ok {
		return fmt.Errorf("the Armory does not sell %q", item)
	}
	if h.Gold < cost {
		return fmt.Errorf("%s costs %d gold, %s has %d", item, cost, h.Name, h.Gold)
	}
	cls := Classes[h.Class]
	switch kind {
	case "weapon":
		w := Weapons[item]
		if cls.NoArmour && !w.WizardOK {
			return fmt.Errorf("the %s cannot use a %s", h.Class, item)
		}
		if h.MaxBody < w.MinBody {
			return fmt.Errorf("a %s needs at least %d Body points", item, w.MinBody)
		}
		if (w.TwoHanded || w.NoShield) && indexOf(h.Armour, "shield") >= 0 {
			return fmt.Errorf("a %s cannot be used with a shield", item)
		}
		if h.Items == nil {
			h.Items = map[string]int{}
		}
		h.Items[h.Weapon]++ // the old weapon is kept (and can be sold)
		h.Weapon = item
	case "armour":
		if cls.NoArmour {
			return fmt.Errorf("the %s cannot wear armour", h.Class)
		}
		if indexOf(h.Armour, item) >= 0 {
			return fmt.Errorf("%s already owns %s", h.Name, item)
		}
		if h.MaxBody < Armour[item].MinBody {
			return fmt.Errorf("%s needs at least %d Body points", item, Armour[item].MinBody)
		}
		if item == "shield" && (Weapons[h.Weapon].TwoHanded || Weapons[h.Weapon].NoShield) {
			return errors.New("a shield cannot be used with a two-handed weapon")
		}
		h.Armour = append(h.Armour, item)
	default:
		if h.Items == nil {
			h.Items = map[string]int{}
		}
		h.Items[item]++
	}
	h.Gold -= cost
	return nil
}

// Sell sells an owned armour piece, spare weapon or item for half price
// (rounded down). The equipped weapon cannot be sold.
func Sell(h *Hero, item string) error {
	cost, kind, ok := itemCost(item)
	if !ok {
		return fmt.Errorf("the Armory does not buy %q", item)
	}
	switch kind {
	case "armour":
		if h.Items[item] > 0 { // sell a spare piece first
			h.Items[item]--
			if h.Items[item] == 0 {
				delete(h.Items, item)
			}
			break
		}
		i := indexOf(h.Armour, item)
		if i < 0 {
			return fmt.Errorf("%s does not own %s", h.Name, item)
		}
		h.Armour = append(h.Armour[:i], h.Armour[i+1:]...)
	default: // spare weapons and items
		if h.Items[item] <= 0 {
			return fmt.Errorf("%s does not own %s", h.Name, item)
		}
		h.Items[item]--
		if h.Items[item] == 0 {
			delete(h.Items, item)
		}
	}
	h.Gold += cost / 2
	return nil
}

// Equip puts a spare weapon or armour piece (e.g. picked up from a fallen
// companion) to use between quests, with the same restrictions as Buy.
func Equip(h *Hero, item string) error {
	_, kind, ok := itemCost(item)
	if !ok || (kind != "weapon" && kind != "armour") {
		return fmt.Errorf("%q cannot be equipped", item)
	}
	if h.Items[item] <= 0 {
		return fmt.Errorf("%s has no spare %s", h.Name, item)
	}
	cls := Classes[h.Class]
	if kind == "weapon" {
		w := Weapons[item]
		if (cls.NoArmour && !w.WizardOK) || h.MaxBody < w.MinBody {
			return fmt.Errorf("%s cannot use a %s", h.Name, item)
		}
		if (w.TwoHanded || w.NoShield) && indexOf(h.Armour, "shield") >= 0 {
			return fmt.Errorf("a %s cannot be used with a shield", item)
		}
		h.Items[item]--
		if h.Weapon != "" {
			h.Items[h.Weapon]++
		}
		h.Weapon = item
	} else {
		a := Armour[item]
		if cls.NoArmour || h.MaxBody < a.MinBody || indexOf(h.Armour, item) >= 0 {
			return fmt.Errorf("%s cannot wear %s", h.Name, item)
		}
		if a.Shield && (Weapons[h.Weapon].TwoHanded || Weapons[h.Weapon].NoShield) {
			return errors.New("a shield cannot be used with a two-handed weapon")
		}
		h.Items[item]--
		h.Armour = append(h.Armour, item)
	}
	if h.Items[item] == 0 {
		delete(h.Items, item)
	}
	return nil
}

// Unequip moves the equipped weapon or a worn armour piece to the hero's
// spare items (between quests). Without a weapon the hero fights with the
// base attack only.
func Unequip(h *Hero, item string) error {
	if h.Items == nil {
		h.Items = map[string]int{}
	}
	if item != "" && h.Weapon == item {
		h.Weapon = ""
		h.Items[item]++
		return nil
	}
	if i := indexOf(h.Armour, item); i >= 0 {
		h.Armour = append(h.Armour[:i], h.Armour[i+1:]...)
		h.Items[item]++
		return nil
	}
	return fmt.Errorf("%s does not wear %s", h.Name, item)
}

// CloneHero returns a deep copy (used to test purchases without side effects).
func CloneHero(h *Hero) *Hero {
	c := *h
	c.Items = copyItems(h.Items)
	c.Armour = append([]string(nil), h.Armour...)
	c.SpellGroups = append([]string(nil), h.SpellGroups...)
	c.Spells = append([]string(nil), h.Spells...)
	c.Artifacts = append([]string(nil), h.Artifacts...)
	c.Searched = append([]int(nil), h.Searched...)
	return &c
}

// ItemPrice returns the Armory/Alchemist price of an item (0, false if not sold).
func ItemPrice(item string) (int, bool) {
	c, _, ok := itemCost(item)
	return c, ok
}
