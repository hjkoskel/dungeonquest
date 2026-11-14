package rules

import (
	"errors"
	"fmt"

	"dungeonrules/dice"
	"dungeonrules/dungeon"
)

// AttackDice returns the hero's current attack dice (without consuming
// one-shot bonuses).
func (g *Game) AttackDice(h *Hero) int {
	n := BaseAttack + Weapons[h.Weapon].Bonus
	if h.Shocked() {
		n = 1
	}
	n += h.Effects.AttackBonusNext
	if h.InPit {
		n--
	}
	return max(1, n)
}

// DefendDice returns the hero's current defend dice.
func (g *Game) DefendDice(h *Hero) int {
	if h.Shocked() && g.Config.Rules.RevisedComatose {
		return 0 // comatose heroes cannot defend
	}
	n := 2
	if !h.Shocked() {
		twoHanded := Weapons[h.Weapon].TwoHanded
		for _, a := range h.Armour {
			ad := Armour[a]
			if ad.Shield && twoHanded {
				continue
			}
			n += ad.Defend
		}
	}
	if h.Effects.RockSkin {
		n++
	}
	if h.Effects.Brace {
		n++
	}
	n += h.Effects.DefendBonusNext
	if h.InPit {
		n--
	}
	return max(1, n)
}

func (g *Game) monsterAttackDice(m *Monster) int {
	n := m.Attack
	if g.sprungPitAt(m.Pos) {
		n--
	}
	return max(1, n)
}

func (g *Game) monsterDefendDice(m *Monster) int {
	n := m.Defend
	if g.sprungPitAt(m.Pos) {
		n--
	}
	return max(1, n)
}

// CanAttack reports whether h can attack m this turn (ignores ActionDone).
func (g *Game) CanAttack(h *Hero, m *Monster) bool {
	if m == nil || m.Dead || !m.Revealed || !h.OnBoard() {
		return false
	}
	w := Weapons[h.Weapon]
	switch {
	case h.Pos.Adjacent(m.Pos):
		return g.EdgePassable(h.Pos, m.Pos)
	case w.Diagonal && h.Pos.Diagonal(m.Pos):
		return g.LOS(h.Pos, m.Pos)
	case w.Ranged:
		return g.LOS(h.Pos, m.Pos)
	}
	return false
}

func (g *Game) heroAttack(h *Hero, target int) error {
	m := g.MonsterByID(target)
	if !g.CanAttack(h, m) {
		return errors.New("target cannot be attacked from here")
	}
	n := g.AttackDice(h)
	h.Effects.AttackBonusNext = 0
	g.useAction()
	att := g.resolveAttackOnMonster(h.Name, m, n)
	if Weapons[h.Weapon].Concussion && len(att) > 0 && dice.Count(att, dice.Skull) == len(att) && !m.Dead && m.Mind > 0 {
		m.Mind--
		g.log("concussion", h.Name, m.label(), "%s suffers a concussion (-1 Mind)", m.label())
	}
	return nil
}

// resolveAttackOnMonster rolls n attack dice against m. Monsters block with
// black shields and only defend when hit.
func (g *Game) resolveAttackOnMonster(attacker string, m *Monster, n int) []dice.Face {
	att := dice.Combat(g.RNG, n)
	hits := dice.Count(att, dice.Skull)
	var def []dice.Face
	blocks := 0
	if hits > 0 && !m.Effects.Asleep {
		def = dice.Combat(g.RNG, g.monsterDefendDice(m))
		blocks = dice.Count(def, dice.BlackShield)
	}
	dmg := max(0, hits-blocks)
	g.logDice("attack", attacker, m.label(), att, def, "%s attacks %s: %d hit(s), %d blocked", attacker, m.label(), hits, min(hits, blocks))
	g.Log[len(g.Log)-1].Amount = dmg
	g.damageMonster(m, dmg)
	return att
}

func (g *Game) damageMonster(m *Monster, dmg int) {
	if dmg <= 0 || m.Dead {
		return
	}
	m.Body -= dmg
	if m.Body > 0 {
		return
	}
	m.Body = 0
	m.Dead = true
	g.log("monster_killed", m.label(), "", "%s is slain", m.label())
	if m.Boss && m.ID == g.Dungeon.Goal.MonsterID {
		g.BossKilled = true
		g.updateGoal()
	}
}

