package main

import (
	"image"
	"math"
	"unicode"

	"golang.org/x/image/draw"
)

// The four buttons above the memo.
const (
	kHDR = iota
	kBlack
	kApp1
	kApp2
	nKeys
)

const keyPad = 12.0 // around and between the buttons

func keyRect(i int) Rect {
	c := home[cKeys]
	w := (c.W - keyPad*(nKeys+1)) / nKeys
	return Rect{c.X + keyPad + (w+keyPad)*float64(i), c.Y + keyPad, w, c.H - 2*keyPad}
}

// addInner traces a button whose corners are the card's own corner moved in by the padding, so the
// space between the two is the same all the way round.
func addInner(x, y, w, h, pad, S float64) {
	o := make([]curvePt, len(corner))
	for i, p := range corner {
		o[i] = curvePt{p.X*cardR + pad*p.NX - pad, p.Y*cardR + pad*p.NY - pad, p.NX, p.NY}
	}
	trace(fourCorners(o, x, y, w, h, S))
}

func (v *View) button(r Rect, c RGB, a float64) {
	S := v.S
	x, y := (r.X+v.dx)*S, (r.Y+v.dy)*S
	x0, y0 := int(x), int(y)
	bw, bh := int(r.W*S)+3, int(r.H*S)+3
	ras.Reset(bw, bh)
	addInner(x-float64(x0), y-float64(y0), r.W, r.H, keyPad, S)
	flush(v.Out, x0, y0, bw, bh, c, func(int) float64 { return a }, nil)
}

// What View.HDR holds.
const (
	hdrOff = iota
	hdrOn
	hdrNone // no screen can do it
)

// keyRect is where button i is now.
func (v *View) keyRect(i int) Rect {
	if v.Hidden[cKeys] {
		return away
	}
	r := keyRect(i)
	r.X += v.Pos[cKeys].X - home[cKeys].X
	r.Y += v.Pos[cKeys].Y - home[cKeys].Y
	return r
}

// keyAt gives the button at a point, counted from 1, or 0.
func (v *View) keyAt(x, y float64) int {
	for i := 0; i < nKeys; i++ {
		if v.keyRect(i).Has(x, y) {
			return i + 1
		}
	}
	return 0
}

// target gives what a click at a point is for: a button, counted from 1, or a box that opens
// something, as onCard and the box. 0 is nothing.
func (v *View) target(x, y float64) int {
	if k := v.keyAt(x, y); k > 0 {
		return k
	}
	for _, i := range []int{cCPU, cGPU, cRAM, cDrive} {
		if v.rect(i).Has(x, y) {
			return onCard + i
		}
	}
	return 0
}

const onCard = 100

func (v *View) DrawKeys() (int, int) { return v.Draw(cKeys) }

