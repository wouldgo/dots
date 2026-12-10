package figure

import (
	"image/color"
	"math"
	"math/rand/v2"

	"glyphlock/internal/geom"
	"glyphlock/internal/render"
	"glyphlock/internal/theme"
)

// Speeds are in rad/s, brakes are factors on the spin.
const (
	defaultFriction = 1.1 // 1/s: speed falls by e every 1/Friction seconds
	defaultKick     = 2.1
	defaultMaxSpin  = 21
	defaultGlow     = 2 // rows

	deleteBrake = 0.55
	clearBrake  = 0.15
	submitKicks = 2
	wrongKicks  = 4
	idleSpin    = 0.35 // until the first event
	restSpeed   = 0.03
	pushTilt    = 1.6 // vertical part of a push axis, against jitter up to 0.5
	pushJitterZ = 0.8
	// startTilt leans the solid toward the viewer, so it reads as 3D at rest.
	startTiltX = -0.45
	startTiltY = 0.6
)

const (
	cameraDist   = 4.0 // eye distance, in figure radii
	edgeBias     = 0.2 // depth bonus: front edges cover their own shading
	cornerBias   = 0.3
	cornerMinZ   = -0.2 // corners farther back are left out
	lightAmbient = 0.45
	lightFacing  = 0.55
	glowStrength = 0.85 // of Theme.Glow at the edge, so edges stay brighter
	slopeStep    = 45.0 // degrees from one slope character to the next
)

// glowRamp goes from the edge inward; past its end the face is clear.
var glowRamp = []rune{'=', ':', '.'}

// Solid is a Mesh with inertia: keys push it, friction stops it. Until the
// first event it turns slowly without friction, and so never rests.
type Solid struct {
	Mesh Mesh
	Rot  geom.Mat3
	Spin geom.Vec3 // angular velocity: axis times rad/s

	Friction float64
	Kick     float64 // added by one key
	MaxSpin  float64
	Glow     float64 // rows of shading inside the front faces

	touched bool // an event has arrived
}

// NewSolid expects points in convex position, as ConvexMesh.
func NewSolid(points []geom.Vec3) *Solid {
	return &Solid{
		Mesh:     ConvexMesh(points),
		Rot:      geom.RotX(startTiltX).Mul(geom.RotY(startTiltY)),
		Spin:     geom.Vec3{Y: idleSpin},
		Friction: defaultFriction,
		Kick:     defaultKick,
		MaxSpin:  defaultMaxSpin,
		Glow:     defaultGlow,
		touched:  false,
	}
}

// push spins around a mostly vertical axis, like a flick of a finger.
func (s *Solid) push(speed float64) {
	axis := geom.Vec3{X: rand.Float64() - 0.5, Y: pushTilt, Z: (rand.Float64() - 0.5) * pushJitterZ}.Norm()
	s.Spin = s.Spin.Add(axis.Scale(speed))
}

// Update never lets the spin exceed MaxSpin.
func (s *Solid) Update(dt float64, events []Event) bool {
	s.touched = s.touched || len(events) > 0
	for _, e := range events {
		switch e {
		case Typed:
			s.push(s.Kick)
		case Deleted:
			s.Spin = s.Spin.Scale(deleteBrake)
		case Cleared:
			s.Spin = s.Spin.Scale(clearBrake)
		case Submitted:
			s.push(s.Kick * submitKicks)
		case Wrong:
			axis := geom.Vec3{X: rand.Float64() - 0.5, Y: rand.Float64() - 0.5, Z: rand.Float64() - 0.5}.Norm()
			s.Spin = s.Spin.Add(axis.Scale(s.Kick * wrongKicks))
		}
	}
	if l := s.Spin.Len(); l > s.MaxSpin {
		s.Spin = s.Spin.Scale(s.MaxSpin / l)
	}
	if l := s.Spin.Len(); l > 0 {
		s.Rot = geom.AxisAngle(s.Spin.Scale(1/l), l*dt).Mul(s.Rot)
	}
	if !s.touched {
		return true
	}
	s.Spin = s.Spin.Scale(math.Exp(-s.Friction * dt))
	if s.Spin.Len() < restSpeed {
		s.Spin = geom.Vec3{}
		return false
	}
	return true
}

// project returns the corners rotated, and where they land on the screen.
func (s *Solid) project(cx, cy, r float64) (world []geom.Vec3, screen []geom.Vec2) {
	world = make([]geom.Vec3, len(s.Mesh.Verts))
	screen = make([]geom.Vec2, len(s.Mesh.Verts))
	for i, v := range s.Mesh.Verts {
		w := s.Rot.Apply(v)
		world[i] = w
		k := cameraDist / (cameraDist - w.Z)
		screen[i] = geom.Vec2{X: cx + w.X*r*k, Y: cy - w.Y*r*k}
	}
	return world, screen
}

