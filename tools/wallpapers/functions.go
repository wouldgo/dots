package main

import (
	"image"
	"math"
	"math/cmplx"
	"math/rand/v2"
)

// One value per pixel in 0..1, row by row from the top: 0 is the
// background, 1 the brightest
type field []float64

// The points of a figure, visited one by one. A figure can have millions:
// walking them twice (bounds, then density) keeps none in memory.
type walk func(visit func(x, y float64))

// Area of the plane on screen; y grows upwards, as in math
type area struct{ x0, x1, y0, y1 float64 }

// Bounds of the points in screen proportions, with a margin around,
// figure centered
func fit(points walk, margin float64) area {
	x0, x1 := math.Inf(1), math.Inf(-1)
	y0, y1 := math.Inf(1), math.Inf(-1)
	points(func(x, y float64) {
		x0, x1 = math.Min(x0, x), math.Max(x1, x)
		y0, y1 = math.Min(y0, y), math.Max(y1, y)
	})
	cx, cy := (x0+x1)/2, (y0+y1)/2
	halfH := (y1 - y0) / 2 / (1 - 2*margin)
	halfW := math.Max((x1-x0)/2/(1-2*margin), halfH*W/H)
	halfH = halfW * H / W
	return area{cx - halfW, cx + halfW, cy - halfH, cy + halfH}
}

// How many points fall on each pixel, on a log scale, as 0..1
func density(points walk, a area) field {
	f := make(field, W*H)
	points(func(x, y float64) {
		px := int((x - a.x0) / (a.x1 - a.x0) * W)
		py := int((a.y1 - y) / (a.y1 - a.y0) * H)
		if px >= 0 && px < W && py >= 0 && py < H {
			f[py*W+px]++
		}
	})
	top := 0.0
	for i, v := range f {
		f[i] = math.Log1p(v)
		top = math.Max(top, f[i])
	}
	return f.scale(1 / top)
}

func (f field) scale(k float64) field {
	for i, v := range f {
		f[i] = math.Min(1, v*k)
	}
	return f
}

func (f field) pow(e float64) field {
	for i, v := range f {
		f[i] = math.Pow(v, e)
	}
	return f
}

// Gaussian blur, rows then columns
func (f field) blur(sigma float64) field {
	radius := int(math.Ceil(3 * sigma))
	kernel := make([]float64, 2*radius+1)
	total := 0.0
	for i := range kernel {
		d := float64(i - radius)
		kernel[i] = math.Exp(-d * d / (2 * sigma * sigma))
		total += kernel[i]
	}
	pass := func(src field, dx, dy int) field {
		dst := make(field, W*H)
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				sum := 0.0
				for i, k := range kernel {
					sx := min(max(x+(i-radius)*dx, 0), W-1)
					sy := min(max(y+(i-radius)*dy, 0), H-1)
					sum += src[sy*W+sx] * k
				}
				dst[y*W+x] = sum / total
			}
		}
		return dst
	}
	return pass(pass(f, 1, 0), 0, 1)
}

// Values to colors: background, then the three ramp colors
func colorize(f field, ramp []string) *image.RGBA {
	stops := []float64{0, 0.12, 0.45, 0.75, 1}
	colors := []rgb{named("bg0_h"), named("bg"), named(ramp[0]), named(ramp[1]), named(ramp[2])}
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	for i, v := range f {
		k := 1
		for k < len(stops)-1 && v > stops[k] {
			k++
		}
		t := (v - stops[k-1]) / (stops[k] - stops[k-1])
		c := colors[k-1].mix(colors[k], math.Max(0, math.Min(1, t)))
		img.SetRGBA(i%W, i/W, c.rgba())
	}
	return img
}

