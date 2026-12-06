package main

import (
	"image/color"
	"log"
	"math"
	"strconv"
)

// Gruvbox dark; the _b names are the bright variants
var palette = map[string]string{
	"bg0_h": "#1d2021", "bg": "#282828", "fg0": "#fbf1c7",
	"red": "#cc241d", "red_b": "#fb4934",
	"green": "#98971a", "green_b": "#b8bb26",
	"yellow": "#d79921", "yellow_b": "#fabd2f",
	"blue": "#458588", "blue_b": "#83a598",
	"purple": "#b16286", "purple_b": "#d3869b",
	"aqua": "#689d6a", "aqua_b": "#8ec07c",
	"orange": "#d65d0e", "orange_b": "#fe8019",
}

// One color as three channels in 0..255, floats for the math
type rgb struct{ R, G, B float64 }

func named(name string) rgb {
	hex, ok := palette[name]
	if !ok {
		log.Fatalf("unknown color %q", name)
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		log.Fatalf("bad color %q: %v", hex, err)
	}
	return rgb{float64((v >> 16) & 0xff), float64((v >> 8) & 0xff), float64(v & 0xff)}
}

func (c rgb) scale(k float64) rgb { return rgb{c.R * k, c.G * k, c.B * k} }
func (c rgb) add(o rgb) rgb       { return rgb{c.R + o.R, c.G + o.G, c.B + o.B} }

// Mix from c (t = 0) to o (t = 1)
func (c rgb) mix(o rgb, t float64) rgb { return c.scale(1 - t).add(o.scale(t)) }

func (c rgb) luma() float64 { return 0.2126*c.R + 0.7152*c.G + 0.0722*c.B }

func (c rgb) rgba() color.RGBA {
	return color.RGBA{channel(c.R), channel(c.G), channel(c.B), 255}
}

func channel(v float64) uint8 {
	return uint8(math.Round(math.Max(0, math.Min(255, v))))
}
