package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Programs such as Wallpaper Engine draw in a window of their own between the desktop's
// picture and its icons. These functions find that window and copy what it shows.

var (
	pEnumWindows      = user32.NewProc("EnumWindows")
	pEnumChildWindows = user32.NewProc("EnumChildWindows")
	pGetClassName     = user32.NewProc("GetClassNameW")
	pGetWindowRect    = user32.NewProc("GetWindowRect")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pIsHung           = user32.NewProc("IsHungAppWindow")
	pWindowPID        = user32.NewProc("GetWindowThreadProcessId")
	pPrintWindow      = user32.NewProc("PrintWindow")
	pGetDC            = user32.NewProc("GetDC")
	pReleaseDC        = user32.NewProc("ReleaseDC")
	pGetAncestor      = user32.NewProc("GetAncestor")
	pWindowFromPoint  = user32.NewProc("WindowFromPoint")
	pBitBlt           = gdi32.NewProc("BitBlt")
	pGdiFlush         = gdi32.NewProc("GdiFlush")
)

var (
	enumMu   sync.Mutex
	enumHwnd []uintptr
	enumWCB  = syscall.NewCallback(func(h, l uintptr) uintptr { enumHwnd = append(enumHwnd, h); return 1 })
)

func windowsOf(parent uintptr) []uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumHwnd = nil
	if parent == 0 {
		call(pEnumWindows, enumWCB, 0)
	} else {
		call(pEnumChildWindows, parent, enumWCB, 0)
	}
	return append([]uintptr{}, enumHwnd...)
}

func class(h uintptr) string {
	b := make([]uint16, 128)
	n := call(pGetClassName, h, ptr(&b[0]), 128)
	return windows.UTF16ToString(b[:min(int(n), 127)])
}

func isDesktop(h uintptr) bool {
	c := class(h)
	return c == "Progman" || c == "WorkerW" || c == "#32769"
}

func pidOf(h uintptr) uint32 { var p uint32; call(pWindowPID, h, ptr(&p)); return p }

func rectOf(h uintptr) RECT { var r RECT; call(pGetWindowRect, h, ptr(&r)); return r }

type source struct {
	h     uintptr
	print bool // PrintWindow, else a plain copy
	name  string
}

// liveSources lists ways to read a wallpaper program's picture on this monitor, best first.
// It is empty when only Windows itself draws the desktop.
func liveSources(m Monitor) []source {
	shell := call(pFindWindow, ptr(u16("Progman")), 0)
	own := pidOf(shell)
	var kids, hosts []uintptr
	for _, t := range windowsOf(0) {
		if !isDesktop(t) {
			continue
		}
		found := false
		for _, k := range windowsOf(t) {
			r := rectOf(k)
			w, h := min(r.R, m.Full.R)-max(r.L, m.Full.L), min(r.B, m.Full.B)-max(r.T, m.Full.T)
			if w <= 0 || h <= 0 || int(w)*int(h)*10 < int(m.Full.R-m.Full.L)*int(m.Full.B-m.Full.T)*9 {
				continue
			}
			if p := pidOf(k); p == own || p == uint32(os.Getpid()) || call(pIsWindowVisible, k) == 0 || call(pIsHung, k) != 0 {
				continue
			}
			kids = append(kids, k)
			found = true
		}
		if found {
			hosts = append(hosts, t)
		}
	}
	var out []source
	for _, k := range kids {
		out = append(out, source{k, true, "print " + class(k)})
	}
	for _, k := range kids {
		out = append(out, source{k, false, "copy " + class(k)})
	}
	for _, t := range hosts {
		out = append(out, source{t, true, "print host " + class(t)}, source{t, false, "copy host " + class(t)})
	}
	return out
}

// dibShot runs f on a fresh w*h bitmap and returns its pixels.
func dibShot(w, h int, f func(dc uintptr) bool) *Buf {
	if w <= 0 || h <= 0 || w*h > 1<<27 {
		return nil
	}
	dc := call(pCreateCompatibleDC, 0)
	defer call(pDeleteDC, dc)
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, dc, ptr(&BITMAPINFO{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}), 0, ptr(&bits), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer call(pDeleteObject, bmp)
	old := call(pSelectObject, dc, bmp)
	defer call(pSelectObject, dc, old)
	if !f(dc) {
		return nil
	}
	call(pGdiFlush)
	return &Buf{w, h, append([]byte{}, unsafe.Slice((*byte)(bits), w*h*4)...)}
}

