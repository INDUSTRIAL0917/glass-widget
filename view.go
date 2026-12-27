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
	keysY = 990.0
	memoY = 1190.0
	colL  = 40 + inset
	colR  = 610 + inset
	colW  = 550 - 2*inset
	edgeR = 1160 - inset
)

// design is one way to draw the widget.
type design struct {
	key, en, ko string
	dots        bool
	radius      float64
	arc         bool
	finish
}

// The designs in the menu. The key is what the settings file holds.
var designs = []design{
	{"black", "Dots on black boxes", "검은 박스 + 도트", true, 26, true, finish{0, 0, 0, true}},
	{"soft", "Dots on dark glass, soft edges", "어두운 유리 + 도트 (테두리 약하게)", true, 26, true, finish{.35, .5, 6, false}},
	{"flat", "Dots on dark glass, no edges", "어두운 유리 + 도트 (테두리 없음)", true, 26, true, finish{0, .5, 6, false}},
	{"", "Dots on liquid glass", "리퀴드 글래스 + 도트", true, 44, false, finish{1, 1, 0, false}},
	{"glass", "Liquid glass", "리퀴드 글래스", false, 44, false, finish{1, 1, 0, false}},
}

// SetDesign takes a key from designs. An unknown one gives dots on glass.
func (v *View) SetDesign(key string) {
	d := designs[3]
	for _, x := range designs {
		if x.key == key {
			d = x
		}
	}
	v.Design, v.Dots, surface = d.key, d.dots, d.finish
	setCorner(d.radius, d.arc)
}

// korean is whether Windows runs in Korean. The menus and hints follow it. The boxes stay in English.
var korean bool

func tr(en, ko string) string {
	if korean {
		return ko
	}
	return en
}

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
	Hidden [nCards]bool
	Design string
	Dots   bool // large numbers, gauges and symbols are made of dots
	Tiny   bool // and so is the small text, if Dots
	Sky    Sky
	NoSky  bool
	load   bool // the gauge being drawn turns orange and red near its end
	HDR    int  // hdrOff, hdrOn or hdrNone
	Black  bool
	Apps   [2]*Buf   // icons
	Name   [2]string // of the apps
	shrunk [2]*Buf   // the same, at the size drawn

	KeyHover, KeyDown int // a button, counted from 1
	Now               time.Time
	Pos               [nCards]XY
	Anchor            Anchor
	Edit              bool    // boxes can be dragged
	card              int     // being drawn
	dx, dy            float64 // from home, for the box being drawn
}

func (v *View) memoRect() Rect { return v.rect(cMemo) }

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
	if v.small(s) {
		return v.tiny(s, x, base, size, c, a)
	}
	return v.plain(w, s, x, base, size, ls, c, a)
}

// plain is line in the ordinary font whatever the design.
func (v *View) plain(w int, s string, x, base, size, ls float64, c RGB, a float64) float64 {
	l, r := bearings(w, s, size)
	x -= l
	drawText(v.Out, w, s, size*v.S, (x+v.dx)*v.S, (base+v.dy)*v.S, ls*v.S, c, a, nil)
	return x + measure(w, s, size, ls) - ls - r
}

// width is how wide line draws s.
func (v *View) width(w int, s string, size, ls float64) float64 {
	if v.small(s) {
		return tinyWidth(s, size)
	}
	return inkWidth(w, s, size, ls)
}

func inkWidth(w int, s string, size, ls float64) float64 {
	l, r := bearings(w, s, size)
	return measure(w, s, size, ls) - ls - l - r
}

