// Package figure is what spins on the lock screen: the Figure contract, the
// registry -figure picks from, and Solid, the convex solid with inertia.
// Concrete figures live in package solids and register themselves.
package figure

import (
	"fmt"
	"math/rand/v2"
	"sort"

	"glyphlock/internal/render"
)

// Event is what happened on the lock screen since the last Update.
type Event int

// Typed and Deleted are one rune each, whatever its bytes.
const (
	Typed Event = iota
	Deleted
	Cleared // the whole password, with Escape or Ctrl+U
	Submitted
	Wrong
)

// Figure state is shared by every output: Update runs once per frame of
// any output, Draw once per output.
type Figure interface {
	// Update returns false once at rest: redrawing stops until an event.
	// events is reused after the call, so it must not be kept.
	Update(dt float64, events []Event) bool
	// Draw paints centered at cx, cy, r pixels from center to farthest point.
	Draw(c *render.Canvas, cx, cy, r float64)
}

// Random is the -figure value that picks any registered figure.
const Random = "random"

var registry = map[string]func() Figure{}

// Register must run from init(): the registry is not safe for concurrent
// use. A duplicate name panics, as two files claiming one name is a build
// mistake.
func Register(name string, newFigure func() Figure) {
	if _, dup := registry[name]; dup || name == Random {
		panic(fmt.Sprintf("figure %q registered twice or reserved", name))
	}
	registry[name] = newFigure
}

// Names is sorted, without Random.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// New resolves Random to a registered name, returned with the figure.
func New(name string) (Figure, string, error) {
	names := Names()
	if name == Random && len(names) > 0 {
		name = names[rand.IntN(len(names))]
	}
	newFigure, ok := registry[name]
	if !ok {
		return nil, "", fmt.Errorf("unknown figure %q, known: %s %v", name, Random, names)
	}
	return newFigure(), name, nil
}
