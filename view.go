package main

import (
	"fmt"
	"math"
	"sort"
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

// The layout is set on ink, not on type boxes: every card keeps inset clear on all four sides,
// and beat between a line of type and what follows it.
const (
	inset = 32.0
	beat  = 22.0
	memoY = 990.0
	colL  = 40 + inset
	colR  = 610 + inset
	colW  = 550 - 2*inset
	edgeR = 1160 - inset
)

var pauseBtn = Rect{edgeR - 44, 86, 44, 44}

type View struct {
	S      float64 // design units to pixels
	W, H   int
	Glass  *Glass
	Base   *Buf // glass only
	Out    *Buf // glass and content
	MemoH  float64
	Memo   Memo
	Focus  bool
	Blink  bool
	Saved  time.Time
	Stats  Stats
	Paused bool
	Hover  bool
	Now    time.Time
	Pos    [nCards]XY
	Anchor Anchor
	Edit   bool    // boxes can be dragged
	dx, dy float64 // from home, for the box being drawn
}

func (v *View) memoRect() Rect { return v.rect(cMemo) }

func (v *View) pauseRect() Rect {
	p := pauseBtn
	p.X += v.Pos[cClock].X - home[cClock].X
	p.Y += v.Pos[cClock].Y - home[cClock].Y
	return p
}

// box fills a rounded rectangle given in the drawn card's home coordinates.
func (v *View) box(x, y, w, h, r float64, c RGB, a float64, cl *Clip) {
	S := v.S
	roundRect(v.Out, (x+v.dx)*S, (y+v.dy)*S, w*S, h*S, r*S, c, a, cl)
}

func (v *View) ink() (c, rev RGB, dim, track float64) {
	if v.Glass != nil && v.Glass.Light {
		return RGB{22, 24, 29}, RGB{255, 255, 255}, .78, .14
	}
	return RGB{255, 255, 255}, RGB{22, 24, 29}, .93, .24
}

// line draws s with its ink starting exactly at x, on the given baseline, and returns where the ink ends.
func (v *View) line(w int, s string, x, base, size, ls float64, c RGB, a float64) float64 {
	l, r := bearings(w, s, size)
	x -= l
	drawText(v.Out, w, s, size*v.S, (x+v.dx)*v.S, (base+v.dy)*v.S, ls*v.S, c, a, nil)
	return x + measure(w, s, size, ls) - ls - r
}

func inkWidth(w int, s string, size, ls float64) float64 {
	l, r := bearings(w, s, size)
	return measure(w, s, size, ls) - ls - l - r
}

// lineR ends the ink at right and returns where it starts.
func (v *View) lineR(w int, s string, right, base, size, ls float64, c RGB, a float64) float64 {
	x := right - inkWidth(w, s, size, ls)
	v.line(w, s, x, base, size, ls, c, a)
	return x
}

func (v *View) Recompose(y0, y1 float64) {
	v.Glass.Compose(v.Base, v.cards(), v.S, int(y0*v.S), int(math.Ceil(y1*v.S)))
}

func (v *View) pixels(r Rect) (x0, y0, x1, y1 int) {
	S := v.S
	return max(0, int(r.X*S)), max(0, int(r.Y*S)), min(v.W, int(math.Ceil((r.X+r.W)*S))), min(v.H, int(math.Ceil((r.Y+r.H)*S)))
}

// Draw refreshes one box and returns the rows it covers.
func (v *View) Draw(i int) (int, int) {
	x0, y0, x1, y1 := v.pixels(v.rect(i))
	for y := y0; y < y1; y++ {
		copy(v.Out.Pix[(y*v.W+x0)*4:(y*v.W+x1)*4], v.Base.Pix[(y*v.W+x0)*4:(y*v.W+x1)*4])
	}
	v.content(i)
	return y0, y1
}

// Gaps copies the glass layer's rows y0..y1 everywhere except over boxes other than skip.
func (v *View) Gaps(y0, y1 float64, skip int) (int, int) {
	a, b := max(0, int(y0*v.S)), min(v.H, int(math.Ceil(y1*v.S)))
	for y := a; y < b; y++ {
		var cut [][2]int
		for i := 0; i < nCards; i++ {
			if p0, q0, p1, q1 := v.pixels(v.rect(i)); i != skip && y >= q0 && y < q1 {
				cut = append(cut, [2]int{p0, p1})
			}
		}
		sort.Slice(cut, func(i, j int) bool { return cut[i][0] < cut[j][0] })
		x := 0
		for _, c := range append(cut, [2]int{v.W, v.W}) {
			if c[0] > x {
				copy(v.Out.Pix[(y*v.W+x)*4:(y*v.W+c[0])*4], v.Base.Pix[(y*v.W+x)*4:(y*v.W+c[0])*4])
			}
			x = max(x, c[1])
		}
	}
	return a, b
}

// DrawAll redraws everything except the content of skip (-1 for none).
func (v *View) DrawAll(skip int) {
	copy(v.Out.Pix, v.Base.Pix)
	for i := 0; i < nCards; i++ {
		if i != skip {
			v.content(i)
		}
	}
}

// DrawTop draws every box but the memo, and returns the changed rows.
func (v *View) DrawTop() (int, int) {
	lo, hi := v.H, 0
	for i := 0; i < cMemo; i++ {
		a, b := v.Draw(i)
		lo, hi = min(lo, a), max(hi, b)
	}
	return lo, hi
}

func (v *View) DrawMemo() (int, int) { return v.Draw(cMemo) }

func (v *View) content(i int) {
	v.dx, v.dy = v.Pos[i].X-home[i].X, v.Pos[i].Y-home[i].Y
	a := 1.0
	if v.Paused {
		a = .55 // frozen values stay visible, but read as old
	}
	switch i {
	case cClock:
		v.drawClock()
	case cCalendar:
		v.drawCalendar()
	case cCPU:
		v.head("CPU", v.Stats.CPUName, colR, 368, v.Stats.CPUTemp, hotCPU, v.Stats.CPUPower, a)
		v.big(colR, 368, v.Stats.CPU, a)
	case cGPU:
		v.drawGPU(a)
	case cDrive:
		v.drawDrives(a)
	case cRAM:
		v.drawRAM(a)
	case cMemo:
		v.drawMemo()
	}
	if v.Edit {
		c, _, _, _ := v.ink()
		v.ring(v.rect(i), 2.5, c, .85)
	}
	v.dx, v.dy = 0, 0
}

// ring outlines a card, just inside its edge.
func (v *View) ring(r Rect, w float64, c RGB, a float64) {
	S := v.S
	x0, y0 := int(r.X*S), int(r.Y*S)
	fx, fy := r.X*S-float64(x0), r.Y*S-float64(y0)
	bw, bh := int(r.W*S)+2, int(r.H*S)+2
	ras.Reset(bw, bh)
	addRound(fx, fy, r.W*S, r.H*S, cardR*S)
	addRoundBack(fx+w*S, fy+w*S, (r.W-2*w)*S, (r.H-2*w)*S, (cardR-w)*S)
	flush(v.Out, x0, y0, bw, bh, c, func(int) float64 { return a }, nil)
}

// The bar shown while boxes are being arranged.
const editHint = "Drag a box to move it. Hold Shift to move them all."

func (v *View) editBar() (bar, reset, done Rect) {
	w, h := v.area()
	bw := 26 + inkWidth(500, editHint, 19, 0) + 26 + 92 + 10 + 88 + 12
	bar = Rect{(w - bw) / 2, h - margin - 64, bw, 64}
	top := Rect{bar.X, margin, bw, 64}
	low, high := false, false
	for _, r := range v.cards() {
		low, high = low || hitsRect(bar, r), high || hitsRect(top, r)
	}
	if low && !high { // keep clear of the boxes
		bar = top
	}
	done = Rect{bar.X + bw - 12 - 88, bar.Y + 12, 88, 40}
	reset = Rect{done.X - 10 - 92, bar.Y + 12, 92, 40}
	return
}

func (v *View) DrawEditBar() {
	b, r, d := v.editBar()
	w, k := RGB{255, 255, 255}, RGB{22, 24, 29}
	v.box(b.X, b.Y, b.W, b.H, 32, k, .9, nil)
	v.line(500, editHint, b.X+26, b.Y+39, 19, 0, w, 1)
	v.box(r.X, r.Y, r.W, r.H, 20, w, .2, nil)
	v.line(600, "Reset", r.X+(r.W-inkWidth(600, "Reset", 19, 0))/2, r.Y+27, 19, 0, w, 1)
	v.box(d.X, d.Y, d.W, d.H, 20, w, 1, nil)
	v.line(600, "Done", d.X+(d.W-inkWidth(600, "Done", 19, 0))/2, d.Y+27, 19, 0, k, 1)
}

func (v *View) drawClock() {
	c, _, dim, track := v.ink()
	drawClock(v.Out, v.Now.Format("15:04"), (colL+v.dx)*v.S, (60+v.dy)*v.S, v.S, c)
	v.lineR(600, v.Now.Format("January 2"), edgeR, 212, 52, -1.56, c, 1)
	v.lineR(500, v.Now.Format("Monday"), edgeR, 254, 28, -.16, c, dim) // on the numerals' baseline
	S := v.S
	k := track * .8
	if v.Hover {
		k = track * 1.6
	}
	p := pauseBtn
	v.box(p.X, p.Y, p.W, p.H, p.H/2, c, k, nil)
	cx, cy := p.X+p.W/2, p.Y+p.H/2
	if v.Paused {
		ras.Reset(int(24*S)+2, int(24*S)+2)
		x0, y0 := math.Floor((cx+v.dx-7)*S), math.Floor((cy+v.dy-10)*S)
		ax, ay := (cx+v.dx-5.5)*S-x0, (cy+v.dy-8.5)*S-y0
		ras.MoveTo(float32(ax), float32(ay))
		ras.LineTo(float32(ax+15*S), float32(ay+8.5*S))
		ras.LineTo(float32(ax), float32(ay+17*S))
		ras.ClosePath()
		flush(v.Out, int(x0), int(y0), int(24*S)+2, int(24*S)+2, c, func(int) float64 { return 1 }, nil)
		v.lineR(550, "Paused", p.X-14, cy+7, 20, 0, c, 1)
	} else {
		v.box(cx-7, cy-8, 5, 16, 1.8, c, 1, nil)
		v.box(cx+2, cy-8, 5, 16, 1.8, c, 1, nil)
	}
}

func (v *View) drawCalendar() {
	c, rev, dim, _ := v.ink()
	n := v.Now
	v.line(650, n.Format("January"), colL, 374, 30, -.6, c, 1)
	v.lineR(500, n.Format("2006"), colL+colW, 374, 20, -.16, c, dim)
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	// the outer columns' names touch the card's text edges
	x0 := colL + inkWidth(500, names[0], 18, -.16)/2
	dx := (colL + colW - inkWidth(500, names[6], 18, -.16)/2 - x0) / 6
	center := func(w int, s string, i int, base, size float64, k RGB, a float64) {
		v.line(w, s, x0+dx*float64(i)-inkWidth(w, s, size, -.16)/2, base, size, -.16, k, a)
	}
	const head, last = 416.0, 738.0
	for i, s := range names {
		center(500, s, i, head, 18, c, dim)
	}
	first := time.Date(n.Year(), n.Month(), 1, 12, 0, 0, 0, n.Location())
	off := int(first.Weekday())
	days := first.AddDate(0, 1, -1).Day()
	rows := max(5, (off+days+6)/7)
	pitch := (last - head) / float64(rows)
	d := math.Min(50, pitch-6)
	for i := 1; i <= days; i++ {
		k := off + i - 1
		base := head + pitch*float64(k/7+1)
		if i == n.Day() {
			x, y := x0+dx*float64(k%7), base-23*.727/2
			v.box(x-d/2, y-d/2, d, d, d/2, c, 1, nil)
			center(700, itoa(i), k%7, base, 23, rev, 1)
		} else {
			center(500, itoa(i), k%7, base, 23, c, 1)
		}
	}
}

func num(x float64, f string) string {
	if x < 0 {
		return "–"
	}
	return fmt.Sprintf(f, x)
}

func (v *View) bar(x, y, w, h, pct, a float64) {
	c, _, _, track := v.ink()
	v.box(x, y, w, h, h/2, c, track, nil)
	if pct > 0 {
		v.box(x, y, math.Max(h, w*math.Min(pct, 100)/100), h, h/2, c, a, nil)
	}
}

// big draws the large percentage and its bar under a label on baseline base.
func (v *View) big(x, base, pct, a float64) {
	c, _, _, _ := v.ink()
	base += beat + 42
	e := v.line(600, num(math.Round(pct), "%.0f"), x, base, 58, -2.32, c, a)
	if pct >= 0 {
		v.line(550, "%", e+7, base, 30, 0, c, a)
	}
	v.bar(x, base+beat, colW, 14, pct, a)
}

func (v *View) head(title, model string, x, base, temp, hot, watt, a float64) {
	c, _, dim, _ := v.ink()
	w := v.lineR(550, num(watt, "%.0fW"), x+colW, base, 22, -.16, c, a) - 18
	ts := num(temp, "%.0f°C")
	if temp >= hot {
		tw := inkWidth(700, ts, 22, -.16)
		v.box(w-tw-28, base-24, tw+28, 32, 16, RGB{255, 90, 60}, a, nil)
		v.lineR(700, ts, w-14, base, 22, -.16, RGB{26, 5, 0}, a)
		w -= tw + 28
	} else {
		w = v.lineR(550, ts, w, base, 22, -.16, c, a)
	}
	e := v.line(650, title, x, base, 22, -.16, c, a) + 14
	for model != "" && e+inkWidth(450, model, 19, -.16) > w-12 {
		r := []rune(strings.TrimSuffix(model, "…"))
		if len(r) < 2 {
			return
		}
		model = strings.TrimSpace(string(r[:len(r)-1])) + "…"
	}
	if model != "" {
		v.line(450, model, e, base, 19, -.16, c, dim*a)
	}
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

func (v *View) drawGPU(a float64) {
	c, _, _, _ := v.ink()
	s := v.Stats
	v.head("GPU", s.GPUName, colR, 568, s.GPUTemp, hotGPU, s.GPUPower, a)
	v.big(colR, 568, s.GPU, a)
	v.line(550, "VRAM", colR, 710, 20, -.16, c, a)
	t, p := "–", -1.0
	if s.VRAMUsed >= 0 && s.VRAMTotal > 0 {
		t, p = fmt.Sprintf("%.1f / %.0fGB", s.VRAMUsed, s.VRAMTotal), s.VRAMUsed/s.VRAMTotal*100
	}
	v.lineR(550, t, edgeR, 710, 20, -.16, c, a)
	v.bar(colR, 724, colW, 14, p, a)
}

func (v *View) drawRAM(a float64) {
	c, _, _, _ := v.ink()
	s := v.Stats
	v.line(650, "RAM", colR, 838, 22, -.16, c, a)
	t, p := "–", -1.0
	if s.RAMUsed >= 0 && s.RAMTotal > 0 {
		t, p = fmt.Sprintf("%.1f / %.0fGB", s.RAMUsed, s.RAMTotal), s.RAMUsed/s.RAMReported*100
	}
	v.lineR(550, t, edgeR, 838, 22, -.16, c, a)
	v.big(colR, 838, p, a)
}

// drawDrives fits the card to the number of drives: one reads like the RAM card, two and three
// are rows, four or more a two-by-two grid.
func (v *View) drawDrives(a float64) {
	c, _, _, _ := v.ink()
	row := func(d Drive, x, base, w, sz, drop, h float64) {
		t, p := size(d.Used, d.Total)
		v.line(650, d.Name+":", x, base, sz, -.16, c, a)
		v.lineR(550, t, x+w, base, sz, -.16, c, a)
		v.bar(x, base+drop, w, h, p, a)
	}
	switch ds := v.Stats.Drives; len(ds) {
	case 0:
		v.line(650, "Drive", colL, 838, 22, -.16, c, a)
		v.big(colL, 838, -1, a)
	case 1:
		t, p := size(ds[0].Used, ds[0].Total)
		v.line(650, ds[0].Name+":", colL, 838, 22, -.16, c, a)
		v.lineR(550, t, colL+colW, 838, 22, -.16, c, a)
		v.big(colL, 838, p, a)
	case 2:
		for i, d := range ds {
			row(d, colL, 837+75*float64(i), colW, 20, 12, 14)
		}
	case 3:
		for i, d := range ds {
			row(d, colL, 836+44*float64(i), colW, 18, 8, 8)
		}
	default:
		const w = (colW - 26) / 2
		for i, d := range ds[:4] {
			row(d, colL+(w+26)*float64(i%2), 837+75*float64(i/2), w, 18, 14, 12)
		}
	}
}

func (v *View) drawMemo() {
	c, _, dim, track := v.ink()
	S := v.S
	v.line(650, "Memo", colL, memoY+48, 22, -.16, c, 1)
	if !v.Saved.IsZero() {
		v.lineR(450, "Saved "+v.Saved.Format("15:04"), edgeR, memoY+48, 19, -.16, c, dim)
	}
	m := &v.Memo
	top := memoY + memoTop
	view := m.view(v.MemoH)
	cl := &Clip{Y0: (top + v.dy) * S, Y1: (top + v.dy + view + 6) * S}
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
		drawText(v.Out, 500, "Click to write", memoSize*S, (colL+v.dx)*S, (top+v.dy+bl)*S, memoLS*S, c, .55, cl)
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
			v.box(colL+x0, y+3, x1-x0, memoLine-6, 6, c, track, cl)
		}
		drawText(v.Out, 500, strings.TrimRight(string(t[r.a:r.b]), " "), memoSize*S, (colL+v.dx)*S, (y+v.dy+bl)*S, memoLS*S, c, 1, cl)
		if len(m.Comp) > 0 {
			ca, cb := max(m.Pos, r.a), min(m.Pos+len(m.Comp), r.b)
			if cb > ca {
				v.box(colL+r.xs[ca-r.a], y+35, r.xs[cb-r.a]-r.xs[ca-r.a], 2, 1, c, .9, cl)
			}
		}
	}
	if v.Focus && v.Blink {
		x, y := m.CaretXY()
		v.box(colL+x, top+y+5, math.Max(1/S, 2.5), 30, 1.2, c, 1, cl)
	}
	if ms := m.maxScroll(v.MemoH); ms > .5 {
		tr := v.MemoH - 80 - 40
		h := math.Max(40, tr*view/(view+ms))
		v.box(1141, memoY+80+(tr-h)*m.Scroll/ms, 6, h, 3, c, .6, nil)
	}
}
