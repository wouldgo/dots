package figure

import (
	"math"
	"testing"

	"glyphlock/internal/geom"
	"glyphlock/internal/render"
	"glyphlock/internal/theme"
)

func TestConvexMeshIgnoresInteriorPoints(t *testing.T) {
	points := []geom.Vec3{
		{X: -1, Y: -1, Z: -1}, {X: 1, Y: -1, Z: -1}, {Y: 1, Z: -1}, {Z: 1},
		{Y: -0.2, Z: -0.5}, // interior
	}
	m := ConvexMesh(points)
	if len(m.Faces) != 4 || len(m.Edges) != 6 {
		t.Fatalf("%d faces, %d edges, want a tetrahedron", len(m.Faces), len(m.Edges))
	}
	for _, f := range m.Faces {
		for _, vi := range f {
			if vi == 4 {
				t.Fatal("the interior point is a corner")
			}
		}
	}
}

func TestSolidComesToRestAndStopsRedrawing(t *testing.T) {
	s := NewSolid(cubeCorners())
	if !s.Update(0, []Event{Typed}) {
		t.Fatal("a pushed solid reports rest")
	}
	steps := 0
	for s.Update(1.0/60, nil) {
		steps++
		if steps > 60*60 {
			t.Fatal("still moving after a minute")
		}
	}
	if s.Spin != (geom.Vec3{}) {
		t.Fatalf("at rest with spin %v", s.Spin)
	}
}

func TestSpinNeverExceedsMaxSpin(t *testing.T) {
	s := NewSolid(cubeCorners())
	keys := make([]Event, 100)
	for i := range keys {
		keys[i] = Typed
	}
	s.Update(0, append(keys, Wrong))
	if l := s.Spin.Len(); l > s.MaxSpin+1e-9 {
		t.Fatalf("spin %v over %v", l, s.MaxSpin)
	}
}

func TestBrakesSlowTheSpin(t *testing.T) {
	for _, e := range []Event{Deleted, Cleared} {
		s := NewSolid(cubeCorners())
		s.Spin = geom.Vec3{X: 0, Y: 5, Z: 0}
		s.Update(0, []Event{e})
		if s.Spin.Len() >= 5 {
			t.Errorf("event %d left spin %v", e, s.Spin.Len())
		}
	}
}

func TestUnknownFigureIsAnError(t *testing.T) {
	if _, _, err := New("tesseract"); err == nil {
		t.Fatal("accepted an unknown figure")
	}
}

func TestEdgesAreOneCellPerStepOfTheLongerAxis(t *testing.T) {
	th := theme.Default()
	cases := []struct{ a, b geom.Vec2 }{
		{geom.Vec2{X: 5, Y: 10}, geom.Vec2{X: 95, Y: 10}},  // horizontal, 10 cells
		{geom.Vec2{X: 5, Y: 10}, geom.Vec2{X: 95, Y: 190}}, // diagonal in cells: 10 x 10
		{geom.Vec2{X: 5, Y: 10}, geom.Vec2{X: 35, Y: 190}}, // steep: 4 x 10
		{geom.Vec2{X: 95, Y: 190}, geom.Vec2{X: 5, Y: 10}}, // reversed
	}
	for _, tc := range cases {
		c := render.NewCanvas(200, 400, 10, 20, &th)
		drawEdge(c, tc.a, tc.b, 0, 0, th.Edge, false)
		dx := math.Abs(math.Floor(tc.b.X/10) - math.Floor(tc.a.X/10))
		dy := math.Abs(math.Floor(tc.b.Y/20) - math.Floor(tc.a.Y/20))
		if got, want := countSet(c), int(max(dx, dy))+1; got != want {
			t.Errorf("%v -> %v: %d cells, want %d", tc.a, tc.b, got, want)
		}
	}
}

func TestDashedEdgesSkipEveryOtherCell(t *testing.T) {
	th := theme.Default()
	c := render.NewCanvas(200, 40, 10, 20, &th)
	drawEdge(c, geom.Vec2{X: 5, Y: 10}, geom.Vec2{X: 95, Y: 10}, 0, 0, th.Edge, true)
	if got := countSet(c); got != 5 {
		t.Fatalf("%d cells of 10, want 5", got)
	}
}

func TestSlopeRune(t *testing.T) {
	cases := []struct {
		d    geom.Vec2
		want rune
	}{
		{geom.Vec2{X: 1, Y: 0}, '-'}, {geom.Vec2{X: -1, Y: 0}, '-'},
		{geom.Vec2{X: 0, Y: 1}, '|'}, {geom.Vec2{X: 0, Y: -1}, '|'},
		{geom.Vec2{X: 1, Y: -1}, '/'}, {geom.Vec2{X: -1, Y: 1}, '/'}, // y grows down: up-right is /
		{geom.Vec2{X: 1, Y: 1}, '\\'}, {geom.Vec2{X: -1, Y: -1}, '\\'},
	}
	for _, tc := range cases {
		if got := slopeRune(tc.d); got != tc.want {
			t.Errorf("slopeRune(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func cubeCorners() []geom.Vec3 {
	var corners []geom.Vec3
	for _, x := range []float64{-1, 1} {
		for _, y := range []float64{-1, 1} {
			for _, z := range []float64{-1, 1} {
				corners = append(corners, geom.Vec3{X: x, Y: y, Z: z})
			}
		}
	}
	return corners
}

func countSet(c *render.Canvas) int {
	n := 0
	for row := range c.Rows {
		for col := range c.Cols {
			if c.At(col, row).Ch != 0 {
				n++
			}
		}
	}
	return n
}