func (s source) shot(m Monitor) *Buf {
	r := rectOf(s.h)
	w, h := int(r.R-r.L), int(r.B-r.T)
	b := dibShot(w, h, func(dc uintptr) bool {
		if s.print {
			return call(pPrintWindow, s.h, dc, 2) != 0 // PW_RENDERFULLCONTENT
		}
		src := call(pGetDC, s.h)
		defer call(pReleaseDC, s.h, src)
		return call(pBitBlt, dc, 0, 0, uintptr(w), uintptr(h), src, 0, 0, 0xCC0020) != 0
	})
	if b == nil {
		return nil
	}
	W, H := int(m.Full.R-m.Full.L), int(m.Full.B-m.Full.T)
	ox, oy := int(m.Full.L-r.L), int(m.Full.T-r.T)
	if ox == 0 && oy == 0 && w == W && h == H {
		return b
	}
	o := newBuf(W, H)
	for y := 0; y < H; y++ {
		sy := min(max(y+oy, 0), h-1)
		for x := 0; x < W; x++ {
			i := (sy*w + min(max(x+ox, 0), w-1)) * 4
			copy(o.Pix[(y*W+x)*4:], b.Pix[i:i+4])
		}
	}
	return o
}

func screenShot(m Monitor) *Buf {
	W, H := int(m.Full.R-m.Full.L), int(m.Full.B-m.Full.T)
	return dibShot(W, H, func(dc uintptr) bool {
		src := call(pGetDC, 0)
		defer call(pReleaseDC, 0, src)
		return call(pBitBlt, dc, 0, 0, uintptr(W), uintptr(H), src, uintptr(m.Full.L), uintptr(m.Full.T), 0xCC0020) != 0
	})
}

func grid(b *Buf, f func(i int, x, y int)) {
	for y := 0; y < 48; y++ {
		for x := 0; x < 30; x++ {
			px, py := (2*x+1)*b.W/60, (2*y+1)*b.H/96
			f((py*b.W+px)*4, px, py)
		}
	}
}

func blank(b *Buf) bool {
	hi := 0
	grid(b, func(i, _, _ int) { hi = max(hi, int(b.Pix[i]), int(b.Pix[i+1]), int(b.Pix[i+2])) })
	return hi < 6
}

func diff(a, b []byte) int {
	d := 0
	for c := 0; c < 3; c++ {
		v := int(a[c]) - int(b[c])
		d += max(v, -v)
	}
	return d / 3
}

// bare finds the grid points where nothing covers the desktop, and counts those on the cards
// that another program covers.
func bare(b *Buf, m Monitor, self uintptr, under []Rect) (pts []int, covered int) {
	grid(b, func(i, x, y int) {
		p := uintptr(uint32(m.Full.L+int32(x))) | uintptr(uint32(m.Full.T+int32(y)))<<32
		h := call(pWindowFromPoint, p)
		if h == 0 {
			return
		}
		if r := call(pGetAncestor, h, 2); r != 0 {
			h = r
		}
		switch {
		case isDesktop(h):
			pts = append(pts, i)
		case h == self: // the window's clear parts show the desktop too
			for _, r := range under {
				if float64(x) > r.X-70 && float64(x) < r.X+r.W+70 && float64(y) > r.Y-70 && float64(y) < r.Y+r.H+70 {
					return
				}
			}
			pts = append(pts, i)
		default:
			for _, r := range under {
				if r.Has(float64(x), float64(y)) {
					covered++
					break
				}
			}
		}
	})
	return
}

// Desktop reads the picture behind the widget.
type Desktop struct {
	mu      sync.Mutex
	good    string // the source that matched the screen last time
	settled bool
	want    bool // a one-time screen copy is needed, which only the window's thread may do
	Dir     string
}

