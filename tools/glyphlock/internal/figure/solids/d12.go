package solids

import (
	"math"

	"glyphlock/internal/figure"
	"glyphlock/internal/geom"
)

func init() {
	figure.Register("d12", newD12)
}

// newD12 is the regular dodecahedron: the cube's corners plus three golden
// rectangles.
func newD12() figure.Figure {
	phi := (1 + math.Sqrt(5)) / 2
	var corners []geom.Vec3
	for _, a := range []float64{-1, 1} {
		for _, b := range []float64{-1, 1} {
			for _, c := range []float64{-1, 1} {
				corners = append(corners, geom.Vec3{X: a, Y: b, Z: c})
			}
			corners = append(corners,
				geom.Vec3{Y: a / phi, Z: b * phi},
				geom.Vec3{X: a / phi, Y: b * phi},
				geom.Vec3{X: a * phi, Z: b / phi},
			)
		}
	}
	return figure.NewSolid(corners)
}
