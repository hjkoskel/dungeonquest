package main

import "math"

// Isometric projection (idea from isoengine/engine/iso.go): a board square is
// a 2:1 diamond, height is subtracted from screen y. On top of that the view
// can be turned in quarter steps around the board centre, so walls never hide
// a figure from every side.
//
// World coordinates: square (x, y) covers [x, x+1] x [y, y+1]; X grows to the
// east, Y to the south, Z (pixels) upwards.
const (
	TileW = 64.0 // diamond width in pixels
	TileH = 32.0 // diamond height in pixels

	wallFull = 56.0 // wall height (pixels) in the normal view
	wallLow  = 14.0 // wall height in the cut-away view
)

type vec struct{ X, Y float64 }

// view is everything the projection depends on.
type view struct {
	rot    int     // quarter turns, 0..3
	cx, cy float64 // rotation centre (board centre)
	wallH  float64 // current wall height
}

func newView(w, h int) view {
	return view{cx: float64(w) / 2, cy: float64(h) / 2, wallH: wallFull}
}

// turn rotates a direction vector by the view rotation.
func (v view) turn(u, w float64) (float64, float64) {
	switch v.rot & 3 {
	case 1:
		return -w, u
	case 2:
		return -u, -w
	case 3:
		return w, -u
	}
	return u, w
}

// unturn is the inverse of turn.
func (v view) unturn(rx, ry float64) (float64, float64) {
	switch v.rot & 3 {
	case 1:
		return ry, -rx
	case 2:
		return -rx, -ry
	case 3:
		return -ry, rx
	}
	return rx, ry
}

// project maps a world point to (unzoomed) screen pixels.
func (v view) project(wx, wy, z float64) vec {
	rx, ry := v.turn(wx-v.cx, wy-v.cy)
	return vec{(rx - ry) * TileW / 2, (rx+ry)*TileH/2 - z}
}

// depth is the painter's sort key: larger is nearer to the viewer.
func (v view) depth(wx, wy float64) float64 {
	rx, ry := v.turn(wx-v.cx, wy-v.cy)
	return rx + ry
}

// unproject returns the world point on the floor (z = 0) under screen point s.
func (v view) unproject(s vec) (float64, float64) {
	a, b := s.X/(TileW/2), s.Y/(TileH/2)
	u, w := v.unturn((a+b)/2, (b-a)/2)
	return u + v.cx, w + v.cy
}

// unprojectDelta converts a screen-space movement to a world movement.
func (v view) unprojectDelta(d vec) (float64, float64) {
	a, b := d.X/(TileW/2), d.Y/(TileH/2)
	return v.unturn((a+b)/2, (b-a)/2)
}

// faceShade returns the brightness of a vertical face with world normal
// (nx, ny), or 0 if the face points away from the viewer.
func (v view) faceShade(nx, ny float64) float64 {
	rx, ry := v.turn(nx, ny)
	switch {
	case ry > 0.5: // faces down-left on screen
		return 0.86
	case rx > 0.5: // faces down-right
		return 0.64
	}
	return 0
}

func floorDiv(f float64) int { return int(math.Floor(f)) }