func (d *Desktop) note(f string, a ...any) {
	p := filepath.Join(d.Dir, "wallpaper-log.txt")
	fl := os.O_APPEND
	if s, err := os.Stat(p); err == nil && s.Size() > 60000 {
		fl = os.O_TRUNC
	}
	if h, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|fl, 0o644); err == nil {
		fmt.Fprintf(h, time.Now().Format("01-02 15:04:05 ")+f+"\r\n", a...)
		h.Close()
	}
}

// Read returns the picture behind the widget, and a key that changes when it should be read again.
// It returns nil when nothing changed since key. With hide set it may blink the widget once to
// copy the screen behind it, if no other way gives what the screen shows.
func (d *Desktop) Read(m Monitor, all []Monitor, self uintptr, under []Rect, hide bool, key string) (*Buf, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	src := liveSources(m)
	walls := wallpapers(m)
	now := fmt.Sprint(len(src) > 0, m.Full, walls)
	usable := func(s source) *Buf {
		b := s.shot(m)
		if b == nil || blank(b) || !s.print && hollow(b, under) {
			return nil
		}
		return b
	}
	if d.good != "" && len(src) > 0 {
		for _, s := range src {
			if s.name == d.good {
				if b := usable(s); b != nil {
					return b, now
				}
			}
		}
	}
	if now == key && d.settled {
		return nil, key
	}
	W, H := int(m.Full.R-m.Full.L), int(m.Full.B-m.Full.T)
	scr := screenShot(m)
	var pts []int
	covered := 0
	if scr != nil {
		pts, covered = bare(scr, m, self, under)
	}
	if key != "" && now == key && (len(pts) < 12 || covered > 3) {
		return nil, key // still covered by other windows
	}
	var log []string
	var best *Buf
	bestD, bestN := 1000, ""
	try := func(name string, b *Buf) bool {
		if b == nil {
			log = append(log, name+": empty")
			return false
		}
		v := 999
		if len(pts) >= 12 {
			ds := make([]int, 0, len(pts))
			for _, i := range pts {
				ds = append(ds, diff(b.Pix[i:], scr.Pix[i:]))
			}
			sort.Ints(ds)
			v = ds[len(ds)*6/10]
		}
		log = append(log, fmt.Sprintf("%s: off by %d", name, v))
		if best == nil || v < bestD {
			best, bestD, bestN = b, v, name
		}
		return v < 12
	}
	found := false
	seen := map[string]bool{}
	for _, s := range src {
		if !found && !seen[s.name] {
			seen[s.name] = true
			found = try(s.name, usable(s))
		}
	}
	for i, w := range walls {
		if !found && i < 8 {
			found = try(fmt.Sprintf("file %d %s", i, filepath.Base(w.Path)), paintWall(w, m, all))
		}
	}
	line := fmt.Sprintf("%dx%d at %d,%d, %d screens; open points %d, covered %d; %s", W, H, m.Full.L, m.Full.T, len(all), len(pts), covered, strings.Join(log, "; "))
	d.good, d.settled = "", true
	switch {
	case bestD < 30:
		if !strings.HasPrefix(bestN, "file ") {
			d.good = bestN
		}
	case hide && len(pts) >= 12 && covered <= 3:
		call(pShowWindow, self, 0)
		time.Sleep(150 * time.Millisecond)
		b := screenShot(m)
		call(pShowWindow, self, 4)
		if b != nil && !blank(b) {
			best, bestN = b, "screen copy"
		}
	default: // covered by other windows, or unsure: look again later
		d.settled = false
		d.want = !hide && len(pts) >= 12 && covered <= 3
	}
	d.note("%s -> %s", line, bestN)
	return best, now
}

// hollow reports that a copy is black exactly where the widget covers it.
func hollow(b *Buf, under []Rect) bool {
	in, out := 0, 0
	grid(b, func(i, x, y int) {
		v := max(int(b.Pix[i]), int(b.Pix[i+1]), int(b.Pix[i+2]))
		for _, r := range under {
			if r.Has(float64(x), float64(y)) {
				in = max(in, v)
				return
			}
		}
		out = max(out, v)
	})
	return in < 6 && out > 20
}
