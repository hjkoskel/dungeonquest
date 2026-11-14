package rules

import "dungeonrules/dungeon"

// revealRadius bounds line-of-sight scans (squares).
const revealRadius = 16

// HeroAt returns the hero standing on p (on board) or nil.
func (g *Game) HeroAt(p Pos) *Hero {
	for _, h := range g.Heroes {
		if h.OnBoard() && h.Pos == p {
			return h
		}
	}
	return nil
}

// MonsterAt returns the living monster on p or nil.
func (g *Game) MonsterAt(p Pos) *Monster {
	for _, m := range g.Monsters {
		if !m.Dead && m.Pos == p {
			return m
		}
	}
	return nil
}

func (g *Game) figureAt(p Pos) bool { return g.HeroAt(p) != nil || g.MonsterAt(p) != nil }

// ChestAt returns the chest index on p or -1.
func (g *Game) ChestAt(p Pos) int {
	for i, c := range g.Dungeon.Chests {
		if c.Pos == p {
			return i
		}
	}
	return -1
}

// TrapAt returns the index of an active (not sprung, not disarmed) trap on p,
// or a sprung pit, or -1.
func (g *Game) TrapAt(p Pos) int {
	for i, t := range g.Dungeon.Traps {
		if t.Pos != p {
			continue
		}
		st := g.Traps[i]
		if st.Disarmed {
			return -1
		}
		if st.Sprung && t.Kind != dungeon.TrapPit {
			return -1
		}
		return i
	}
	return -1
}

// KnownTrapAt returns a trap on p the heroes know about (discovered and
// unsprung, or any sprung pit), or -1.
func (g *Game) KnownTrapAt(p Pos) int {
	i := g.TrapAt(p)
	if i < 0 {
		return -1
	}
	if g.Traps[i].Discovered || g.Traps[i].Sprung {
		return i
	}
	return -1
}

func (g *Game) sprungPitAt(p Pos) bool {
	i := g.TrapAt(p)
	return i >= 0 && g.Traps[i].Sprung && g.Dungeon.Traps[i].Kind == dungeon.TrapPit
}

// SquareBlocked reports furniture or fallen rock on p.
func (g *Game) SquareBlocked(p Pos) bool {
	d := g.Dungeon
	if !d.In(p) {
		return true
	}
	return g.Fallen[d.Idx(p)] || g.ChestAt(p) >= 0
}

// DoorKnown reports whether the heroes can see/use door i.
func (g *Game) DoorKnown(i int) bool {
	dr := g.Dungeon.Doors[i]
	if dr.Kind == dungeon.DoorSecret {
		return g.Doors[i].Discovered
	}
	return g.Revealed[g.Dungeon.Idx(dr.A)] || g.Revealed[g.Dungeon.Idx(dr.B)]
}

// EdgePassable reports whether a figure can cross the edge p-q given the
// current door states (walls, closed doors and rock block).
func (g *Game) EdgePassable(p, q Pos) bool {
	k, di := g.Dungeon.Edge(p, q)
	switch k {
	case dungeon.EdgeOpen:
		return true
	case dungeon.EdgeDoor:
		return g.Doors[di].Open
	}
	return false
}

// HeroCanStep reports whether a hero may step from p to q, ignoring figures
// and traps. passRock allows walking through walls and rock.
func (g *Game) HeroCanStep(p, q Pos, passRock bool) bool {
	d := g.Dungeon
	if !d.In(q) || !p.Adjacent(q) {
		return false
	}
	if passRock {
		return g.ChestAt(q) < 0
	}
	return g.EdgePassable(p, q) && !g.SquareBlocked(q)
}

func (g *Game) monsterCanStep(p, q Pos) bool {
	return g.EdgePassable(p, q) && !g.SquareBlocked(q) && !g.sprungPitAt(q)
}

func (g *Game) sightEdgeClear(p, q Pos) bool {
	if !g.EdgePassable(p, q) {
		return false
	}
	return !g.Fallen[g.Dungeon.Idx(q)]
}

// LOS reports whether b is visible from a: a straight line between square
// centres must not cross a wall, closed door, rock or another figure. Lines
// passing exactly through a corner are visible if either side is open
// ("even if the line just touches a corner"). Integer arithmetic only.
func (g *Game) LOS(a, b Pos) bool {
	if a == b {
		return true
	}
	nx, ny := iabs(b.X-a.X), iabs(b.Y-a.Y)
	sx, sy := sign(b.X-a.X), sign(b.Y-a.Y)
	p := a
	ix, iy := 0, 0
	for ix < nx || iy < ny {
		dec := (1+2*ix)*ny - (1+2*iy)*nx
		var q Pos
		switch {
		case dec == 0:
			q = Pos{X: p.X + sx, Y: p.Y + sy}
			h := Pos{X: p.X + sx, Y: p.Y}
			v := Pos{X: p.X, Y: p.Y + sy}
			okH := g.sightEdgeClear(p, h) && g.sightEdgeClear(h, q)
			okV := g.sightEdgeClear(p, v) && g.sightEdgeClear(v, q)
			if !okH && !okV {
				return false
			}
			ix++
			iy++
		case dec < 0:
			q = Pos{X: p.X + sx, Y: p.Y}
			if !g.sightEdgeClear(p, q) {
				return false
			}
			ix++
		default:
			q = Pos{X: p.X, Y: p.Y + sy}
			if !g.sightEdgeClear(p, q) {
				return false
			}
			iy++
		}
		p = q
		if p != b && g.figureAt(p) {
			return false
		}
	}
	return true
}

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func sign(x int) int {
	switch {
	case x > 0:
		return 1
	case x < 0:
		return -1
	}
	return 0
}

