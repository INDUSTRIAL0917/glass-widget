package main

import (
	"embed"
	"encoding/json"
	"image"
	"math"
	"os"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

//go:embed assets/*.ttf assets/digits.json assets/AMDFamily17.bin
var assets embed.FS

// Buf is premultiplied BGRA, top-down: the layout Windows layered windows take.
type Buf struct {
	W, H int
	Pix  []byte
}

func newBuf(w, h int) *Buf { return &Buf{w, h, make([]byte, w*h*4)} }

type RGB struct{ R, G, B uint8 }

// Clip limits text vertically and can fade its first and last rows (scrolling memo).
type Clip struct {
	Y0, Y1           float64
	FadeTop, FadeBot float64
}

type Face struct {
	f        *sfnt.Font
	upm      float64
	asc, dsc float64
}

var (
	faces     = map[int]*Face{}
	fallbacks []*Face
	fbTried   bool
	sbuf      sfnt.Buffer
)

func mkFace(f *sfnt.Font) *Face {
	u := float64(f.UnitsPerEm())
	m, _ := f.Metrics(&sbuf, fixed.I(int(u)), font.HintingNone)
	return &Face{f, u, float64(m.Ascent) / 64 / u, float64(m.Descent) / 64 / u}
}

func face(w int) *Face {
	if f := faces[w]; f != nil {
		return f
	}
	b, err := assets.ReadFile("assets/p" + itoa(w) + ".ttf")
	if err != nil {
		panic(err)
	}
	f, err := sfnt.Parse(b)
	if err != nil {
		panic(err)
	}
	faces[w] = mkFace(f)
	return faces[w]
}

func systemFallbacks() []*Face {
	if !fbTried {
		fbTried = true
		for _, p := range []string{`C:\Windows\Fonts\malgun.ttf`, `C:\Windows\Fonts\seguisym.ttf`, `C:\Windows\Fonts\seguiemj.ttf`} {
			if fh, err := os.Open(p); err == nil { // kept open: glyphs are read on demand
				if f, err := sfnt.ParseReaderAt(fh); err == nil {
					fallbacks = append(fallbacks, mkFace(f))
				} else {
					fh.Close()
				}
			}
		}
	}
	return fallbacks
}

func glyph(fc *Face, r rune) (*Face, sfnt.GlyphIndex) {
	if g, err := fc.f.GlyphIndex(&sbuf, r); err == nil && g != 0 {
		return fc, g
	}
	if p := face(500); p != fc {
		if g, err := p.f.GlyphIndex(&sbuf, r); err == nil && g != 0 {
			return p, g
		}
	}
	for _, p := range systemFallbacks() {
		if g, err := p.f.GlyphIndex(&sbuf, r); err == nil && g != 0 {
			return p, g
		}
	}
	return fc, 0
}

type advKey struct {
	f *Face
	r rune
}

var advCache = map[advKey]float64{}

func advance(fc *Face, r rune, size float64) float64 {
	k := advKey{fc, r}
	a, ok := advCache[k]
	if !ok {
		f, g := glyph(fc, r)
		v, _ := f.f.GlyphAdvance(&sbuf, g, fixed.I(int(f.upm)), font.HintingNone)
		a = float64(v) / 64 / f.upm
		advCache[k] = a
	}
	return a * size
}

type inkKey struct {
	w int
	r rune
}

var inkCache = map[inkKey][2]float64{}

// bearings gives the empty space before the first letter's ink and after the last letter's.
func bearings(w int, s string, size float64) (l, r float64) {
	rs := []rune(s)
	if len(rs) == 0 {
		return
	}
	get := func(c rune) [2]float64 {
		k := inkKey{w, c}
		v, ok := inkCache[k]
		if !ok {
			f, g := glyph(face(w), c)
			b, adv, err := f.f.GlyphBounds(&sbuf, g, fixed.I(int(f.upm)), font.HintingNone)
			if err == nil {
				v = [2]float64{float64(b.Min.X) / 64 / f.upm, float64(adv-b.Max.X) / 64 / f.upm}
			}
			inkCache[k] = v
		}
		return v
	}
	return get(rs[0])[0] * size, get(rs[len(rs)-1])[1] * size
}

func measure(w int, s string, size, ls float64) float64 {
	t := 0.0
	for _, r := range s {
		t += advance(face(w), r, size) + ls
	}
	return t
}

var ras vector.Rasterizer

// drawText draws one line. x and base are device pixels; returns the end x.
func drawText(dst *Buf, w int, s string, size, x, base, ls float64, c RGB, alpha float64, clip *Clip) float64 {
	fc := face(w)
	width := measure(w, s, size, ls)
	if s == "" {
		return x
	}
	x0, y0 := int(math.Floor(x-size*.2)), int(math.Floor(base-size*1.1))
	bw, bh := int(width+size*.5)+2, int(size*1.5)+3
	ras.Reset(bw, bh)
	ras.DrawOp = 0
	px := x - float64(x0)
	py := base - float64(y0)
	for _, r := range s {
		f, g := glyph(fc, r)
		segs, err := f.f.LoadGlyph(&sbuf, g, fixed.I(int(f.upm)), nil)
		k := size / f.upm / 64
		if err == nil {
			open := false
			p := func(q fixed.Point26_6) (float32, float32) {
				return float32(px + float64(q.X)*k), float32(py + float64(q.Y)*k)
			}
			for _, sg := range segs {
				a, b := p(sg.Args[0])
				switch sg.Op {
				case sfnt.SegmentOpMoveTo:
					if open {
						ras.ClosePath()
					}
					ras.MoveTo(a, b)
					open = true
				case sfnt.SegmentOpLineTo:
					ras.LineTo(a, b)
				case sfnt.SegmentOpQuadTo:
					u, v := p(sg.Args[1])
					ras.QuadTo(a, b, u, v)
				case sfnt.SegmentOpCubeTo:
					u, v := p(sg.Args[1])
					m, n := p(sg.Args[2])
					ras.CubeTo(a, b, u, v, m, n)
				}
			}
			if open {
				ras.ClosePath()
			}
		}
		px += advance(fc, r, size) + ls
	}
	flush(dst, x0, y0, bw, bh, c, func(int) float64 { return alpha }, clip)
	return x + width
}

var maskPix []uint8

// flush composites the rasterizer's coverage onto dst.
func flush(dst *Buf, x0, y0, bw, bh int, c RGB, rowAlpha func(y int) float64, clip *Clip) {
	if cap(maskPix) < bw*bh {
		maskPix = make([]uint8, bw*bh)
	}
	m := &image.Alpha{Pix: maskPix[:bw*bh], Stride: bw, Rect: image.Rect(0, 0, bw, bh)}
	clear(m.Pix)
	ras.Draw(m, m.Rect, image.Opaque, image.Point{})
	for y := 0; y < bh; y++ {
		dy := y0 + y
		if dy < 0 || dy >= dst.H {
			continue
		}
		ra := rowAlpha(dy)
		if clip != nil {
			fy := float64(dy) + .5
			if fy < clip.Y0 || fy > clip.Y1 {
				continue
			}
			if clip.FadeTop > 0 {
				ra *= math.Min(1, (fy-clip.Y0)/clip.FadeTop)
			}
			if clip.FadeBot > 0 {
				ra *= math.Min(1, (clip.Y1-fy)/clip.FadeBot)
			}
		}
		ia := int(ra*256 + .5)
		for x := 0; x < bw; x++ {
			cv := int(m.Pix[y*bw+x])
			dx := x0 + x
			if cv == 0 || dx < 0 || dx >= dst.W {
				continue
			}
			blend(dst, (dy*dst.W+dx)*4, c, cv*ia>>8)
		}
	}
}

func blend(dst *Buf, i int, c RGB, a int) {
	p := dst.Pix[i : i+4 : i+4]
	n := 255 - a
	p[0] = uint8((int(c.B)*a + int(p[0])*n + 127) / 255)
	p[1] = uint8((int(c.G)*a + int(p[1])*n + 127) / 255)
	p[2] = uint8((int(c.R)*a + int(p[2])*n + 127) / 255)
	p[3] = uint8((255*a + int(p[3])*n + 127) / 255)
}

const kappa = .5522847

func roundRect(dst *Buf, x, y, w, h, r float64, c RGB, alpha float64, clip *Clip) {
	if w <= 0 || h <= 0 {
		return
	}
	r = math.Min(r, math.Min(w, h)/2)
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	bw, bh := int(math.Ceil(x+w))-x0+1, int(math.Ceil(y+h))-y0+1
	ras.Reset(bw, bh)
	addRound(x-float64(x0), y-float64(y0), w, h, r)
	flush(dst, x0, y0, bw, bh, c, func(int) float64 { return alpha }, clip)
}

func addRound(x, y, w, h, r float64) {
	k := r * (1 - kappa)
	f := func(a float64) float32 { return float32(a) }
	ras.MoveTo(f(x+r), f(y))
	ras.LineTo(f(x+w-r), f(y))
	ras.CubeTo(f(x+w-k), f(y), f(x+w), f(y+k), f(x+w), f(y+r))
	ras.LineTo(f(x+w), f(y+h-r))
	ras.CubeTo(f(x+w), f(y+h-k), f(x+w-k), f(y+h), f(x+w-r), f(y+h))
	ras.LineTo(f(x+r), f(y+h))
	ras.CubeTo(f(x+k), f(y+h), f(x), f(y+h-k), f(x), f(y+h-r))
	ras.LineTo(f(x), f(y+r))
	ras.CubeTo(f(x), f(y+k), f(x+k), f(y), f(x+r), f(y))
	ras.ClosePath()
}

// addRoundBack traces the same shape the other way round, to cut a hole.
func addRoundBack(x, y, w, h, r float64) {
	k := r * (1 - kappa)
	f := func(a float64) float32 { return float32(a) }
	ras.MoveTo(f(x+r), f(y))
	ras.CubeTo(f(x+k), f(y), f(x), f(y+k), f(x), f(y+r))
	ras.LineTo(f(x), f(y+h-r))
	ras.CubeTo(f(x), f(y+h-k), f(x+k), f(y+h), f(x+r), f(y+h))
	ras.LineTo(f(x+w-r), f(y+h))
	ras.CubeTo(f(x+w-k), f(y+h), f(x+w), f(y+h-k), f(x+w), f(y+h-r))
	ras.LineTo(f(x+w), f(y+r))
	ras.CubeTo(f(x+w), f(y+k), f(x+w-k), f(y), f(x+w-r), f(y))
	ras.ClosePath()
}

type digitShape struct {
	Adv float64        `json:"adv"`
	C   [][][2]float32 `json:"c"`
}

var digits map[string]digitShape

// drawClock draws HH:MM in the rounded numerals; (x, y) is the top-left of its 220-high box.
func drawClock(dst *Buf, s string, x, y, sc float64, c RGB) {
	if digits == nil {
		b, _ := assets.ReadFile("assets/digits.json")
		json.Unmarshal(b, &digits)
	}
	x0, y0 := int(x)-4, int(y)
	bw, bh := int(720*sc), int(222*sc)
	ras.Reset(bw, bh)
	ox, oy := x-float64(x0), y-float64(y0)
	cx := 0.0
	if s != "" { // start on the first numeral's ink
		lo := float32(9)
		for _, ct := range digits[s[:1]].C {
			for _, p := range ct {
				lo = min(lo, p[0])
			}
		}
		cx = -float64(lo) * 236
	}
	for _, r := range s {
		if r == ':' {
			for _, cy := range []float64{76, 154} {
				addRound(ox+(cx+32-18.5)*sc, oy+(cy-18.5)*sc, 37*sc, 37*sc, 18.5*sc)
			}
			cx += 57
			continue
		}
		d := digits[string(r)]
		for _, ct := range d.C {
			for i, p := range ct {
				a := float32(ox + (cx+float64(p[0])*236)*sc)
				b := float32(oy + (194-float64(p[1])*236)*sc)
				if i == 0 {
					ras.MoveTo(a, b)
				} else {
					ras.LineTo(a, b)
				}
			}
			ras.ClosePath()
		}
		cx += d.Adv*236 - 7
	}
	flush(dst, x0, y0, bw, bh, c, func(dy int) float64 {
		return math.Max(0, math.Min(1, .90-.26*(float64(dy)-y)/(220*sc)))
	}, nil)
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
