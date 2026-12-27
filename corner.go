package main

import (
	"math"
	"sync"
)

// The corner every box and button uses. The glass looks have the continuous curve iOS draws for a
// rounded rectangle, as measured by others from UIBezierPath: it leaves the straight edge 1.53 radii
// from the corner, bends gradually, and is close to a true arc in the middle. The others have an arc.

const appleReach = 1.52866483

var (
	cardR       = 44.0
	cornerReach = appleReach
	corner      = appleCorner
	cornerField = sync.OnceValue(makeField)
)

// setCorner changes the corner. Only the window's thread may, as it also does all the drawing.
func setCorner(r float64, arc bool) {
	c, reach := appleCorner, appleReach
	if arc {
		c, reach = arcCorner, 1
	}
	if r == cardR && reach == cornerReach {
		return
	}
	cardR, cornerReach, corner = r, reach, c
	cornerField = sync.OnceValue(makeField)
}

var arcCorner = func() []curvePt {
	const n = 48
	var o []curvePt
	for i := 0; i <= n; i++ {
		s, c := math.Sincos(math.Pi / 2 * float64(i) / n)
		o = append(o, curvePt{1 - c, 1 - s, c, s})
	}
	return o
}()

// curvePt is a point of the top left corner for a radius of 1, and the way in from there.
type curvePt struct{ X, Y, NX, NY float64 }

var appleCorner = func() []curvePt {
	curves := [3][4]XY{
		{{0, 1.52866483}, {0, 1.08849299}, {0, .86840701}, {.07491139, .63149379}},
		{{.07491139, .63149379}, {.16905956, .37282383}, {.37282383, .16905956}, {.63149379, .07491139}},
		{{.63149379, .07491139}, {.86840701, 0}, {1.08849299, 0}, {1.52866483, 0}},
	}
	const n = 16
	var o []curvePt
	for k, b := range curves {
		for i := 0; i <= n; i++ {
			if k > 0 && i == 0 {
				continue
			}
			t := float64(i) / n
			u := 1 - t
			at := func(a, b, c, d float64) (p, dp float64) {
				return u*u*u*a + 3*u*u*t*b + 3*u*t*t*c + t*t*t*d, u*u*(b-a) + 2*u*t*(c-b) + t*t*(d-c)
			}
			x, dx := at(b[0].X, b[1].X, b[2].X, b[3].X)
			y, dy := at(b[0].Y, b[1].Y, b[2].Y, b[3].Y)
			l := math.Hypot(dx, dy)
			o = append(o, curvePt{x, y, -dy / l, dx / l})
		}
	}
	return o
}()

// fourCorners lays a corner, in design units, around a rectangle. x and y are in pixels.
func fourCorners(c []curvePt, x, y, w, h, S float64) [][2]float32 {
	o := make([][2]float32, 0, 4*len(c))
	for k := 0; k < 4; k++ {
		for i := range c {
			p := c[i]
			if k%2 == 1 {
				p = c[len(c)-1-i]
			}
			px, py := p.X, p.Y
			if k == 1 || k == 2 {
				px = w - px
			}
			if k >= 2 {
				py = h - py
			}
			o = append(o, [2]float32{float32(x + px*S), float32(y + py*S)})
		}
	}
	return o
}

// roundPath turns into plain arcs as the room for the longer curve runs out, down to a pill.
func roundPath(x, y, w, h, r float64) [][2]float32 {
	t := 1.0
	if r > 0 {
		t = math.Max(0, math.Min(1, (math.Min(w, h)/2/r-1)/math.Max(cornerReach-1, 1e-6)))
	}
	o := make([]curvePt, len(corner))
	for i, p := range corner {
		s, c := math.Sincos(math.Pi / 2 * float64(i) / float64(len(corner)-1))
		o[i] = curvePt{X: r * (p.X*t + (1-c)*(1-t)), Y: r * (p.Y*t + (1-s)*(1-t))}
	}
	return fourCorners(o, x, y, w, h, 1)
}

func trace(o [][2]float32) {
	ras.MoveTo(o[0][0], o[0][1])
	for _, p := range o[1:] {
		ras.LineTo(p[0], p[1])
	}
	ras.ClosePath()
}

func addRound(x, y, w, h, r float64) { trace(roundPath(x, y, w, h, r)) }

// addRoundBack traces the same shape the other way round, to cut a hole.
func addRoundBack(x, y, w, h, r float64) {
	o := roundPath(x, y, w, h, r)
	for i, j := 0, len(o)-1; i < j; i, j = i+1, j-1 {
		o[i], o[j] = o[j], o[i]
	}
	trace(o)
}

// The glass needs the distance to a card's edge at every pixel. The curve has no formula for it, so
// it is worked out once around one corner, on a grid finer than the pixels.
const fieldStep = .5

func makeField() field {
	n := int(math.Ceil((cardR*cornerReach+shadowR+2)/fieldStep)) + 2 // from the corner's inner end outwards
	q := cardR * cornerReach
	pts := []XY{{0, q + 200}}
	for _, p := range corner {
		pts = append(pts, XY{p.X * cardR, p.Y * cardR})
	}
	pts = append(pts, XY{q + 200, 0})
	f := make([][3]float32, n*n)
	par(n, func(lo, hi int) {
		for j := lo; j < hi; j++ {
			for i := 0; i < n; i++ {
				x, y := q-float64(i)*fieldStep, q-float64(j)*fieldStep
				best, side := 1e18, 1.0
				var bx, by, tx, ty float64
				for k := 1; k < len(pts); k++ {
					a, b := pts[k-1], pts[k]
					ex, ey := b.X-a.X, b.Y-a.Y
					t := math.Max(0, math.Min(1, ((x-a.X)*ex+(y-a.Y)*ey)/(ex*ex+ey*ey)))
					dx, dy := x-a.X-ex*t, y-a.Y-ey*t
					if d := dx*dx + dy*dy; d < best {
						best, bx, by, tx, ty = d, dx, dy, ex, ey
					}
				}
				if tx*by-ty*bx > 0 { // right of the path is inside
					side = -1
				}
				// outwards, seen from the card's centre
				l := math.Hypot(tx, ty)
				f[j*n+i] = [3]float32{float32(side * math.Sqrt(best)), float32(-ty / l), float32(tx / l)}
			}
		}
	})
	return field{n, f}
}

type field struct {
	n int
	p [][3]float32
}

// sdCard is the distance to a card's edge, negative inside, and the way out.
func sdCard(px, py, w, h float64) (d, nx, ny float64) {
	q := cardR * cornerReach
	qx, qy := math.Abs(px)-(w/2-q), math.Abs(py)-(h/2-q)
	switch {
	case qx > 0 && qy > 0:
		fd := cornerField()
		f, n := fd.p, fd.n
		u, v := math.Min(qx/fieldStep, float64(n)-1.001), math.Min(qy/fieldStep, float64(n)-1.001)
		i, j := int(u), int(v)
		a, b := u-float64(i), v-float64(j)
		k := j*n + i
		at := func(c int) float64 {
			return (float64(f[k][c])*(1-a)+float64(f[k+1][c])*a)*(1-b) + (float64(f[k+n][c])*(1-a)+float64(f[k+n+1][c])*a)*b
		}
		d, nx, ny = at(0), at(1), at(2)
		l := math.Max(math.Hypot(nx, ny), 1e-6)
		nx, ny = nx/l, ny/l
	case qx > qy:
		d, nx = qx-q, 1
	default:
		d, ny = qy-q, 1
	}
	return d, math.Copysign(nx, px), math.Copysign(ny, py)
}
