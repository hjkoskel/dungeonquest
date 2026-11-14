package rules

import (
	"errors"

	"dungeonrules/dice"
)

// rest (Revised Rules, Action 7, extended): with no enemy in sight the
// resting hero and every hero he can see settle down to rest.
//
//  1. Resting takes time and makes noise: every monster that can reach the
//     group within RuleSet.RestHearing walking squares (closed doors stop it)
//     may move up to its full Move toward the group, and monsters next to a
//     resting hero may make a surprise attack; any surprise attack ruins the
//     rest. With the AI Zargon this is resolved at once (every listener
//     closes in). With a human Zargon the game enters PhaseRest and Zargon
//     moves/attacks with the listeners himself, then sends end_rest.
//  2. If not surprised, each resting hero rolls one combat die. If nobody
//     rolls a black shield they all recover Body and Mind fully; else one
//     wandering monster per black shield ambushes the resting hero.
func (g *Game) rest(h *Hero) error {
	if !g.Config.Rules.Rest {
		return errors.New("resting is not enabled")
	}
	if g.anyMonsterInSight() {
		return errors.New("cannot rest while enemies are in sight")
	}
	g.useAction()
	rs := &RestState{Hero: h.ID, Group: []int{h.ID}}
	for _, o := range g.Heroes {
		if o != h && o.OnBoard() && g.LOS(h.Pos, o.Pos) {
			rs.Group = append(rs.Group, o.ID)
		}
	}
	g.log("rest", h.Name, "", "%s rests with %d companion(s)", h.Name, len(rs.Group)-1)
	listeners := g.restListeners(rs.Group)
	for _, l := range listeners {
		rs.Listeners = append(rs.Listeners, l.m.ID)
	}
	if g.Config.HumanZargon && len(listeners) > 0 {
		for _, l := range listeners {
			l.m.Moved, l.m.Acted = false, false
		}
		g.Rest = rs
		g.Phase = PhaseRest
		g.log("rest_window", "Zargon", "", "Zargon: %d monster(s) hear the resting heroes", len(listeners))
		return nil
	}
	// AI Zargon: every listener closes in and attacks if it can.
	for _, l := range listeners {
		m := l.m
		if !g.restGroupOnBoard(rs) {
			break
		}
		path := l.path
		if len(path) > m.Move {
			path = path[:m.Move]
		}
		for len(path) > 0 {
			if o := g.MonsterAt(path[len(path)-1]); o == nil || o == m {
				break
			}
			path = path[:len(path)-1]
		}
		if len(path) > 0 {
			m.Pos = path[len(path)-1]
			g.log("monster_move", m.label(), "", "%s creeps toward the resting heroes", m.label())
			g.revealMonsterIfSeen(m)
		}
		for _, id := range rs.Group {
			if x := g.HeroByID(id); g.MonsterCanAttack(m, x) {
				if !m.Revealed {
					g.revealMonster(m)
				}
				rs.Surprised = true
				g.resolveAttackOnHero(m.label()+" (surprise)", x, g.monsterAttackDice(m))
				break
			}
		}
	}
	g.finishRest(rs)
	return nil
}

type listener struct {
	m    *Monster
	path []Pos // shortest path to a square next to a resting hero
}

// restListeners returns the monsters (id order) within hearing range.
func (g *Game) restListeners(group []int) []listener {
	hearing := g.Config.Rules.RestHearing
	if hearing <= 0 {
		return nil
	}
	var out []listener
	for _, m := range g.Monsters {
		if m.Dead || m.Effects.Asleep {
			continue
		}
		goal := func(p Pos) bool {
			if o := g.MonsterAt(p); o != nil && o != m {
				return false
			}
			for _, id := range group {
				x := g.HeroByID(id)
				if x.OnBoard() && p.Adjacent(x.Pos) && g.EdgePassable(p, x.Pos) {
					return true
				}
			}
			return false
		}
		step := func(p, q Pos) bool { return g.monsterCanStep(p, q) && g.HeroAt(q) == nil }
		if path := g.FindPath(m.Pos, goal, step); path != nil && len(path) <= hearing {
			out = append(out, listener{m: m, path: path})
		}
	}
	return out
}

func (g *Game) restGroupOnBoard(rs *RestState) bool {
	for _, id := range rs.Group {
		if g.HeroByID(id).OnBoard() {
			return true
		}
	}
	return false
}

// applyRestWindow handles human Zargon actions while heroes rest.
func (g *Game) applyRestWindow(a Action) error {
	rs := g.Rest
	switch a.Type {
	case ActEndRest:
		g.log("end_rest", "Zargon", "", "Zargon lets the heroes rest")
		g.finishRest(rs)
		return nil
	case ActMonsterMove, ActMonsterAttack:
	default:
		return ErrWrongPhase
	}
	m := g.MonsterByID(a.Actor)
	if m == nil || m.Dead || !containsInt(rs.Listeners, a.Actor) {
		return errors.New("that monster does not hear the resting heroes")
	}
	if a.Type == ActMonsterMove {
		return g.monsterMove(m, a.Path)
	}
	if !containsInt(rs.Group, a.Target) {
		return errors.New("surprise attacks only hit resting heroes")
	}
	if err := g.monsterAttack(m, a.Target); err != nil {
		return err
	}
	rs.Surprised = true
	return nil
}

// finishRest rolls the rest dice unless the party was surprised.
func (g *Game) finishRest(rs *RestState) {
	g.Rest = nil
	if g.Phase == PhaseRest {
		g.Phase = PhaseHeroes
	}
	for _, id := range rs.Listeners { // rest movement does not use up Zargon's turn
		m := g.MonsterByID(id)
		m.Moved, m.Acted = false, false
	}
	h := g.HeroByID(rs.Hero)
	if rs.Surprised {
		g.log("rest_fail", h.Name, "", "Monsters surprise the resting party!")
		return
	}
	var group []*Hero
	for _, id := range rs.Group {
		if x := g.HeroByID(id); x.OnBoard() {
			group = append(group, x)
		}
	}
	if len(group) == 0 {
		return
	}
	roll := dice.Combat(g.RNG, len(group))
	black := dice.Count(roll, dice.BlackShield)
	g.logDice("rest_roll", h.Name, "", roll, nil, "Rest roll")
	if black == 0 {
		for _, o := range group {
			o.Body, o.Mind = o.MaxBody, o.MaxMind
		}
		g.log("rest_ok", h.Name, "", "The party rests undisturbed and recovers")
		return
	}
	g.log("rest_fail", h.Name, "", "The rest is interrupted!")
	if h.OnBoard() {
		g.spawnWandering(h, black)
	}
}

// brace (Revised Combat Rules): sacrifice the action for one extra defend die
// until the start of the hero's next turn.
func (g *Game) brace(h *Hero) error {
	if !g.Config.Rules.Brace {
		return errors.New("bracing is not enabled")
	}
	g.useAction()
	h.Effects.Brace = true
	g.log("defend", h.Name, "", "%s braces for attacks (+1 defend die)", h.Name)
	return nil
}
