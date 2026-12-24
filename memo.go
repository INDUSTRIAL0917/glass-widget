package main

import (
	"math"
	"unicode"
)

const (
	memoSize = 26.0
	memoLine = 42.0
	memoLS   = -.52
	memoW    = 1056.0
	memoTop  = 72.0 // text top, from the card's top
	memoMin  = 260.0
)

type memoRow struct {
	a, b int // rune range
	xs   []float64
}

type snap struct {
	t        string
	pos, sel int
}

// Memo is a small plain-text editor. Positions are in design units.
type Memo struct {
	T        []rune
	Pos, Sel int // caret and selection anchor
	Comp     []rune
	rows     []memoRow
	Scroll   float64
	goalX    float64
	undo     []snap
	redo     []snap
	typing   bool
}

func cjk(r rune) bool {
	return r >= 0x1100 && r <= 0x11FF || r >= 0x2E80 && r <= 0xD7FF || r >= 0xF900 && r <= 0xFAFF || r >= 0xFF00 && r <= 0xFFEF
}

func (m *Memo) shown() []rune {
	if len(m.Comp) == 0 {
		return m.T
	}
	o := append([]rune{}, m.T[:m.Pos]...)
	o = append(o, m.Comp...)
	return append(o, m.T[m.Pos:]...)
}

func (m *Memo) caret() int { return m.Pos + len(m.Comp) }

func (m *Memo) Layout() {
	t := m.shown()
	m.rows = m.rows[:0]
	fc := face(500)
	a := 0
	xs := []float64{0}
	brk := -1
	x := 0.0
	emit := func(b int) { m.rows = append(m.rows, memoRow{a, b, append([]float64{}, xs[:b-a+1]...)}) }
	for i := 0; i < len(t); i++ {
		r := t[i]
		if r == '\n' {
			emit(i)
			a, xs, brk, x = i+1, []float64{0}, -1, 0
			continue
		}
		if i > a && (t[i-1] == ' ' || cjk(r) || cjk(t[i-1])) {
			brk = i
		}
		w := advance(fc, r, memoSize) + memoLS
		if x+w > memoW && r != ' ' && i > a {
			cut := i
			if brk > a {
				cut = brk
			}
			emit(cut)
			i = cut - 1
			a, xs, brk, x = cut, []float64{0}, -1, 0
			continue
		}
		x += w
		xs = append(xs, x)
	}
	emit(len(t))
}

func (m *Memo) rowOf(p int) int {
	for i := len(m.rows) - 1; i > 0; i-- {
		if p >= m.rows[i].a {
			return i
		}
	}
	return 0
}

// Height is the card height this text wants.
func (m *Memo) Height(maxH float64) float64 {
	return math.Min(maxH, math.Max(memoMin, 92+memoLine*float64(len(m.rows))))
}

func (m *Memo) view(cardH float64) float64 { return cardH - memoTop - 20 }

func (m *Memo) maxScroll(cardH float64) float64 {
	return math.Max(0, memoLine*float64(len(m.rows))-m.view(cardH))
}

func (m *Memo) ScrollBy(d, cardH float64) {
	m.Scroll = math.Max(0, math.Min(m.maxScroll(cardH), m.Scroll+d))
}

func (m *Memo) Reveal(cardH float64) {
	y := memoLine * float64(m.rowOf(m.caret()))
	if y < m.Scroll {
		m.Scroll = y
	}
	if y+memoLine > m.Scroll+m.view(cardH) {
		m.Scroll = y + memoLine - m.view(cardH)
	}
	m.ScrollBy(0, cardH)
}

func (m *Memo) CaretXY() (x, y float64) {
	i := m.rowOf(m.caret())
	r := m.rows[i]
	return r.xs[min(m.caret()-r.a, len(r.xs)-1)], memoLine*float64(i) - m.Scroll
}

func (m *Memo) Hit(x, y float64) int {
	i := max(0, min(len(m.rows)-1, int(math.Floor((y+m.Scroll)/memoLine))))
	r := m.rows[i]
	best := 0
	for k, v := range r.xs {
		if math.Abs(v-x) < math.Abs(r.xs[best]-x) {
			best = k
		}
	}
	p := r.a + best
	if p == r.b && i+1 < len(m.rows) && m.rows[i+1].a == r.b && p > r.a {
		p-- // soft-wrapped end belongs to the next row
	}
	return p
}

