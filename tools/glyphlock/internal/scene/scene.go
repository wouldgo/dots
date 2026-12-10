// Package scene composes a lock screen frame: the figure and the status line
// under it.
package scene

import (
	"strings"

	"glyphlock/internal/figure"
	"glyphlock/internal/render"
)

const (
	figureCenterY = 0.45 // of the height
	figureRadius  = 0.28 // of the shorter side
	statusBelow   = 1.3  // in figure radii under the center
	capsLockBelow = 2    // in rows under the status
	maxDots       = 24   // longer passwords show no more
)

// Status is what the line under the figure reports.
type Status struct {
	Typed     int // runes typed so far
	Verifying bool
	Wrong     bool
	CapsLock  bool
}

// Draw clears c first: it owns the whole canvas.
func Draw(c *render.Canvas, fig figure.Figure, st Status) {
	c.Clear()
	cx, cy := c.W/2, c.H*figureCenterY
	r := min(c.W, c.H) * figureRadius
	fig.Draw(c, cx, cy, r)

	row := int((cy + r*statusBelow) / c.CellH)
	t := c.Theme
	switch {
	case st.Verifying:
		c.Text(row, "verifying", t.Verifying)
	case st.Wrong:
		c.Text(row, "wrong password", t.Wrong)
	case st.Typed > 0:
		c.Text(row, strings.TrimSpace(strings.Repeat("• ", min(st.Typed, maxDots))), t.Text)
	}
	if st.CapsLock {
		c.Text(row+capsLockBelow, "caps lock", t.Wrong)
	}
}
