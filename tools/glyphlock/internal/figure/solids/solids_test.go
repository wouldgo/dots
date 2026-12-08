package solids

import (
	"math"
	"slices"
	"testing"

	"glyphlock/internal/figure"
	"glyphlock/internal/geom"
)

// Every registered figure that is a Solid must be a closed convex polyhedron.
func TestRegisteredSolidsAreClosedConvexMeshes(t *testing.T) {
	want := map[string]struct{ faces, edges, sides int }{
		"cube":    {6, 12, 4},
		"pyramid": {5, 8, 0}, // mixed sides
		"d12":     {12, 30, 5},
	}
	for _, name := range figure.Names() {
		fig, _, err := figure.New(name)
		if err != nil {
			t.Fatal(err)
		}
		s, ok := fig.(*figure.Solid)
		if !ok {
			continue
		}
		m := s.Mesh
		if w, ok := want[name]; ok && (len(m.Faces) != w.faces || len(m.Edges) != w.edges) {
			t.Errorf("%s: %d faces, %d edges, want %d and %d", name, len(m.Faces), len(m.Edges), w.faces, w.edges)
		}
		if v, e, f := len(m.Verts), len(m.Edges), len(m.Faces); v-e+f != 2 {
			t.Errorf("%s: Euler V-E+F = %d", name, v-e+f)
		}
		var farthest float64
		for _, v := range m.Verts {
			farthest = max(farthest, v.Len())
		}
		if math.Abs(farthest-1) > 1e-9 {
			t.Errorf("%s: farthest corner at %v", name, farthest)
		}
		uses := map[[2]int]int{}
		for fi, f := range m.Faces {
			if w := want[name].sides; w > 0 && len(f) != w {
				t.Errorf("%s: face %d has %d sides", name, fi, len(f))
			}
			for i := range f {
				uses[undirected(f[i], f[(i+1)%len(f)])]++
			}
			// Counterclockwise from outside: the winding normal points away
			// from the center at every corner
			var c geom.Vec3
			for _, vi := range f {
				c = c.Add(m.Verts[vi])
			}
			for i := range f {
				a, b, cc := m.Verts[f[i]], m.Verts[f[(i+1)%len(f)]], m.Verts[f[(i+2)%len(f)]]
				if b.Sub(a).Cross(cc.Sub(b)).Dot(c) <= 0 {
					t.Errorf("%s: face %d not counterclockwise from outside", name, fi)
					break
				}
			}
		}
		for e, n := range uses {
			if n != 2 {
				t.Errorf("%s: edge %v in %d faces", name, e, n)
			}
		}
	}
}

func TestRandomPicksARegisteredFigure(t *testing.T) {
	for range 20 {
		_, name, err := figure.New("random")
		if !slices.Contains(figure.Names(), name) || err != nil {
			t.Fatalf("random gave %q, %v", name, err)
		}
	}
}

func undirected(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}