// resolveAttackOnHero: monster (or trap/spell) attacks with n dice, hero
// blocks with white shields.
func (g *Game) resolveAttackOnHero(attacker string, h *Hero, n int) {
	att := dice.Combat(g.RNG, n)
	hits := dice.Count(att, dice.Skull)
	var def []dice.Face
	blocks := 0
	if hits > 0 {
		def = dice.Combat(g.RNG, g.DefendDice(h))
		h.Effects.DefendBonusNext = 0
		blocks = dice.Count(def, dice.WhiteShield)
	}
	dmg := max(0, hits-blocks)
	g.logDice("attack", attacker, h.Name, att, def, "%s attacks %s: %d hit(s), %d blocked", attacker, h.Name, hits, min(hits, blocks))
	g.Log[len(g.Log)-1].Amount = dmg
	g.damageHero(h, dmg, attacker)
}

// damageHero applies Body damage, handling Rock Skin and death.
func (g *Game) damageHero(h *Hero, dmg int, source string) {
	if dmg <= 0 || !h.OnBoard() {
		return
	}
	h.Body -= dmg
	if h.Effects.RockSkin {
		h.Effects.RockSkin = false
		g.log("effect_end", h.Name, "", "%s's Rock Skin crumbles", h.Name)
	}
	if h.Body > 0 {
		return
	}
	h.Body = 0
	if g.Config.Rules.AutoDrinkHealing && h.Items["potion_healing"] > 0 {
		h.Items["potion_healing"]--
		if h.Items["potion_healing"] == 0 {
			delete(h.Items, "potion_healing")
		}
		g.drinkHealing(h)
		return
	}
	g.killHero(h, fmt.Sprintf("%s has been killed by %s", h.Name, source))
}

// killHero handles death: artifacts are left on the floor if another hero is
// in the same room/corridor to pick them up, otherwise the monsters claim them.
func (g *Game) killHero(h *Hero, msg string) {
	h.Body = 0
	h.Dead = true
	g.log("hero_killed", h.Name, "", "%s", msg)
	// Everything the hero carried is dropped where he fell.
	l := Loot{Pos: h.Pos, Owner: h.Name, Artifacts: h.Artifacts, Gold: h.Gold, Items: map[string]int{}}
	for k, v := range h.Items {
		l.Items[k] += v
	}
	if h.Weapon != "" {
		l.Items[h.Weapon]++
	}
	for _, a := range h.Armour {
		l.Items[a]++
	}
	h.Artifacts, h.Gold, h.Items, h.Weapon, h.Armour = nil, 0, nil, "", nil
	if g.Dungeon.At(l.Pos).Kind == dungeon.Solid {
		// Died inside rock (Pass Through Rock): nobody can reach the body.
		for _, a := range l.Artifacts {
			if a == g.Dungeon.Goal.Artifact {
				g.ArtifactLost = true
			}
		}
		g.log("loot_lost", h.Name, "", "%s's possessions are sealed in the rock", h.Name)
	} else {
		g.Loot = append(g.Loot, l)
		p := l.Pos
		g.log("loot", h.Name, "", "%s's possessions lie on the floor", h.Name)
		g.Log[len(g.Log)-1].Pos = &p
	}
	if g.CurrentHero() == h {
		g.endTurnNow()
	}
	g.updateGoal()
}

func (g *Game) damageHeroMind(h *Hero, dmg int) {
	if dmg <= 0 || !h.OnBoard() {
		return
	}
	h.Mind = max(0, h.Mind-dmg)
	if h.Mind == 0 {
		g.log("shock", h.Name, "", "%s is in shock", h.Name)
	}
}

func (g *Game) heal(h *Hero, n int) {
	h.Body = min(h.MaxBody, h.Body+n)
}

func (g *Game) logDice(kind, actor, target string, att, def []dice.Face, format string, args ...any) {
	g.log(kind, actor, target, format, args...)
	e := &g.Log[len(g.Log)-1]
	e.Combat, e.Defend = att, def
}
