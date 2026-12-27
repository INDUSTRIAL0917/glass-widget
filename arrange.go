package main

import (
	"math"
	"sort"
)

// The eight boxes, in the order they are drawn.
const (
	cClock = iota
	cCalendar
	cCPU
	cGPU
	cDrive
	cRAM
	cKeys
	cMemo
	nCards
)

var cardName = [nCards]string{"clock", "calendar", "cpu", "gpu", "drive", "ram", "keys", "memo"}

func cardTitle(i int) string {
	return [nCards]string{tr("Clock", "시계"), tr("Calendar", "달력"), "CPU", "GPU", tr("Drives", "드라이브"), "RAM", tr("Buttons", "버튼"), tr("Memo", "메모")}[i]
}

// home is where each box is drawn before it is moved. The memo's height is its shortest.
var home = [nCards]Rect{
	{40, 40, 1120, 260}, {40, 320, 550, 450}, {610, 320, 550, 180},
	{610, 520, 550, 250}, {40, 790, 550, 180}, {610, 790, 550, 180}, {40, keysY, 1120, 180}, {40, memoY, 1120, memoMin},
}

const (
	gap    = 20.0 // between boxes
	margin = 40.0 // from the screen's edge
	pull   = 14.0 // how close a box must be to snap
)

type XY struct{ X, Y float64 }

func (v *View) area() (w, h float64) { return float64(v.W) / v.S, float64(v.H) / v.S }

// away is where hidden boxes are: they touch nothing and nothing touches them.
var away = Rect{X: -1e6, Y: -1e6}

func (v *View) rect(i int) Rect {
	if v.Hidden[i] {
		return away
	}
	r := Rect{v.Pos[i].X, v.Pos[i].Y, home[i].W, home[i].H}
	if i == cMemo {
		r.H = v.MemoH
	}
	return r
}

func (v *View) cards() []Rect {
	o := make([]Rect, nCards)
	for i := range o {
		o[i] = v.rect(i)
	}
	return o
}

func hitsRect(a, b Rect) bool {
	return a.X < b.X+b.W-1 && b.X < a.X+a.W-1 && a.Y < b.Y+b.H-1 && b.Y < a.Y+a.H-1
}

func (v *View) sharp(p XY) XY { return XY{math.Round(p.X*v.S) / v.S, math.Round(p.Y*v.S) / v.S} }

// Home puts every box back in the original layout.
func (v *View) Home() {
	w, h := v.area()
	dx := 0.0
	if h > w {
		dx = math.Max(0, (w-1200)/2)
	}
	for i := range v.Pos {
		v.Pos[i] = v.sharp(XY{home[i].X + dx, home[i].Y})
	}
}

// Place restores saved positions, moved as a group if the screen changed, or the original layout, and
// closes the room of hidden boxes. The saved positions are those with nothing hidden, so a box that is
// shown again returns to its place. After a drag with boxes hidden, only the others have one.
func (v *View) Place(saved map[string][2]float64) {
	hid := v.Hidden
	v.MemoH = memoMin
	v.Hidden = [nCards]bool{}
	whole := true
	for i, n := range cardName {
		_, ok := saved[n]
		whole = whole && (ok || i == cKeys)
		if len(saved) > 0 && !ok && hid[i] {
			v.Hidden[i] = true // no place to keep
		}
	}
	v.Home()
	_, keys := saved["keys"]
	switch {
	case len(saved) == 0:
	case whole && !keys && !hid[cKeys]: // from before there were buttons
		v.addKeys(saved)
	default:
		var lost []int
		for i, n := range cardName {
			if p, ok := saved[n]; ok {
				v.Pos[i] = XY{p[0], p[1]}
			} else if !hid[i] {
				lost = append(lost, i)
				v.Hidden[i] = true
			}
		}
		v.ShiftAll(0, 0)
		ok := v.valid()
		for _, i := range lost {
			ok = ok && v.insert(i)
		}
		if !ok {
			v.Hidden = [nCards]bool{}
			v.Home()
		}
	}
	placed := v.Hidden
	v.Hidden = hid
	var gone []int
	for i := range hid {
		if hid[i] && !placed[i] {
			gone = append(gone, i)
		}
	}
	sort.Slice(gone, func(a, b int) bool { return v.Pos[gone[a]].Y > v.Pos[gone[b]].Y }) // from the bottom, as what is below moves
	for _, i := range gone {
		v.closeUp(i)
	}
}

