package main

import (
	"image"
	_ "image/jpeg"
	"math"
)

// Colors a photo moves towards: the accents, plus the darkest and the
// lightest. No grays, or everything ends up gray.
var lutColors = []string{
	"bg0_h", "fg0",
	"red", "red_b", "green", "green_b", "yellow", "yellow_b",
	"blue", "blue_b", "purple", "purple_b", "aqua", "aqua_b", "orange", "orange_b",
}

const (
	lutSize = 33   // points per channel of the color table
	spread  = 60.0 // how far a palette color pulls, in 0..255 units
	darken  = 0.85 // calmer behind windows
)

// Color table: for a grid of colors, the gruvbox color each one becomes.
// Colors in between are interpolated by lookup.
type lut [lutSize][lutSize][lutSize]rgb

// Every color moves towards the palette colors close to it (the hue),
// keeping its own luminance (the light). Black lifts to bg0_h.
func gruvboxLUT() *lut {
	targets := make([]rgb, len(lutColors))
	for i, name := range lutColors {
		targets[i] = named(name)
	}
	floor := named("bg0_h")
	step := 255.0 / (lutSize - 1)

	var table lut
	for r := 0; r < lutSize; r++ {
		for g := 0; g < lutSize; g++ {
			for b := 0; b < lutSize; b++ {
				src := rgb{float64(r) * step, float64(g) * step, float64(b) * step}

				var sum rgb
				var weights float64
				for _, t := range targets {
					d := (src.R-t.R)*(src.R-t.R) + (src.G-t.G)*(src.G-t.G) + (src.B-t.B)*(src.B-t.B)
					w := math.Exp(-d / (2 * spread * spread))
					sum = sum.add(t.scale(w))
					weights += w
				}
				out := sum.scale(1 / (weights + 1e-12))

				out = out.scale((src.luma() + 1) / (out.luma() + 1))
				out = rgb{math.Min(out.R, 255), math.Min(out.G, 255), math.Min(out.B, 255)}

				out = rgb{
					floor.R + out.R*(1-floor.R/255),
					floor.G + out.G*(1-floor.G/255),
					floor.B + out.B*(1-floor.B/255),
				}
				table[r][g][b] = out
			}
		}
	}
	return &table
}

// The color c becomes: trilinear interpolation between the 8 table points
// around it
func (t *lut) lookup(c rgb) rgb {
	r0, r1, fr := cell(c.R)
	g0, g1, fg := cell(c.G)
	b0, b1, fb := cell(c.B)
	c00 := t[r0][g0][b0].mix(t[r1][g0][b0], fr)
	c10 := t[r0][g1][b0].mix(t[r1][g1][b0], fr)
	c01 := t[r0][g0][b1].mix(t[r1][g0][b1], fr)
	c11 := t[r0][g1][b1].mix(t[r1][g1][b1], fr)
	return c00.mix(c10, fg).mix(c01.mix(c11, fg), fb)
}

// Table index below v, the one above, and how far v is between them
func cell(v float64) (int, int, float64) {
	x := v / 255 * (lutSize - 1)
	i := int(x)
	if i >= lutSize-1 {
		return lutSize - 1, lutSize - 1, 0
	}
	return i, i + 1, x - float64(i)
}

func recolor(src image.Image, strength float64) *image.RGBA {
	table := gruvboxLUT()
	bounds := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := src.At(x, y).RGBA()
			original := rgb{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
			c := original.mix(table.lookup(original), strength).scale(darken)
			out.SetRGBA(x-bounds.Min.X, y-bounds.Min.Y, c.rgba())
		}
	}
	return out
}
