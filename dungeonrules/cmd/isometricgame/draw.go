package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	rl "github.com/gen2brain/raylib-go/raylib"
)

// textures holds every texture of the asset directory by name.
type textures struct {
	t   map[string]rl.Texture2D
	top map[string]float64 // first non-transparent row of each texture
}

// surfaces repeat across the geometry and get mipmaps.
var surfaces = map[string]bool{
	"floor_room": true, "floor_corridor": true, "wall_face": true, "wall_top": true,
	"rock_face": true, "rock_top": true, "door_wood": true, "door_secret": true, "exit_door": true,
}

// loadTextures must be called after InitWindow. Missing placeholder PNGs
// are generated first; existing files (real artwork) are kept.
func loadTextures(dir string) (*textures, error) {
	if n, err := ensureAssets(dir, false); err != nil {
		return nil, err
	} else if n > 0 {
		fmt.Fprintf(os.Stderr, "generated %d placeholder textures in %s\n", n, dir)
	}
	ts := &textures{t: map[string]rl.Texture2D{}, top: map[string]float64{}}
	for _, name := range assetNames() {
		path := filepath.Join(dir, name+".png")
		ts.top[name] = opaqueTop(path)
		t := rl.LoadTexture(path)
		if !rl.IsTextureValid(t) {
			return nil, fmt.Errorf("cannot load texture %s", name)
		}
		if surfaces[name] {
			rl.GenTextureMipmaps(&t)
			rl.SetTextureFilter(t, rl.FilterTrilinear)
			rl.SetTextureWrap(t, rl.WrapRepeat)
		} else {
			rl.SetTextureFilter(t, rl.FilterBilinear)
			rl.SetTextureWrap(t, rl.WrapClamp)
		}
		ts.t[name] = t
	}
	return ts, nil
}

func (ts *textures) unload() {
	for _, t := range ts.t {
		rl.UnloadTexture(t)
	}
}

// topOf returns the first row of a sprite that is not transparent, so
// health bars and icons sit right above the figure's head.
func (ts *textures) topOf(name string) float64 { return ts.top[name] }

func opaqueTop(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return 0
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a > 0x4000 {
				return float64(y - b.Min.Y)
			}
		}
	}
	return 0
}

func (ts *textures) has(name string) bool { _, ok := ts.t[name]; return ok }

// size returns the pixel size of a texture as drawn (sprites 1:1).
func (ts *textures) size(name string) (float64, float64) {
	t, ok := ts.t[name]
	if !ok {
		return 1, 1
	}
	return float64(t.Width), float64(t.Height)
}

// drawQuads sends textured quads to rlgl. Consecutive quads with the same
// texture end up in the same draw call.
func (ts *textures) drawQuads(qs []quad) {
	for i := range qs {
		q := &qs[i]
		t, ok := ts.t[q.tex]
		if !ok {
			t = ts.t["white"]
		}
		rl.CheckRenderBatchLimit(4)
		rl.SetTexture(t.ID)
		rl.Begin(rl.Quads)
		for k := 0; k < 4; k++ {
			c := q.col[k]
			rl.Color4ub(c.R, c.G, c.B, c.A)
			rl.TexCoord2f(float32(q.uv[k].X), float32(q.uv[k].Y))
			rl.Vertex2f(float32(q.p[k].X), float32(q.p[k].Y))
		}
		rl.End()
	}
	rl.SetTexture(0)
}

func (ts *textures) drawScene(s *scene) {
	rl.DisableBackfaceCulling()
	ts.drawQuads(s.ground)
	for _, it := range s.items {
		ts.drawQuads(it.quads)
	}
	rl.DrawRenderBatchActive()
	rl.EnableBackfaceCulling()
}
