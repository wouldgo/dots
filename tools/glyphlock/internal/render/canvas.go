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

func (c *Canvas) Plot(x, y float64, ch rune, clr color.RGBA, z float64) {
	c.Set(int(math.Floor(x/c.CellW)), int(math.Floor(y/c.CellH)), ch, clr, z)
}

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

// Frame is XRGB8888 little endian (B, G, R, X) as wl_shm wants it. Paint
// clears only the cells it painted last time, so Pix must not be written by
// anyone else between paints.
type Frame struct {
	Pix    []byte
	W, H   int
	Stride int
	drawn  []int // cell indexes painted by the last Paint
	fresh  bool  // never painted: the first Paint fills everything
}

func NewFrame(pix []byte, w, h int) *Frame {
	return &Frame{Pix: pix, W: w, H: h, Stride: w * 4, fresh: true}
}

// Paint requires the same cell size on every call; it returns the pixels
// that changed.
func (f *Frame) Paint(c *Canvas, g *Glyphs) image.Rectangle {
	bg := c.Theme.Background
	var damage image.Rectangle
	if f.fresh {
		row := make([]byte, f.Stride)
		for x := 0; x < f.W; x++ {
			row[x*4], row[x*4+1], row[x*4+2], row[x*4+3] = bg.B, bg.G, bg.R, 255
		}
		for y := 0; y < f.H; y++ {
			copy(f.Pix[y*f.Stride:], row)
		}
		f.fresh = false
		damage = image.Rect(0, 0, f.W, f.H)
	}

	for _, i := range f.drawn {
		r := f.cellRect(c, g, i)
		f.fill(r, bg)
		damage = damage.Union(r)
	}
	f.drawn = f.drawn[:0]

	for i, cell := range c.cells {
		if cell.Ch == 0 {
			continue
		}
		r := f.cellRect(c, g, i)
		f.glyph(r, g.Mask(cell.Ch), cell.Col, bg)
		f.drawn = append(f.drawn, i)
		damage = damage.Union(r)
	}
	return damage
}

func (f *Frame) cellRect(c *Canvas, g *Glyphs, i int) image.Rectangle {
	x, y := (i%c.Cols)*g.CellW, (i/c.Cols)*g.CellH
	return image.Rect(x, y, x+g.CellW, y+g.CellH).Intersect(image.Rect(0, 0, f.W, f.H))
}

func (f *Frame) fill(r image.Rectangle, clr color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		p := f.Pix[y*f.Stride+r.Min.X*4 : y*f.Stride+r.Max.X*4]
		for x := 0; x < len(p); x += 4 {
			p[x], p[x+1], p[x+2], p[x+3] = clr.B, clr.G, clr.R, 255
		}
	}
}

func (f *Frame) glyph(r image.Rectangle, mask *image.Alpha, fg, bg color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		p := f.Pix[y*f.Stride+r.Min.X*4 : y*f.Stride+r.Max.X*4]
		m := mask.Pix[(y-r.Min.Y)*mask.Stride:]
		for x := 0; x < len(p); x += 4 {
			a := uint32(m[x/4])
			p[x] = uint8((uint32(fg.B)*a + uint32(bg.B)*(255-a)) / 255)
			p[x+1] = uint8((uint32(fg.G)*a + uint32(bg.G)*(255-a)) / 255)
			p[x+2] = uint8((uint32(fg.R)*a + uint32(bg.R)*(255-a)) / 255)
			p[x+3] = 255
		}
	}
}

// RGBA copies f into a new image, for PNG output.
func (f *Frame) RGBA() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, f.W, f.H))
	for i := 0; i < f.W*f.H; i++ {
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] =
			f.Pix[i*4+2], f.Pix[i*4+1], f.Pix[i*4], 0xff
	}
	return img
}
