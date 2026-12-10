package figure

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"glyphlock/internal/geom"
)

// planeEps is the distance under which a corner counts as on a face plane.
const planeEps = 1e-6

// Mesh faces list corner indexes counterclockwise seen from outside; every
// edge belongs to exactly two faces.
type Mesh struct {
	Verts []geom.Vec3
	Faces [][]int
	Edges [][2]int
}

// ConvexMesh expects points in convex position; the result is centered on
// their mean and scaled so the farthest corner is at distance 1.
func ConvexMesh(points []geom.Vec3) Mesh {
	verts := normalize(points)
	var faces [][]int
	seen := map[string]bool{}
	n := len(verts)
	for a := 0; a < n; a++ {
		for b := a + 1; b < n; b++ {
			for c := b + 1; c < n; c++ {
				face, ok := supportingFace(verts, a, b, c)
				if !ok {
					continue
				}
				key := fmt.Sprint(face.corners)
				if seen[key] {
					continue
				}
				seen[key] = true
				faces = append(faces, orderAround(verts, face.corners, face.normal))
			}
		}
	}
	return Mesh{Verts: verts, Faces: faces, Edges: faceEdges(faces)}
}

func normalize(points []geom.Vec3) []geom.Vec3 {
	var center geom.Vec3
	for _, p := range points {
		center = center.Add(p)
	}
	center = center.Scale(1 / float64(len(points)))
	var radius float64
	verts := make([]geom.Vec3, len(points))
	for i, p := range points {
		verts[i] = p.Sub(center)
		radius = max(radius, verts[i].Len())
	}
	for i := range verts {
		verts[i] = verts[i].Scale(1 / radius)
	}
	return verts
}

type plane struct {
	corners []int     // ascending, every corner on the plane
	normal  geom.Vec3 // outward
}

// supportingFace reports the plane through corners a, b, c when no corner
// lies on its far side, that is when the plane holds a face.
func supportingFace(verts []geom.Vec3, a, b, c int) (plane, bool) {
	normal := verts[b].Sub(verts[a]).Cross(verts[c].Sub(verts[a]))
	if normal.Len() < planeEps {
		return plane{}, false // collinear
	}
	normal = normal.Norm()
	d := normal.Dot(verts[a])
	var on []int
	above, below := false, false
	for i, v := range verts {
		switch s := normal.Dot(v) - d; {
		case s > planeEps:
			above = true
		case s < -planeEps:
			below = true
		default:
			on = append(on, i)
		}
	}
	if above && below {
		return plane{}, false
	}
	if above {
		normal = normal.Scale(-1)
	}
	return plane{corners: on, normal: normal}, true
}

// orderAround sorts the corners of a face counterclockwise around normal.
func orderAround(verts []geom.Vec3, idx []int, normal geom.Vec3) []int {
	var c geom.Vec3
	for _, i := range idx {
		c = c.Add(verts[i])
	}
	c = c.Scale(1 / float64(len(idx)))
	u := verts[idx[0]].Sub(c).Norm()
	v := normal.Cross(u)
	angle := make(map[int]float64, len(idx))
	for _, i := range idx {
		d := verts[i].Sub(c)
		angle[i] = math.Atan2(d.Dot(v), d.Dot(u))
	}
	out := slices.Clone(idx)
	sort.Slice(out, func(a, b int) bool { return angle[out[a]] < angle[out[b]] })
	return out
}

// edgeKey is symmetric: both directions of an edge share one key.
func edgeKey(a, b int) [2]int {
	if a > b {
		a, b = b, a
	}
	return [2]int{a, b}
}

func faceEdges(faces [][]int) [][2]int {
	seen := map[[2]int]bool{}
	var edges [][2]int
	for _, f := range faces {
		for i := range f {
			e := edgeKey(f[i], f[(i+1)%len(f)])
			if !seen[e] {
				seen[e] = true
				edges = append(edges, e)
			}
		}
	}
	return edges
}
