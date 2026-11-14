package dungeon

import "dungeonrules/wfc"

// Socket is the label on one side of a WFC module. Two modules may be
// neighbours when the touching sockets are compatible (see compatible).
type Socket uint8

const (
	SockRock     Socket = iota // solid rock reaches the edge
	SockCorr                   // corridor continues across the edge
	SockCorrDoor               // corridor ends in a door on this edge
	SockRoomIn                 // room continues (same room) across the edge
	SockRoomWall               // room wall on this edge
	SockRoomDoor               // room wall with a door in the middle
)

// ModuleKind is the content of a macro cell.
type ModuleKind uint8

const (
	ModRock ModuleKind = iota
	ModCorridor
	ModRoom
)

// Module is one WFC tile. Sides are in N, E, S, W order.
type Module struct {
	Kind   ModuleKind `json:"kind"`
	Sides  [4]Socket  `json:"sides"`
	Weight int        `json:"weight"`
}

func compatible(a, b Socket) bool {
	switch a {
	case SockRock, SockRoomWall:
		return b == SockRock || b == SockRoomWall
	case SockCorr:
		return b == SockCorr
	case SockCorrDoor:
		return b == SockRoomDoor
	case SockRoomDoor:
		return b == SockCorrDoor
	case SockRoomIn:
		return b == SockRoomIn
	}
	return false
}

// borderOK reports whether a socket may face the outside of the map.
func borderOK(s Socket) bool { return s == SockRock || s == SockRoomWall }

// BuildModules enumerates every module variant with its weight. The order of
// the returned slice is fixed and is part of the generator's determinism.
//
// Weights are integers; they are the main tuning knob for the look of the
// dungeon (room sizes, corridor density, number of doors).
func BuildModules(w Weights) []Module {
	mods := []Module{{Kind: ModRock, Sides: [4]Socket{}, Weight: w.Rock}}

	// Corridors: each side is Rock, Corr or CorrDoor (3^4 combinations).
	corr := [3]Socket{SockRock, SockCorr, SockCorrDoor}
	for i := 0; i < 81; i++ {
		var s [4]Socket
		v := i
		conn, doors := 0, 0
		for k := 0; k < 4; k++ {
			s[k] = corr[v%3]
			v /= 3
			if s[k] != SockRock {
				conn++
			}
			if s[k] == SockCorrDoor {
				doors++
			}
		}
		if conn == 0 {
			continue
		}
		var shape int
		switch conn {
		case 1:
			shape = w.CorrDeadEnd
		case 2:
			if (s[0] != SockRock) == (s[2] != SockRock) { // N+S or E+W
				shape = w.CorrStraight
			} else {
				shape = w.CorrCorner
			}
		case 3:
			shape = w.CorrT
		case 4:
			shape = w.CorrCross
		}
		weight := shape * pick(w.CorrDoorMul, doors)
		if weight > 0 {
			mods = append(mods, Module{Kind: ModCorridor, Sides: s, Weight: weight})
		}
	}

	// Rooms: each side is RoomIn, RoomWall or RoomDoor.
	room := [3]Socket{SockRoomIn, SockRoomWall, SockRoomDoor}
	for i := 0; i < 81; i++ {
		var s [4]Socket
		v := i
		in, doors := 0, 0
		for k := 0; k < 4; k++ {
			s[k] = room[v%3]
			v /= 3
			if s[k] == SockRoomIn {
				in++
			}
			if s[k] == SockRoomDoor {
				doors++
			}
		}
		weight := pick(w.RoomIn, in) * pick(w.RoomDoorMul, doors)
		if in == 0 && doors == 0 {
			weight = 0 // isolated single-cell room is useless
		}
		if weight > 0 {
			mods = append(mods, Module{Kind: ModRoom, Sides: s, Weight: weight})
		}
	}
	return mods
}

func pick(xs []int, i int) int {
	if i < len(xs) {
		return xs[i]
	}
	return 0
}

// newModel builds the WFC model for a module list.
func newModel(mods []Module) *wfc.Model {
	weights := make([]int, len(mods))
	for i, m := range mods {
		weights[i] = m.Weight
	}
	return wfc.NewModel(weights, func(a, b int, d wfc.Dir) bool {
		return compatible(mods[a].Sides[d], mods[b].Sides[d.Opposite()])
	})
}
