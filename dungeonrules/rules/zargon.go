package rules

import (
	"errors"
	"fmt"
)

func (g *Game) applyZargon(a Action) error {
	if g.Phase == PhaseRest {
		return g.applyRestWindow(a)
	}
	if g.Phase != PhaseZargon || a.Type == ActEndRest {
		return ErrWrongPhase
	}
	if a.Type == ActEndZargonTurn {
		g.log("end_zargon_turn", "Zargon", "", "Zargon ends the turn")
		g.endZargonTurn()
		return nil
	}
	m := g.MonsterByID(a.Actor)
	if m == nil || m.Dead {
		return errors.New("no such monster")
	}
	if m.Disabled {
		return errors.New("monster cannot act this turn")
	}
	switch a.Type {
	case ActMonsterMove:
		return g.monsterMove(m, a.Path)
	case ActMonsterAttack:
		return g.monsterAttack(m, a.Target)
	}
	return fmt.Errorf("unknown action %q", a.Type)
}

func (g *Game) monsterMove(m *Monster, path []Pos) error {
	if m.Moved {
		return errors.New("monster already moved")
	}
	limit := m.MoveLeft
	if g.Phase == PhaseRest {
		limit = m.Move // monsters creeping toward a resting party use full Move
	}
	if len(path) == 0 || len(path) > limit {
		return fmt.Errorf("path length must be 1..%d", limit)
	}
	prev := m.Pos
	for i, q := range path {
		if !prev.Adjacent(q) || !g.monsterCanStep(prev, q) {
			return fmt.Errorf("monster cannot step from %v to %v", prev, q)
		}
		if g.HeroAt(q) != nil {
			return errors.New("monsters cannot pass heroes")
		}
		if i == len(path)-1 {
			if o := g.MonsterAt(q); o != nil && o != m {
				return errors.New("destination occupied")
			}
		}
		prev = q
	}
	m.Pos = path[len(path)-1]
	m.Moved = true
	g.log("monster_move", m.label(), "", "%s moves to %v", m.label(), m.Pos)
	g.revealMonsterIfSeen(m)
	return nil
}

// MonsterCanAttack reports whether m can attack h (orthogonally adjacent with
// no wall or closed door between).
func (g *Game) MonsterCanAttack(m *Monster, h *Hero) bool {
	return h != nil && h.OnBoard() && !m.Dead && m.Pos.Adjacent(h.Pos) && g.EdgePassable(m.Pos, h.Pos)
}

func (g *Game) monsterAttack(m *Monster, target int) error {
	if m.Acted {
		return errors.New("monster already acted")
	}
	h := g.HeroByID(target)
	if !g.MonsterCanAttack(m, h) {
		return errors.New("hero not in reach")
	}
	m.Acted = true
	g.resolveAttackOnHero(m.label(), h, g.monsterAttackDice(m))
	return nil
}

// PlayZargonTurn is the built-in Zargon AI: every revealed monster that can
// see a hero moves toward the nearest one and attacks the weakest adjacent
// hero. It issues ordinary actions through Apply, so the turn is part of the
// replayable history. Deterministic: monsters act in id order.
func (g *Game) PlayZargonTurn() error {
	if g.Phase != PhaseZargon {
		return ErrWrongPhase
	}
	for _, m := range g.Monsters {
		if g.Phase != PhaseZargon {
			return nil // all heroes dead
		}
		if m.Dead || !m.Revealed || m.Disabled {
			continue
		}
		var visible []*Hero
		for _, h := range g.Heroes {
			if h.OnBoard() && g.LOS(m.Pos, h.Pos) {
				visible = append(visible, h)
			}
		}
		if len(visible) == 0 {
			continue
		}
		if h := g.weakestAdjacent(m); h != nil {
			if _, err := g.Apply(Action{Type: ActMonsterAttack, Actor: m.ID, Target: h.ID}); err != nil {
				return err
			}
			continue
		}
		if path := g.monsterPathToward(m, visible); len(path) > 0 {
			if _, err := g.Apply(Action{Type: ActMonsterMove, Actor: m.ID, Path: path}); err != nil {
				return err
			}
		}
		if h := g.weakestAdjacent(m); h != nil {
			if _, err := g.Apply(Action{Type: ActMonsterAttack, Actor: m.ID, Target: h.ID}); err != nil {
				return err
			}
		}
	}
	if g.Phase != PhaseZargon {
		return nil
	}
	_, err := g.Apply(Action{Type: ActEndZargonTurn})
	return err
}

func (g *Game) weakestAdjacent(m *Monster) *Hero {
	var best *Hero
	for _, h := range g.Heroes {
		if g.MonsterCanAttack(m, h) && (best == nil || h.Body < best.Body) {
			best = h
		}
	}
	return best
}

func (g *Game) monsterPathToward(m *Monster, targets []*Hero) []Pos {
	goal := func(p Pos) bool {
		if o := g.MonsterAt(p); o != nil && o != m {
			return false
		}
		for _, h := range targets {
			if p.Adjacent(h.Pos) && g.EdgePassable(p, h.Pos) {
				return true
			}
		}
		return false
	}
	step := func(p, q Pos) bool { return g.monsterCanStep(p, q) && g.HeroAt(q) == nil }
	path := g.FindPath(m.Pos, goal, step)
	if len(path) > m.MoveLeft {
		path = path[:m.MoveLeft]
	}
	for len(path) > 0 {
		if o := g.MonsterAt(path[len(path)-1]); o == nil || o == m {
			break
		}
		path = path[:len(path)-1]
	}
	return path
}
