package rules

import (
	"errors"

	"dungeonrules/dice"
	"dungeonrules/dungeon"
)

// monstersInSight reports whether any revealed monster is visible to h.
func (g *Game) monstersInSight(h *Hero) bool { return len(g.VisibleMonsters(h)) > 0 }

// searchScope returns the squares a search from h covers: the whole room, or
// in a corridor every corridor square in line of sight.
func (g *Game) searchScope(h *Hero) []Pos {
	d := g.Dungeon
	if r := d.At(h.Pos).Region; r > 0 {
		return d.Room(r).Squares
	}
	var out []Pos
	for y := h.Pos.Y - revealRadius; y <= h.Pos.Y+revealRadius; y++ {
		for x := h.Pos.X - revealRadius; x <= h.Pos.X+revealRadius; x++ {
			p := Pos{X: x, Y: y}
			if d.In(p) && d.At(p).Kind == dungeon.Corridor && g.LOS(h.Pos, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func (g *Game) searchTreasure(h *Hero) error {
	d := g.Dungeon
	room := d.At(h.Pos).Region
	if room <= 0 || h.InPit {
		return errors.New("treasure can only be searched for in rooms")
	}
	for _, m := range g.Monsters {
		if !m.Dead && d.At(m.Pos).Region == room {
			return errors.New("the room is not clear of monsters")
		}
	}
	if containsInt(h.Searched, room) {
		return errors.New("already searched this room for treasure")
	}
	g.useAction()

	// Unknown chest traps are sprung by searching before searching for traps.
	for i, c := range d.Chests {
		st := &g.Chests[i]
		if c.Room == room && c.Trap != "" && !st.TrapGone && !st.TrapDiscovered {
			st.TrapGone = true
			g.log("chest_trap", h.Name, "", "A poison needle in the chest pricks %s!", h.Name)
			g.damageHero(h, c.Damage, "chest trap")
			g.endTurnNow()
			return nil
		}
	}
	h.Searched = append(h.Searched, room)
	// Special treasure: the quest artifact, found by the first searcher.
	goal := d.Goal
	if goal.NeedsArtifact() && room == goal.Room && !g.ArtifactFound {
		g.ArtifactFound = true
		h.Artifacts = append(h.Artifacts, goal.Artifact)
		g.log("artifact", h.Name, "", "%s finds the %s!", h.Name, goal.Artifact)
		g.updateGoal()
		return nil
	}
	found := false
	for i, c := range d.Chests {
		st := &g.Chests[i]
		if c.Room != room || st.Looted || (c.Trap != "" && !st.TrapGone) {
			continue
		}
		st.Looted = true
		h.Gold += c.Gold
		g.log("treasure", h.Name, "", "%s opens a chest and finds %d gold coins", h.Name, c.Gold)
		g.Log[len(g.Log)-1].Amount = c.Gold
		found = true
	}
	if found {
		return nil
	}
	g.drawTreasure(h)
	return nil
}

// drawTreasure draws a uniformly random card: equivalent to shuffling the
// deck before every draw as the rules require.
func (g *Game) drawTreasure(h *Hero) {
	if len(g.Deck) == 0 {
		g.log("treasure", h.Name, "", "%s finds nothing", h.Name)
		return
	}
	k := g.RNG.IntN(len(g.Deck))
	id := g.Deck[k]
	c := TreasureDeck[id]
	if c.Valuable() {
		g.Deck = append(g.Deck[:k], g.Deck[k+1:]...)
		g.Removed = append(g.Removed, id)
	}
	switch c.Kind {
	case CardGold:
		h.Gold += c.Amount
		g.log("treasure", h.Name, "", "%s finds %d gold coins", h.Name, c.Amount)
		g.Log[len(g.Log)-1].Amount = c.Amount
	case CardPotion:
		if h.Items == nil {
			h.Items = map[string]int{}
		}
		h.Items[c.Item]++
		g.log("treasure", h.Name, "", "%s finds a %s", h.Name, c.Item)
	case CardWandering:
		g.log("treasure", h.Name, "", "A wandering monster surprises %s!", h.Name)
		g.spawnWandering(h, 1)
	case CardHazard:
		f := dice.RollFace(g.RNG)
		g.logDice("hazard", h.Name, "", []dice.Face{f}, nil, "Hazard! An arrow flies at %s", h.Name)
		if f == dice.Skull {
			g.damageHero(h, c.Amount, "hazard")
		}
	case CardPoison:
		f := dice.RollFace(g.RNG)
		g.logDice("poison", h.Name, "", []dice.Face{f}, nil, "Poison! %s touches a poisoned object", h.Name)
		if f == dice.Skull {
			g.damageHero(h, c.Amount, "poison")
		}
	case CardMagicTrap:
		room := g.Dungeon.At(h.Pos).Region
		if !containsInt(g.Fireburst, room) {
			g.Fireburst = append(g.Fireburst, room)
		}
		g.log("fireburst", h.Name, "", "Magical trap! A fireburst glows in the room and will explode at Zargon's turn")
	default:
		g.log("treasure", h.Name, "", "%s finds nothing", h.Name)
	}
}

// spawnWandering places n wandering monsters next to h; each attacks at once.
func (g *Game) spawnWandering(h *Hero, n int) {
	def, ok := MonsterDefs[g.Dungeon.Wandering]
	if !ok {
		return
	}
	for _, p := range g.emptySquaresNear(h.Pos, n) {
		m := newMonster(len(g.Monsters), def, p, false)
		g.Monsters = append(g.Monsters, m)
		g.revealMonster(m)
		if h.OnBoard() && p.Adjacent(h.Pos) {
			g.resolveAttackOnHero(m.label(), h, g.monsterAttackDice(m))
		}
	}
}

func (g *Game) explodeFirebursts() {
	if len(g.Fireburst) == 0 {
		return
	}
	d := g.Dungeon
	for _, room := range g.Fireburst {
		g.log("fireburst", "Fireburst", "", "The fireburst explodes!")
		for _, h := range g.Heroes {
			if h.OnBoard() && d.At(h.Pos).Region == room {
				g.resolveAttackOnHero("Fireburst", h, 3)
			}
		}
		for _, m := range g.Monsters {
			if !m.Dead && d.At(m.Pos).Region == room {
				g.resolveAttackOnMonster("Fireburst", m, 3)
			}
		}
	}
	g.Fireburst = nil
	g.checkOutcome()
}

func (g *Game) searchSecret(h *Hero) error {
	if g.monstersInSight(h) {
		return errors.New("cannot search while monsters are in sight")
	}
	g.useAction()
	scope := map[Pos]bool{}
	for _, p := range g.searchScope(h) {
		scope[p] = true
	}
	found := 0
	for i, dr := range g.Dungeon.Doors {
		if dr.Kind != dungeon.DoorSecret || g.Doors[i].Discovered {
			continue
		}
		if scope[dr.A] || scope[dr.B] {
			g.Doors[i].Discovered = true
			found++
			p := dr.A
			g.log("secret_door", h.Name, "", "%s finds a secret door", h.Name)
			g.Log[len(g.Log)-1].Pos = &p
		}
	}
	if found == 0 {
		g.log("search", h.Name, "", "%s finds no secret doors", h.Name)
	}
	return nil
}

func (g *Game) searchTraps(h *Hero) error {
	if g.monstersInSight(h) {
		return errors.New("cannot search while monsters are in sight")
	}
	g.useAction()
	d := g.Dungeon
	scope := map[Pos]bool{}
	for _, p := range g.searchScope(h) {
		scope[p] = true
	}
	found := 0
	for i, t := range d.Traps {
		st := &g.Traps[i]
		if !t.Detectable || st.Discovered || st.Sprung || st.Disarmed || !scope[t.Pos] {
			continue
		}
		st.Discovered = true
		found++
		p := t.Pos
		g.log("trap_found", h.Name, "", "%s finds a %s trap", h.Name, t.Kind)
		g.Log[len(g.Log)-1].Pos = &p
	}
	room := d.At(h.Pos).Region
	for i, c := range d.Chests {
		st := &g.Chests[i]
		if room > 0 && c.Room == room && c.Trap != "" && !st.TrapGone && !st.TrapDiscovered {
			st.TrapDiscovered = true
			found++
			p := c.Pos
			g.log("trap_found", h.Name, "", "%s notices the chest looks dangerous", h.Name)
			g.Log[len(g.Log)-1].Pos = &p
		}
	}
	if found == 0 {
		g.log("search", h.Name, "", "%s finds no traps", h.Name)
	}
	return nil
}

// CanDisarm reports whether h has the means to disarm traps.
func (g *Game) CanDisarm(h *Hero) bool {
	return Classes[h.Class].Disarm || h.Items["toolkit"] > 0
}

func (g *Game) disarm(h *Hero, id int, chest bool) error {
	if !g.CanDisarm(h) {
		return errors.New("needs a tool kit (or be the Dwarf)")
	}
	d := g.Dungeon
	fail := dice.Skull // tool kit
	if Classes[h.Class].Disarm {
		fail = dice.BlackShield
	}
	if chest {
		if id < 0 || id >= len(d.Chests) {
			return errors.New("no such chest")
		}
		c, st := d.Chests[id], &g.Chests[id]
		if c.Trap == "" || st.TrapGone || !st.TrapDiscovered {
			return errors.New("no known trap on that chest")
		}
		if !h.Pos.Adjacent(c.Pos) {
			return errors.New("must stand next to the chest")
		}
		g.useAction()
		f := dice.RollFace(g.RNG)
		st.TrapGone = true
		if f == fail {
			g.logDice("disarm_fail", h.Name, "", []dice.Face{f}, nil, "%s springs the chest trap", h.Name)
			g.damageHero(h, c.Damage, "chest trap")
		} else {
			g.logDice("disarm", h.Name, "", []dice.Face{f}, nil, "%s disarms the chest trap", h.Name)
		}
		return nil
	}
	if id < 0 || id >= len(d.Traps) {
		return errors.New("no such trap")
	}
	t, st := d.Traps[id], &g.Traps[id]
	if !st.Discovered || st.Sprung || st.Disarmed {
		return errors.New("no known unsprung trap there")
	}
	if !h.Pos.Adjacent(t.Pos) || !g.HeroCanStep(h.Pos, t.Pos, false) || g.figureAt(t.Pos) {
		return errors.New("must stand next to the trap with a free path onto it")
	}
	g.useAction()
	from := h.Pos
	h.Pos = t.Pos
	h.InPit = false
	f := dice.RollFace(g.RNG)
	if f == fail {
		g.logDice("disarm_fail", h.Name, "", []dice.Face{f}, nil, "%s fails to disarm the trap", h.Name)
		g.springTrap(h, id, from, nil, 0)
	} else {
		st.Disarmed = true
		g.logDice("disarm", h.Name, "", []dice.Face{f}, nil, "%s disarms the %s trap", h.Name, t.Kind)
	}
	g.revealFrom(h)
	return nil
}
