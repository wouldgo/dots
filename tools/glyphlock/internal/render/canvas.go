// Package render draws a grid of characters and turns it into pixels.
package render

import (
	"image"
	"image/color"
	"math"
	"unicode/utf8"

	"glyphlock/internal/theme"
)

// Cell Z is depth, larger is nearer; an empty cell has Ch 0 and Z -Inf.
type Cell struct {
	Ch  rune
	Col color.RGBA
	Z   float64
}

// Canvas takes pixel coordinates in Plot so figures keep their shape
// whatever the cell size; cells past Cols x Rows are never drawn.
type Canvas struct {
	Cols, Rows   int
	CellW, CellH float64
	W, H         float64
	Theme        *theme.Theme
	cells        []Cell
}

// NewCanvas leaves out the cells that w and h would cut.
func NewCanvas(w, h, cellW, cellH int, t *theme.Theme) *Canvas {
	c := &Canvas{
		Cols: w / cellW, Rows: h / cellH,
		CellW: float64(cellW), CellH: float64(cellH),
		W: float64(w), H: float64(h),
		Theme: t,
	}
	c.cells = make([]Cell, c.Cols*c.Rows)
	c.Clear()
	return c
}

// Clear also forgets the depth: anything can be drawn again.
func (c *Canvas) Clear() {
	for i := range c.cells {
		c.cells[i] = Cell{Z: math.Inf(-1)}
	}
}

// Set keeps the nearer of the two at equal cell: a tie goes to the new one.
// Out-of-grid cells are ignored.
func (c *Canvas) Set(col, row int, ch rune, clr color.RGBA, z float64) {
	if col < 0 || row < 0 || col >= c.Cols || row >= c.Rows {
		return
	}
	cell := &c.cells[row*c.Cols+col]
	if z < cell.Z {
		return
	}
	*cell = Cell{Ch: ch, Col: clr, Z: z}
}

// Plot is Set at the cell that contains pixel x, y.
func (c *Canvas) Plot(x, y float64, ch rune, clr color.RGBA, z float64) {
	c.Set(int(math.Floor(x/c.CellW)), int(math.Floor(y/c.CellH)), ch, clr, z)
}

// CellCenter is in pixels.
func (c *Canvas) CellCenter(col, row int) (x, y float64) {
	return (float64(col) + 0.5) * c.CellW, (float64(row) + 0.5) * c.CellH
}

// At returns the empty Cell outside the grid.
func (c *Canvas) At(col, row int) Cell {
	if col < 0 || row < 0 || col >= c.Cols || row >= c.Rows {
		return Cell{Z: math.Inf(-1)}
	}
	return c.cells[row*c.Cols+col]
}

// AtPixel is At for the cell that contains pixel x, y.
func (c *Canvas) AtPixel(x, y float64) Cell {
	return c.At(int(math.Floor(x/c.CellW)), int(math.Floor(y/c.CellH)))
}

// Text is drawn over everything; spaces leave the cell beneath visible.
func (c *Canvas) Text(row int, s string, clr color.RGBA) {
	col := (c.Cols - utf8.RuneCountInString(s)) / 2
	for _, r := range s {
		if r != ' ' {
			c.Set(col, row, r, clr, math.Inf(1))
		}
		col++
	}
}

// BytesPerPixel is that of ARGB8888 and XRGB8888.
const BytesPerPixel = 4

// Layer is a Canvas with the glyphs its cells were sized for.
type Layer struct {
	Canvas *Canvas
	Glyphs *Glyphs
}

// Frame is ARGB8888 premultiplied, little endian (B, G, R, A), as wl_shm wants
// it. Paint clears only the cells it painted last time, so Pix must not be
// written by anyone else between paints.
type Frame struct {
	Pix    []byte
	W, H   int
	Stride int
	drawn  []image.Rectangle // cells painted by the last Paint
	fresh  bool              // never painted: the first Paint fills everything
}

