package main

import (
	"math"
	"strings"
)

// A five by seven dot font.
var dotGlyph = func() map[rune][]string {
	m := map[rune][]string{}
	for k, s := range map[rune]string{
		'a': "00000 00000 01110 00001 01111 10001 01111", 'b': "10000 10000 11110 10001 10001 10001 11110",
		'c': "00000 00000 01110 10001 10000 10001 01110", 'd': "00001 00001 01111 10001 10001 10001 01111",
		'e': "00000 00000 01110 10001 11111 10000 01110", 'f': "0011 0100 1111 0100 0100 0100 0100",
		'g': "00000 01111 10001 10001 01111 00001 01110", 'h': "10000 10000 11110 10001 10001 10001 10001",
		'i': "1 0 1 1 1 1 1", 'j': "001 000 001 001 001 101 010",
		'k': "1000 1000 1001 1010 1100 1010 1001", 'l': "110 010 010 010 010 010 111",
		'm': "00000 00000 11110 10101 10101 10101 10101", 'n': "00000 00000 11110 10001 10001 10001 10001",
		'o': "00000 00000 01110 10001 10001 10001 01110", 'p': "00000 11110 10001 10001 11110 10000 10000",
		'q': "00000 01111 10001 10001 01111 00001 00001", 'r': "0000 0000 1011 1100 1000 1000 1000",
		's': "00000 00000 01111 10000 01110 00001 11110", 't': "0100 0100 1111 0100 0100 0100 0011",
		'u': "00000 00000 10001 10001 10001 10001 01111", 'v': "00000 00000 10001 10001 10001 01010 00100",
		'w': "00000 00000 10101 10101 10101 10101 01111", 'x': "00000 00000 10001 01010 00100 01010 10001",
		'y': "00000 10001 10001 10001 01111 00001 01110", 'z': "00000 00000 11111 00010 00100 01000 11111",
		'0': "01110 10001 10001 10001 10001 10001 01110", '1': "010 110 010 010 010 010 111",
		'2': "01110 10001 00001 00010 00100 01000 11111", '3': "11110 00001 00001 01110 00001 00001 11110",
		'4': "00010 00110 01010 10010 11111 00010 00010", '5': "11111 10000 11110 00001 00001 10001 01110",
		'6': "00110 01000 10000 11110 10001 10001 01110", '7': "11111 00001 00010 00100 00100 00100 00100",
		'8': "01110 10001 10001 01110 10001 10001 01110", '9': "01110 10001 10001 01111 00001 00010 01100",
		'A': "01110 10001 10001 11111 10001 10001 10001",
		'B': "11110 10001 10001 11110 10001 10001 11110",
		'C': "01110 10001 10000 10000 10000 10001 01110",
		'D': "11110 10001 10001 10001 10001 10001 11110",
		'E': "11111 10000 10000 11110 10000 10000 11111",
		'F': "11111 10000 10000 11110 10000 10000 10000",
		'G': "01110 10001 10000 10111 10001 10001 01110",
		'H': "10001 10001 10001 11111 10001 10001 10001",
		'I': "111 010 010 010 010 010 111",
		'J': "00111 00010 00010 00010 00010 10010 01100",
		'K': "10001 10010 10100 11000 10100 10010 10001",
		'L': "10000 10000 10000 10000 10000 10000 11111",
		'M': "10001 11011 10101 10101 10001 10001 10001",
		'N': "10001 11001 10101 10101 10011 10001 10001",
		'O': "01110 10001 10001 10001 10001 10001 01110",
		'P': "11110 10001 10001 11110 10000 10000 10000",
		'Q': "01110 10001 10001 10001 10101 10010 01101",
		'R': "11110 10001 10001 11110 10100 10010 10001",
		'S': "01111 10000 10000 01110 00001 00001 11110",
		'T': "11111 00100 00100 00100 00100 00100 00100",
		'U': "10001 10001 10001 10001 10001 10001 01110",
		'V': "10001 10001 10001 10001 10001 01010 00100",
		'W': "10001 10001 10001 10101 10101 11011 10001",
		'X': "10001 10001 01010 00100 01010 10001 10001",
		'Y': "10001 10001 01010 00100 00100 00100 00100",
		'Z': "11111 00001 00010 00100 01000 10000 11111",
		':': "0 0 1 0 1 0 0",
		'(': "001 010 100 100 100 010 001", ')': "100 010 001 001 001 010 100",
		'%': "11000 11001 00010 00100 01000 10011 00011", '/': "00001 00001 00010 00100 01000 10000 10000",
		'.': "0 0 0 0 0 0 1", '…': "00000 00000 00000 00000 00000 00000 10101",
		' ': "00 00 00 00 00 00 00", '°': "111 101 111 000 000 000 000",
		'+': "000 000 010 111 010 000 000", '-': "000 000 000 111 000 000 000",
	} {
		m[k] = strings.Fields(s)
	}
	return m
}()

