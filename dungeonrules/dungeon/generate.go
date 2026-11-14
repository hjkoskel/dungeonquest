package dungeon

import (
	"errors"
	"fmt"
	"strconv"

	"dungeonrules/rng"
	"dungeonrules/wfc"
)

// Weights tune the WFC module distribution. Slices are indexed by a count
// (number of RoomIn sides, number of doors); missing entries mean weight 0.
type Weights struct {
	Rock         int   `json:"rock"`
	CorrDeadEnd  int   `json:"corr_dead_end"`
	CorrStraight int   `json:"corr_straight"`
	CorrCorner   int   `json:"corr_corner"`
	CorrT        int   `json:"corr_t"`
	CorrCross    int   `json:"corr_cross"`
	CorrDoorMul  []int `json:"corr_door_mul"` // by number of door sides
	RoomIn       []int `json:"room_in"`       // by number of RoomIn sides
	RoomDoorMul  []int `json:"room_door_mul"` // by number of door sides
}

// Config controls generation. Everything that affects the output is in here,
// so (seed, Config) fully determines a Dungeon.
type Config struct {
	MacroW       int     `json:"macro_w"`   // WFC grid width in cells
	MacroH       int     `json:"macro_h"`   // WFC grid height in cells
	CellSize     int     `json:"cell_size"` // squares per cell side (odd)
	MinRooms     int     `json:"min_rooms"`
	MaxRoomCells int     `json:"max_room_cells"`
	MaxAttempts  int     `json:"max_attempts"`
	Weights      Weights `json:"weights"`

	Difficulty         int `json:"difficulty"` // 1.. ; scales monsters
	MaxMonstersPerRoom int `json:"max_monsters_per_room"`
	CorridorMonsters   int `json:"corridor_monsters"`
	TrapCount          int `json:"trap_count"`
	ChestChance        int `json:"chest_chance"`       // percent per room
	ChestTrapChance    int `json:"chest_trap_chance"`  // percent per chest
	SecretDoorChance   int `json:"secret_door_chance"` // percent per door
	// GoalWeights chooses the quest goal: [kill boss, artifact, both].
	GoalWeights []int `json:"goal_weights"`
}

// DefaultConfig returns a configuration giving a board of roughly the size of
// the original tabletop board (26x19) scaled to 35x25 squares.
func DefaultConfig() Config {
	return Config{
		MacroW:       7,
		MacroH:       5,
		CellSize:     5,
		MinRooms:     6,
		MaxRoomCells: 4,
		MaxAttempts:  200,
		Weights: Weights{
			Rock:         120,
			CorrDeadEnd:  1,
			CorrStraight: 12,
			CorrCorner:   8,
			CorrT:        5,
			CorrCross:    2,
			CorrDoorMul:  []int{3, 3, 1},
			RoomIn:       []int{30, 10, 4},
			RoomDoorMul:  []int{2, 4, 2, 1},
		},
		Difficulty:         1,
		MaxMonstersPerRoom: 2,
		CorridorMonsters:   2,
		TrapCount:          6,
		ChestChance:        30,
		ChestTrapChance:    40,
		SecretDoorChance:   12,
		GoalWeights:        []int{1, 1, 1},
	}
}

// ErrNoDungeon is returned when no valid layout was found within MaxAttempts.
var ErrNoDungeon = errors.New("dungeon: no valid layout found")

