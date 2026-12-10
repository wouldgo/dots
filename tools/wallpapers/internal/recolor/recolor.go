// Package recolor moves a photo's colors towards the gruvbox palette.
package recolor

import (
	"image"
	"math"

	"wallpapers/internal/palette"
)

// lutColors leaves out the grays, or every photo ends up gray.
var lutColors = []string{
	"bg0_h", "fg0",
	"red", "red_b", "green", "green_b", "yellow", "yellow_b",
	"blue", "blue_b", "purple", "purple_b", "aqua", "aqua_b", "orange", "orange_b",
}

// floorColor is what black lifts to.
const floorColor = "bg0_h"

const (
	lutSize = 33   // points per channel of the color table
	spread  = 60.0 // how far a palette color pulls, in 0..255 units
	darken  = 0.85 // calmer behind windows
	// weightEps keeps the division finite where every weight underflows.
	weightEps = 1e-12
	// lumaOffset keeps the luminance ratio finite around black.
	lumaOffset = 1
)

// lut maps a grid of colors to their gruvbox replacement; lookup
// interpolates between grid points.
type lut [lutSize][lutSize][lutSize]palette.RGB

func gruvboxLUT() (*lut, error) {
	targets := make([]palette.RGB, len(lutColors))
	for i, name := range lutColors {
		c, err := palette.Named(name)
		if err != nil {
			return nil, err
		}
		targets[i] = c
	}
	floor, err := palette.Named(floorColor)
	if err != nil {
		return nil, err
	}
	step := 255.0 / (lutSize - 1)

	var table lut
	for r := 0; r < lutSize; r++ {
		for g := 0; g < lutSize; g++ {
			for b := 0; b < lutSize; b++ {
				src := palette.RGB{R: float64(r) * step, G: float64(g) * step, B: float64(b) * step}
				table[r][g][b] = gruvbox(src, targets, floor)
			}
		}
	}
	return &table, nil
}

// gruvbox keeps src's luminance and takes the hue of the targets near it; no
// channel of the result is under floor's or over 255.
func gruvbox(src palette.RGB, targets []palette.RGB, floor palette.RGB) palette.RGB {
	var sum palette.RGB
	var weights float64
	for _, t := range targets {
		d := (src.R-t.R)*(src.R-t.R) + (src.G-t.G)*(src.G-t.G) + (src.B-t.B)*(src.B-t.B)
		w := math.Exp(-d / (2 * spread * spread))
		sum = sum.Add(t.Scale(w))
		weights += w
	}
	hue := sum.Scale(1 / (weights + weightEps))
	lit := hue.Scale((src.Luma() + lumaOffset) / (hue.Luma() + lumaOffset))
	return palette.RGB{R: lift(lit.R, floor.R), G: lift(lit.G, floor.G), B: lift(lit.B, floor.B)}
}

// lift maps 0..255 to floor..255, cutting v at 255 first.
func lift(v, floor float64) float64 {
	return floor + math.Min(v, 255)*(1-floor/255)
}

// lookup is exact at grid points and trilinear between them.
func (t *lut) lookup(c palette.RGB) palette.RGB {
	r0, r1, fr := cell(c.R)
	g0, g1, fg := cell(c.G)
	b0, b1, fb := cell(c.B)
	c00 := t[r0][g0][b0].Mix(t[r1][g0][b0], fr)
	c10 := t[r0][g1][b0].Mix(t[r1][g1][b0], fr)
	c01 := t[r0][g0][b1].Mix(t[r1][g0][b1], fr)
	c11 := t[r0][g1][b1].Mix(t[r1][g1][b1], fr)
	return c00.Mix(c10, fg).Mix(c01.Mix(c11, fg), fb)
}

// cell returns the grid indexes around v and its fraction between them;
// v = 255 has no index above and maps to the last one with fraction 0.
func cell(v float64) (int, int, float64) {
	x := v / 255 * (lutSize - 1)
	i := int(x)
	if i >= lutSize-1 {
		return lutSize - 1, lutSize - 1, 0
	}
	return i, i + 1, x - float64(i)
}

// Recolor returns an image with its origin at 0,0, whatever src's bounds;
// strength 0 keeps the original colors, 1 is fully gruvbox.
func Recolor(src image.Image, strength float64) (*image.RGBA, error) {
	table, err := gruvboxLUT()
	if err != nil {
		return nil, err
	}
	bounds := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := src.At(x, y).RGBA()
			original := palette.RGB{R: float64(r >> 8), G: float64(g >> 8), B: float64(b >> 8)}
			c := original.Mix(table.lookup(original), strength).Scale(darken)
			out.SetRGBA(x-bounds.Min.X, y-bounds.Min.Y, c.RGBA())
		}
	}
	return out, nil
}
