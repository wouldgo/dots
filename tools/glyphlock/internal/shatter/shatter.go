// Package shatter breaks a lock screen into flying characters: the cells
// vanish in a wave from the figure outward, and what is behind shows through.
package shatter

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"glyphlock/internal/render"
	"glyphlock/internal/scene"
	"glyphlock/internal/theme"
)

// Times are in seconds, speeds and gravity in screen heights.
const (
	waveTime   = 0.75 // from the center to the farthest corner
	waveJitter = 0.15 // ragged front
	flashTime  = 0.07 // a cell lights up this long before it breaks

	debrisShare = 0.35 // of the empty cells that throw a character
	minLife     = 0.35
	maxLife     = 0.8
	minSpeed    = 0.15
	maxSpeed    = 0.75
	gravity     = 1.3
)

// debrisRamp is what a piece wears down to over its life.
var debrisRamp = []rune{'#', '%', '*', '+', ':', '.'}

// look is how a cell appears; the zero look is the untouched lock screen.
type look struct {
	ch   rune // 0 for none
	col  color.RGBA
	gone bool // transparent behind ch
}

type piece struct {
	cell    int     // where it breaks off
	x, y    float64 // center of cell, in pixels
	vx, vy  float64 // pixels per second
	gravity float64
	life    float64
	ch      rune // its character on the lock screen, 0 for none
	col     color.RGBA
}

// Shatter is one output's animation, a function of the time since the start.
type Shatter struct {
	glyphs     *render.Glyphs
	theme      *theme.Theme
	intact     *render.Frame
	cols, rows int       // the last ones may stick out of the screen
	breakAt    []float64 // by cell
	pieces     []piece
	duration   float64

	next  []look // scratch for Paint
	shown []look // by the last Paint, whatever its buffer
}

// New copies s as drawn now.
func New(s *scene.Screen) *Shatter {
	c, g := s.Figure.Canvas, s.Figure.Glyphs
	w, h := int(c.W), int(c.H)
	intact := render.NewFrame(make([]byte, w*h*render.BytesPerPixel), w, h)
	s.Paint(intact)

	cols, rows := (w+g.CellW-1)/g.CellW, (h+g.CellH-1)/g.CellH
	cx, cy := s.Center()
	farthest := math.Hypot(max(cx, c.W-cx), max(cy, c.H-cy))
	breakAt := make([]float64, cols*rows)
	var pieces []piece
	var duration float64
	for i := range breakAt {
		x, y := c.CellCenter(i%cols, i/cols)
		dist := math.Hypot(x-cx, y-cy)
		breakAt[i] = flashTime + dist/farthest*waveTime + rand.Float64()*waveJitter
		duration = max(duration, breakAt[i])

		ch, col := lettering(s, x, y)
		if col == (color.RGBA{}) {
			if rand.Float64() >= debrisShare {
				continue
			}
			col = s.Theme.BackEdge
		}
		speed := between(minSpeed, maxSpeed) * c.H
		angle := math.Atan2(y-cy, x-cx) + between(-0.5, 0.5)
		p := piece{
			cell:    i,
			x:       x,
			y:       y,
			vx:      speed * math.Cos(angle),
			vy:      speed * math.Sin(angle),
			gravity: gravity * c.H,
			life:    between(minLife, maxLife),
			ch:      ch,
			col:     col,
		}
		pieces = append(pieces, p)
		duration = max(duration, breakAt[i]+p.life)
	}
	return &Shatter{
		glyphs:   g,
		theme:    s.Theme,
		intact:   intact,
		cols:     cols,
		rows:     rows,
		breakAt:  breakAt,
		pieces:   pieces,
		duration: duration,
		next:     make([]look, cols*rows),
		shown:    make([]look, cols*rows),
	}
}

// lettering finds what s shows at pixel x, y. The status line gives only its
// color: its characters are larger than a cell. Nothing there is the zero
// color.
func lettering(s *scene.Screen, x, y float64) (rune, color.RGBA) {
	if cell := s.Figure.Canvas.AtPixel(x, y); cell.Ch != 0 {
		return cell.Ch, cell.Col
	}
	if cell := s.Status.Canvas.AtPixel(x, y); cell.Ch != 0 {
		return 0, cell.Col
	}
	return 0, color.RGBA{}
}

func between(lo, hi float64) float64 { return lo + rand.Float64()*(hi-lo) }

// Duration is when nothing is left on the screen.
func (s *Shatter) Duration() float64 { return s.duration }

// Buffer is a frame Paint brings up to date from what it last held.
type Buffer struct {
	frame *render.Frame
	holds []look
}

// NewBuffer overwrites f, which must have the size of the screen, with the
// whole lock screen.
func (s *Shatter) NewBuffer(f *render.Frame) *Buffer {
	f.Copy(f.Bounds(), s.intact)
	return &Buffer{frame: f, holds: make([]look, len(s.next))}
}

// Paint draws the screen at time t. It returns the pixels that differ from
// the previous Paint, into this buffer or another.
func (s *Shatter) Paint(b *Buffer, t float64) image.Rectangle {
	s.lay(t)
	var damage image.Rectangle
	for i, l := range s.next {
		if l == s.shown[i] && l == b.holds[i] {
			continue
		}
		r := b.frame.CellRect(s.glyphs, i%s.cols, i/s.cols)
		if l != s.shown[i] {
			damage = damage.Union(r)
		}
		if l != b.holds[i] {
			s.paintCell(b.frame, r, l)
		}
	}
	copy(s.shown, s.next)
	copy(b.holds, s.next)
	return damage
}

func (s *Shatter) paintCell(f *render.Frame, r image.Rectangle, l look) {
	bg := s.theme.Background
	if l.gone {
		bg = color.RGBA{}
	}
	switch {
	case l.ch != 0:
		f.Glyph(r, s.glyphs.Mask(l.ch), l.col, bg)
	case l.gone:
		f.Fill(r, bg)
	default:
		f.Copy(r, s.intact)
	}
}

// lay fills next with the looks at time t.
func (s *Shatter) lay(t float64) {
	for i, at := range s.breakAt {
		s.next[i] = look{ch: 0, col: color.RGBA{}, gone: t >= at}
	}
	for _, p := range s.pieces {
		age := t - s.breakAt[p.cell]
		switch {
		case age <= -flashTime || age >= p.life:
		case age < 0:
			s.next[p.cell] = look{ch: p.rune(0), col: s.theme.Edge, gone: false}
		default:
			x := p.x + p.vx*age
			y := p.y + p.vy*age + p.gravity*age*age/2
			col, row := int(math.Floor(x))/s.glyphs.CellW, int(math.Floor(y))/s.glyphs.CellH
			if x < 0 || y < 0 || col >= s.cols || row >= s.rows {
				continue
			}
			cell := &s.next[row*s.cols+col]
			cell.ch = p.rune(age / p.life)
			cell.col = theme.Mix(s.theme.Edge, p.col, 2*age/p.life)
		}
	}
}

// rune keeps the piece's own character for the first part of its life; worn
// is the share already lived, under 1.
func (p *piece) rune(worn float64) rune {
	i := int(worn * float64(len(debrisRamp)))
	if p.ch != 0 && i < len(debrisRamp)/2 {
		return p.ch
	}
	return debrisRamp[i]
}
