package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

type Drive struct {
	Name        string
	Used, Total uint64
}

// Stats is one reading. A negative number means "not available".
type Stats struct {
	CPUName, GPUName               string
	CPU, CPUTemp, CPUPower         float64
	GPU, GPUTemp, GPUPower         float64
	VRAMUsed, VRAMTotal            float64 // GB
	RAMUsed, RAMTotal, RAMReported float64 // GB
	Drives                         []Drive
}

func emptyStats() Stats {
	return Stats{CPU: -1, CPUTemp: -1, CPUPower: -1, GPU: -1, GPUTemp: -1, GPUPower: -1, VRAMUsed: -1, RAMUsed: -1}
}

const (
	hotCPU = 85.0
	hotGPU = 80.0
)

var fixedCards = []Rect{
	{40, 40, 1120, 260}, {40, 320, 550, 460}, {610, 320, 550, 180},
	{610, 520, 550, 260}, {40, 800, 550, 190}, {610, 800, 550, 190},
}

var pauseBtn = Rect{1068, 56, 44, 44}

type View struct {
	S       float64 // design units to pixels
	W, H    int
	MaxMemo float64
	Glass   *Glass
	Base    *Buf // glass only
	Out     *Buf // glass and content
	MemoH   float64
	Memo    Memo
	Focus   bool
	Blink   bool
	Saved   time.Time
	Stats   Stats
	Paused  bool
	Hover   bool
	Now     time.Time
}

func (v *View) memoRect() Rect { return Rect{40, 1010, 1120, v.MemoH} }
func (v *View) cards() []Rect  { return append(append([]Rect{}, fixedCards...), v.memoRect()) }

func (v *View) ink() (c, rev RGB, dim, track float64) {
	if v.Glass != nil && v.Glass.Light {
		return RGB{22, 24, 29}, RGB{255, 255, 255}, .78, .14
	}
	return RGB{255, 255, 255}, RGB{22, 24, 29}, .93, .24
}

// txt draws a line inside a CSS-like line box: top, line height, size, weight, letter spacing.
func (v *View) txt(w int, s string, x, top, lh, size, ls float64, c RGB, a float64) float64 {
	f := face(w)
	base := top + lh/2 + (f.asc-f.dsc)/2*size
	return drawText(v.Out, w, s, size*v.S, x*v.S, base*v.S, ls*v.S, c, a, nil) / v.S
}

func (v *View) txtR(w int, s string, right, top, lh, size, ls float64, c RGB, a float64) float64 {
	x := right - measure(w, s, size, ls)
	v.txt(w, s, x, top, lh, size, ls, c, a)
	return x
}

func (v *View) restore(y0, y1 float64) (int, int) {
	a, b := max(0, int(y0*v.S)), min(v.H, int(math.Ceil(y1*v.S)))
	copy(v.Out.Pix[a*v.W*4:b*v.W*4], v.Base.Pix[a*v.W*4:b*v.W*4])
	return a, b
}

func (v *View) Recompose(y0, y1 float64) {
	v.Glass.Compose(v.Base, v.cards(), v.S, int(y0*v.S), int(math.Ceil(y1*v.S)))
}

// DrawTop draws clock and calendar and usage cards, and returns the changed rows.
func (v *View) DrawTop() (int, int) {
	a, b := v.restore(0, 1010)
	v.drawClock()
	v.drawCalendar()
	v.drawUsage()
	return a, b
}

func (v *View) drawClock() {
	c, _, dim, track := v.ink()
	drawClock(v.Out, v.Now.Format("15:04"), 80*v.S, 60*v.S, v.S, c)
	v.txtR(600, v.Now.Format("January 2"), 1112, 119.6, 57.2, 52, -1.56, c, 1)
	v.txtR(500, v.Now.Format("Monday"), 1112, 186.8, 33.6, 28, -.16, c, dim)
	S := v.S
	k := track * .8
	if v.Hover {
		k = track * 1.6
	}
	p := pauseBtn
	roundRect(v.Out, p.X*S, p.Y*S, p.W*S, p.H*S, p.H/2*S, c, k, nil)
	cx, cy := p.X+p.W/2, p.Y+p.H/2
	if v.Paused {
		ras.Reset(int(24*S)+2, int(24*S)+2)
		x0, y0 := math.Floor((cx-7)*S), math.Floor((cy-10)*S)
		ax, ay := (cx-5.5)*S-x0, (cy-8.5)*S-y0
		ras.MoveTo(float32(ax), float32(ay))
		ras.LineTo(float32(ax+15*S), float32(ay+8.5*S))
		ras.LineTo(float32(ax), float32(ay+17*S))
		ras.ClosePath()
		flush(v.Out, int(x0), int(y0), int(24*S)+2, int(24*S)+2, c, func(int) float64 { return 1 }, nil)
		v.txtR(550, "Paused", p.X-14, p.Y, p.H, 20, 0, c, 1)
	} else {
		roundRect(v.Out, (cx-7)*S, (cy-8)*S, 5*S, 16*S, 1.8*S, c, 1, nil)
		roundRect(v.Out, (cx+2)*S, (cy-8)*S, 5*S, 16*S, 1.8*S, c, 1, nil)
	}
}