func (v *View) drawKeys() {
	c, rev, _, _ := v.ink()
	for i := 0; i < nKeys; i++ {
		r := keyRect(i)
		ink, a, fade := c, .13, 1.0
		lit := i == kHDR && v.HDR == hdrOn || i == kBlack && v.Black
		dead := i == kHDR && v.HDR == hdrNone
		light := lit && v.Dots // a small red light instead of a filled button
		if light {
			lit = false
		}
		plain := v.Dots && surface.solid // no button is drawn until the pointer is on it
		if plain {
			a = 0
		}
		if lit {
			ink, a = rev, 1
		}
		if dead {
			fade = .4
		} else if v.KeyHover == i+1 {
			a += .09
			if lit {
				a = .9
			}
			if v.KeyDown == i+1 {
				a += .1
				if lit {
					a = .75
				}
			}
		}
		if a > 0 {
			v.button(r, c, a)
		}
		if plain && i > 0 { // a line of dots, halfway between two buttons
			for k := -5; k <= 5; k++ {
				v.box(r.X-keyPad/2-2.1, r.Y+r.H/2+float64(k)*12-2.1, 4.2, 4.2, 2.1, c, .34, nil)
			}
		}
		if light {
			v.light(r.X+r.W-22, r.Y+21)
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		switch i {
		case kHDR:
			if v.Dots {
				v.dotWord("HDR", x, y, ink, fade)
				break
			}
			const sz, ls = 42, -1.2
			v.line(600, "HDR", x-inkWidth(600, "HDR", sz, ls)/2, y+sz*.355, sz, ls, ink, fade)
		case kBlack:
			if v.Dots {
				v.dotMoon(x, y, ink)
			} else {
				v.moon(x, y, 27, ink)
			}
		default:
			if s := dotShort(v.Name[i-kApp1]); v.Dots && s != "" {
				v.dotWord(s, x, y, ink, 1)
			} else if b := v.Apps[i-kApp1]; b != nil {
				v.picture(i-kApp1, b, x, y, 76)
			} else if s := v.Name[i-kApp1]; s != "" { // the icon couldn't be read
				s = initial(s)
				v.line(700, s, x-inkWidth(700, s, 48, 0)/2, y+17, 48, 0, ink, 1)
			} else { // nothing chosen yet
				v.box(x-20, y-2.5, 40, 5, 2.5, ink, 1, nil)
				v.box(x-2.5, y-20, 5, 40, 2.5, ink, 1, nil)
			}
		}
	}
}

// light is a red light ending at right. It is made of the dots the small text has, as one solid spot
// would look brighter than the date in the same colour.
func (v *View) light(right, y float64) {
	const p = 3.0
	r := p * .42
	x := math.Round((right-3*p-2*r+v.dx)*v.S)/v.S - v.dx
	y = math.Round((y+v.dy)*v.S)/v.S - v.dy
	for j := 0; j < 4; j++ {
		for i := 0; i < 4; i++ {
			if (i == 0 || i == 3) && (j == 0 || j == 3) {
				continue
			}
			v.box(x+float64(i)*p, y+float64(j)*p, 2*r, 2*r, r, dotRed, 1, nil)
		}
	}
}

// moon is a crescent: a disc with another disc's bite.
func (v *View) moon(x, y, r float64, c RGB) {
	S := v.S
	x, y, r = (x+v.dx)*S, (y+v.dy)*S, r*S
	x0, y0, n := int(x-r)-1, int(y-r)-1, int(2*r)+4
	fx, fy := x-float64(x0), y-float64(y0)
	bx, by, br := fx+r*.46, fy-r*.40, r*.80
	ras.Reset(n, n)
	// where the two circles meet
	d := math.Hypot(bx-fx, by-fy)
	k := (d*d + r*r - br*br) / (2 * d)
	t := math.Atan2(by-fy, bx-fx)
	o := math.Acos(k / r)
	bo := math.Acos((d - k) / br)
	const m = 64
	for i := 0; i <= m; i++ {
		s, q := math.Sincos(t + o + (2*math.Pi-2*o)*float64(i)/m)
		if i == 0 {
			ras.MoveTo(float32(fx+r*q), float32(fy+r*s))
		} else {
			ras.LineTo(float32(fx+r*q), float32(fy+r*s))
		}
	}
	for i := 0; i <= m; i++ {
		s, q := math.Sincos(t + math.Pi + bo - 2*bo*float64(i)/m)
		ras.LineTo(float32(bx+br*q), float32(by+br*s))
	}
	ras.ClosePath()
	flush(v.Out, x0, y0, n, n, c, func(int) float64 { return 1 }, nil)
}

// picture draws an app's icon with its longer side s, centred. It is scaled once for each size.
func (v *View) picture(slot int, b *Buf, x, y, s float64) {
	n := int(math.Round(s * v.S))
	w, h := n, n
	if b.W > b.H {
		h = max(1, n*b.H/b.W)
	} else {
		w = max(1, n*b.W/b.H)
	}
	t := v.shrunk[slot]
	if t == nil || t.W != w || t.H != h {
		t = newBuf(w, h)
		as := func(b *Buf) *image.RGBA {
			return &image.RGBA{Pix: b.Pix, Stride: b.W * 4, Rect: image.Rect(0, 0, b.W, b.H)}
		}
		draw.CatmullRom.Scale(as(t), image.Rect(0, 0, w, h), as(b), image.Rect(0, 0, b.W, b.H), draw.Src, nil)
		v.shrunk[slot] = t
	}
	x0, y0 := int(math.Round((x+v.dx)*v.S-float64(w)/2)), int(math.Round((y+v.dy)*v.S-float64(h)/2))
	for j := max(0, -y0); j < h && y0+j < v.Out.H; j++ {
		for i := max(0, -x0); i < w && x0+i < v.Out.W; i++ {
			p := t.Pix[(j*w+i)*4:][:4]
			q := v.Out.Pix[((y0+j)*v.Out.W+x0+i)*4:][:4]
			k := 255 - int(p[3])
			for c := range q {
				q[c] = uint8(min(255, int(p[c])+(int(q[c])*k+127)/255))
			}
		}
	}
}

// trimIcon cuts the clear space around an icon, so that every icon looks the same size.
func trimIcon(b *Buf) *Buf {
	x0, y0, x1, y1 := b.W, b.H, 0, 0
	for y := 0; y < b.H; y++ {
		for x := 0; x < b.W; x++ {
			if b.Pix[(y*b.W+x)*4+3] > 12 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+1), max(y1, y+1)
			}
		}
	}
	if x1 <= x0 { // an old icon without transparency, or nothing at all
		seen := false
		for i := range b.Pix {
			seen = seen || b.Pix[i] != 0
		}
		if !seen {
			return nil
		}
		for i := 3; i < len(b.Pix); i += 4 {
			b.Pix[i] = 255
		}
		return b
	}
	o := newBuf(x1-x0, y1-y0)
	for y := 0; y < o.H; y++ {
		copy(o.Pix[y*o.W*4:(y+1)*o.W*4], b.Pix[((y+y0)*b.W+x0)*4:])
	}
	return o
}

func initial(s string) string {
	for _, r := range s {
		return string(unicode.ToUpper(r))
	}
	return ""
}
