package render

import (
	"fmt"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
)

// The compositor writes text with a TrueType font when one was loaded with
// LoadFont (the same Alegreya face the GUI uses), and with the built-in 7x13
// bitmap font otherwise.
var (
	textFont  *opentype.Font
	textFaces = map[int]font.Face{}
)

// LoadFont loads the TTF used for video frame text.
func LoadFont(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("render: %w", err)
	}
	f, err := opentype.Parse(data)
	if err != nil {
		return fmt.Errorf("render: %s: %w", path, err)
	}
	textFont = f
	textFaces = map[int]font.Face{}
	return nil
}

// faceFor returns the face for a nominal text size (pixel height of a line).
func faceFor(size int) font.Face {
	if textFont == nil {
		return basicfont.Face7x13
	}
	if size <= 0 {
		size = 13
	}
	if f, ok := textFaces[size]; ok {
		return f
	}
	f, err := opentype.NewFace(textFont, &opentype.FaceOptions{
		Size: float64(size + 2), DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return basicfont.Face7x13
	}
	textFaces[size] = f
	return f
}