// dotCols is how many columns of dots s takes.
func dotCols(s string) int {
	n := -1
	for _, r := range s {
		n += len(dotGlyph[r][0]) + 1
	}
	return max(n, 0)
}

var (
	dotRed    = RGB{255, 26, 36} // the only red there is
	dotOrange = RGB{255, 150, 30}
)

// Dots past these percentages of a gauge light up in orange and red, as on a sound level meter.
const (
	loadWarm = 75.0
	loadHigh = 90.0
)

// dots writes s with its first dot's edge at x and its last row's edge on base, and returns where it ends.
func (v *View) dots(s string, x, base, pitch, r float64, c RGB, a float64) float64 {
	x += r
	for _, ch := range s {
		g := dotGlyph[ch]
		for j, row := range g {
			for k, b := range row {
				if b == '1' {
					v.box(x+float64(k)*pitch-r, base-2*r-float64(6-j)*pitch, 2*r, 2*r, r, c, a, nil)
				}
			}
		}
		x += float64(len(g[0])+1) * pitch
	}
	return x - 2*pitch + r
}

func (v *View) dotBar(x, y, w, h, pct, a float64) {
	c, _, _, track := v.ink()
	r := math.Min(h, 10) * .42
	n := int(w/12) + 1
	lit := int(math.Round(math.Min(pct, 100) / 100 * float64(n)))
	if pct > 0 {
		lit = max(lit, 1)
	}
	for i := 0; i < n; i++ {
		al, k := track, c
		if i < lit {
			al = a
			if v.load {
				switch p := float64(i+1) / float64(n) * 100; {
				case p >= loadHigh:
					k = dotRed
				case p >= loadWarm:
					k = dotOrange
				}
			}
		}
		v.box(x+float64(i)*(w-2*r)/float64(n-1), y+h/2-r, 2*r, 2*r, r, k, al, nil)
	}
}

// dotMoon is the black screen button's crescent.
func (v *View) dotMoon(x, y float64, c RGB) {
	for i := -5; i <= 5; i++ {
		for j := -5; j <= 5; j++ {
			p, q := float64(i), float64(j)
			if p*p+q*q <= 26 && (p-2.4)*(p-2.4)+(q+2)*(q+2) > 17 {
				v.box(x+p*6-2.6, y+q*6-2.6, 5.2, 5.2, 2.6, c, 1, nil)
			}
		}
	}
}

// dotShort makes a button's three letters from an app's name. It is empty if the name starts in a
// script the font doesn't have; the app's icon stands in then.
func dotShort(s string) string {
	o := ""
	for _, r := range strings.ToUpper(s) {
		if r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			if o += string(r); len(o) == 3 {
				break
			}
		} else if o == "" && r > 127 {
			return ""
		}
	}
	return o
}

// dotWord centres s on x and y in the size the buttons use.
func (v *View) dotWord(s string, x, y float64, c RGB, a float64) {
	w := float64(dotCols(s)-1)*6 + 5.2
	v.dots(s, x-w/2, y+20.6, 6, 2.6, c, a)
}

// dotsR is dots ending at right, with round gaps. It returns where they start.
func (v *View) dotsR(s string, right, base, pitch float64, c RGB, a float64) float64 {
	x := right - float64(dotCols(s)-1)*pitch - 2*pitch*.42
	v.dots(s, x, base, pitch, pitch*.42, c, a)
	return x
}

// small reports whether s is to be drawn as small dots.
func (v *View) small(s string) bool {
	if !v.Tiny || !v.Dots {
		return false
	}
	for _, r := range strings.ToUpper(s) {
		if dotGlyph[r] == nil {
			return false
		}
	}
	return true
}

func tinyPitch(size float64) float64 {
	if size > 24 {
		return 4
	}
	return 3
}

func tinyWidth(s string, size float64) float64 {
	p := tinyPitch(size)
	return float64(dotCols(strings.ToUpper(s))-1)*p + p*.84
}

// tiny draws s in capitals, on whole pixels because the dots are only a few pixels apart.
func (v *View) tiny(s string, x, base, size float64, c RGB, a float64) float64 {
	p := tinyPitch(size)
	if s != "%" { // it stands beside a large number
		base += 2.13 // the dots are taller than the font's capitals: keep the same middle
	}
	v.wholeDots(strings.ToUpper(s), x, base, p, c, a)
	return math.Round((x+v.dx)*v.S)/v.S - v.dx + tinyWidth(s, size)
}

// wholeDots is dots with round gaps, moved to the nearest whole pixel.
func (v *View) wholeDots(s string, x, base, pitch float64, c RGB, a float64) float64 {
	h := 6*pitch + pitch*.84
	x = math.Round((x+v.dx)*v.S)/v.S - v.dx
	top := math.Round((base-h+v.dy)*v.S)/v.S - v.dy
	return v.dots(s, x, top+h, pitch, pitch*.42, c, a)
}
