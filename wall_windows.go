package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// WallInfo says which picture the desktop shows on a monitor, and how it is placed.
type WallInfo struct {
	Path string
	Pos  int // 0 center, 1 tile, 2 stretch, 3 fit, 4 fill, 5 span
	Back uint32
	Mod  int64
}

func (w WallInfo) Key() string { return fmt.Sprint(w) }

var (
	clsidWall = windows.GUID{Data1: 0xC2CF3110, Data2: 0x460E, Data3: 0x4fc1, Data4: [8]byte{0xB9, 0xD0, 0x8A, 0x1C, 0x0C, 0x9C, 0xC4, 0xBD}}
	iidWall   = windows.GUID{Data1: 0xB92B56A9, Data2: 0x8B55, Data3: 0x4E14, Data4: [8]byte{0x9A, 0x89, 0x01, 0x99, 0xBB, 0xB6, 0xF9, 0x3B}}
)

type comObj struct{ vt *[32]uintptr }

func (o *comObj) call(i int, a ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.vt[i], append([]uintptr{ptr(o)}, a...)...)
	return r
}

// wallpapers lists the pictures the desktop may be showing on m, likeliest first.
func wallpapers(m Monitor) []WallInfo {
	pos, back := 4, uint32(0)
	var sure, near, rest []string
	var o *comObj
	if hr := uint32(call(pCoCreate, ptr(&clsidWall), 0, 1|4, ptr(&iidWall), ptr(&o))); hr == 0 && o != nil {
		var n uint32
		o.call(6, ptr(&n))
		for i := uint32(0); i < min(n, 16); i++ {
			var id, p *uint16
			if uint32(o.call(5, uintptr(i), ptr(&id))) != 0 || id == nil {
				continue
			}
			var r RECT
			okRect := uint32(o.call(7, ptr(id), ptr(&r))) == 0
			path := ""
			if uint32(o.call(4, ptr(id), ptr(&p))) == 0 && p != nil {
				path = windows.UTF16PtrToString(p)
				call(pCoTaskMemFree, ptr(p))
			}
			name := windows.UTF16PtrToString(id)
			call(pCoTaskMemFree, ptr(id))
			w, h := r.R-r.L, r.B-r.T
			switch {
			case path == "":
			case m.Path != "" && strings.EqualFold(name, m.Path):
				sure = append(sure, path)
			case okRect && r == m.Full:
				near = append([]string{path}, near...)
			case okRect && (h > w) == (m.Full.B-m.Full.T > m.Full.R-m.Full.L):
				near = append(near, path)
			default:
				rest = append(rest, path)
			}
		}
		var q int32
		if uint32(o.call(11, ptr(&q))) == 0 {
			pos = int(q)
		}
		o.call(9, ptr(&back))
		o.call(2)
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\Desktop`, registry.QUERY_VALUE); err == nil {
		// Windows also notes each screen's picture here: a path, then the screen's identity.
		names, _ := k.ReadValueNames(0)
		for _, n := range names {
			if !strings.HasPrefix(n, "TranscodedImageCache_") {
				continue
			}
			b, _, err := k.GetBinaryValue(n)
			if err != nil || len(b) < 26 {
				continue
			}
			u := make([]uint16, (len(b)-24)/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(b[24+2*i:])
			}
			path := windows.UTF16ToString(u)
			if m.Path != "" && strings.Contains(strings.ToLower(string(utf16.Decode(u))), strings.ToLower(m.Path)) {
				sure = append(sure, path)
			} else {
				rest = append(rest, path)
			}
		}
		if p, _, err := k.GetStringValue("WallPaper"); err == nil {
			rest = append(rest, p)
		}
		k.Close()
	}
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(transcoded()), "Transcoded_*"))
	rest = append(rest, files...)
	var out []WallInfo
	seen := map[string]bool{"": true}
	for _, p := range append(append(sure, near...), rest...) {
		if k := strings.ToLower(p); !seen[k] {
			seen[k] = true
			w := WallInfo{Path: p, Pos: pos, Back: back}
			if s, err := os.Stat(p); err == nil {
				w.Mod = s.ModTime().UnixNano()
			} else {
				continue
			}
			out = append(out, w)
		}
	}
	if len(out) == 0 {
		out = []WallInfo{{Pos: pos, Back: back}}
	}
	return out
}

func exifTurn(b []byte) int {
	i := bytes.Index(b[:min(len(b), 1<<16)], []byte("Exif\x00\x00"))
	if i < 0 || len(b) < i+14 {
		return 1
	}
	t := b[i+6:]
	var o binary.ByteOrder = binary.LittleEndian
	if t[0] == 'M' {
		o = binary.BigEndian
	}
	d := int(o.Uint32(t[4:]))
	if d+2 > len(t) {
		return 1
	}
	for k := 0; k < int(o.Uint16(t[d:])); k++ {
		e := d + 2 + k*12
		if e+12 > len(t) {
			break
		}
		if o.Uint16(t[e:]) == 0x112 {
			return int(o.Uint16(t[e+8:]))
		}
	}
	return 1
}

func decode(p string) image.Image {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil
	}
	turn := exifTurn(b)
	if turn != 3 && turn != 6 && turn != 8 {
		return im
	}
	r := im.Bounds()
	w, h := r.Dx(), r.Dy()
	o := image.NewRGBA(image.Rect(0, 0, w, h))
	if turn != 3 {
		o = image.NewRGBA(image.Rect(0, 0, h, w))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := im.At(r.Min.X+x, r.Min.Y+y)
			switch turn {
			case 3:
				o.Set(w-1-x, h-1-y, c)
			case 6:
				o.Set(h-1-y, x, c)
			case 8:
				o.Set(y, w-1-x, c)
			}
		}
	}
	return o
}

// paintWall lays the wallpaper out the way Windows does and returns the monitor's pixels.
func paintWall(w WallInfo, m Monitor, all []Monitor) *Buf {
	W, H := int(m.Full.R-m.Full.L), int(m.Full.B-m.Full.T)
	dst := image.NewRGBA(image.Rect(0, 0, W, H))
	bg := image.NewUniform(rgbColor{uint8(w.Back), uint8(w.Back >> 8), uint8(w.Back >> 16)})
	draw.Draw(dst, dst.Rect, bg, image.Point{}, draw.Src)
	var im image.Image
	if w.Path != "" {
		im = decode(w.Path)
		if im == nil { // HEIC and the like: Windows keeps its own converted copy
			im = decode(transcoded())
		}
	}
	if im != nil {
		r := im.Bounds()
		iw, ih := float64(r.Dx()), float64(r.Dy())
		area := image.Rect(0, 0, W, H)
		if w.Pos == 5 {
			u := m.Full
			for _, o := range all {
				u.L, u.T, u.R, u.B = min(u.L, o.Full.L), min(u.T, o.Full.T), max(u.R, o.Full.R), max(u.B, o.Full.B)
			}
			area = image.Rect(int(u.L-m.Full.L), int(u.T-m.Full.T), int(u.R-m.Full.L), int(u.B-m.Full.T))
		}
		aw, ah := float64(area.Dx()), float64(area.Dy())
		k := max(aw/iw, ah/ih)
		put := func(tw, th float64) {
			x, y := area.Min.X+int((aw-tw)/2), area.Min.Y+int((ah-th)/2)
			t := image.Rect(x, y, x+int(tw+.5), y+int(th+.5))
			if t.Dx() == r.Dx() && t.Dy() == r.Dy() {
				draw.Draw(dst, t, im, r.Min, draw.Over)
			} else {
				draw.CatmullRom.Scale(dst, t, im, r, draw.Over, nil)
			}
		}
		switch w.Pos {
		case 0:
			put(iw, ih)
		case 1:
			for y := 0; y < H; y += r.Dy() {
				for x := 0; x < W; x += r.Dx() {
					draw.Draw(dst, image.Rect(x, y, x+r.Dx(), y+r.Dy()), im, r.Min, draw.Over)
				}
			}
		case 2:
			put(aw, ah)
		case 3:
			k = min(aw/iw, ah/ih)
			put(iw*k, ih*k)
		default:
			put(iw*k, ih*k)
		}
	}
	for i := 0; i < len(dst.Pix); i += 4 {
		dst.Pix[i], dst.Pix[i+2] = dst.Pix[i+2], dst.Pix[i]
	}
	return &Buf{W, H, dst.Pix}
}

type rgbColor struct{ r, g, b uint8 }

func (c rgbColor) RGBA() (uint32, uint32, uint32, uint32) {
	return uint32(c.r) * 257, uint32(c.g) * 257, uint32(c.b) * 257, 0xffff
}

func transcoded() string {
	return filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Themes\TranscodedWallpaper`)
}
