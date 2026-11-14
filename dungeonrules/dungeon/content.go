package dungeon

import (
	"errors"

	"dungeonrules/rng"
)

type weighted struct {
	Name   string
	Weight int
}

// Monster pools by difficulty (index = difficulty-1, last entry is reused).
// Names must match rules.MonsterDefs.
var monsterPools = [][]weighted{
	{{"Goblin", 6}, {"Orc", 5}, {"Skeleton", 3}, {"Zombie", 2}, {"Fimir", 1}},
	{{"Goblin", 3}, {"Orc", 5}, {"Skeleton", 3}, {"Zombie", 3}, {"Fimir", 3}, {"Mummy", 2}, {"Chaos Warrior", 1}},
	{{"Orc", 3}, {"Skeleton", 2}, {"Zombie", 2}, {"Fimir", 4}, {"Mummy", 3}, {"Chaos Warrior", 3}},
}

var bossByDifficulty = []string{"Chaos Warrior", "Gargoyle", "Gargoyle"}
var wanderingByDifficulty = []string{"Goblin", "Orc", "Fimir"}

// Artifacts that can be the object of an artifact quest (names from the
// booklet's artifact list).
var questArtifacts = []string{
	"Talisman of Lore", "Spirit Blade", "Borin's Armor", "Wizard's Staff",
	"Elven Bracers", "Orc's Bane", "Ring of Return", "Amulet of the North",
}

var goalKinds = []string{GoalKillBoss, GoalArtifact, GoalBoth}

var trapKinds = []weighted{
	{string(TrapPit), 5}, {string(TrapSpear), 4}, {string(TrapFallingBlock), 2}, {string(TrapWandering), 1},
}

func byDifficulty[T any](xs []T, diff int) T {
	i := diff - 1
	if i < 0 {
		i = 0
	}
	if i >= len(xs) {
		i = len(xs) - 1
	}
	return xs[i]
}

func pickWeighted(r *rng.Rand, xs []weighted) string {
	ws := make([]int, len(xs))
	for i, x := range xs {
		ws[i] = x.Weight
	}
	return xs[r.Weighted(ws)].Name
}

