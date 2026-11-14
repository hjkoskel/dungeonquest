package rules

import (
	"errors"
	"fmt"

	"dungeonrules/dice"
)

func (g *Game) castSpell(h *Hero, spell string, target int, targetHero bool) error {
	def, ok := Spells[spell]
	if !ok {
		return fmt.Errorf("unknown spell %q", spell)
	}
	if !h.HasSpell(spell) {
		return fmt.Errorf("%s cannot cast %s", h.Name, def.Name)
	}
	var th *Hero
	var tm *Monster
	switch def.Target {
	case TargetSelfOrAlly:
		if !targetHero {
			return errors.New("this spell targets a hero")
		}
		th = g.HeroByID(target)
		if th == nil || !th.OnBoard() || !g.LOS(h.Pos, th.Pos) {
			return errors.New("target hero not visible")
		}
	case TargetEnemy:
		if targetHero {
			return errors.New("this spell targets a monster")
		}
		tm = g.MonsterByID(target)
		if tm == nil || tm.Dead || !tm.Revealed || !g.LOS(h.Pos, tm.Pos) {
			return errors.New("target monster not visible")
		}
		if spell == "sleep" && tm.Undead {
			return errors.New("the undead cannot be put to sleep")
		}
	}

	h.Spells = append(h.Spells[:indexOf(h.Spells, spell)], h.Spells[indexOf(h.Spells, spell)+1:]...)
	g.useAction()
	tname := ""
	if th != nil {
		tname = th.Name
	} else {
		tname = tm.label()
	}
	g.log("cast", h.Name, tname, "%s casts %s on %s", h.Name, def.Name, tname)

	switch spell {
	case "rock_skin":
		th.Effects.RockSkin = true
	case "heal_body":
		g.heal(th, 4)
	case "water_of_healing":
		if g.Config.Rules.RevisedSpells {
			g.heal(th, 2)
		} else {
			g.heal(th, 4)
		}
	case "pass_through_rock":
		th.Effects.PassRock = true
	case "courage":
		th.Effects.AttackBonusNext += 2
	case "swift_wind":
		th.Effects.SwiftWind = true
	case "veil_of_mist":
		th.Effects.VeilOfMist = true
	case "fire_of_wrath":
		g.saveableDamage(tm, 1, 5)
	case "ball_of_flame":
		if g.Config.Rules.RevisedSpells {
			g.saveableDamage(tm, 3, 6)
		} else {
			g.saveableDamage(tm, 2, 5)
		}
	case "tempest":
		tm.Effects.SkipTurns = 1
	case "sleep":
		tm.Effects.Asleep = true
	case "genie":
		g.resolveAttackOnMonster("Genie", tm, 5)
	}
	return nil
}

// saveableDamage: the monster rolls one red die per point of damage, each
// result >= save cancels one point.
func (g *Game) saveableDamage(m *Monster, dmg, save int) {
	r := dice.Red(g.RNG, dmg)
	saved := dice.CountAtLeast(r, save)
	g.logRed("spell_damage", m.label(), "", r, "%s resists %d of %d damage", m.label(), saved, dmg)
	g.damageMonster(m, dmg-saved)
}
