package ctrl

import (
	"fmt"
	"strconv"
	"strings"

	"dungeonrules/rules"
)

// Help lists the text commands.
const Help = `commands: roll | move X Y | attack ID | cast SPELL ID [hero] | search treasure|traps|secret
 disarm TRAP | disarm chest ID | open [DOOR|exit] | pickup | drink ITEM | rest | defend | leave
 end | auto | view | new [SEED] | save FILE | load FILE
 zargon: zmove ID X Y | zattack ID HERO | zend | endrest | zai`

// Command executes one text command (the command box of the GUI).
func (c *Controller) Command(line string) error {
	raw := strings.Fields(strings.TrimSpace(line)) // file names keep their case
	if len(raw) == 0 {
		return nil
	}
	f := make([]string, len(raw))
	for i, w := range raw {
		f[i] = strings.ToLower(w)
	}
	num := func(i int) (int, error) {
		if i >= len(f) {
			return 0, fmt.Errorf("%s: missing number", f[0])
		}
		return strconv.Atoi(f[i])
	}
	err := func() error {
		switch f[0] {
		case "help", "?":
			c.Msg = Help
			return nil
		case "roll":
			return c.Press("roll")
		case "move":
			x, err := num(1)
			if err != nil {
				return err
			}
			y, err := num(2)
			if err != nil {
				return err
			}
			return c.moveTo(Pos{X: x, Y: y})
		case "attack":
			id, err := num(1)
			if err != nil {
				return err
			}
			a := c.heroAction(rules.ActAttack)
			a.Target = id
			return c.apply(a)
		case "cast":
			if len(f) < 3 {
				return fmt.Errorf("usage: cast SPELL TARGET [hero]")
			}
			id, err := num(2)
			if err != nil {
				return err
			}
			a := c.heroAction(rules.ActCast)
			a.Spell, a.Target = f[1], id
			a.TargetHero = len(f) > 3 && f[3] == "hero"
			return c.apply(a)
		case "search":
			if len(f) < 2 {
				return fmt.Errorf("usage: search treasure|traps|secret")
			}
			return c.Press("search_" + f[1])
		case "disarm":
			a := c.heroAction(rules.ActDisarm)
			i := 1
			if len(f) > 1 && f[1] == "chest" {
				a.Chest, i = true, 2
			}
			id, err := num(i)
			if err != nil {
				return err
			}
			a.Target = id
			return c.apply(a)
		case "open":
			a := c.heroAction(rules.ActOpenDoor)
			switch {
			case len(f) > 1 && f[1] == "exit":
				a.Target = rules.ExitDoor
			case len(f) > 1:
				id, err := num(1)
				if err != nil {
					return err
				}
				a.Target = id
			default:
				return c.Press("open")
			}
			return c.apply(a)
		case "pickup", "pick":
			return c.Press("pick_up")
		case "drink":
			if len(f) < 2 {
				return fmt.Errorf("usage: drink potion_healing|potion_strength|potion_defense")
			}
			item := f[1]
			if !strings.HasPrefix(item, "potion_") {
				item = "potion_" + item
			}
			return c.Press("drink:" + item)
		case "rest", "defend", "leave", "auto", "view":
			return c.Press(f[0])
		case "end":
			return c.Press("end_turn")
		case "new":
			if c.Embedded {
				return fmt.Errorf("use the menu to start quests in a campaign")
			}
			cfg := c.G.Config
			cfg.Seed++
			if len(f) > 1 {
				s, err := strconv.ParseUint(f[1], 10, 64)
				if err != nil {
					return err
				}
				cfg.Seed = s
			}
			cfg.Party = nil
			return c.restart(cfg)
		case "save", "load":
			if len(f) < 2 {
				return fmt.Errorf("usage: %s FILE", f[0])
			}
			if f[0] == "save" {
				if err := c.Save(raw[1]); err != nil {
					return err
				}
				c.Msg = "Saved to " + raw[1]
				return nil
			}
			if err := c.Load(raw[1]); err != nil {
				return err
			}
			c.Msg = "Loaded " + raw[1]
			return nil
		case "zmove":
			id, err := num(1)
			if err != nil {
				return err
			}
			x, err := num(2)
			if err != nil {
				return err
			}
			y, err := num(3)
			if err != nil {
				return err
			}
			c.Sel = id
			return c.zargonClick(Pos{X: x, Y: y})
		case "zattack":
			id, err := num(1)
			if err != nil {
				return err
			}
			hid, err := num(2)
			if err != nil {
				return err
			}
			return c.apply(rules.Action{Type: rules.ActMonsterAttack, Actor: id, Target: hid})
		case "zend":
			return c.Press("end_zargon")
		case "endrest":
			return c.Press("end_rest")
		case "zai":
			return c.Press("zargon_ai")
		}
		return fmt.Errorf("unknown command %q (try help)", f[0])
	}()
	if err != nil && !strings.HasPrefix(c.Msg, "Not possible") {
		c.Msg = err.Error()
	}
	return err
}