// Draw dashes the edges behind, shades the front faces inward from their
// edges, and puts front edges and corners on top.
func (s *Solid) Draw(c *render.Canvas, cx, cy, r float64) {
	t := c.Theme
	world, screen := s.project(cx, cy, r)
	eye := geom.Vec3{Z: cameraDist}

	edgeFront := map[[2]int]bool{}
	for _, f := range s.Mesh.Faces {
		a, b, cc := world[f[0]], world[f[1]], world[f[2]]
		normal := b.Sub(a).Cross(cc.Sub(a))
		if normal.Dot(eye.Sub(a)) <= 0 {
			continue
		}
		for i := range f {
			edgeFront[edgeKey(f[i], f[(i+1)%len(f)])] = true
		}
		light := lightAmbient + lightFacing*normal.Norm().Z
		s.drawGlow(c, f, world, screen, light)
	}

	for _, e := range s.Mesh.Edges {
		a, b := e[0], e[1]
		if edgeFront[e] {
			drawEdge(c, screen[a], screen[b], world[a].Z+edgeBias, world[b].Z+edgeBias, t.Edge, false)
		} else {
			drawEdge(c, screen[a], screen[b], world[a].Z, world[b].Z, t.BackEdge, true)
		}
	}
	for i, p := range screen {
		if world[i].Z > cornerMinZ {
			c.Plot(p.X, p.Y, '+', t.Edge, world[i].Z+cornerBias)
		}
	}
}

// drawGlow gives the whole face f one depth, the mean of its corners.
func (s *Solid) drawGlow(c *render.Canvas, f []int, world []geom.Vec3, screen []geom.Vec2, light float64) {
	t := c.Theme
	poly := make([]geom.Vec2, len(f))
	var z float64
	minX, minY, maxX, maxY := screen[f[0]].X, screen[f[0]].Y, screen[f[0]].X, screen[f[0]].Y
	for i, vi := range f {
		poly[i] = screen[vi]
		z += world[vi].Z
		minX, maxX = min(minX, poly[i].X), max(maxX, poly[i].X)
		minY, maxY = min(minY, poly[i].Y), max(maxY, poly[i].Y)
	}
	z /= float64(len(f))
	// width is in rows, so the shading is as thick across as down
	width := s.Glow * c.CellH
	for row := int(minY / c.CellH); row <= int(maxY/c.CellH); row++ {
		for col := int(minX / c.CellW); col <= int(maxX/c.CellW); col++ {
			x, y := c.CellCenter(col, row)
			p := geom.Vec2{X: x, Y: y}
			if !geom.InsideConvex(poly, p) {
				continue
			}
			d := geom.DistToPolygon(poly, p) / width
			if d >= 1 {
				continue
			}
			ch := glowRamp[min(len(glowRamp)-1, int(d*float64(len(glowRamp))))]
			c.Set(col, row, ch, theme.Mix(t.Background, t.Glow, (1-d)*light*glowStrength), z)
		}
	}
}

// drawEdge sets one cell per step of the longer axis (Bresenham on the
// grid); dashed leaves every other cell empty.
func drawEdge(c *render.Canvas, a, b geom.Vec2, za, zb float64, clr color.RGBA, dashed bool) {
	ch := slopeRune(b.Sub(a))
	x0, y0 := int(a.X/c.CellW), int(a.Y/c.CellH)
	x1, y1 := int(b.X/c.CellW), int(b.Y/c.CellH)
	dx, dy := x1-x0, y1-y0
	sx, sy := 1, 1
	if dx < 0 {
		sx, dx = -1, -dx
	}
	if dy < 0 {
		sy, dy = -1, -dy
	}
	steps := max(dx, dy)
	err := dx - dy
	for i := 0; ; i++ {
		if !dashed || i%2 == 0 {
			t := 0.0
			if steps > 0 {
				t = float64(i) / float64(steps)
			}
			c.Set(x0, y0, ch, clr, za+(zb-za)*t)
		}
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// slopeRune takes d in screen pixels, y growing down.
func slopeRune(d geom.Vec2) rune {
	a := math.Atan2(-d.Y, d.X) * 180 / math.Pi
	if a < 0 {
		a += 180
	}
	switch {
	case a < 0.5*slopeStep || a >= 3.5*slopeStep:
		return '-'
	case a < 1.5*slopeStep:
		return '/'
	case a < 2.5*slopeStep:
		return '|'
	default:
		return '\\'
	}
}
