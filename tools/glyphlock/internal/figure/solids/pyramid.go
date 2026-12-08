package solids

import (
	"glyphlock/internal/figure"
	"glyphlock/internal/geom"
)

// pyramidHeight is Giza's, against a base side of 2.
const pyramidHeight = 1.27

func init() {
	figure.Register("pyramid", newPyramid)
}

func newPyramid() figure.Figure {
	return figure.NewSolid([]geom.Vec3{
		{Y: pyramidHeight},
		{X: -1, Z: -1}, {X: 1, Z: -1}, {X: 1, Z: 1}, {X: -1, Z: 1},
	})
}
