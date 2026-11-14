package rules

import (
	"errors"
	"fmt"

	"dungeonrules/dice"
	"dungeonrules/dungeon"
)

func (g *Game) rollMove(h *Hero) error {
	t := &g.Turn
	if t.Move != MoveNotStarted {
		return errors.New("movement already rolled or finished this turn")
	}
	revised := g.Config.Rules.RevisedMovement
	n, penalty := 2, 0
	if h.Shocked() {
		n = 1
	}
	for _, a := range h.Armour {
		if ad := Armour[a]; ad.MovePenalty > 0 {
			if revised {
				penalty += ad.MovePenalty
			} else {
				n = 1 // original: plate mail allows only one red die
			}
		}
	}
	if h.Effects.SwiftWind {
		n *= 2
		h.Effects.SwiftWind = false
	}
	roll := dice.Red(g.RNG, n)
	total := dice.Sum(roll)
	if revised {
		// Base movement is a guaranteed minimum; the total never exceeds 12.
		total = min(MaxMovement, max(BaseMovement, total-penalty))
	}
	t.Move = MoveInProgress
	t.MoveRoll = roll
	t.MoveLeft = total
	g.logRed("roll_move", h.Name, "", roll, "%s rolls %d for movement", h.Name, t.MoveLeft)
	return nil
}

// validatePath checks a hero path without revealing hidden information
// (hidden traps never make a path invalid; they stop it during execution).
func (g *Game) validatePath(h *Hero, path []Pos) error {
	t := &g.Turn
	if t.Move != MoveInProgress {
		return errors.New("roll for movement first (or movement is over)")
	}
	if len(path) == 0 {
		return errors.New("empty path")
	}
	if len(path) > t.MoveLeft {
		return fmt.Errorf("path of %d squares exceeds remaining movement %d", len(path), t.MoveLeft)
	}
	d := g.Dungeon
	prev := h.Pos
	for i, q := range path {
		last := i == len(path)-1
		if !g.HeroCanStep(prev, q, h.Effects.PassRock) {
			return fmt.Errorf("cannot step from %v to %v", prev, q)
		}
		if m := g.MonsterAt(q); m != nil && m.Revealed && !h.Effects.VeilOfMist {
			return fmt.Errorf("square %v is blocked by a monster", q)
		}
		if ti := g.KnownTrapAt(q); ti >= 0 && last && !g.Traps[ti].Sprung {
			return fmt.Errorf("cannot stop on the known trap at %v (jump needs a square beyond it)", q)
		}
		if last {
			if o := g.HeroAt(q); o != nil && o != h && !d.IsStairs(q) && !g.sprungPitAt(q) {
				return fmt.Errorf("square %v is occupied by %s", q, o.Name)
			}
		}
		prev = q
	}
	return nil
}

func (g *Game) moveHero(h *Hero, path []Pos) error {
	if err := g.validatePath(h, path); err != nil {
		return err
	}
	t := &g.Turn
	from := h.Pos
	trail := []Pos{from}
	defer func() {
		// Never end on another hero's square (possible when stopped short).
		for len(trail) > 1 && h.OnBoard() && h.Pos == trail[len(trail)-1] {
			if o := g.otherHeroAt(h, h.Pos); o == nil || g.Dungeon.IsStairs(h.Pos) || g.sprungPitAt(h.Pos) {
				break
			}
			trail = trail[:len(trail)-1]
			h.Pos = trail[len(trail)-1]
		}
		g.log("move", h.Name, "", "%s moves to %v", h.Name, h.Pos)
	}()
	for i := 0; i < len(path); i++ {
		q := path[i]
		if m := g.MonsterAt(q); m != nil && (!h.Effects.VeilOfMist || i == len(path)-1) {
			// A monster the heroes had not seen blocks the way: stop short.
			if !m.Revealed {
				g.revealMonster(m)
			}
			break
		}
		t.MoveLeft--
		if ti := g.KnownTrapAt(q); ti >= 0 && i < len(path)-1 {
			// Jumping a known trap: anything but a skull on one combat die.
			f := dice.RollFace(g.RNG)
			if f != dice.Skull {
				g.logDice("jump", h.Name, "", []dice.Face{f}, nil, "%s jumps over the trap at %v", h.Name, q)
				continue
			}
			g.logDice("jump_fail", h.Name, "", []dice.Face{f}, nil, "%s fails to jump the trap", h.Name)
			h.Pos = q
			g.springTrap(h, ti, prevStep(path, i, from), path, i)
			break
		}
		h.Pos = q
		h.InPit = false
		trail = append(trail, q)
		g.revealFrom(h)
		if g.sprungPitAt(q) { // voluntarily climbing into an open pit
			g.damageHero(h, 1, "pit")
			h.InPit = true
			g.log("pit", h.Name, "", "%s climbs down into the pit", h.Name)
			g.endTurnNow()
			break
		}
		if ti := g.TrapAt(q); ti >= 0 && !g.Traps[ti].Sprung {
			if g.springTrap(h, ti, prevStep(path, i, from), path, i) {
				break
			}
		}
	}
	if t.MoveLeft == 0 && t.Move == MoveInProgress {
		g.endMovement()
	}
	return nil
}

