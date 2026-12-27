package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	pConfigSizes = user32.NewProc("GetDisplayConfigBufferSizes")
	pQueryConfig = user32.NewProc("QueryDisplayConfig")
	pGetInfo     = user32.NewProc("DisplayConfigGetDeviceInfo")
	pSetInfo     = user32.NewProc("DisplayConfigSetDeviceInfo")
)

type (
	dcHeader struct {
		Type, Size uint32
		Adapter    [2]uint32
		ID         uint32
	}
	dcPath struct {
		SrcAdapter              [2]uint32
		SrcID, SrcMode, SrcFlag uint32
		DstAdapter              [2]uint32
		DstID                   uint32
		_                       [9]uint32
		Flags                   uint32
	}
	dcSource struct {
		dcHeader
		Name [32]uint16
	}
	dcColor struct { // Windows 10 1709 and later
		dcHeader
		Bits, Encoding, Depth uint32
	}
	dcColor2 struct { // Windows 11 24H2 and later, which tells HDR from wide colour
		dcHeader
		Bits, Encoding, Depth, Mode uint32
	}
	dcSwitch struct {
		dcHeader
		On uint32
	}
)

// hdrScreen is a connected screen and what it can do.
type hdrScreen struct {
	dev     string // \\.\DISPLAY1
	adapter [2]uint32
	id      uint32
	can, on bool
	newer   bool
}

func hdrScreens() []hdrScreen {
	if !has(pQueryConfig) || !has(pGetInfo) {
		return nil
	}
	const active = 2
	var np, nm uint32
	var paths []dcPath
	for try := 0; ; try++ { // the set of screens may change between the two calls
		if call(pConfigSizes, active, ptr(&np), ptr(&nm)) != 0 || np == 0 || try > 3 {
			return nil
		}
		paths = make([]dcPath, np)
		modes := make([][16]uint32, nm+1)
		if call(pQueryConfig, active, ptr(&np), ptr(&paths[0]), ptr(&nm), ptr(&modes[0]), 0) == 0 {
			break
		}
	}
	var out []hdrScreen
	for _, p := range paths[:np] {
		s := &dcSource{dcHeader: dcHeader{1, 0, p.SrcAdapter, p.SrcID}}
		s.Size = uint32(unsafe.Sizeof(*s))
		if call(pGetInfo, ptr(s)) != 0 {
			continue
		}
		o := hdrScreen{dev: windows.UTF16ToString(s.Name[:]), adapter: p.DstAdapter, id: p.DstID}
		c := &dcColor2{dcHeader: dcHeader{15, 0, o.adapter, o.id}}
		c.Size = uint32(unsafe.Sizeof(*c))
		if int32(call(pGetInfo, ptr(c))) == 0 {
			o.newer, o.can, o.on = true, c.Bits&16 != 0 && c.Bits&8 == 0, c.Bits&32 != 0
		} else {
			c := &dcColor{dcHeader: dcHeader{9, 0, o.adapter, o.id}}
			c.Size = uint32(unsafe.Sizeof(*c))
			if int32(call(pGetInfo, ptr(c))) == 0 {
				o.can, o.on = c.Bits&1 != 0 && c.Bits&8 == 0, c.Bits&2 != 0 && c.Bits&4 == 0
			}
		}
		out = append(out, o)
	}
	return out
}

func (s hdrScreen) set(on bool) bool {
	kind := uint32(10)
	if s.newer {
		kind = 16
	}
	w := &dcSwitch{dcHeader: dcHeader{kind, 0, s.adapter, s.id}}
	w.Size = uint32(unsafe.Sizeof(*w))
	if on {
		w.On = 1
	}
	return int32(call(pSetInfo, ptr(w))) == 0
}

// mainScreen is the one the HDR and black screen buttons act on: the main screen, unless only
// another one has HDR.
func mainScreen(ms []Monitor, hs []hdrScreen) (Monitor, *hdrScreen) {
	var main Monitor
	for i, m := range ms {
		if m.Primary || i == 0 {
			main = m
		}
	}
	var other *hdrScreen
	for i := range hs {
		if !hs[i].can {
			continue
		}
		if hs[i].dev == main.Dev {
			return main, &hs[i]
		}
		if other == nil {
			other = &hs[i]
		}
	}
	if other != nil {
		for _, m := range ms {
			if m.Dev == other.dev {
				return m, other
			}
		}
	}
	return main, nil
}

type hdrState struct {
	state int // as in View.HDR
	fail  bool
}

// hdrLoop reads and switches HDR away from the window's thread, because a switch takes a second or two.
func (a *App) hdrLoop() {
	for range a.hdrKick {
		toggle := a.hdrFlip.Load()
		ms := monitors()
		_, s := mainScreen(ms, hdrScreens())
		var o hdrState
		if toggle && s != nil {
			o.fail = !s.set(!s.on)
			_, s = mainScreen(ms, hdrScreens())
		}
		switch {
		case s == nil:
			o.state = hdrNone
		case s.on:
			o.state = hdrOn
		}
		a.mu.Lock()
		a.hdr = o
		a.mu.Unlock()
		if toggle {
			a.hdrFlip.Store(false) // clicks made during the switch are not queued up
		}
		call(pPostMessage, a.hwnd, wmHDR, 0, 0)
	}
}

func (a *App) askHDR(toggle bool) {
	if toggle {
		a.hdrFlip.Store(true)
	}
	select {
	case a.hdrKick <- struct{}{}:
	default:
	}
}