// Generate builds the dungeon for seed. The same (seed, cfg) always produces
// an identical Dungeon on every platform and Go version.
//
// Random streams:
//
//	"layout/<attempt>"  WFC solve of attempt n (fresh stream per retry)
//	"content"           stairs, monsters, traps, chests, secret doors
func Generate(seed uint64, cfg Config) (*Dungeon, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	mods := BuildModules(cfg.Weights)
	model := newModel(mods)
	W, H := cfg.MacroW, cfg.MacroH
	border := func(x, y, t int) bool {
		s := mods[t].Sides
		if y == 0 && !borderOK(s[wfc.North]) {
			return false
		}
		if x == W-1 && !borderOK(s[wfc.East]) {
			return false
		}
		if y == H-1 && !borderOK(s[wfc.South]) {
			return false
		}
		if x == 0 && !borderOK(s[wfc.West]) {
			return false
		}
		return true
	}

	for attempt := 0; attempt < cfg.MaxAttempts; attempt++ {
		r := rng.Derive(seed, "layout/"+strconv.Itoa(attempt))
		tiles, err := model.Solve(W, H, r, border)
		if err != nil {
			continue
		}
		d := expand(cfg, mods, tiles)
		d.prune()
		if !d.layoutOK(cfg) {
			continue
		}
		d.Seed = seed
		d.Config = cfg
		d.Attempts = attempt + 1
		if err := d.placeContent(rng.Derive(seed, "content")); err != nil {
			continue
		}
		return d, nil
	}
	return nil, ErrNoDungeon
}

func (c Config) validate() error {
	if c.MacroW < 2 || c.MacroH < 2 {
		return fmt.Errorf("dungeon: macro grid too small (%dx%d)", c.MacroW, c.MacroH)
	}
	if c.CellSize < 3 || c.CellSize%2 == 0 {
		return fmt.Errorf("dungeon: cell size must be odd and >= 3, got %d", c.CellSize)
	}
	if c.MaxAttempts < 1 {
		return errors.New("dungeon: MaxAttempts must be >= 1")
	}
	return nil
}

// expand turns the collapsed macro grid into squares, rooms and doors.
func expand(cfg Config, mods []Module, tiles []int) *Dungeon {
	W, H, cs := cfg.MacroW, cfg.MacroH, cfg.CellSize
	d := &Dungeon{Width: W * cs, Height: H * cs, Macro: tiles}
	d.Squares = make([]Square, d.Width*d.Height)
	for i := range d.Squares {
		d.Squares[i] = Square{Kind: Solid, Region: -1}
	}

	// Union room cells joined by RoomIn sides into rooms.
	parent := make([]int, W*H)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra < rb {
			parent[rb] = ra
		} else if rb < ra {
			parent[ra] = rb
		}
	}
	for i, t := range tiles {
		m := mods[t]
		if m.Kind != ModRoom {
			continue
		}
		x, y := i%W, i/W
		if m.Sides[wfc.East] == SockRoomIn && x+1 < W {
			union(i, i+1)
		}
		if m.Sides[wfc.South] == SockRoomIn && y+1 < H {
			union(i, i+W)
		}
	}
	roomID := make([]int, W*H)
	next := 1
	for i, t := range tiles {
		if mods[t].Kind != ModRoom {
			continue
		}
		r := find(i)
		if roomID[r] == 0 {
			roomID[r] = next
			next++
		}
		roomID[i] = roomID[r]
	}

	c := cs / 2
	set := func(x, y int, k SquareKind, region int) {
		d.Squares[y*d.Width+x] = Square{Kind: k, Region: region}
	}
	for i, t := range tiles {
		m := mods[t]
		ox, oy := (i%W)*cs, (i/W)*cs
		switch m.Kind {
		case ModRoom:
			for y := 0; y < cs; y++ {
				for x := 0; x < cs; x++ {
					set(ox+x, oy+y, RoomFloor, roomID[i])
				}
			}
		case ModCorridor:
			set(ox+c, oy+c, Corridor, 0)
			for dir := wfc.Dir(0); dir < 4; dir++ {
				if m.Sides[dir] == SockRock {
					continue
				}
				for k := 1; k <= c; k++ {
					set(ox+c+wfc.DX[dir]*k, oy+c+wfc.DY[dir]*k, Corridor, 0)
				}
			}
		}
	}
	// Doors: on every corridor side that ends in a door.
	for i, t := range tiles {
		m := mods[t]
		if m.Kind != ModCorridor {
			continue
		}
		ox, oy := (i%W)*cs, (i/W)*cs
		for dir := wfc.Dir(0); dir < 4; dir++ {
			if m.Sides[dir] != SockCorrDoor {
				continue
			}
			a := Pos{ox + c + wfc.DX[dir]*c, oy + c + wfc.DY[dir]*c}
			b := Pos{a.X + wfc.DX[dir], a.Y + wfc.DY[dir]}
			d.Doors = append(d.Doors, Door{ID: len(d.Doors), A: a, B: b, Kind: DoorNormal})
		}
	}
	d.Reindex()
	return d
}