func (v *View) drawCalendar() {
	c, rev, dim, _ := v.ink()
	n := v.Now
	v.txt(650, n.Format("January"), 84, 348, 36, 30, -.6, c, 1)
	v.txtR(500, n.Format("2006"), 546, 351, 36, 20, -.16, c, dim)
	col := 494.0 / 7
	center := func(w int, s string, i int, top, lh, size float64, k RGB, a float64) {
		v.txt(w, s, 68+col*(float64(i)+.5)-measure(w, s, size, -.16)/2, top, lh, size, -.16, k, a)
	}
	for i, s := range []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} {
		center(500, s, i, 398, 26, 18, c, dim)
	}
	first := time.Date(n.Year(), n.Month(), 1, 12, 0, 0, 0, n.Location())
	off := int(first.Weekday())
	days := first.AddDate(0, 1, -1).Day()
	pitch, d := 60.0, 50.0
	if off+days > 35 {
		pitch, d = 52, 46
	}
	for i := 1; i <= days; i++ {
		k := off + i - 1
		top := 438 + pitch*float64(k/7)
		if i == n.Day() {
			x := 68 + col*(float64(k%7)+.5)
			roundRect(v.Out, (x-d/2)*v.S, top*v.S, d*v.S, d*v.S, d/2*v.S, c, 1, nil)
			center(700, itoa(i), k%7, top, d, 23, rev, 1)
		} else {
			center(500, itoa(i), k%7, top, d, 23, c, 1)
		}
	}
}

func num(x float64, f string) string {
	if x < 0 {
		return "–"
	}
	return fmt.Sprintf(f, x)
}

func (v *View) bar(x, y, w, pct, a float64) {
	c, _, _, track := v.ink()
	S := v.S
	roundRect(v.Out, x*S, y*S, w*S, 14*S, 7*S, c, track, nil)
	if pct > 0 {
		roundRect(v.Out, x*S, y*S, math.Max(14, w*math.Min(pct, 100)/100)*S, 14*S, 7*S, c, a, nil)
	}
}

func (v *View) big(x, top, pct, a float64) {
	c, _, _, _ := v.ink()
	s := num(math.Round(pct), "%.0f")
	e := v.txt(600, s, x, top-4, 60, 58, -2.32, c, a)
	if pct >= 0 {
		f := face(600)
		base := top + 26 + (f.asc-f.dsc)/2*58
		drawText(v.Out, 550, "%", 30*v.S, (e+3)*v.S, base*v.S, 0, c, a, nil)
	}
}

func (v *View) head(title, model string, x, top, temp, hot, watt, a float64) {
	c, _, dim, _ := v.ink()
	right := x + 486
	w := v.txtR(550, num(watt, "%.0fW"), right, top, 32, 22, -.16, c, a) - 18
	ts := num(temp, "%.0f°C")
	if temp >= hot {
		tw := measure(700, ts, 22, -.16)
		roundRect(v.Out, (w-tw-28)*v.S, top*v.S, (tw+28)*v.S, 32*v.S, 16*v.S, RGB{255, 90, 60}, a, nil)
		v.txtR(700, ts, w-14, top, 32, 22, -.16, RGB{26, 5, 0}, a)
		w -= tw + 28
	} else {
		w = v.txtR(550, ts, w, top, 32, 22, -.16, c, a)
	}
	e := v.txt(650, title, x, top, 32, 22, -.16, c, a) + 12
	for model != "" && e+measure(450, model, 19, -.16) > w-12 {
		r := []rune(strings.TrimSuffix(model, "…"))
		if len(r) < 2 {
			return
		}
		model = strings.TrimSpace(string(r[:len(r)-1])) + "…"
	}
	v.txt(450, model, e, top+1, 32, 19, -.16, c, dim*a)
}

func size(used, total uint64) (string, float64) {
	const g = 1 << 30
	pct := 0.0
	if total > 0 {
		pct = float64(used) / float64(total) * 100
	}
	if total >= 1000*g {
		return fmt.Sprintf("%.2f / %.2fTB", float64(used)/g/1024, float64(total)/g/1024), pct
	}
	return fmt.Sprintf("%.0f / %.0fGB", float64(used)/g, float64(total)/g), pct
}