// lineR ends the ink at right and returns where it starts.
func (v *View) lineR(w int, s string, right, base, size, ls float64, c RGB, a float64) float64 {
	x := right - v.width(w, s, size, ls)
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
	if v.Hidden[i] {
		return v.H, 0
	}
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
	if v.Hidden[i] {
		return
	}
	v.dx, v.dy = v.Pos[i].X-home[i].X, v.Pos[i].Y-home[i].Y
	v.card = i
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
	case cKeys:
		v.drawKeys()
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
func editHint() string {
	return tr("Drag a box to move it. Hold Shift to move them all.", "박스를 끌어서 옮기세요. Shift를 누르고 끌면 전체가 움직여요.")
}

func (v *View) editBar() (bar, reset, done Rect) {
	w, h := v.area()
	bw := 26 + inkWidth(500, editHint(), 19, 0) + 26 + 92 + 10 + 88 + 12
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
	v.plain(500, editHint(), b.X+26, b.Y+39, 19, 0, w, 1)
	v.box(r.X, r.Y, r.W, r.H, 20, w, .2, nil)
	s := tr("Reset", "초기화")
	v.plain(600, s, r.X+(r.W-inkWidth(600, s, 19, 0))/2, r.Y+27, 19, 0, w, 1)
	v.box(d.X, d.Y, d.W, d.H, 20, w, 1, nil)
	s = tr("Done", "완료")
	v.plain(600, s, d.X+(d.W-inkWidth(600, s, 19, 0))/2, d.Y+27, 19, 0, k, 1)
}

func (v *View) drawClock() {
	c, _, dim, _ := v.ink()
	sky, temp := v.sky()
	if v.Dots {
		const base, pitch = 254.0, 26.0
		v.dots(v.Now.Format("15:04"), colL, base, pitch, 10.6, c, .94)
		if !v.Hidden[cCalendar] { // which has the date
			if sky != nil { // level with the middle of the numerals
				const mid, p = base - 10.6 - 3*pitch, 10.0
				v.icon(sky, v.dotsR(temp, edgeR, mid+3*p+.42*p, p, c, 1)-30, mid, 7.4, c)
			}
			return
		}
		// three lines of one size, the first and last level with the numerals' ends
		if sky != nil {
			v.icon(sky, v.dotsR(temp, edgeR, 118, 6, c, 1)-24, 97.5, 4.8, c)
		}
		d := strings.ToUpper(v.Now.Format("Jan 2"))
		x := v.dotsR(d[4:], edgeR, 186, 6, c, 1)
		v.dotsR(d[:3], x-15.6, 186, 6, c, 1)
		v.dotsR(strings.ToUpper(v.Now.Format("Mon")), edgeR, 254, 6, c, dim)
		return
	}
	drawClock(v.Out, v.Now.Format("15:04"), (colL+v.dx)*v.S, (60+v.dy)*v.S, v.S, c)
	if sky != nil {
		v.icon(sky, v.lineR(500, temp, edgeR, 131, 34, -.6, c, 1)-20, 119, 5, c)
	}
	v.lineR(600, v.Now.Format("January 2"), edgeR, 212, 52, -1.56, c, 1)
	v.lineR(500, v.Now.Format("Monday"), edgeR, 254, 28, -.16, c, dim) // on the numerals' baseline
}

func (v *View) drawCalendar() {
	c, rev, dim, _ := v.ink()
	n := v.Now
	head, faint := 416.0, dim
	if v.Tiny && v.Dots {
		// one line, larger than the weekdays, in the form the clock's date has. Its top is level with
		// the first line of the box beside it.
		const base = 385.0
		e := v.wholeDots(strings.ToUpper(n.Format("Jan")), colL, base, 5, c, 1)
		v.wholeDots(n.Format("2006"), e+16, base, 5, c, .7)
		head, faint = 424, .6 // the weekdays step back behind the dates
	} else {
		v.line(650, n.Format("January"), colL, 374, 30, -.6, c, 1)
		v.lineR(500, n.Format("2006"), colL+colW, 374, 20, -.16, c, dim)
	}
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	// the outer columns' names touch the card's text edges
	x0 := colL + v.width(500, names[0], 18, -.16)/2
	dx := (colL + colW - v.width(500, names[6], 18, -.16)/2 - x0) / 6
	center := func(w int, s string, i int, base, size float64, k RGB, a float64) {
		v.line(w, s, x0+dx*float64(i)-v.width(w, s, size, -.16)/2, base, size, -.16, k, a)
	}
	const last = 738.0
	for i, s := range names {
		if surface.solid && i == int(n.Weekday()) { // red like the date, to read as a pair; small red text is lost on glass
			center(500, s, i, head, 18, dotRed, 1)
		} else {
			center(500, s, i, head, 18, c, faint)
		}
	}
	first := time.Date(n.Year(), n.Month(), 1, 12, 0, 0, 0, n.Location())
	off := int(first.Weekday())
	days := first.AddDate(0, 1, -1).Day()
	rows := max(5, (off+days+6)/7)
	pitch := (last - head) / float64(rows)
	d := math.Min(50, pitch-6)
	for i := 1; i <= days; i++ {
		k := off + i - 1
		base := math.Round((head+pitch*float64(k/7+1)+v.dy)*v.S)/v.S - v.dy // whole pixels keep the rows equally sharp
		if i == n.Day() && v.Dots {
			center(700, itoa(i), k%7, base, 23, dotRed, 1)
		} else if i == n.Day() {
			// the circle sits on whole pixels so that its edge is equally sharp all round, and the digits
			// are centred on the circle, not on their column
			const half = 23 * .3535
			x, y := x0+dx*float64(k%7), base-half
			x, y = math.Round((x+v.dx)*v.S)/v.S-v.dx, math.Round((y+v.dy)*v.S)/v.S-v.dy
			d := 2 * math.Round(d*v.S/2) / v.S
			v.box(x-d/2, y-d/2, d, d, d/2, c, 1, nil)
			v.line(700, itoa(i), x-v.width(700, itoa(i), 23, -.16)/2, y+half, 23, -.16, rev, 1)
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
	if v.Dots {
		v.dotBar(x, y, w, h, pct, a)
		return
	}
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
	var e float64
	if v.Dots && pct >= 0 {
		e = v.dots(num(math.Round(pct), "%.0f"), x, base, 7, 3, c, a) + 3
	} else {
		e = v.line(600, num(math.Round(pct), "%.0f"), x, base, 58, -2.32, c, a)
	}
	if pct >= 0 {
		v.line(550, "%", e+7, base, 30, 0, c, a)
	}
	v.load = v.card != cDrive
	v.bar(x, base+beat, colW, 14, pct, a)
	v.load = false
}

func (v *View) head(title, model string, x, base, temp, hot, watt, a float64) {
	c, _, _, _ := v.ink()
	w := v.lineR(550, num(watt, "%.0fW"), x+colW, base, 22, -.16, c, a) - 18
	ts := num(temp, "%.0f°C")
	if temp >= hot {
		tw := v.width(700, ts, 22, -.16)
		v.box(w-tw-28, base-24, tw+28, 32, 16, RGB{255, 90, 60}, a, nil)
		v.lineR(700, ts, w-14, base, 22, -.16, RGB{26, 5, 0}, a)
		w -= tw + 28
	} else {
		w = v.lineR(550, ts, w, base, 22, -.16, c, a)
	}
	// the model says which box this is; the title stands in while it isn't known
	if model == "" {
		model = title
	}
	for x+v.width(650, model, 22, -.16) > w-12 {
		r := []rune(strings.TrimSuffix(model, "…"))
		if len(r) < 2 {
			return
		}
		model = strings.TrimSpace(string(r[:len(r)-1])) + "…"
	}
	v.line(650, model, x, base, 22, -.16, c, a)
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
	v.load = true
	v.bar(colR, 724, colW, 14, p, a)
	v.load = false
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