// closeUp moves the boxes below hidden box i up into its room.
func (v *View) closeUp(i int) {
	room := Rect{v.Pos[i].X, v.Pos[i].Y, home[i].W, home[i].H}
	c := v.cards()
	order := make([]int, 0, nCards)
	for k, r := range c {
		if !v.Hidden[k] && r.Y >= room.Y+room.H-1 {
			order = append(order, k)
		}
	}
	sort.Slice(order, func(a, b int) bool { return c[order[a]].Y < c[order[b]].Y })
	beside := func(a, b Rect) bool { return a.X < b.X+b.W-1 && b.X < a.X+a.W-1 }
	moved := []Rect{room}
	for _, k := range order {
		r := c[k]
		linked := false
		for _, m := range moved {
			linked = linked || beside(r, m)
		}
		if !linked {
			continue
		}
		y := math.Max(room.Y, r.Y-room.H-gap)
		for n, d := range c {
			if n != k && !v.Hidden[n] && d.Y < r.Y && beside(r, d) {
				y = math.Max(y, d.Y+d.H+gap)
			}
		}
		if y < r.Y-.5 {
			c[k].Y = y
			moved = append(moved, c[k])
			v.Pos[k] = v.sharp(XY{r.X, y})
		}
	}
}

// insert shows box i in the free spot that makes the group grow least.
func (v *View) insert(i int) bool {
	v.Hidden[i] = true
	c := v.cards()
	b := v.bounds()
	at, best := XY{}, 1e18
	v.Hidden[i] = false
	W, H := home[i].W, home[i].H
	for k, r := range c {
		if v.Hidden[k] || k == i {
			continue
		}
		for _, x := range []float64{r.X, r.X + r.W - W, r.X + r.W + gap, r.X - gap - W} {
			for _, y := range []float64{r.Y, r.Y + r.H - H, r.Y + r.H + gap, r.Y - gap - H} {
				v.Pos[i] = v.sharp(XY{x, y})
				if !v.valid() {
					continue
				}
				n := v.bounds()
				if s := (n.W*n.H-b.W*b.H)*10 + y; s < best {
					at, best = v.Pos[i], s
				}
			}
		}
	}
	v.Pos[i] = at
	return best < 1e18
}

// addKeys puts the buttons into an arrangement made without them: in the memo's place, with the memo
// and what is under it moved down, or else wherever there is room.
func (v *View) addKeys(saved map[string][2]float64) {
	v.MemoH = memoMin
	was := v.Pos
	for i, n := range cardName {
		if p, ok := saved[n]; ok {
			was[i] = XY{p[0], p[1]}
		} else if i != cKeys {
			return
		}
	}
	m := was[cMemo]
	v.Pos = was
	for i, r := range v.cards() {
		if i != cKeys && r.Y >= m.Y-1 && r.X < m.X+home[cMemo].W && r.X+r.W > m.X {
			v.Pos[i].Y += home[cKeys].H + gap
		}
	}
	v.Pos[cKeys] = m
	v.ShiftAll(0, 0)
	if v.valid() {
		return
	}
	v.Pos = was
	b := v.cards()
	for i, r := range b {
		if i == cKeys {
			continue
		}
		for _, y := range []float64{r.Y + r.H + gap, r.Y - gap - home[cKeys].H, r.Y} {
			for _, x := range []float64{r.X, r.X + r.W + gap, r.X - gap - home[cKeys].W} {
				v.Pos = was
				v.Pos[cKeys] = v.sharp(XY{x, y})
				if v.valid() {
					return
				}
			}
		}
	}
	v.Home()
}

// Positions gives what Place reads back, for the boxes that show.
func (v *View) Positions() map[string][2]float64 {
	o := map[string][2]float64{}
	for i, n := range cardName {
		if v.Hidden[i] {
			continue
		}
		o[n] = [2]float64{v.Pos[i].X, v.Pos[i].Y}
	}
	return o
}

// ShiftAll moves every box together, keeping the group on the screen.
func (v *View) ShiftAll(dx, dy float64) {
	w, h := v.area()
	b := v.bounds()
	x0, y0, x1, y1 := b.X, b.Y, b.X+b.W, b.Y+b.H
	t := 1 + 1/v.S // a pixel of rounding
	keep := func(d, lo, hi, size float64) float64 {
		if hi+d > size+t {
			d = size - hi
		}
		if lo+d < -t {
			d = -lo
		}
		return d
	}
	dx, dy = keep(dx, x0, x1, w), keep(dy, y0, y1, h)
	for i := range v.Pos {
		v.Pos[i] = v.sharp(XY{v.Pos[i].X + dx, v.Pos[i].Y + dy})
	}
}