// NewFrame draws into pix, w*h*BytesPerPixel long, without copying it.
func NewFrame(pix []byte, w, h int) *Frame {
	return &Frame{Pix: pix, W: w, H: h, Stride: w * BytesPerPixel, fresh: true}
}

// Paint is PaintLayers with one layer.
func (f *Frame) Paint(c *Canvas, g *Glyphs) image.Rectangle {
	return f.PaintLayers(c.Theme.Background, Layer{Canvas: c, Glyphs: g})
}

// PaintLayers returns the pixels that changed. A cell with a glyph hides the
// layers before it, its background included.
func (f *Frame) PaintLayers(bg color.RGBA, layers ...Layer) image.Rectangle {
	var damage image.Rectangle
	if f.fresh {
		damage = f.Bounds()
		f.Fill(damage, bg)
		f.fresh = false
	}

	for _, r := range f.drawn {
		f.Fill(r, bg)
		damage = damage.Union(r)
	}
	f.drawn = f.drawn[:0]

	for _, l := range layers {
		for i, cell := range l.Canvas.cells {
			if cell.Ch == 0 {
				continue
			}
			r := f.CellRect(l.Glyphs, i%l.Canvas.Cols, i/l.Canvas.Cols)
			f.Glyph(r, l.Glyphs.Mask(cell.Ch), cell.Col, bg)
			f.drawn = append(f.drawn, r)
			damage = damage.Union(r)
		}
	}
	return damage
}

// Bounds is the whole of f.
func (f *Frame) Bounds() image.Rectangle { return image.Rect(0, 0, f.W, f.H) }

// CellRect is cut at the edges of f.
func (f *Frame) CellRect(g *Glyphs, col, row int) image.Rectangle {
	x, y := col*g.CellW, row*g.CellH
	return image.Rect(x, y, x+g.CellW, y+g.CellH).Intersect(f.Bounds())
}

// span is the bytes of row y between the sides of r.
func (f *Frame) span(r image.Rectangle, y int) []byte {
	row := y * f.Stride
	return f.Pix[row+r.Min.X*BytesPerPixel : row+r.Max.X*BytesPerPixel]
}

// Copy takes the pixels of r from src, which must have the size of f.
func (f *Frame) Copy(r image.Rectangle, src *Frame) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(f.span(r, y), src.span(r, y))
	}
}

// Fill requires r inside f; the zero color makes it transparent.
func (f *Frame) Fill(r image.Rectangle, clr color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		p := f.span(r, y)
		for x := 0; x < len(p); x += BytesPerPixel {
			p[x], p[x+1], p[x+2], p[x+3] = clr.B, clr.G, clr.R, clr.A
		}
	}
}

// Glyph replaces r with the glyph over bg, opaque or the zero color.
func (f *Frame) Glyph(r image.Rectangle, mask *image.Alpha, fg, bg color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		p := f.span(r, y)
		m := mask.Pix[(y-r.Min.Y)*mask.Stride:]
		for x := 0; x < len(p); x += BytesPerPixel {
			a := uint32(m[x/BytesPerPixel])
			if a == 0 { // most of a cell, and idle frames are mostly this
				p[x], p[x+1], p[x+2], p[x+3] = bg.B, bg.G, bg.R, bg.A
				continue
			}
			p[x] = uint8((uint32(fg.B)*a + uint32(bg.B)*(255-a)) / 255)
			p[x+1] = uint8((uint32(fg.G)*a + uint32(bg.G)*(255-a)) / 255)
			p[x+2] = uint8((uint32(fg.R)*a + uint32(bg.R)*(255-a)) / 255)
			p[x+3] = uint8((uint32(fg.A)*a + uint32(bg.A)*(255-a)) / 255)
		}
	}
}

// RGBA copies f into a new image, for PNG output.
func (f *Frame) RGBA() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	for i := 0; i < len(img.Pix); i += BytesPerPixel {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = f.Pix[i+2], f.Pix[i+1], f.Pix[i], 0xff
	}
	return img
}