func (m *Memo) Range() (int, int) { return min(m.Pos, m.Sel), max(m.Pos, m.Sel) }

func (m *Memo) save(typing bool) {
	if typing && m.typing {
		return
	}
	m.undo = append(m.undo, snap{string(m.T), m.Pos, m.Sel})
	if len(m.undo) > 200 {
		m.undo = m.undo[1:]
	}
	m.redo = nil
	m.typing = typing
}

func (m *Memo) replace(a, b int, s []rune) {
	t := append([]rune{}, m.T[:a]...)
	t = append(t, s...)
	m.T = append(t, m.T[b:]...)
	m.Pos = a + len(s)
	m.Sel = m.Pos
}

func (m *Memo) Insert(s string) {
	var c []rune
	for _, r := range s {
		if r == '\t' {
			r = ' '
		}
		if r == '\n' || r >= 32 && r != 127 && r != 0xFEFF {
			c = append(c, r)
		}
	}
	if len(c) == 0 {
		return
	}
	word := len(c) == 1 && !unicode.IsSpace(c[0])
	m.save(word)
	a, b := m.Range()
	m.replace(a, b, c)
	m.Layout()
}

func (m *Memo) Delete(dir int, word bool) bool {
	a, b := m.Range()
	if a == b {
		n := a + dir
		if word {
			n = m.word(a, dir)
		}
		if n < 0 || n > len(m.T) {
			return false
		}
		a, b = min(a, n), max(a, n)
	}
	if a == b {
		return false
	}
	m.save(false)
	m.replace(a, b, nil)
	m.Layout()
	return true
}

func (m *Memo) word(p, dir int) int {
	sp := func(i int) bool { return unicode.IsSpace(m.T[i]) }
	if dir < 0 {
		for p > 0 && sp(p-1) {
			p--
		}
		for p > 0 && !sp(p-1) {
			p--
		}
	} else {
		for p < len(m.T) && !sp(p) {
			p++
		}
		for p < len(m.T) && sp(p) {
			p++
		}
	}
	return p
}

func (m *Memo) moveTo(p int, sel bool) {
	m.Pos = max(0, min(len(m.T), p))
	if !sel {
		m.Sel = m.Pos
	}
	m.typing = false
}

func (m *Memo) Move(dir int, word, sel bool) {
	a, b := m.Range()
	switch {
	case a != b && !sel && !word:
		if dir < 0 {
			m.moveTo(a, false)
		} else {
			m.moveTo(b, false)
		}
	case word:
		m.moveTo(m.word(m.Pos, dir), sel)
	default:
		m.moveTo(m.Pos+dir, sel)
	}
}

func (m *Memo) MoveRow(d int, sel, keep bool) {
	x, y := m.CaretXY()
	if !keep {
		m.goalX = x
	}
	i := m.rowOf(m.Pos) + d
	switch {
	case i < 0:
		m.moveTo(0, sel)
	case i >= len(m.rows):
		m.moveTo(len(m.T), sel)
	default:
		m.moveTo(m.Hit(m.goalX, y+float64(d)*memoLine+memoLine/2), sel)
	}
}

func (m *Memo) Edge(end, all, sel bool) {
	r := m.rows[m.rowOf(m.Pos)]
	p := r.a
	if end {
		p = r.b
		if i := m.rowOf(m.Pos); i+1 < len(m.rows) && m.rows[i+1].a == r.b && r.b > r.a {
			p--
		}
	}
	if all {
		p = 0
		if end {
			p = len(m.T)
		}
	}
	m.moveTo(p, sel)
}

func (m *Memo) step(from, to *[]snap) bool {
	if len(*from) == 0 {
		return false
	}
	*to = append(*to, snap{string(m.T), m.Pos, m.Sel})
	s := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	m.T, m.Pos, m.Sel, m.typing = []rune(s.t), s.pos, s.sel, false
	m.Layout()
	return true
}

func (m *Memo) Undo() bool { return m.step(&m.undo, &m.redo) }
func (m *Memo) Redo() bool { return m.step(&m.redo, &m.undo) }
