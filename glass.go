package main

import (
	"math"
	"runtime"
	"sync"
)

const (
	lens    = 78.0 // how far the rim bends the wallpaper
	lensW   = 25.0
	fadeW   = 46.0
	shadowR = 64.0
)

// finish is how the cards are made.
type finish struct {
	rim, lens float64 // how much of the edge's light and of its bending of the wallpaper is left
	lift      float64 // a little light in the glass, for a card without an edge to stand out on black
	solid     bool    // plain black
}

var surface = finish{rim: 1, lens: 1}

type Rect struct{ X, Y, W, H float64 }

func (r Rect) Has(x, y float64) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }

// Glass holds the wallpaper behind the window at three blur levels.
type Glass struct {
	W, H            int
	soft, mid, edge []byte
	Light           bool
}

func par(n int, f func(a, b int)) {
	p := runtime.GOMAXPROCS(0)
	if p > 8 {
		p = 8
	}
	var wg sync.WaitGroup
	for i := 0; i < p; i++ {
		a, b := n*i/p, n*(i+1)/p
		if a < b {
			wg.Add(1)
			go func() { defer wg.Done(); f(a, b) }()
		}
	}
	wg.Wait()
}

func boxSizes(sigma float64) [3]int {
	w := math.Sqrt(12*sigma*sigma/3 + 1)
	l := int(w)
	if l%2 == 0 {
		l--
	}
	if l < 1 {
		l = 1
	}
	m := int(math.Round((12*sigma*sigma - float64(3*l*l+12*l+9)) / float64(-4*l-4)))
	var o [3]int
	for i := range o {
		if i < m {
			o[i] = l
		} else {
			o[i] = l + 2
		}
	}
	return o
}

// blur is a three-pass box approximation of a Gaussian, on BGRA.
func blur(src []byte, w, h int, sigma float64) []byte {
	a := append([]byte(nil), src...)
	b := make([]byte, len(src))
	for _, k := range boxSizes(sigma) {
		r := k / 2
		if r == 0 {
			continue
		}
		pass := func(n, m, step, line int) {
			par(m, func(lo, hi int) {
				for j := lo; j < hi; j++ {
					o := j * line
					for c := 0; c < 3; c++ {
						at := func(i int) int {
							if i < 0 {
								i = 0
							} else if i >= n {
								i = n - 1
							}
							return int(a[o+i*step+c])
						}
						s := 0
						for i := -r; i <= r; i++ {
							s += at(i)
						}
						for i := 0; i < n; i++ {
							b[o+i*step+c] = byte((s + k/2) / k)
							s += at(i+r+1) - at(i-r)
						}
					}
				}
			})
			a, b = b, a
		}
		pass(w, h, 4, w*4)
		pass(h, w, w*4, 4)
	}
	return a
}

// NewGlass takes the wallpaper as laid out on the monitor and keeps the window's part of it.
func NewGlass(wall *Buf, ox, oy, w, h int, sc float64, cards []Rect) *Glass {
	crop := func(p []byte) []byte {
		o := make([]byte, w*h*4)
		for y := 0; y < h; y++ {
			sy := min(max(y+oy, 0), wall.H-1)
			for x := 0; x < w; x++ {
				sx := min(max(x+ox, 0), wall.W-1)
				copy(o[(y*w+x)*4:], p[(sy*wall.W+sx)*4:(sy*wall.W+sx)*4+4])
			}
		}
		return o
	}
	g := &Glass{W: w, H: h}
	g.soft = crop(blur(wall.Pix, wall.W, wall.H, 11*sc))
	g.mid = crop(blur(wall.Pix, wall.W, wall.H, 5.5*sc))
	g.edge = crop(blur(wall.Pix, wall.W, wall.H, 2.2*sc))
	g.Relight(cards, sc)
	return g
}

// Relight picks dark or light glass from what is behind the cards.
func (g *Glass) Relight(cards []Rect, sc float64) {
	w, h := g.W, g.H
	sum, n := 0.0, 0.0
	for _, c := range cards {
		for y := max(int(c.Y*sc), 0); y < int((c.Y+c.H)*sc) && y < h; y += 4 {
			for x := max(int(c.X*sc), 0); x < int((c.X+c.W)*sc) && x < w; x += 4 {
				p := g.soft[(y*w+x)*4:]
				sum += .114*float64(p[0]) + .587*float64(p[1]) + .299*float64(p[2])
				n++
			}
		}
	}
	g.Light = n > 0 && sum/n > 172 && !surface.solid
}

func (g *Glass) sample(p []byte, x, y float64, o *[3]float64) {
	x = math.Max(0, math.Min(x, float64(g.W)-1.001))
	y = math.Max(0, math.Min(y, float64(g.H)-1.001))
	ix, iy := int(x), int(y)
	fx, fy := x-float64(ix), y-float64(iy)
	i := (iy*g.W + ix) * 4
	q := p[i : i+8 : i+8]
	r := p[i+g.W*4 : i+g.W*4+8]
	for c := 0; c < 3; c++ {
		a := float64(q[c])*(1-fx) + float64(q[c+4])*fx
		b := float64(r[c])*(1-fx) + float64(r[c+4])*fx
		o[c] = a*(1-fy) + b*fy
	}
}

func smooth(u float64) float64 { u = math.Max(0, math.Min(1, u)); return u * u * (3 - 2*u) }

