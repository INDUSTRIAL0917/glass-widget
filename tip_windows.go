package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// The buttons show only pictures, so Windows' own tooltip names them.

var (
	comctl32     = windows.NewLazySystemDLL("comctl32.dll")
	pInitCtl     = comctl32.NewProc("InitCommonControlsEx")
	pSendMessage = user32.NewProc("SendMessageW")
)

type toolInfo struct {
	Size, Flags uint32
	Hwnd, ID    uintptr
	Rect        RECT
	Inst        uintptr
	Text        *uint16
	Param       uintptr
	_           uintptr
}

func (a *App) makeTips() {
	call(pInitCtl, ptr(&[2]uint32{8, 4}))
	a.tip = call(pCreateWindowEx, 8|0x80, ptr(u16("tooltips_class32")), 0, 0x80000000|1|2, 0, 0, 0, 0, a.hwnd, 0, a.inst, 0)
	a.tips(0x432) // TTM_ADDTOOLW
}

// tips tells the tooltip where the buttons are and what they are called.
func (a *App) tips(msg uintptr) {
	if a.tip == 0 {
		return
	}
	v := &a.v
	for i := 0; i < nKeys; i++ {
		s := ""
		switch i {
		case kHDR:
			s = [3]string{tr("Turn HDR on", "HDR 켜기"), tr("Turn HDR off", "HDR 끄기"), tr("No HDR screen", "HDR 모니터 없음")}[v.HDR]
		case kBlack:
			s = tr("Black screens. Click or press Esc to come back", "모든 화면 검게. 클릭하거나 Esc를 누르면 풀려요")
		default:
			if s = a.apps[i-kApp1].name; s == "" {
				s = tr("Choose an app", "앱 고르기")
			}
		}
		r := v.keyRect(i)
		if v.Edit {
			r = Rect{}
		}
		t := &toolInfo{Flags: 0x10, Hwnd: a.hwnd, ID: uintptr(i + 1), Text: u16(s), // subclass
			Rect: RECT{int32(r.X * v.S), int32(r.Y * v.S), int32((r.X + r.W) * v.S), int32((r.Y + r.H) * v.S)}}
		t.Size = uint32(unsafe.Sizeof(*t))
		call(pSendMessage, a.tip, msg, 0, ptr(t))
		if msg != 0x432 {
			call(pSendMessage, a.tip, 0x434, 0, ptr(t)) // TTM_NEWTOOLRECTW
		}
	}
}

func (a *App) newTips() { a.tips(0x439) } // TTM_UPDATETIPTEXTW