func (v *View) drawUsage() {
	c, _, _, _ := v.ink()
	s := v.Stats
	a := 1.0
	if v.Paused {
		a = .55 // frozen values stay visible, but read as old
	}
	v.head("CPU", s.CPUName, 642, 344, s.CPUTemp, hotCPU, s.CPUPower, a)
	v.big(642, 385, s.CPU, a)
	v.bar(642, 454, 486, s.CPU, a)

	v.head("GPU", s.GPUName, 642, 544, s.GPUTemp, hotGPU, s.GPUPower, a)
	v.big(642, 590.5, s.GPU, a)
	v.bar(642, 665, 486, s.GPU, a)
	v.txt(550, "VRAM", 642, 701.5, 24, 20, -.16, c, a)
	vs, vp := "–", -1.0
	if s.VRAMUsed >= 0 && s.VRAMTotal > 0 {
		vs, vp = fmt.Sprintf("%.1f / %.0fGB", s.VRAMUsed, s.VRAMTotal), s.VRAMUsed/s.VRAMTotal*100
	}
	v.txtR(550, vs, 1128, 701.5, 24, 20, -.16, c, a)
	v.bar(642, 734, 486, vp, a)

	v.txt(650, "RAM", 642, 824, 32, 22, -.16, c, a)
	rs, rp := "–", -1.0
	if s.RAMUsed >= 0 && s.RAMTotal > 0 {
		rs, rp = fmt.Sprintf("%.1f / %.0fGB", s.RAMUsed, s.RAMTotal), s.RAMUsed/s.RAMReported*100
	}
	v.txtR(550, rs, 1128, 824, 32, 22, -.16, c, a)
	v.big(642, 870, rp, a)
	v.bar(642, 944, 486, rp, a)

	switch n := len(s.Drives); {
	case n == 0:
		v.txt(650, "Drive", 72, 824, 32, 22, -.16, c, a)
		v.big(72, 870, -1, a)
		v.bar(72, 944, 486, -1, a)
	case n == 1:
		d := s.Drives[0]
		t, p := size(d.Used, d.Total)
		v.txt(650, d.Name+" Drive", 72, 824, 32, 22, -.16, c, a)
		v.txtR(550, t, 558, 824, 32, 22, -.16, c, a)
		v.big(72, 870, p, a)
		v.bar(72, 944, 486, p, a)
	default:
		n = min(n, 3)
		top, pitch, gap := 828.0, 78.0, 12.0
		if n == 3 {
			top, pitch, gap = 819, 52, 3
		}
		for i, d := range s.Drives[:n] {
			t, p := size(d.Used, d.Total)
			y := top + pitch*float64(i)
			v.txt(650, d.Name+" Drive", 72, y, 28, 20, -.16, c, a)
			v.txtR(550, t, 558, y, 28, 20, -.16, c, a)
			v.bar(72, y+28+gap, 486, p, a)
		}
	}
}

func (v *View) DrawMemo() (int, int) {
	a, b := v.restore(1010, v.memoRect().Y+v.MemoH+shadowR)
	c, _, dim, track := v.ink()
	S := v.S
	v.txt(650, "Memo", 72, 1036, 32, 22, -.16, c, 1)
	if !v.Saved.IsZero() {
		v.txtR(450, "Saved "+v.Saved.Format("15:04"), 1128, 1036, 32, 19, -.16, c, dim)
	}
	m := &v.Memo
	top := 1010 + memoTop
	view := m.view(v.MemoH)
	cl := &Clip{Y0: top * S, Y1: (top + view + 6) * S}
	if m.Scroll > 0 {
		cl.FadeTop = 56 * S
	}
	if m.Scroll < m.maxScroll(v.MemoH)-1 && m.maxScroll(v.MemoH) > 0 {
		cl.FadeBot = 40 * S
	}
	f := face(500)
	bl := memoLine/2 + (f.asc-f.dsc)/2*memoSize
	t := m.shown()
	if len(t) == 0 && !v.Focus {
		drawText(v.Out, 500, "Click to write", memoSize*S, 72*S, (top+bl)*S, memoLS*S, c, .55, cl)
	}
	sa, sb := m.Range()
	for i, r := range m.rows {
		y := top + memoLine*float64(i) - m.Scroll
		if y > top+view || y+memoLine < top {
			continue
		}
		if sa != sb && v.Focus && len(m.Comp) == 0 && sb >= r.a && sa <= r.b {
			x0 := r.xs[max(0, sa-r.a)]
			x1 := r.xs[min(len(r.xs)-1, sb-r.a)]
			if sb > r.b {
				x1 += 8
			}
			roundRect(v.Out, (72+x0)*S, (y+3)*S, (x1-x0)*S, (memoLine-6)*S, 6*S, c, track, cl)
		}
		drawText(v.Out, 500, strings.TrimRight(string(t[r.a:r.b]), " "), memoSize*S, 72*S, (y+bl)*S, memoLS*S, c, 1, cl)
		if len(m.Comp) > 0 {
			ca, cb := max(m.Pos, r.a), min(m.Pos+len(m.Comp), r.b)
			if cb > ca {
				roundRect(v.Out, (72+r.xs[ca-r.a])*S, (y+36)*S, (r.xs[cb-r.a]-r.xs[ca-r.a])*S, 2*S, S, c, .9, cl)
			}
		}
	}
	if v.Focus && v.Blink {
		x, y := m.CaretXY()
		roundRect(v.Out, (72+x)*S, (top+y+6)*S, math.Max(1, 2.5*S), 30*S, 1.2*S, c, 1, cl)
	}
	if ms := m.maxScroll(v.MemoH); ms > .5 {
		tr := v.MemoH - 80 - 40
		h := math.Max(40, tr*view/(view+ms))
		roundRect(v.Out, 1141*S, (1090+(tr-h)*m.Scroll/ms)*S, 6*S, h*S, 3*S, c, .6, nil)
	}
	return a, b
}
