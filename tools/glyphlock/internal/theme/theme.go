// Package theme holds the colors everything is painted with, read from an
// alacritty-style TOML file.
package theme

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Theme colors are opaque: Mix and the renderer ignore alpha.
type Theme struct {
	Background color.RGBA
	Edge       color.RGBA // edges and corners in front
	BackEdge   color.RGBA // edges behind, dashed
	Glow       color.RGBA // shading inside the front faces, next to the edges
	Text       color.RGBA
	Verifying  color.RGBA
	Wrong      color.RGBA
}

// gruvbox is gruvbox dark, as the rest of the desktop.
var gruvbox = Theme{
	Background: Hex(0x282828),
	Edge:       Hex(0xfabd2f),
	BackEdge:   Hex(0x665c54),
	Glow:       Hex(0xd79921),
	Text:       Hex(0xebdbb2),
	Verifying:  Hex(0x83a598),
	Wrong:      Hex(0xfb4934),
}

type fileConfig struct {
	Colors map[string]string `toml:"colors"`
}

// Default returns a copy: callers may change it freely.
func Default() Theme { return gruvbox }

// DefaultPath does not check that the file exists.
func DefaultPath() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("config path: %w", err)
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "glyphlock", "glyphlock.toml"), nil
}

// Load overlays path on Default(). A missing file is an error only
// when required; unknown keys always are, so a typo never passes silently.
func Load(path string, required bool) (Theme, error) {
	t := Default()
	var cfg fileConfig
	md, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) && !required {
		return t, nil
	}
	if err != nil {
		return t, fmt.Errorf("%s: %w", path, err)
	}
	if un := md.Undecoded(); len(un) > 0 {
		return t, fmt.Errorf("%s: unknown key %s", path, un[0])
	}
	fields := map[string]*color.RGBA{
		"background": &t.Background,
		"edge":       &t.Edge,
		"back_edge":  &t.BackEdge,
		"glow":       &t.Glow,
		"text":       &t.Text,
		"verifying":  &t.Verifying,
		"wrong":      &t.Wrong,
	}
	for k, v := range cfg.Colors {
		dst, ok := fields[k]
		if !ok {
			return t, fmt.Errorf("%s: unknown color %q", path, k)
		}
		c, err := parseColor(v)
		if err != nil {
			return t, fmt.Errorf("%s: colors.%s: %w", path, k, err)
		}
		*dst = c
	}
	return t, nil
}

// parseColor accepts alacritty's forms, "#rrggbb" and "0xrrggbb".
func parseColor(s string) (color.RGBA, error) {
	h, ok := strings.CutPrefix(strings.ToLower(s), "#")
	if !ok {
		h, ok = strings.CutPrefix(h, "0x")
	}
	if !ok || len(h) != 6 {
		return color.RGBA{}, fmt.Errorf("%q is not #rrggbb", s)
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return color.RGBA{}, fmt.Errorf("%q is not #rrggbb", s)
	}
	return Hex(uint32(v)), nil
}

// Hex takes 0xrrggbb.
func Hex(v uint32) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// Mix clamps t to 0..1: 0 is a, 1 is b.
func Mix(a, b color.RGBA, t float64) color.RGBA {
	t = max(0, min(1, t))
	return color.RGBA{R: lerp8(a.R, b.R, t), G: lerp8(a.G, b.G, t), B: lerp8(a.B, b.B, t), A: 0xff}
}

func lerp8(x, y uint8, t float64) uint8 {
	return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5)
}
