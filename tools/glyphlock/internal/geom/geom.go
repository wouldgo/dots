// Package geom is the vector math of figures and of their projection.
package geom

import "math"

// Vec2 is in screen pixels, Y growing down.
type Vec2 struct{ X, Y float64 }

// Sub is the vector from b to a.
func (a Vec2) Sub(b Vec2) Vec2 { return Vec2{a.X - b.X, a.Y - b.Y} }

// Dot is 0 for perpendicular vectors.
func (a Vec2) Dot(b Vec2) float64 { return a.X*b.X + a.Y*b.Y }

// Cross changes sign with the side of a that b is on.
func (a Vec2) Cross(b Vec2) float64 { return a.X*b.Y - a.Y*b.X }

// Len is in pixels.
func (a Vec2) Len() float64 { return math.Hypot(a.X, a.Y) }

// Vec3 is right-handed: X right, Y up, Z toward the viewer.
type Vec3 struct{ X, Y, Z float64 }

// Add returns a new vector, as every method here.
func (a Vec3) Add(b Vec3) Vec3 { return Vec3{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }

// Sub is the vector from b to a.
func (a Vec3) Sub(b Vec3) Vec3 { return Vec3{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }

// Scale by a negative k flips the direction.
func (a Vec3) Scale(k float64) Vec3 { return Vec3{a.X * k, a.Y * k, a.Z * k} }

// Dot is 0 for perpendicular vectors.
func (a Vec3) Dot(b Vec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }

// Len is Euclidean.
func (a Vec3) Len() float64 { return math.Sqrt(a.Dot(a)) }

// Norm requires a non-zero vector: zero gives NaN.
func (a Vec3) Norm() Vec3 { return a.Scale(1 / a.Len()) }

// Cross follows the right hand: X cross Y is Z.
func (a Vec3) Cross(b Vec3) Vec3 {
	return Vec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X}
}

// Mat3 is stored by rows.
type Mat3 [3]Vec3

// Apply rotates v when m is a rotation.
func (m Mat3) Apply(v Vec3) Vec3 { return Vec3{m[0].Dot(v), m[1].Dot(v), m[2].Dot(v)} }

// T is the transpose, for a rotation also its inverse.
func (m Mat3) T() Mat3 {
	return Mat3{{m[0].X, m[1].X, m[2].X}, {m[0].Y, m[1].Y, m[2].Y}, {m[0].Z, m[1].Z, m[2].Z}}
}

// Mul applies n first, then m.
func (m Mat3) Mul(n Mat3) Mat3 {
	cols := n.T()
	var r Mat3
	for i := range 3 {
		r[i] = Vec3{m[i].Dot(cols[0]), m[i].Dot(cols[1]), m[i].Dot(cols[2])}
	}
	return r
}

// RotX takes radians, counterclockwise seen from +X.
func RotX(a float64) Mat3 {
	s, c := math.Sincos(a)
	return Mat3{{1, 0, 0}, {0, c, -s}, {0, s, c}}
}

// RotY takes radians, counterclockwise seen from +Y.
func RotY(a float64) Mat3 {
	s, c := math.Sincos(a)
	return Mat3{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}

// AxisAngle requires k of unit length; angle is in radians.
func AxisAngle(k Vec3, angle float64) Mat3 {
	s, c := math.Sincos(angle)
	t := 1 - c
	return Mat3{
		{t*k.X*k.X + c, t*k.X*k.Y - s*k.Z, t*k.X*k.Z + s*k.Y},
		{t*k.X*k.Y + s*k.Z, t*k.Y*k.Y + c, t*k.Y*k.Z - s*k.X},
		{t*k.X*k.Z - s*k.Y, t*k.Y*k.Z + s*k.X, t*k.Z*k.Z + c},
	}
}

// InsideConvex accepts either winding; points on an edge are inside.
func InsideConvex(poly []Vec2, p Vec2) bool {
	sign := 0.0
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		c := b.Sub(a).Cross(p.Sub(a))
		if c == 0 {
			continue
		}
		if sign == 0 {
			sign = c
		} else if (c > 0) != (sign > 0) {
			return false
		}
	}
	return true
}

// DistToPolygon measures to the nearest edge, from inside as from outside.
func DistToPolygon(poly []Vec2, p Vec2) float64 {
	best := math.Inf(1)
	for i := range poly {
		a, b := poly[i], poly[(i+1)%len(poly)]
		ab := b.Sub(a)
		t := 0.0
		if l := ab.Dot(ab); l > 0 {
			t = max(0, min(1, p.Sub(a).Dot(ab)/l))
		}
		best = min(best, p.Sub(Vec2{a.X + ab.X*t, a.Y + ab.Y*t}).Len())
	}
	return best
}
