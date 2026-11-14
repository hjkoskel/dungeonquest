// Package dungeon contains the static description of a quest map and the
// seeded generator that builds it with Wave Function Collapse.
//
// A Dungeon is immutable during play: dynamic things (open doors, sprung
// traps, monster positions) live in the rules.Game state.
package dungeon

// Pos is a square on the board. X grows to the east, Y to the south.
type Pos struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Dirs are the four orthogonal offsets in N, E, S, W order.
var Dirs = [4]Pos{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

// Add returns p + o.
func (p Pos) Add(o Pos) Pos { return Pos{p.X + o.X, p.Y + o.Y} }

// Adjacent reports orthogonal adjacency.
func (p Pos) Adjacent(q Pos) bool { return abs(p.X-q.X)+abs(p.Y-q.Y) == 1 }

// Diagonal reports diagonal adjacency.
func (p Pos) Diagonal(q Pos) bool { return abs(p.X-q.X) == 1 && abs(p.Y-q.Y) == 1 }

// Manhattan distance.
func (p Pos) Manhattan(q Pos) int { return abs(p.X-q.X) + abs(p.Y-q.Y) }

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// SquareKind is the floor type of a square.
type SquareKind uint8

const (
	Solid     SquareKind = iota // rock, never walkable
	Corridor                    // corridor floor
	RoomFloor                   // floor inside a room
)

// Square is one board square. Region is -1 for solid rock, 0 for corridors
// and the room ID (1..N) for room floor. A wall exists on every edge between
// two walkable squares of different regions unless a door is placed there.
type Square struct {
	Kind   SquareKind `json:"k"`
	Region int        `json:"r"`
}

// DoorKind distinguishes ordinary and secret doors.
type DoorKind string

const (
	DoorNormal DoorKind = "normal"
	DoorSecret DoorKind = "secret"
)

// Door sits on the edge between two orthogonally adjacent squares A and B.
// ID equals the index in Dungeon.Doors.
type Door struct {
	ID   int      `json:"id"`
	A    Pos      `json:"a"`
	B    Pos      `json:"b"`
	Kind DoorKind `json:"kind"`
}

// Room is a connected set of room squares.
type Room struct {
	ID      int   `json:"id"`
	Squares []Pos `json:"squares"` // row-major order
	Min     Pos   `json:"min"`
	Max     Pos   `json:"max"`
	Cells   int   `json:"cells"` // number of WFC macro cells
}

// TrapKind enumerates floor traps.
type TrapKind string

const (
	TrapPit          TrapKind = "pit"
	TrapSpear        TrapKind = "spear"
	TrapFallingBlock TrapKind = "falling_block"
	TrapWandering    TrapKind = "wandering_monster" // cannot be found by searching
)

// Trap is a hidden floor trap.
type Trap struct {
	ID         int      `json:"id"`
	Pos        Pos      `json:"pos"`
	Kind       TrapKind `json:"kind"`
	Detectable bool     `json:"detectable"`
}

// Chest is a treasure chest (furniture, blocks movement).
type Chest struct {
	ID     int    `json:"id"`
	Pos    Pos    `json:"pos"`
	Room   int    `json:"room"`
	Gold   int    `json:"gold"`
	Trap   string `json:"trap,omitempty"` // "" or "poison_needle"
	Damage int    `json:"damage,omitempty"`
}

// MonsterSpawn is the initial placement of a monster.
type MonsterSpawn struct {
	ID   int    `json:"id"`
	Type string `json:"type"`
	Pos  Pos    `json:"pos"`
	Boss bool   `json:"boss,omitempty"`
}

// Quest goal kinds.
const (
	GoalKillBoss = "kill_boss" // slay the boss
	GoalArtifact = "artifact"  // recover the artifact and carry it out of the exit door
	GoalBoth     = "both"      // both of the above
)

// Goal describes what completes the quest. In every case the party must
// finally leave through the wooden exit door.
type Goal struct {
	Kind       string `json:"kind"`
	MonsterID  int    `json:"monster_id"`         // the boss (always present, guards the goal room)
	Room       int    `json:"room"`               // goal room (boss and artifact)
	Artifact   string `json:"artifact,omitempty"` // artifact name for artifact goals
	RewardGold int    `json:"reward_gold"`
}

// NeedsBoss reports whether the boss must be killed.
func (g Goal) NeedsBoss() bool { return g.Kind == GoalKillBoss || g.Kind == GoalBoth }

// NeedsArtifact reports whether the artifact must be carried out.
func (g Goal) NeedsArtifact() bool { return g.Kind == GoalArtifact || g.Kind == GoalBoth }

// Exit is the wooden exit door. It sits on the outer map edge of square Pos,
// on side Dir (index into Dirs: 0=N, 1=E, 2=S, 3=W).
type Exit struct {
	Pos  Pos `json:"pos"`
	Dir  int `json:"dir"`
	Room int `json:"room"`
}

// Outside returns the off-board position beyond the exit door.
func (e Exit) Outside() Pos { return e.Pos.Add(Dirs[e.Dir]) }

// Dungeon is a complete generated quest map.
type Dungeon struct {
	Seed     uint64   `json:"seed,string"`
	Config   Config   `json:"config"`
	Attempts int      `json:"attempts"` // WFC attempts needed (diagnostics)
	Width    int      `json:"width"`
	Height   int      `json:"height"`
	Squares  []Square `json:"squares"`
	Macro    []int    `json:"macro"` // collapsed WFC module per macro cell

	Doors     []Door         `json:"doors"`
	Rooms     []Room         `json:"rooms"` // Rooms[i].ID == i+1
	StartRoom int            `json:"start_room"`
	Stairs    []Pos          `json:"stairs"`
	Traps     []Trap         `json:"traps"`
	Chests    []Chest        `json:"chests"`
	Monsters  []MonsterSpawn `json:"monsters"`
	Goal      Goal           `json:"goal"`
	Exit      Exit           `json:"exit"`
	Wandering string         `json:"wandering_monster"`

	doorIdx []int // edge -> door index, rebuilt lazily
}

// In reports whether p is on the board.
func (d *Dungeon) In(p Pos) bool { return p.X >= 0 && p.Y >= 0 && p.X < d.Width && p.Y < d.Height }

// Idx converts a position to a slice index (row-major).
func (d *Dungeon) Idx(p Pos) int { return p.Y*d.Width + p.X }

// PosOf converts an index back to a position.
func (d *Dungeon) PosOf(i int) Pos { return Pos{i % d.Width, i / d.Width} }

// At returns the square at p (solid when off board).
func (d *Dungeon) At(p Pos) Square {
	if !d.In(p) {
		return Square{Kind: Solid, Region: -1}
	}
	return d.Squares[d.Idx(p)]
}

// Room returns the room with the given id or nil.
func (d *Dungeon) Room(id int) *Room {
	if id < 1 || id > len(d.Rooms) {
		return nil
	}
	return &d.Rooms[id-1]
}

// IsStairs reports whether p is a stairway square.
func (d *Dungeon) IsStairs(p Pos) bool {
	for _, s := range d.Stairs {
		if s == p {
			return true
		}
	}
	return false
}

// edgeSlot returns the index used for the edge between adjacent a and b.
func (d *Dungeon) edgeSlot(a, b Pos) int {
	if b.Y == a.Y {
		if b.X < a.X {
			a = b
		}
		return d.Idx(a) * 2
	}
	if b.Y < a.Y {
		a = b
	}
	return d.Idx(a)*2 + 1
}

// Reindex rebuilds lookup tables. Call it after modifying Doors or after
// unmarshalling from JSON (it is also called lazily).
func (d *Dungeon) Reindex() {
	d.doorIdx = make([]int, d.Width*d.Height*2)
	for i := range d.doorIdx {
		d.doorIdx[i] = -1
	}
	for i, dr := range d.Doors {
		d.doorIdx[d.edgeSlot(dr.A, dr.B)] = i
	}
}

// DoorBetween returns the door index on the edge a-b or -1.
func (d *Dungeon) DoorBetween(a, b Pos) int {
	if !d.In(a) || !d.In(b) || !a.Adjacent(b) {
		return -1
	}
	if len(d.doorIdx) != d.Width*d.Height*2 {
		d.Reindex()
	}
	return d.doorIdx[d.edgeSlot(a, b)]
}

// EdgeKind describes the static edge between two adjacent squares.
type EdgeKind uint8

const (
	EdgeBlocked EdgeKind = iota // off board, solid, or not adjacent
	EdgeWall                    // wall between different regions
	EdgeOpen                    // same region, nothing in between
	EdgeDoor                    // a door (normal or secret)
)

// Edge classifies the edge between a and b and returns the door id for doors.
func (d *Dungeon) Edge(a, b Pos) (EdgeKind, int) {
	if !d.In(a) || !d.In(b) || !a.Adjacent(b) {
		return EdgeBlocked, -1
	}
	sa, sb := d.At(a), d.At(b)
	if sa.Kind == Solid || sb.Kind == Solid {
		return EdgeBlocked, -1
	}
	if di := d.DoorBetween(a, b); di >= 0 {
		return EdgeDoor, di
	}
	if sa.Region == sb.Region {
		return EdgeOpen, -1
	}
	return EdgeWall, -1
}

// StaticWalkable is true if the edge can be crossed when every door is open.
func (d *Dungeon) StaticWalkable(a, b Pos) bool {
	k, _ := d.Edge(a, b)
	return k == EdgeOpen || k == EdgeDoor
}

// Distances runs a BFS from the sources over StaticWalkable edges. Squares for
// which blocked returns true are not entered. Unreachable squares get -1.
func (d *Dungeon) Distances(from []Pos, blocked func(p Pos) bool) []int {
	dist := make([]int, len(d.Squares))
	for i := range dist {
		dist[i] = -1
	}
	queue := make([]Pos, 0, len(d.Squares))
	for _, p := range from {
		if d.In(p) && dist[d.Idx(p)] < 0 {
			dist[d.Idx(p)] = 0
			queue = append(queue, p)
		}
	}
	for qi := 0; qi < len(queue); qi++ {
		p := queue[qi]
		for _, o := range Dirs {
			q := p.Add(o)
			if !d.StaticWalkable(p, q) || dist[d.Idx(q)] >= 0 {
				continue
			}
			if blocked != nil && blocked(q) {
				continue
			}
			dist[d.Idx(q)] = dist[d.Idx(p)] + 1
			queue = append(queue, q)
		}
	}
	return dist
}
