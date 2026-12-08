package render

import (
	"image"
	"math"
	"testing"

	"glyphlock/internal/theme"
)

func TestNearerPlotsWinAndFartherOnesAreDropped(t *testing.T) {
	th := theme.Default()
	c := NewCanvas(100, 100, 10, 20, &th)
	c.Set(1, 1, 'a', th.Edge, 0)
	c.Set(1, 1, 'b', th.Edge, -1)
	if got := c.cells[c.Cols+1].Ch; got != 'a' {
		t.Fatalf("farther plot won: %q", got)
	}
	c.Set(1, 1, 'c', th.Edge, 0)
	if got := c.cells[c.Cols+1].Ch; got != 'c' {
		t.Fatalf("a tie kept the old one: %q", got)
	}
}

func TestPlotsOutsideTheGridAreIgnored(t *testing.T) {
	th := theme.Default()
	c := NewCanvas(100, 100, 10, 20, &th)
	for _, p := range [][2]int{{-1, 0}, {0, -1}, {c.Cols, 0}, {0, c.Rows}} {
		c.Set(p[0], p[1], 'x', th.Edge, 0)
	}
	if n := countSet(c); n != 0 {
		t.Fatalf("%d cells set", n)
	}
}

func TestTextIsOverEverythingAndCentered(t *testing.T) {
	th := theme.Default()
	c := NewCanvas(100, 100, 10, 20, &th) // 10 columns
	c.Set(4, 2, 'z', th.Edge, math.MaxFloat64)
	c.Text(2, "ab", th.Text)
	if a, b := c.cells[2*c.Cols+4].Ch, c.cells[2*c.Cols+5].Ch; a != 'a' || b != 'b' {
		t.Fatalf("row reads %q%q", a, b)
	}
}

func TestClearEmptiesEveryCell(t *testing.T) {
	th := theme.Default()
	c := NewCanvas(100, 100, 10, 20, &th)
	c.Text(0, "abc", th.Text)
	c.Clear()
	if n := countSet(c); n != 0 {
		t.Fatalf("%d cells left", n)
	}
	c.Set(0, 0, 'x', th.Edge, -1e300)
	if countSet(c) != 1 {
		t.Fatal("a cleared cell refused a far plot")
	}
}

// pixel reads f at x, y as R, G, B.
func pixel(f *Frame, x, y int) [3]uint8 {
	i := y*f.Stride + x*4
	return [3]uint8{f.Pix[i+2], f.Pix[i+1], f.Pix[i]}
}

func TestACellGoneFromTheCanvasIsBackgroundInTheNextFrame(t *testing.T) {
	th := theme.Default()
	g := NewGlyphs(LoadFont(testFont), 16)
	w, h := g.CellW*4, g.CellH*2
	c := NewCanvas(w, h, g.CellW, g.CellH, &th)
	f := NewFrame(make([]byte, w*h*4), w, h)
	bg := [3]uint8{th.Background.R, th.Background.G, th.Background.B}

	c.Set(1, 0, '#', th.Edge, 0)
	first := f.Paint(c, g)
	if first != image.Rect(0, 0, w, h) {
		t.Fatalf("first paint damaged %v, want everything", first)
	}
	painted := false
	for y := 0; y < g.CellH; y++ {
		for x := g.CellW; x < 2*g.CellW; x++ {
			painted = painted || pixel(f, x, y) != bg
		}
	}
	if !painted {
		t.Fatal("'#' left no pixel")
	}

	c.Clear()
	damage := f.Paint(c, g)
	if want := image.Rect(g.CellW, 0, 2*g.CellW, g.CellH); damage != want {
		t.Fatalf("damage %v, want the cleared cell %v", damage, want)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if pixel(f, x, y) != bg {
				t.Fatalf("pixel %d,%d is %v, not background", x, y, pixel(f, x, y))
			}
		}
	}
}

func countSet(c *Canvas) int {
	n := 0
	for _, cell := range c.cells {
		if cell.Ch != 0 {
			n++
		}
	}
	return n
}
