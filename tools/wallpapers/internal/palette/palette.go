// Package palette is the gruvbox dark palette and the color math on it.
package palette

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
)

// colors is gruvbox dark; the _b names are the bright variants.
var colors = map[string]string{
	"bg0_h": "#1d2021", "bg": "#282828", "fg0": "#fbf1c7",
	"red": "#cc241d", "red_b": "#fb4934",
	"green": "#98971a", "green_b": "#b8bb26",
	"yellow": "#d79921", "yellow_b": "#fabd2f",
	"blue": "#458588", "blue_b": "#83a598",
	"purple": "#b16286", "purple_b": "#d3869b",
	"aqua": "#689d6a", "aqua_b": "#8ec07c",
	"orange": "#d65d0e", "orange_b": "#fe8019",
}

// Rec. 709 luma weights, for sRGB primaries.
const (
	lumaR = 0.2126
	lumaG = 0.7152
	lumaB = 0.0722
)

// RGB channels are 0..255 but unclamped: only RGBA clamps.
type RGB struct{ R, G, B float64 }

// Named fails on a name the palette lacks.
func Named(name string) (RGB, error) {
	hex, ok := colors[name]
	if !ok {
		return RGB{}, fmt.Errorf("unknown color %q", name)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return RGB{}, fmt.Errorf("bad color %q: %w", hex, err)
	}
	return RGB{float64((v >> 16) & 0xff), float64((v >> 8) & 0xff), float64(v & 0xff)}, nil
}

// Scale does not clamp, so weighted sums of colors stay exact.
func (c RGB) Scale(k float64) RGB { return RGB{c.R * k, c.G * k, c.B * k} }

// Add does not clamp, as Scale.
func (c RGB) Add(o RGB) RGB { return RGB{c.R + o.R, c.G + o.G, c.B + o.B} }

// Mix does not clamp t: 0 is c, 1 is o.
func (c RGB) Mix(o RGB, t float64) RGB { return c.Scale(1 - t).Add(o.Scale(t)) }

// Luma weighs the gamma-encoded channels: perceived brightness, not physical
// luminance.
func (c RGB) Luma() float64 { return lumaR*c.R + lumaG*c.G + lumaB*c.B }

// RGBA rounds and clamps each channel; the result is opaque.
func (c RGB) RGBA() color.RGBA {
	return color.RGBA{channel(c.R), channel(c.G), channel(c.B), 0xff}
}

func channel(v float64) uint8 {
	return uint8(math.Round(math.Max(0, math.Min(255, v))))
}