// prune keeps only the largest connected component (by number of rooms, then
// squares), renumbers rooms in row-major order and rebuilds the room list.
func (d *Dungeon) prune() {
	comp := make([]int, len(d.Squares))
	for i := range comp {
		comp[i] = -1
	}
	type stat struct{ rooms, squares, first int }
	var stats []stat
	for i, s := range d.Squares {
		if s.Kind == Solid || comp[i] >= 0 {
			continue
		}
		id := len(stats)
		seen := map[int]bool{}
		st := stat{first: i}
		queue := []int{i}
		comp[i] = id
		for qi := 0; qi < len(queue); qi++ {
			p := d.PosOf(queue[qi])
			st.squares++
			if r := d.Squares[queue[qi]].Region; r > 0 && !seen[r] {
				seen[r] = true
				st.rooms++
			}
			for _, o := range Dirs {
				q := p.Add(o)
				if d.StaticWalkable(p, q) && comp[d.Idx(q)] < 0 {
					comp[d.Idx(q)] = id
					queue = append(queue, d.Idx(q))
				}
			}
		}
		stats = append(stats, st)
	}
	best := -1
	for i, st := range stats {
		if best < 0 || st.rooms > stats[best].rooms ||
			(st.rooms == stats[best].rooms && st.squares > stats[best].squares) {
			best = i
		}
	}

	renum := map[int]int{}
	nextRoom := 1
	for i := range d.Squares {
		if comp[i] != best {
			d.Squares[i] = Square{Kind: Solid, Region: -1}
			continue
		}
		if r := d.Squares[i].Region; r > 0 {
			if _, ok := renum[r]; !ok {
				renum[r] = nextRoom
				nextRoom++
			}
			d.Squares[i].Region = renum[r]
		}
	}
	doors := d.Doors[:0]
	for _, dr := range d.Doors {
		if d.At(dr.A).Kind != Solid && d.At(dr.B).Kind != Solid {
			dr.ID = len(doors)
			doors = append(doors, dr)
		}
	}
	d.Doors = doors
	d.Reindex()

	d.Rooms = make([]Room, nextRoom-1)
	for i := range d.Rooms {
		d.Rooms[i].ID = i + 1
		d.Rooms[i].Min = Pos{1 << 30, 1 << 30}
		d.Rooms[i].Max = Pos{-1, -1}
	}
	for i, s := range d.Squares {
		if s.Region <= 0 {
			continue
		}
		r := &d.Rooms[s.Region-1]
		p := d.PosOf(i)
		r.Squares = append(r.Squares, p)
		r.Min.X, r.Min.Y = min(r.Min.X, p.X), min(r.Min.Y, p.Y)
		r.Max.X, r.Max.Y = max(r.Max.X, p.X), max(r.Max.Y, p.Y)
	}
}

func (d *Dungeon) layoutOK(cfg Config) bool {
	if len(d.Rooms) < cfg.MinRooms {
		return false
	}
	area := cfg.CellSize * cfg.CellSize
	for i := range d.Rooms {
		d.Rooms[i].Cells = len(d.Rooms[i].Squares) / area
		if d.Rooms[i].Cells > cfg.MaxRoomCells {
			return false
		}
	}
	return true
}