// Mandelbrot set: how fast z = z² + c runs away, smoothed. Inside the set
// it never does: background.
func mandelbrot() field {
	f := make(field, W*H)
	top := 0.0
	for py := 0; py < H; py++ {
		im := -1.125 + 2.25*float64(py)/(H-1)
		for px := 0; px < W; px++ {
			re := -2.75 + 4.0*float64(px)/(W-1)
			c, z := complex(re, im), complex(0, 0)
			for i := 0; i < 200; i++ {
				z = z*z + c
				if cmplx.Abs(z) > 4 {
					v := float64(i) + 1 - math.Log2(math.Log2(cmplx.Abs(z)))
					f[py*W+px] = v
					top = math.Max(top, v)
					break
				}
			}
		}
	}
	return f.scale(1 / top).pow(0.5)
}

// Clifford attractor: x, y = sin(a·y) + c·cos(a·x), sin(b·x) + d·cos(b·y),
// many random starts, the first steps dropped
func clifford() field {
	const a, b, c, d = -1.4, 1.6, 1.0, 0.7
	points := func(visit func(x, y float64)) {
		rng := rand.New(rand.NewPCG(4, 4))
		for start := 0; start < 200_000; start++ {
			x, y := rng.Float64()*2-1, rng.Float64()*2-1
			for step := 0; step < 80; step++ {
				x, y = math.Sin(a*y)+c*math.Cos(a*x), math.Sin(b*x)+d*math.Cos(b*y)
				if step > 10 {
					visit(x, y)
				}
			}
		}
	}
	return density(points, fit(points, 0.12)).pow(1.3)
}

// Lorenz attractor, the "butterfly": one long trajectory seen from the side
// (x across, z up)
func lorenz() field {
	const sigma, rho, beta, dt = 10.0, 28.0, 8.0 / 3.0, 0.002
	points := func(visit func(x, y float64)) {
		x, y, z := 0.1, 0.0, 0.0
		for i := 0; i < 1_500_000; i++ {
			x, y, z = x+sigma*(y-x)*dt, y+(x*(rho-z)-y)*dt, z+(x*y-beta*z)*dt
			visit(x, z)
		}
	}
	return density(points, fit(points, 0.12)).blur(1.2).scale(1.6).pow(0.8)
}

// Harmonograph: the curve of two damped pendulums per axis. Drawn at twice
// the size, then halved, for smooth lines; brighter at the start, fading as
// the pendulums slow down.
func harmonograph() field {
	const samples, duration, ss = 1_500_000, 180.0, 2
	curve := func(t float64) (float64, float64) {
		x := math.Sin(2.01*t)*math.Exp(-0.004*t) + math.Sin(3.0*t+1.3)*math.Exp(-0.006*t)
		y := math.Sin(3.003*t+0.4)*math.Exp(-0.005*t) + math.Sin(2.0*t+2.0)*math.Exp(-0.004*t)
		return x, y
	}
	points := func(visit func(x, y float64)) {
		for i := 0; i < samples; i++ {
			visit(curve(duration * float64(i) / samples))
		}
	}
	a := fit(points, 0.12)

	big := make(field, W*ss*H*ss)
	for i := 0; i < samples; i++ {
		x, y := curve(duration * float64(i) / samples)
		brightness := 1 - 0.8*float64(i)/samples
		cx := (x - a.x0) / (a.x1 - a.x0) * W * ss
		cy := (a.y1 - y) / (a.y1 - a.y0) * H * ss
		// a dot of radius ss: line width ss at the end
		for py := int(cy) - ss; py <= int(cy)+ss; py++ {
			for px := int(cx) - ss; px <= int(cx)+ss; px++ {
				if px < 0 || px >= W*ss || py < 0 || py >= H*ss {
					continue
				}
				if math.Hypot(float64(px)-cx, float64(py)-cy) <= ss {
					big[py*W*ss+px] = math.Max(big[py*W*ss+px], brightness)
				}
			}
		}
	}

	f := make(field, W*H)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			sum := 0.0
			for dy := 0; dy < ss; dy++ {
				for dx := 0; dx < ss; dx++ {
					sum += big[(y*ss+dy)*W*ss+x*ss+dx]
				}
			}
			f[y*W+x] = sum / (ss * ss)
		}
	}
	return f
}
