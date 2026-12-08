package recolor

import (
	"image"
	"image/color"
	"math"
	"testing"

	"wallpapers/internal/palette"
)

func TestCellAt255HasNoIndexAbove(t *testing.T) {
	i0, i1, f := cell(255)
	if i0 != lutSize-1 || i1 != lutSize-1 || f != 0 {
		t.Fatalf("cell(255) = %d, %d, %v", i0, i1, f)
	}
}

func TestCellBetweenGridPoints(t *testing.T) {
	step := 255.0 / (lutSize - 1)
	i0, i1, f := cell(step * 2.25)
	if i0 != 2 || i1 != 3 || math.Abs(f-0.25) > 1e-9 {
		t.Fatalf("cell = %d, %d, %v", i0, i1, f)
	}
}

func TestLookupIsLinearBetweenNeighborsOnEachAxis(t *testing.T) {
	table := mustLUT(t)
	step := 255.0 / (lutSize - 1)
	base := [3]int{3, 17, 30}
	for axis := range 3 {
		at := [3]float64{float64(base[0]) * step, float64(base[1]) * step, float64(base[2]) * step}
		at[axis] += step / 2
		next := base
		next[axis]++
		got := table.lookup(palette.RGB{R: at[0], G: at[1], B: at[2]})
		want := table[base[0]][base[1]][base[2]].Mix(table[next[0]][next[1]][next[2]], 0.5)
		if math.Abs(got.R-want.R)+math.Abs(got.G-want.G)+math.Abs(got.B-want.B) > 1e-6 {
			t.Fatalf("axis %d: got %v, want %v", axis, got, want)
		}
	}
}

func TestLookupAtACellCenterIsTheMeanOfItsCorners(t *testing.T) {
	table := mustLUT(t)
	step := 255.0 / (lutSize - 1)
	base := [3]int{3, 17, 30}
	var want palette.RGB
	for _, d := range [][3]int{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 1, 0}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}} {
		want = want.Add(table[base[0]+d[0]][base[1]+d[1]][base[2]+d[2]].Scale(1.0 / 8))
	}
	got := table.lookup(palette.RGB{R: (float64(base[0]) + 0.5) * step, G: (float64(base[1]) + 0.5) * step, B: (float64(base[2]) + 0.5) * step})
	if math.Abs(got.R-want.R)+math.Abs(got.G-want.G)+math.Abs(got.B-want.B) > 1e-6 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestNoTableEntryIsDarkerThanTheFloor(t *testing.T) {
	table := mustLUT(t)
	floor, err := palette.Named(floorColor)
	if err != nil {
		t.Fatal(err)
	}
	for r := range lutSize {
		for g := range lutSize {
			for b := range lutSize {
				c := table[r][g][b]
				if c.R < floor.R || c.G < floor.G || c.B < floor.B || c.R > 255 || c.G > 255 || c.B > 255 {
					t.Fatalf("entry %d,%d,%d = %v", r, g, b, c)
				}
			}
		}
	}
}

func TestStrengthZeroKeepsTheOriginalOnlyDarkened(t *testing.T) {
	src := image.NewRGBA(image.Rect(10, 10, 12, 11)) // not at the origin
	src.SetRGBA(10, 10, color.RGBA{200, 100, 40, 255})
	src.SetRGBA(11, 10, color.RGBA{0, 255, 128, 255})
	out, err := Recolor(src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds %v", out.Bounds())
	}
	for x, in := range []color.RGBA{{200, 100, 40, 255}, {0, 255, 128, 255}} {
		want := palette.RGB{R: float64(in.R), G: float64(in.G), B: float64(in.B)}.Scale(darken).RGBA()
		if got := out.RGBAAt(x, 0); got != want {
			t.Fatalf("pixel %d: got %v, want %v", x, got, want)
		}
	}
}

func mustLUT(t *testing.T) *lut {
	t.Helper()
	table, err := gruvboxLUT()
	if err != nil {
		t.Fatal(err)
	}
	return table
}