func (g *Game) otherHeroAt(h *Hero, p Pos) *Hero {
	for _, o := range g.Heroes {
		if o != h && o.OnBoard() && o.Pos == p {
			return o
		}
	}
	return nil
}

func prevStep(path []Pos, i int, from Pos) Pos {
	if i == 0 {
		return from
	}
	return path[i-1]
}

// springTrap triggers trap ti under hero h. It returns true when movement
// stops.
func (g *Game) springTrap(h *Hero, ti int, prev Pos, path []Pos, i int) bool {
	tr := g.Dungeon.Traps[ti]
	st := &g.Traps[ti]
	st.Sprung, st.Discovered = true, true
	p := tr.Pos
	switch tr.Kind {
	case dungeon.TrapPit:
		g.log("trap", h.Name, "", "%s falls into a pit!", h.Name)
		h.InPit = true
		g.damageHero(h, 1, "pit trap")
		g.endTurnNow()
		return true
	case dungeon.TrapSpear:
		f := dice.RollFace(g.RNG)
		g.logDice("trap", h.Name, "", []dice.Face{f}, nil, "A spear shoots out at %s", h.Name)
		if f == dice.Skull {
			g.damageHero(h, 1, "spear trap")
			g.endTurnNow()
			return true
		}
		return false
	case dungeon.TrapFallingBlock:
		roll := dice.Combat(g.RNG, 3)
		g.logDice("trap", h.Name, "", roll, nil, "The ceiling caves in on %s!", h.Name)
		g.damageHero(h, dice.Count(roll, dice.Skull), "falling block")
		g.Fallen[g.Dungeon.Idx(p)] = true
		// The hero ends up on a free neighbouring square.
		var fwd *Pos
		if i+1 < len(path) {
			fwd = &path[i+1]
		}
		order := []Pos{prev}
		if fwd != nil {
			forward := true
			if g.Config.Rules.RevisedFallingBlock {
				r := dice.Red(g.RNG, 1)
				forward = r[0]%2 == 0
				g.logRed("falling_block_dir", h.Name, "", r, "%s is pushed %s", h.Name, map[bool]string{true: "forward", false: "back"}[forward])
			}
			if forward {
				order = []Pos{*fwd, prev}
			} else {
				order = []Pos{prev, *fwd}
			}
		}
		for _, o := range dungeon.Dirs {
			order = append(order, p.Add(o))
		}
		for _, c := range order {
			if g.HeroCanStep(p, c, false) && !g.figureAt(c) {
				h.Pos = c
				break
			}
		}
		g.revealFrom(h)
		g.endTurnNow()
		return true
	case dungeon.TrapWandering:
		g.log("trap", h.Name, "", "Wandering monsters ambush %s!", h.Name)
		g.spawnWandering(h, 1)
		g.endMovement()
		if h.Dead {
			g.endTurnNow()
		}
		return true
	}
	return false
}

// ExitDoor is the door id used with open_door for the wooden exit door.
const ExitDoor = -1

// ExitKnown reports whether the heroes have seen the exit door.
func (g *Game) ExitKnown() bool { return g.Revealed[g.Dungeon.Idx(g.Dungeon.Exit.Pos)] }

func (g *Game) openDoor(h *Hero, id int) error {
	d := g.Dungeon
	if id == ExitDoor {
		if h.Pos != d.Exit.Pos || !g.ExitKnown() {
			return errors.New("hero must stand at the exit door")
		}
		if g.ExitOpen {
			return errors.New("exit door is already open")
		}
		g.ExitOpen = true
		g.log("exit_open", h.Name, "", "%s opens the wooden exit door", h.Name)
		return nil
	}
	if id < 0 || id >= len(d.Doors) {
		return errors.New("no such door")
	}
	dr := d.Doors[id]
	if h.Pos != dr.A && h.Pos != dr.B {
		return errors.New("hero must stand next to the door")
	}
	if !g.DoorKnown(id) {
		return errors.New("no door there")
	}
	if g.Doors[id].Open {
		return errors.New("door is already open")
	}
	g.Doors[id].Open = true
	g.log("door_open", h.Name, "", "%s opens a door", h.Name)
	for _, p := range []Pos{dr.A, dr.B} {
		if r := d.At(p).Region; r > 0 {
			g.revealRoom(r)
		}
	}
	g.revealFrom(h)
	return nil
}

