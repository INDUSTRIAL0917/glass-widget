package main

import (
	"syscall"
	"unsafe"
)

// The black screens cover every monitor, so that an OLED panel rests while the PC keeps working.
// Moving the mouse doesn't lift them. A click or Esc does.

var (
	pGetStockObject = gdi32.NewProc("GetStockObject")
	pGetForeground  = user32.NewProc("GetForegroundWindow")
)

const blackClass = "GlassWidgetBlack"

var (
	black     = map[uintptr]string{} // each window and the monitor it covers
	blackDown bool                   // the click began on a black screen
	blackBack uintptr                // the window that was in use
)

func registerBlack(inst uintptr) {
	wc := &WNDCLASSEX{WndProc: syscall.NewCallback(blackProc), Instance: inst, Background: call(pGetStockObject, 4), ClassName: u16(blackClass)}
	wc.Size = uint32(unsafe.Sizeof(*wc))
	call(pRegisterClassEx, ptr(wc))
}

func (a *App) openBlack() {
	if len(black) > 0 {
		return
	}
	blackDown, blackBack = false, call(pGetForeground)
	var main uintptr
	for _, m := range monitors() {
		r := m.Full
		h := call(pCreateWindowEx, 8|0x80, ptr(u16(blackClass)), ptr(u16("Glass Widget black screen")), 0x80000000,
			uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0, 0, a.inst, 0)
		if h == 0 {
			continue
		}
		black[h] = m.Dev
		call(pShowWindow, h, 4)
		call(pSetTimer, h, 1, 1000, 0)
		if m.Primary || main == 0 {
			main = h
		}
	}
	if main == 0 {
		return
	}
	call(pSetForeground, main)
	call(pSetFocus, main)
	call(pSetCursor, 0)
	a.v.Black = true
	a.keys()
}

// closeBlack hands the keyboard back to the window that had it, not to the memo.
func closeBlack() {
	if len(black) == 0 {
		return
	}
	a := &app
	all := black
	black = map[uintptr]string{}
	a.inMenu = true
	if _, ours := all[call(pGetForeground)]; ours && blackBack != 0 && blackBack != a.hwnd {
		call(pSetForeground, blackBack)
	}
	for h := range all {
		call(pDestroyWindow, h)
	}
	a.inMenu = false
	if !a.v.Focus {
		call(pSetFocus, 0)
	}
	a.v.Black = false
	a.keys()
}

func blackProc(h uintptr, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case 0x20: // WM_SETCURSOR
		call(pSetCursor, 0)
		return 1
	case 0x201, 0x204, 0x207:
		blackDown = true
		return 0
	case 0x202, 0x205, 0x208: // on release, so that nothing underneath gets half a click
		if blackDown {
			closeBlack()
		}
		return 0
	case 0x100:
		if w == 0x1B {
			closeBlack()
		}
		return 0
	case 0x10: // WM_CLOSE
		closeBlack()
		return 0
	case 0x113, 0x7E: // stay on top, and follow the monitor if it changes
		dev, ours := black[h]
		if !ours {
			return 0
		}
		for _, m := range monitors() {
			if m.Dev == dev {
				r := m.Full
				call(pSetWindowPos, h, ^uintptr(0), uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x10)
				return 0
			}
		}
		if msg == 0x113 { // the monitor was unplugged
			if len(black) == 1 {
				closeBlack()
			} else {
				delete(black, h)
				call(pDestroyWindow, h)
			}
		}
		return 0
	}
	return call(pDefWindowProc, h, uintptr(msg), w, l)
}
