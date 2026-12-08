// Package solids registers the convex figures: one file per figure, an
// init() calling figure.Register with the corners only.
package solids

import (
	"glyphlock/internal/figure"
	"glyphlock/internal/geom"
)

func init() {
	figure.Register("cube", newCube)
}

func newCube() figure.Figure {
	var corners []geom.Vec3
	for _, x := range []float64{-1, 1} {
		for _, y := range []float64{-1, 1} {
			for _, z := range []float64{-1, 1} {
				corners = append(corners, geom.Vec3{X: x, Y: y, Z: z})
			}
		}
	}
	return figure.NewSolid(corners)
}