// leave: through the open exit door (completes the quest when the objectives
// are achieved) or back up the stairway (retreat).
func (g *Game) leave(h *Hero) error {
	d := g.Dungeon
	switch {
	case h.Pos == d.Exit.Pos && g.ExitOpen:
		h.LeftBy = "exit"
		if d.Goal.NeedsArtifact() && h.HasArtifact(d.Goal.Artifact) {
			g.ArtifactOut = true
		}
		g.log("leave", h.Name, "", "%s leaves through the exit door", h.Name)
	case d.IsStairs(h.Pos):
		h.LeftBy = "stairs"
		g.log("leave", h.Name, "", "%s retreats up the stairway", h.Name)
	default:
		return errors.New("hero must be at the open exit door or on the stairway")
	}
	h.Escaped = true
	h.InPit = false
	g.endTurnNow()
	g.updateGoal()
	return nil
}

// pickUp takes loot from the hero's square or an adjacent square.
func (g *Game) pickUp(h *Hero) error {
	for i, l := range g.Loot {
		if l.Pos == h.Pos || (l.Pos.Adjacent(h.Pos) && g.EdgePassable(h.Pos, l.Pos)) {
			h.Artifacts = append(h.Artifacts, l.Artifacts...)
			h.Gold += l.Gold
			if h.Items == nil {
				h.Items = map[string]int{}
			}
			for k, v := range l.Items { // order irrelevant: only sums
				h.Items[k] += v
			}
			g.Loot = append(g.Loot[:i], g.Loot[i+1:]...)
			g.log("pick_up", h.Name, "", "%s picks up the possessions of %s (%d gold, artifacts %v)", h.Name, l.Owner, l.Gold, l.Artifacts)
			g.updateGoal()
			return nil
		}
	}
	return errors.New("nothing to pick up here")
}

func (g *Game) drink(h *Hero, item string) error {
	if h.Items[item] <= 0 {
		return fmt.Errorf("%s has no %s", h.Name, item)
	}
	switch item {
	case "potion_healing", "potion_strength", "potion_defense":
	default:
		return fmt.Errorf("%s cannot be drunk", item)
	}
	h.Items[item]--
	if h.Items[item] == 0 {
		delete(h.Items, item)
	}
	switch item {
	case "potion_healing":
		g.drinkHealing(h)
	case "potion_strength":
		h.Effects.AttackBonusNext += 2
		g.log("drink", h.Name, "", "%s drinks a Potion of Strength", h.Name)
	case "potion_defense":
		h.Effects.DefendBonusNext += 2
		g.log("drink", h.Name, "", "%s drinks a Potion of Defense", h.Name)
	}
	return nil
}

func (g *Game) drinkHealing(h *Hero) {
	r := dice.Red(g.RNG, 1)
	g.heal(h, r[0])
	g.logRed("drink", h.Name, "", r, "%s drinks a Potion of Healing (+%d Body)", h.Name, r[0])
}

func (g *Game) passItem(h *Hero, to int, item string) error {
	o := g.HeroByID(to)
	if o == nil || o == h || !o.OnBoard() {
		return errors.New("invalid recipient")
	}
	if !h.Pos.Adjacent(o.Pos) {
		return errors.New("heroes must be adjacent")
	}
	for _, x := range []*Hero{h, o} {
		for _, dir := range dungeon.Dirs {
			if m := g.MonsterAt(x.Pos.Add(dir)); m != nil && m.Revealed {
				return errors.New("cannot pass items next to a monster")
			}
		}
	}
	if h.Items[item] <= 0 {
		return fmt.Errorf("%s has no %s", h.Name, item)
	}
	h.Items[item]--
	if h.Items[item] == 0 {
		delete(h.Items, item)
	}
	if o.Items == nil {
		o.Items = map[string]int{}
	}
	o.Items[item]++
	g.log("pass_item", h.Name, o.Name, "%s passes %s to %s", h.Name, item, o.Name)
	return nil
}
