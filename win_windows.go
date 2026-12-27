package main

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	imm32    = windows.NewLazySystemDLL("imm32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	pRegisterClassEx     = user32.NewProc("RegisterClassExW")
	pCreateWindowEx      = user32.NewProc("CreateWindowExW")
	pDefWindowProc       = user32.NewProc("DefWindowProcW")
	pDestroyWindow       = user32.NewProc("DestroyWindow")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetWindowPos        = user32.NewProc("SetWindowPos")
	pGetMessage          = user32.NewProc("GetMessageW")
	pTranslateMessage    = user32.NewProc("TranslateMessage")
	pDispatchMessage     = user32.NewProc("DispatchMessageW")
	pPostMessage         = user32.NewProc("PostMessageW")
	pPostThreadMessage   = user32.NewProc("PostThreadMessageW")
	pPostQuitMessage     = user32.NewProc("PostQuitMessage")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pUpdateLayered       = user32.NewProc("UpdateLayeredWindowIndirect")
	pLoadCursor          = user32.NewProc("LoadCursorW")
	pSetCursor           = user32.NewProc("SetCursor")
	pLoadImage           = user32.NewProc("LoadImageW")
	pFindWindow          = user32.NewProc("FindWindowW")
	pEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	pEnumDisplayDevices  = user32.NewProc("EnumDisplayDevicesW")
	pGetMonitorInfo      = user32.NewProc("GetMonitorInfoW")
	pSystemParameters    = user32.NewProc("SystemParametersInfoW")
	pGetKeyState         = user32.NewProc("GetKeyState")
	pSetFocus            = user32.NewProc("SetFocus")
	pSetForeground       = user32.NewProc("SetForegroundWindow")
	pSetCapture          = user32.NewProc("SetCapture")
	pReleaseCapture      = user32.NewProc("ReleaseCapture")
	pTrackMouseEvent     = user32.NewProc("TrackMouseEvent")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pScreenToClient      = user32.NewProc("ScreenToClient")
	pCreatePopupMenu     = user32.NewProc("CreatePopupMenu")
	pAppendMenu          = user32.NewProc("AppendMenuW")
	pTrackPopupMenu      = user32.NewProc("TrackPopupMenu")
	pDestroyMenu         = user32.NewProc("DestroyMenu")
	pRegisterMessage     = user32.NewProc("RegisterWindowMessageW")
	pMessageBox          = user32.NewProc("MessageBoxW")
	pOpenClipboard       = user32.NewProc("OpenClipboard")
	pCloseClipboard      = user32.NewProc("CloseClipboard")
	pEmptyClipboard      = user32.NewProc("EmptyClipboard")
	pGetClipboardData    = user32.NewProc("GetClipboardData")
	pSetClipboardData    = user32.NewProc("SetClipboardData")
	pSetDpiAwareness     = user32.NewProc("SetProcessDpiAwarenessContext")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")

	pUILanguage      = kernel32.NewProc("GetUserDefaultUILanguage")
	pGlobalAlloc     = kernel32.NewProc("GlobalAlloc")
	pGlobalLock      = kernel32.NewProc("GlobalLock")
	pGlobalUnlock    = kernel32.NewProc("GlobalUnlock")
	pGetSystemTimes  = kernel32.NewProc("GetSystemTimes")
	pMemoryStatus    = kernel32.NewProc("GlobalMemoryStatusEx")
	pInstalledMemory = kernel32.NewProc("GetPhysicallyInstalledSystemMemory")

	pNotifyIcon = shell32.NewProc("Shell_NotifyIconW")

	pImmGetContext     = imm32.NewProc("ImmGetContext")
	pImmReleaseContext = imm32.NewProc("ImmReleaseContext")
	pImmGetString      = imm32.NewProc("ImmGetCompositionStringW")
	pImmSetCandidate   = imm32.NewProc("ImmSetCandidateWindow")
	pImmSetComposition = imm32.NewProc("ImmSetCompositionWindow")
	pImmNotify         = imm32.NewProc("ImmNotifyIME")

	pCoInitializeEx = ole32.NewProc("CoInitializeEx")
	pCoCreate       = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
)

