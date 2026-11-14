package dungeon

import (
	"strings"
)

// MonsterGlyphs maps monster types to map letters for ASCII rendering.
var MonsterGlyphs = map[string]byte{
	"Goblin": 'g', "Orc": 'o', "Fimir": 'f', "Skeleton": 's', "Zombie": 'z',
	"Mummy": 'm', "Chaos Warrior": 'c', "Gargoyle": 'a',
}

// Overlay lets callers draw dynamic state (heroes, live monsters) on the map.
// It is called for each square and may return 0 to keep the default glyph.
type Overlay func(p Pos) byte

// RenderASCII draws the dungeon at double resolution so walls and doors that
// sit on square edges are visible:
//
//	#  rock          |,-,+  walls        D  door       S  secret door   X  exit door
//	.  corridor      (space) room floor  <  stairs     $  chest
//	^  trap          letters monsters    &  boss
func (d *Dungeon) RenderASCII(over Overlay) string {
	W, H := 2*d.Width+1, 2*d.Height+1
	grid := make([][]byte, H)
	for y := range grid {
		grid[y] = []byte(strings.Repeat(" ", W))
	}
	solid := func(p Pos) bool { return d.At(p).Kind == Solid }

	glyph := map[int]byte{}
	for _, t := range d.Traps {
		glyph[d.Idx(t.Pos)] = '^'
	}
	for _, c := range d.Chests {
		glyph[d.Idx(c.Pos)] = '$'
	}
	for _, s := range d.Stairs {
		glyph[d.Idx(s)] = '<'
	}
	for _, m := range d.Monsters {
		g, ok := MonsterGlyphs[m.Type]
		if !ok {
			g = 'M'
		}
		if m.Boss {
			g = '&'
		}
		glyph[d.Idx(m.Pos)] = g
	}

	for y := 0; y < d.Height; y++ {
		for x := 0; x < d.Width; x++ {
			p := Pos{x, y}
			cx, cy := 2*x+1, 2*y+1
			s := d.At(p)
			ch := byte('#')
			switch s.Kind {
			case Corridor:
				ch = '.'
			case RoomFloor:
				ch = ' '
			}
			if g, ok := glyph[d.Idx(p)]; ok {
				ch = g
			}
			if over != nil {
				if g := over(p); g != 0 {
					ch = g
				}
			}
			grid[cy][cx] = ch
		}
	}
	exitOut := d.Exit.Outside()
	edge := func(a, b Pos, wallCh byte) byte {
		if (a == d.Exit.Pos && b == exitOut) || (b == d.Exit.Pos && a == exitOut) {
			return 'X'
		}
		if solid(a) && solid(b) {
			return '#'
		}
		k, di := d.Edge(a, b)
		switch k {
		case EdgeOpen:
			if d.At(a).Kind == Corridor {
				return '.'
			}
			return ' '
		case EdgeDoor:
			if d.Doors[di].Kind == DoorSecret {
				return 'S'
			}
			return 'D'
		}
		return wallCh
	}
	for y := 0; y < d.Height; y++ {
		for x := -1; x < d.Width; x++ {
			grid[2*y+1][2*x+2] = edge(Pos{x, y}, Pos{x + 1, y}, '|')
		}
	}
	for y := -1; y < d.Height; y++ {
		for x := 0; x < d.Width; x++ {
			grid[2*y+2][2*x+1] = edge(Pos{x, y}, Pos{x, y + 1}, '-')
		}
	}
	for y := 0; y < H; y += 2 {
		for x := 0; x < W; x += 2 {
			var n, e, s, w byte = ' ', ' ', ' ', ' '
			if y > 0 {
				n = grid[y-1][x]
			}
			if y < H-1 {
				s = grid[y+1][x]
			}
			if x > 0 {
				w = grid[y][x-1]
			}
			if x < W-1 {
				e = grid[y][x+1]
			}
			isWall := func(c byte) bool { return c == '|' || c == '-' || c == 'D' || c == 'S' || c == 'X' }
			switch {
			case isWall(n) || isWall(s) || isWall(e) || isWall(w):
				grid[y][x] = '+'
			case n == '#' || s == '#' || e == '#' || w == '#':
				grid[y][x] = '#'
			case n == '.' || e == '.':
				grid[y][x] = '.'
			}
		}
	}
	var sb strings.Builder
	for _, row := range grid {
		sb.Write(row)
		sb.WriteByte('\n')
	}
	return sb.String()
}
