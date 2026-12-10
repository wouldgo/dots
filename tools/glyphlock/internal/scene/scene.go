// Package scene composes a lock screen frame: the figure and the status line
// under it, in larger characters.
package scene

import (
	"image"
	"strings"

	"golang.org/x/image/font/sfnt"

	"glyphlock/internal/figure"
	"glyphlock/internal/render"
	"glyphlock/internal/theme"
)

const (
	figureCenterY = 0.45 // of the height
	figureRadius  = 0.28 // of the shorter side
	statusScale   = 2.5  // of the figure's font size
	statusBelow   = 1.3  // in figure radii under the center
	capsLockBelow = 1    // in rows under the status
	maxDots       = 24   // longer passwords show no more
)

// Status is what the line under the figure reports.
type Status struct {
	Typed     int // runes typed so far
	Verifying bool
	Wrong     bool
	CapsLock  bool
}

// Glyphs are the two sizes of one font.
type Glyphs struct {
	Figure *render.Glyphs
	Status *render.Glyphs
}

// NewGlyphs takes the figure's size, in buffer pixels.
func NewGlyphs(font *sfnt.Font, px float64) Glyphs {
	return Glyphs{Figure: render.NewGlyphs(font, px), Status: render.NewGlyphs(font, px*statusScale)}
}

// Screen is what one output shows, at one size and scale.
type Screen struct {
	Theme  *theme.Theme
	Figure render.Layer
	Status render.Layer
}

// NewScreen is empty until Draw.
func NewScreen(w, h int, g Glyphs, t *theme.Theme) *Screen {
	return &Screen{
		Theme:  t,
		Figure: render.Layer{Canvas: render.NewCanvas(w, h, g.Figure.CellW, g.Figure.CellH, t), Glyphs: g.Figure},
		Status: render.Layer{Canvas: render.NewCanvas(w, h, g.Status.CellW, g.Status.CellH, t), Glyphs: g.Status},
	}
}

// Center is that of the figure, in pixels.
func (s *Screen) Center() (x, y float64) {
	return s.Figure.Canvas.W / 2, s.Figure.Canvas.H * figureCenterY
}

// Draw replaces what s showed before.
func (s *Screen) Draw(fig figure.Figure, st Status) {
	c := s.Figure.Canvas
	c.Clear()
	cx, cy := s.Center()
	r := min(c.W, c.H) * figureRadius
	fig.Draw(c, cx, cy, r)

	line := s.Status.Canvas
	line.Clear()
	row := int((cy + r*statusBelow) / line.CellH)
	switch {
	case st.Verifying:
		line.Text(row, "verifying", s.Theme.Verifying)
	case st.Wrong:
		line.Text(row, "wrong password", s.Theme.Wrong)
	case st.Typed > 0:
		line.Text(row, dots(st.Typed, line.Cols), s.Theme.Text)
	}
	if st.CapsLock {
		line.Text(row+capsLockBelow, "caps lock", s.Theme.Wrong)
	}
}

// Paint returns the pixels of f that changed.
func (s *Screen) Paint(f *render.Frame) image.Rectangle {
	return f.PaintLayers(s.Theme.Background, s.Figure, s.Status)
}

// dots is one per rune, spaced, as many as fit in cols.
func dots(runes, cols int) string {
	n := min(runes, maxDots, (cols+1)/2)
	return strings.TrimSpace(strings.Repeat("• ", n))
}