type (
	POINT struct{ X, Y int32 }
	SIZE  struct{ CX, CY int32 }
	RECT  struct{ L, T, R, B int32 }
	MSG   struct {
		Hwnd    uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Pt      POINT
		Private uint32
	}
	WNDCLASSEX struct {
		Size, Style                        uint32
		WndProc                            uintptr
		ClsExtra, WndExtra                 int32
		Instance, Icon, Cursor, Background uintptr
		MenuName, ClassName                *uint16
		IconSm                             uintptr
	}
	MONITORINFO struct {
		Size          uint32
		Monitor, Work RECT
		Flags         uint32
		Device        [32]uint16
	}
	WINDOWPOS struct {
		Hwnd, After  uintptr
		X, Y, CX, CY int32
		Flags        uint32
	}
	BITMAPINFO struct {
		Size                   uint32
		Width, Height          int32
		Planes, BitCount       uint16
		Compression, SizeImage uint32
		XPels, YPels           int32
		Used, Important        uint32
		Colors                 [4]byte
	}
	ULWINFO struct {
		Size     uint32
		_        uint32
		HdcDst   uintptr
		PtDst    *POINT
		PSize    *SIZE
		HdcSrc   uintptr
		PtSrc    *POINT
		CrKey    uint32
		_        uint32
		Blend    *[4]byte
		Flags    uint32
		_        uint32
		PrcDirty *RECT
	}
	NOTIFYICONDATA struct {
		Size          uint32
		_             uint32
		Hwnd          uintptr
		ID, Flags, CB uint32
		_             uint32
		Icon          uintptr
		Tip           [128]uint16
		State, Mask   uint32
		Info          [256]uint16
		Version       uint32
		InfoTitle     [64]uint16
		InfoFlags     uint32
		Guid          [16]byte
		BalloonIcon   uintptr
	}
	TRACKMOUSE struct {
		Size, Flags uint32
		Hwnd        uintptr
		Hover       uint32
	}
	CANDIDATEFORM struct {
		Index, Style uint32
		Pos          POINT
		Area         RECT
	}
	COMPOSITIONFORM struct {
		Style uint32
		Pos   POINT
		Area  RECT
	}
)

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

// ptr hands an address to Windows. Storing it first forces p onto the heap, where it cannot
// move, and keeps it alive well past the call.
func ptr[T any](p *T) uintptr {
	i := keepN.Add(1)
	keep[i%uint32(len(keep))].Store(unsafe.Pointer(p))
	return uintptr(unsafe.Pointer(p))
}

type held struct{ p unsafe.Pointer }

func (h *held) Store(p unsafe.Pointer) { atomic.StorePointer(&h.p, p) }

var (
	keep  [512]held
	keepN atomic.Uint32
)

func call(p *windows.LazyProc, a ...uintptr) uintptr { r, _, _ := p.Call(a...); return r }

func has(p *windows.LazyProc) bool { return p.Find() == nil }

func lo(v uintptr) int32 { return int32(int16(v & 0xffff)) }
func hi(v uintptr) int32 { return int32(int16(v >> 16 & 0xffff)) }

type Monitor struct {
	ID         uintptr
	Full, Work RECT
	Primary    bool
	Path       string // the screen's own identity, as the wallpaper service names it
	Dev        string // \\.\DISPLAY1
}

var enumOut []Monitor
var enumCB = syscall.NewCallback(func(h, dc, r, l uintptr) uintptr {
	var mi MONITORINFO
	mi.Size = uint32(unsafe.Sizeof(mi))
	if call(pGetMonitorInfo, h, ptr(&mi)) != 0 {
		enumOut = append(enumOut, Monitor{h, mi.Monitor, mi.Work, mi.Flags&1 != 0, devicePath(&mi.Device[0]), windows.UTF16ToString(mi.Device[:])})
	}
	return 1
})

func devicePath(dev *uint16) string {
	d := new(struct {
		Size   uint32
		Name   [32]uint16
		Text   [128]uint16
		State  uint32
		ID     [128]uint16
		RegKey [128]uint16
	})
	d.Size = uint32(unsafe.Sizeof(*d))
	if call(pEnumDisplayDevices, ptr(dev), 0, ptr(d), 1) == 0 {
		return ""
	}
	return windows.UTF16ToString(d.ID[:])
}

var monMu sync.Mutex

func monitors() []Monitor {
	monMu.Lock()
	defer monMu.Unlock()
	enumOut = nil
	call(pEnumDisplayMonitors, 0, 0, enumCB, 0)
	return enumOut
}

func clipGet(owner uintptr) string {
	if call(pOpenClipboard, owner) == 0 {
		return ""
	}
	defer call(pCloseClipboard)
	h := call(pGetClipboardData, 13)
	if h == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer call(pGlobalUnlock, h)
	return windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&p)))
}

func clipSet(owner uintptr, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil || call(pOpenClipboard, owner) == 0 {
		return
	}
	defer call(pCloseClipboard)
	call(pEmptyClipboard)
	h := call(pGlobalAlloc, 2, uintptr(len(u)*2))
	if h == 0 {
		return
	}
	p := call(pGlobalLock, h)
	copy(unsafe.Slice(*(**uint16)(unsafe.Pointer(&p)), len(u)), u)
	call(pGlobalUnlock, h)
	call(pSetClipboardData, 13, h)
}