func (v *View) valid() bool {
	w, h := v.area()
	c := v.cards()
	t := 1 + 1/v.S
	for i, a := range c {
		if v.Hidden[i] {
			continue
		}
		if a.X < -t || a.Y < -t || a.X+a.W > w+t || a.Y+a.H > h+t {
			return false
		}
		for _, b := range c[:i] {
			if hitsRect(a, b) {
				return false
			}
		}
	}
	return true
}

// bounds is the rectangle around all boxes.
func (v *View) bounds() Rect {
	x0, y0, x1, y1 := 1e9, 1e9, -1e9, -1e9
	for i, r := range v.cards() {
		if v.Hidden[i] {
			continue
		}
		x0, y0, x1, y1 = math.Min(x0, r.X), math.Min(y0, r.Y), math.Max(x1, r.X+r.W), math.Max(y1, r.Y+r.H)
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}
}

// MemoLimit is how tall the memo may grow: to the next box below it, or until the whole group
// fills the screen's height.
func (v *View) MemoLimit() float64 {
	_, h := v.area()
	if v.Hidden[cMemo] {
		return memoMin
	}
	m := v.rect(cMemo)
	end := h - margin
	if v.Anchor.Row == rowBottom { // the group moves up as the memo grows
		end = h - 2*margin + v.bounds().Y
	}
	for i := 0; i < cMemo; i++ {
		if r := v.rect(i); r.Y > m.Y && r.X < m.X+m.W && r.X+r.W > m.X {
			end = math.Min(end, r.Y-gap)
		}
	}
	return math.Max(memoMin, end-m.Y)
}

// Anchor is a place on the screen that the whole group keeps, whatever its size.
type Anchor struct{ Row, Col int }

const (
	free = iota
	rowTop
	rowMiddle
	rowBottom
)

const (
	colLeft = iota + 1
	colCenter
	colRight
)

type Spot struct {
	Name string
	At   Anchor
}

// Spots are the places offered: three on an upright screen, seven on a wide one.
func (v *View) Spots() []Spot {
	if w, h := v.area(); h > w {
		return []Spot{{tr("Top", "위"), Anchor{rowTop, colCenter}}, {tr("Middle", "가운데"), Anchor{rowMiddle, colCenter}}, {tr("Bottom", "아래"), Anchor{rowBottom, colCenter}}}
	}
	return []Spot{
		{tr("Top left", "왼쪽 위"), Anchor{rowTop, colLeft}}, {tr("Top center", "가운데 위"), Anchor{rowTop, colCenter}}, {tr("Top right", "오른쪽 위"), Anchor{rowTop, colRight}},
		{tr("Center", "정가운데"), Anchor{rowMiddle, colCenter}},
		{tr("Bottom left", "왼쪽 아래"), Anchor{rowBottom, colLeft}}, {tr("Bottom center", "가운데 아래"), Anchor{rowBottom, colCenter}}, {tr("Bottom right", "오른쪽 아래"), Anchor{rowBottom, colRight}},
	}
}

// Fit turns an anchor into the nearest one this screen offers.
func (v *View) Fit(a Anchor) Anchor {
	if a.Row < rowTop || a.Row > rowBottom {
		a.Row = rowTop
	}
	if a.Col < colLeft || a.Col > colRight {
		a.Col = colLeft
	}
	if w, h := v.area(); h > w || a.Row == rowMiddle {
		a.Col = colCenter
	}
	return a
}

// Align moves the group to its anchor. In the middle it is centred at its shortest, so that a
// growing memo doesn't push the clock around.
func (v *View) Align() {
	if v.Anchor.Row == free {
		return
	}
	v.Anchor = v.Fit(v.Anchor)
	w, h := v.area()
	b := v.bounds()
	x, y := margin, margin
	switch v.Anchor.Col {
	case colCenter:
		x = (w - b.W) / 2
	case colRight:
		x = w - margin - b.W
	}
	switch v.Anchor.Row {
	case rowMiddle:
		tall := v.MemoH
		v.MemoH = memoMin
		b = v.bounds()
		v.MemoH = tall
		y = (h - b.H) / 2
	case rowBottom:
		y = h - margin - b.H
	}
	d := v.sharp(XY{math.Max(0, x) - b.X, math.Max(0, y) - b.Y})
	for i := range v.Pos {
		v.Pos[i] = v.sharp(XY{v.Pos[i].X + d.X, v.Pos[i].Y + d.Y})
	}
}