// Compose draws shadows and glass cards into rows y0..y1 of dst (device pixels), replacing what is there.
func (g *Glass) Compose(dst *Buf, cards []Rect, sc float64, y0, y1 int) {
	g.compose(dst, cards, sc, y0, y1, false)
}

// Over lays one card on top of a finished picture.
func (g *Glass) Over(dst *Buf, c Rect, sc float64) {
	g.compose(dst, []Rect{c}, sc, int((c.Y-shadowR)*sc), int((c.Y+c.H+shadowR)*sc)+1, true)
}

func (g *Glass) compose(dst *Buf, cards []Rect, sc float64, y0, y1 int, over bool) {
	y0, y1 = max(y0, 0), min(y1, dst.H)
	if y1 <= y0 {
		return
	}
	sh1, sh2, shc := .20, .12, RGB{}
	if g.Light {
		sh1, sh2, shc = .14, .08, RGB{30, 50, 90}
	}
	par(y1-y0, func(a, b int) {
		var s, m, e [3]float64
		for y := y0 + a; y < y0+b; y++ {
			row := dst.Pix[y*dst.W*4 : (y+1)*dst.W*4]
			if !over {
				clear(row)
			}
			dy := (float64(y) + .5) / sc
			for _, c := range cards {
				if dy < c.Y-shadowR || dy > c.Y+c.H+shadowR {
					continue
				}
				xa, xb := max(int((c.X-shadowR)*sc), 0), min(int((c.X+c.W+shadowR)*sc), dst.W)
				cx, cy := c.X+c.W/2, c.Y+c.H/2
				for x := xa; x < xb; x++ {
					px := (float64(x)+.5)/sc - cx
					d1, _, _ := sdCard(px, dy-14-cy, c.W, c.H)
					if d1 > 50 {
						continue
					}
					d2, _, _ := sdCard(px, dy-2-cy, c.W, c.H)
					al := 1 - (1-sh1*.5*math.Erfc(d1/25.5))*(1-sh2*.5*math.Erfc(d2/4.3))
					if over {
						blend(dst, (y*dst.W+x)*4, shc, int(al*255+.5))
					} else if v := uint8(al*255 + .5); v > row[x*4+3] {
						p := row[x*4 : x*4+4]
						p[0], p[1], p[2], p[3] = uint8(float64(shc.B)*al), uint8(float64(shc.G)*al), uint8(float64(shc.R)*al), v
					}
				}
			}
			for _, c := range cards {
				if dy < c.Y-1 || dy > c.Y+c.H+1 {
					continue
				}
				xa, xb := max(int((c.X-1)*sc), 0), min(int((c.X+c.W+1)*sc)+1, dst.W)
				cx, cy := c.X+c.W/2, c.Y+c.H/2
				for x := xa; x < xb; x++ {
					sd, nx, ny := sdCard((float64(x)+.5)/sc-cx, dy-cy, c.W, c.H)
					d := -sd
					cov := math.Max(0, math.Min(1, d*sc+.5))
					if cov == 0 {
						continue
					}
					u := smooth(1 - d/fadeW)
					sx, sy := float64(x), float64(y)
					if d < lensW {
						t := math.Max(0, math.Min(1, 1-d/lensW))
						bend := (1 - math.Sqrt(math.Max(0, 1-t*t))) * lens * surface.lens * sc
						sx, sy = sx-nx*bend, sy-ny*bend
					}
					if u == 0 {
						p := g.soft[(y*g.W+x)*4:]
						s = [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
					} else {
						g.sample(g.mid, sx, sy, &m)
						if u < .5 {
							g.sample(g.soft, sx, sy, &s)
							k := u * 2
							for i := range s {
								s[i] += (m[i] - s[i]) * k
							}
						} else {
							g.sample(g.edge, sx, sy, &e)
							k := u*2 - 1
							for i := range s {
								s[i] = m[i] + (e[i]-m[i])*k
							}
						}
					}
					gr := (s[0] + s[1] + s[2]) / 3
					tint, add := 0.0, 0.0
					if g.Light {
						tint, add = .40, 153
					} else {
						tint, add = .705+.13*math.Exp(-math.Max(d, 0)/15), 4+surface.lift
					}
					if surface.solid {
						tint, add = 0, 0
					}
					for i := range s {
						s[i] = math.Max(0, math.Min(255, (gr+(s[i]-gr)*1.25)*tint+add))
					}
					if !g.Light { // keep white text readable over bright patches
						if l := .114*s[0] + .587*s[1] + .299*s[2]; l > 118 {
							k := 1 + ((118+(l-118)*.25)/l-1)*(1-u)
							s[0], s[1], s[2] = s[0]*k, s[1]*k, s[2]*k
						}
					}
					l := nx*-.55 + ny*-.83
					lp, ln := math.Max(l, 0), math.Max(-l, 0)
					w := 0.0
					if d < 4 {
						w = math.Max(0, 1-math.Abs(d-1.1)/1.3) * (math.Pow(lp, 1.6)*.95 + ln*ln*.6 + .16)
					}
					if d < 22 {
						q := math.Min(1, 1-d/22)
						w += q * q * q * lp * .16
					}
					w = math.Min(w, 1) * surface.rim
					p := row[x*4 : x*4+4 : x*4+4]
					for i := 0; i < 3; i++ {
						v := s[i]*(1-w) + 255*w
						p[i] = uint8(v*cov + float64(p[i])*(1-cov) + .5)
					}
					p[3] = uint8(255*cov + float64(p[3])*(1-cov) + .5)
				}
			}
		}
	})
}