// placeContent puts stairs, the quest goal, chests, traps, monsters and secret
// doors into the layout. All choices come from r and iterate in fixed order.
func (d *Dungeon) placeContent(r *rng.Rand) error {
	cfg := d.Config
	n := len(d.Squares)
	occupied := make([]bool, n) // stairs, monsters, traps, chests
	blocked := make([]bool, n)  // chests and falling blocks (impassable)
	isBlocked := func(p Pos) bool { return blocked[d.Idx(p)] }
	reachAll := func() bool {
		dist := d.Distances(d.Stairs, isBlocked)
		for i, s := range d.Squares {
			if s.Kind != Solid && !blocked[i] && dist[i] < 0 {
				return false
			}
		}
		return true
	}

	// --- Start room and 2x2 stairway.
	d.StartRoom = 1 + r.IntN(len(d.Rooms))
	start := d.Room(d.StartRoom)
	var stairCands []Pos
	inStart := func(p Pos) bool { return d.At(p).Region == d.StartRoom }
	for _, p := range start.Squares {
		if inStart(p.Add(Pos{1, 0})) && inStart(p.Add(Pos{0, 1})) && inStart(p.Add(Pos{1, 1})) {
			stairCands = append(stairCands, p)
		}
	}
	if len(stairCands) == 0 {
		return errors.New("dungeon: start room too small for stairs")
	}
	s0 := stairCands[r.IntN(len(stairCands))]
	d.Stairs = []Pos{s0, s0.Add(Pos{1, 0}), s0.Add(Pos{0, 1}), s0.Add(Pos{1, 1})}
	for _, p := range d.Stairs {
		occupied[d.Idx(p)] = true
	}
	dist := d.Distances(d.Stairs, nil)

	// --- Goal room = room farthest from the stairs.
	goal, goalDist := 0, -1
	for _, rm := range d.Rooms {
		if rm.ID == d.StartRoom {
			continue
		}
		md := 1 << 30
		for _, p := range rm.Squares {
			if v := dist[d.Idx(p)]; v >= 0 && v < md {
				md = v
			}
		}
		if md > goalDist {
			goal, goalDist = rm.ID, md
		}
	}
	if goal == 0 {
		return errors.New("dungeon: no goal room")
	}
	gr := d.Room(goal)
	center := Pos{(gr.Min.X + gr.Max.X) / 2, (gr.Min.Y + gr.Max.Y) / 2}
	bossPos, bd := gr.Squares[0], 1<<30
	for _, p := range gr.Squares {
		if v := p.Manhattan(center); v < bd {
			bossPos, bd = p, v
		}
	}
	addMonster := func(t string, p Pos, boss bool) {
		d.Monsters = append(d.Monsters, MonsterSpawn{ID: len(d.Monsters), Type: t, Pos: p, Boss: boss})
		occupied[d.Idx(p)] = true
	}
	addMonster(byDifficulty(bossByDifficulty, cfg.Difficulty), bossPos, true)
	kind := GoalKillBoss
	if k := r.Weighted(cfg.GoalWeights); k >= 0 && k < len(goalKinds) {
		kind = goalKinds[k]
	}
	d.Goal = Goal{Kind: kind, MonsterID: 0, Room: goal, RewardGold: 50 * (2 + cfg.Difficulty)}
	if d.Goal.NeedsArtifact() {
		d.Goal.Artifact = questArtifacts[r.IntN(len(questArtifacts))]
	}
	d.Wandering = byDifficulty(wanderingByDifficulty, cfg.Difficulty)

	// --- Wooden exit door on the outer wall of a border room, as far from
	// the stairs as possible, preferring a room other than the goal room.
	if err := d.placeExit(r, dist, goal); err != nil {
		return err
	}
	occupied[d.Idx(d.Exit.Pos)] = true

	// --- Chests (blocking furniture), never next to a door or cutting a path.
	nearDoor := make([]bool, n)
	for _, dr := range d.Doors {
		nearDoor[d.Idx(dr.A)] = true
		nearDoor[d.Idx(dr.B)] = true
	}
	nearDoor[d.Idx(d.Exit.Pos)] = true
	for _, rm := range d.Rooms {
		if rm.ID == d.StartRoom || !r.Chance(cfg.ChestChance) {
			continue
		}
		var cands []Pos
		for _, p := range rm.Squares {
			if !occupied[d.Idx(p)] && !nearDoor[d.Idx(p)] {
				cands = append(cands, p)
			}
		}
		if len(cands) == 0 {
			continue
		}
		p := cands[r.IntN(len(cands))]
		blocked[d.Idx(p)] = true
		if !reachAll() {
			blocked[d.Idx(p)] = false
			continue
		}
		occupied[d.Idx(p)] = true
		ch := Chest{ID: len(d.Chests), Pos: p, Room: rm.ID, Gold: 25 * (1 + r.IntN(4)) * max(1, cfg.Difficulty)}
		if r.Chance(cfg.ChestTrapChance) {
			ch.Trap, ch.Damage = "poison_needle", 1
		}
		d.Chests = append(d.Chests, ch)
	}

	// --- Floor traps.
	var trapCands []Pos
	for i, s := range d.Squares {
		if s.Kind == Solid || occupied[i] || s.Region == d.StartRoom || dist[i] <= 3 {
			continue
		}
		trapCands = append(trapCands, d.PosOf(i))
	}
	r.Shuffle(len(trapCands), func(i, j int) { trapCands[i], trapCands[j] = trapCands[j], trapCands[i] })
	for _, p := range trapCands {
		if len(d.Traps) >= cfg.TrapCount {
			break
		}
		kind := TrapKind(pickWeighted(r, trapKinds))
		if kind == TrapFallingBlock {
			blocked[d.Idx(p)] = true
			ok := reachAll()
			blocked[d.Idx(p)] = false
			if !ok {
				kind = TrapPit
			}
		}
		d.Traps = append(d.Traps, Trap{ID: len(d.Traps), Pos: p, Kind: kind, Detectable: kind != TrapWandering})
		occupied[d.Idx(p)] = true
	}

	// --- Monsters in rooms and corridors.
	pool := byDifficulty(monsterPools, cfg.Difficulty)
	for _, rm := range d.Rooms {
		if rm.ID == d.StartRoom {
			continue
		}
		count := r.IntN(cfg.MaxMonstersPerRoom + 1)
		if rm.ID == goal && count == 0 {
			count = 1
		}
		var free []Pos
		for _, p := range rm.Squares {
			if !occupied[d.Idx(p)] {
				free = append(free, p)
			}
		}
		for k := 0; k < count && len(free) > 0; k++ {
			i := r.IntN(len(free))
			addMonster(pickWeighted(r, pool), free[i], false)
			free = append(free[:i], free[i+1:]...)
		}
	}
	var corr []Pos
	for i, s := range d.Squares {
		if s.Kind == Corridor && !occupied[i] && dist[i] > 6 {
			corr = append(corr, d.PosOf(i))
		}
	}
	for k := 0; k < cfg.CorridorMonsters && len(corr) > 0; k++ {
		i := r.IntN(len(corr))
		addMonster(pickWeighted(r, pool), corr[i], false)
		corr = append(corr[:i], corr[i+1:]...)
	}

	// --- Secret doors (never on the start room).
	for i := range d.Doors {
		dr := &d.Doors[i]
		if d.At(dr.A).Region == d.StartRoom || d.At(dr.B).Region == d.StartRoom {
			continue
		}
		if r.Chance(cfg.SecretDoorChance) {
			dr.Kind = DoorSecret
		}
	}
	return nil
}

// borderDir returns the side (index into Dirs) of p that faces the map edge,
// or -1.
func (d *Dungeon) borderDir(p Pos) int {
	for i, o := range Dirs {
		if !d.In(p.Add(o)) {
			return i
		}
	}
	return -1
}

func (d *Dungeon) placeExit(r *rng.Rand, dist []int, goal int) error {
	best, bestScore := 0, -1
	for _, rm := range d.Rooms {
		if rm.ID == d.StartRoom {
			continue
		}
		onBorder := false
		md := 1 << 30
		for _, p := range rm.Squares {
			if d.borderDir(p) >= 0 {
				onBorder = true
			}
			if v := dist[d.Idx(p)]; v >= 0 && v < md {
				md = v
			}
		}
		if !onBorder {
			continue
		}
		score := md
		if rm.ID != goal {
			score += 1 << 20 // prefer a different room than the goal room
		}
		if score > bestScore {
			best, bestScore = rm.ID, score
		}
	}
	if best == 0 {
		return errors.New("dungeon: no border room for the exit door")
	}
	var cands []Pos
	for _, p := range d.Room(best).Squares {
		if d.borderDir(p) >= 0 {
			cands = append(cands, p)
		}
	}
	p := cands[r.IntN(len(cands))]
	d.Exit = Exit{Pos: p, Dir: d.borderDir(p), Room: best}
	return nil
}