// revealRoom places a room's contents on the board (Zargon's job when a door
// is opened or a hero enters).
func (g *Game) revealRoom(room int) {
	rm := g.Dungeon.Room(room)
	if rm == nil {
		return
	}
	for _, p := range rm.Squares {
		g.Revealed[g.Dungeon.Idx(p)] = true
	}
	for _, m := range g.Monsters {
		if !m.Dead && !m.Revealed && g.Dungeon.At(m.Pos).Region == room {
			g.revealMonster(m)
		}
	}
}

func (g *Game) revealMonster(m *Monster) {
	m.Revealed = true
	p := m.Pos
	g.log("monster_revealed", m.label(), "", "A %s appears", m.Type)
	g.Log[len(g.Log)-1].Pos = &p
}

// revealFrom updates what the heroes know after h moved or opened a door.
func (g *Game) revealFrom(h *Hero) {
	if !h.OnBoard() {
		return
	}
	d := g.Dungeon
	if r := d.At(h.Pos).Region; r > 0 {
		g.revealRoom(r)
	}
	for y := h.Pos.Y - revealRadius; y <= h.Pos.Y+revealRadius; y++ {
		for x := h.Pos.X - revealRadius; x <= h.Pos.X+revealRadius; x++ {
			p := Pos{X: x, Y: y}
			if !d.In(p) || d.At(p).Kind == dungeon.Solid {
				continue
			}
			i := d.Idx(p)
			m := g.MonsterAt(p)
			if g.Revealed[i] && (m == nil || m.Revealed) {
				continue
			}
			if g.LOS(h.Pos, p) {
				g.Revealed[i] = true
				if m != nil && !m.Revealed {
					g.revealMonster(m)
				}
			}
		}
	}
}

// revealMonsterIfSeen is called after monsters move.
func (g *Game) revealMonsterIfSeen(m *Monster) {
	if m.Revealed || m.Dead {
		return
	}
	for _, h := range g.Heroes {
		if h.OnBoard() && g.LOS(h.Pos, m.Pos) {
			g.revealMonster(m)
			return
		}
	}
}

// VisibleMonsters lists revealed living monsters in h's line of sight.
func (g *Game) VisibleMonsters(h *Hero) []*Monster {
	var out []*Monster
	for _, m := range g.Monsters {
		if !m.Dead && m.Revealed && g.LOS(h.Pos, m.Pos) {
			out = append(out, m)
		}
	}
	return out
}

// FindPath runs a BFS from 'from' and returns the shortest path (excluding
// 'from') to the first square satisfying goal, or nil. step decides which
// moves are allowed. Neighbours are explored in N, E, S, W order, so the
// result is deterministic.
func (g *Game) FindPath(from Pos, goal func(Pos) bool, step func(p, q Pos) bool) []Pos {
	d := g.Dungeon
	if goal(from) {
		return []Pos{}
	}
	prev := make([]int, len(d.Squares))
	for i := range prev {
		prev[i] = -2
	}
	prev[d.Idx(from)] = -1
	queue := []Pos{from}
	for qi := 0; qi < len(queue); qi++ {
		p := queue[qi]
		for _, o := range dungeon.Dirs {
			q := p.Add(o)
			if !d.In(q) || prev[d.Idx(q)] != -2 || !step(p, q) {
				continue
			}
			prev[d.Idx(q)] = d.Idx(p)
			if goal(q) {
				var path []Pos
				for c := d.Idx(q); c != d.Idx(from); c = prev[c] {
					path = append(path, d.PosOf(c))
				}
				for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
					path[i], path[j] = path[j], path[i]
				}
				return path
			}
			queue = append(queue, q)
		}
	}
	return nil
}

// emptySquaresNear returns up to n free squares closest to p (BFS through
// passable edges), used to place wandering monsters.
func (g *Game) emptySquaresNear(p Pos, n int) []Pos {
	d := g.Dungeon
	seen := make([]bool, len(d.Squares))
	seen[d.Idx(p)] = true
	queue := []Pos{p}
	var out []Pos
	for qi := 0; qi < len(queue) && len(out) < n; qi++ {
		c := queue[qi]
		for _, o := range dungeon.Dirs {
			q := c.Add(o)
			if !d.In(q) || seen[d.Idx(q)] || !g.EdgePassable(c, q) || g.SquareBlocked(q) {
				continue
			}
			seen[d.Idx(q)] = true
			queue = append(queue, q)
			if !g.figureAt(q) && g.TrapAt(q) < 0 && !d.IsStairs(q) && len(out) < n {
				out = append(out, q)
			}
		}
	}
	return out
}
