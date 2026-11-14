package render

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"

	"dungeonrules/rules"
)

// Recorder writes one PNG frame per call to Frame and can assemble them into
// a video with ffmpeg.
type Recorder struct {
	Dir     string // frame directory
	Imgs    map[string]image.Image
	ShowAll bool
	frames  int
}

// Background colour around the board.
var Background = color.RGBA{10, 10, 14, 255}

// Frame renders the current game state.
func (r *Recorder) Frame(g *rules.Game, caption string) error {
	if r.frames == 0 {
		if err := os.MkdirAll(r.Dir, 0o755); err != nil {
			return err
		}
	}
	s := Build(g, Options{ShowAll: r.ShowAll})
	AddHUD(&s, g, caption)
	img := Compose(s, r.Imgs, Background)
	f, err := os.Create(filepath.Join(r.Dir, fmt.Sprintf("frame_%05d.png", r.frames)))
	if err != nil {
		return err
	}
	defer f.Close()
	r.frames++
	return png.Encode(f, img)
}

// Frames returns the number of frames written.
func (r *Recorder) Frames() int { return r.frames }

// Encode runs ffmpeg to turn the frames into a video (H.264 MP4). The last
// frame is held for two extra seconds so the outcome can be read.
func (r *Recorder) Encode(out string, fps int) error {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found; frames are in %s", r.Dir)
	}
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-framerate", fmt.Sprint(fps), "-i", filepath.Join(r.Dir, "frame_%05d.png"),
		"-vf", "tpad=stop_mode=clone:stop_duration=2,pad=ceil(iw/2)*2:ceil(ih/2)*2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", out)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