// Snap pulls box i at p to the margins and to its neighbours' edges.
func (v *View) Snap(i int, p XY) XY {
	w, h := v.area()
	r := v.rect(i)
	p.X, p.Y = math.Max(0, math.Min(p.X, w-r.W)), math.Max(0, math.Min(p.Y, h-r.H))
	xs := []float64{margin, w - margin - r.W, (w - r.W) / 2}
	ys := []float64{margin, h - margin - r.H}
	for k, o := range v.cards() {
		if k != i {
			xs = append(xs, o.X, o.X+o.W-r.W, o.X+o.W+gap, o.X-gap-r.W)
			ys = append(ys, o.Y, o.Y+o.H-r.H, o.Y+o.H+gap, o.Y-gap-r.H)
		}
	}
	near := func(a float64, c []float64, hi float64) float64 {
		best, d := a, pull
		for _, q := range c {
			if e := math.Abs(q - a); e < d && q >= 0 && q <= hi+.5 {
				best, d = q, e
			}
		}
		return best
	}
	return v.sharp(XY{near(p.X, xs, w-r.W), near(p.Y, ys, h-r.H)})
}

// Drop settles box i after a drag that began at from. Dropped on free space it stays there. Dropped
// on another box it trades places, or is slotted in above or below. If nothing fits it goes back.
func (v *View) Drop(i int, from XY) {
	r := v.rect(i)
	hit, most := -1, 0.0
	for k, o := range v.cards() {
		if k != i && hitsRect(r, o) {
			a := (math.Min(r.X+r.W, o.X+o.W) - math.Max(r.X, o.X)) * (math.Min(r.Y+r.H, o.Y+o.H) - math.Max(r.Y, o.Y))
			if a > most {
				hit, most = k, a
			}
		}
	}
	if hit < 0 {
		return
	}
	dropped := v.Pos
	before := v.Pos
	before[i] = from
	o := v.rect(hit)
	if o.W == r.W && o.H == r.H {
		v.Pos = before
		v.Pos[i], v.Pos[hit] = before[hit], before[i]
		if v.valid() {
			return
		}
	}
	v.Pos = dropped
	if a, b := o.X, o.X+o.W-r.W; math.Abs(r.X-a) <= math.Abs(r.X-b) {
		dropped[i].X = a
	} else {
		dropped[i].X = b
	}
	tall := v.MemoH
	for _, h := range []float64{tall, memoMin} { // a long memo may have to shorten and scroll
		v.MemoH = h
		v.Pos = dropped
		v.pack(i, before)
		if v.valid() {
			return
		}
	}
	v.MemoH = tall
	v.Pos = before
}

// pack restacks the boxes from the top, in the order their middles have now.
func (v *View) pack(moved int, before [nCards]XY) {
	c := v.cards()
	top := 1e9
	for i, p := range before {
		if !v.Hidden[i] {
			top = math.Min(top, p.Y)
		}
	}
	wide := func(r Rect) bool { return r.W > 600 }
	key := [nCards]float64{}
	for i, r := range c {
		key[i] = r.Y + r.H/2
	}
	if wide(c[moved]) { // a full-width box goes above or below a whole row, never into it
		for i := range c {
			if i == moved || wide(c[i]) {
				continue
			}
			lo, hi := c[i].Y, c[i].Y+c[i].H
			for again := true; again; {
				again = false
				for k, r := range c {
					if k != moved && !wide(r) && r.Y < hi && r.Y+r.H > lo && (r.Y < lo || r.Y+r.H > hi) {
						lo, hi, again = math.Min(lo, r.Y), math.Max(hi, r.Y+r.H), true
					}
				}
			}
			key[i] = (lo + hi) / 2
		}
	}
	var order []int
	for i := range c {
		if !v.Hidden[i] {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		p, q := order[a], order[b]
		if key[p] != key[q] {
			return key[p] < key[q]
		}
		return c[p].Y < c[q].Y
	})
	var done []Rect
	floor := top
	for _, i := range order {
		r := c[i]
		r.Y = floor
		if wide(r) {
			for _, d := range done {
				r.Y = math.Max(r.Y, d.Y+d.H+gap)
			}
		}
		for again := true; again; {
			again = false
			for _, d := range done {
				if hitsRect(Rect{r.X, r.Y - gap + 1, r.W, r.H + 2*gap - 2}, d) {
					r.Y, again = d.Y+d.H+gap, true
				}
			}
		}
		if wide(r) {
			floor = r.Y + r.H + gap
		}
		done = append(done, r)
		v.Pos[i] = v.sharp(XY{r.X, r.Y})
	}
}
