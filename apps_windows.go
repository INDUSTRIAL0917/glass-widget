package main

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The two app buttons hold anything in the Start menu's list of programs, named by its app ID, or
// a file picked by hand, named by its path.

var (
	pCreateItem    = shell32.NewProc("SHCreateItemFromParsingName")
	pGetObject     = gdi32.NewProc("GetObjectW")
	pGetDIBits     = gdi32.NewProc("GetDIBits")
	pIsIconic      = user32.NewProc("IsIconic")
	pTextLength    = user32.NewProc("GetWindowTextLengthW")
	pGetWindowLong = user32.NewProc("GetWindowLongPtrW")
	pAllowForeg    = user32.NewProc("AllowSetForegroundWindow")
	pAppIDOf       = kernel32.NewProc("GetApplicationUserModelId")
	comdlg32       = windows.NewLazySystemDLL("comdlg32.dll")
	pOpenFileName  = comdlg32.NewProc("GetOpenFileNameW")

	iidItem     = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
	iidItem2    = windows.GUID{Data1: 0x7e9fb0d3, Data2: 0x919f, Data3: 0x4307, Data4: [8]byte{0xab, 0x2e, 0x9b, 0x18, 0x60, 0x31, 0x0c, 0x93}}
	iidImage    = windows.GUID{Data1: 0xbcc18b79, Data2: 0xba16, Data3: 0x442f, Data4: [8]byte{0x80, 0xc4, 0x8a, 0x59, 0xc3, 0x0c, 0x46, 0x3b}}
	iidEnumItem = windows.GUID{Data1: 0x70629033, Data2: 0xe363, Data3: 0x4a28, Data4: [8]byte{0xa5, 0x67, 0x0d, 0xb7, 0x80, 0x06, 0xe6, 0xd7}}
	bhidEnum    = windows.GUID{Data1: 0x94f60519, Data2: 0x2850, Data3: 0x4924, Data4: [8]byte{0xaa, 0x5a, 0xd1, 0x5e, 0x84, 0x86, 0x80, 0x39}}
	pkeyTarget  = struct {
		windows.GUID
		pid uint32
	}{windows.GUID{Data1: 0xb9b4b3fc, Data2: 0x2b51, Data3: 0x4a42, Data4: [8]byte{0xb5, 0xd8, 0x32, 0x41, 0x46, 0xaf, 0xcf, 0x25}}, 2}
)

const appsFolder = `shell:AppsFolder\`

type startApp struct{ name, id string }

func failed(hr uintptr) bool { return int32(hr) < 0 }

func shellItem(path string, iid *windows.GUID) *comObj {
	var o *comObj
	if failed(call(pCreateItem, ptr(u16(path)), 0, ptr(iid), ptr(&o))) {
		return nil
	}
	return o
}

func (o *comObj) name(kind uintptr) string {
	var p *uint16
	if failed(o.call(5, kind, ptr(&p))) || p == nil {
		return ""
	}
	defer call(pCoTaskMemFree, ptr(p))
	return windows.UTF16PtrToString(p)
}

// startApps lists the Start menu's programs by name.
func startApps() []startApp {
	f := shellItem("shell:AppsFolder", &iidItem)
	if f == nil {
		return nil
	}
	defer f.call(2)
	var e *comObj
	if failed(f.call(3, 0, ptr(&bhidEnum), ptr(&iidEnumItem), ptr(&e))) || e == nil {
		return nil
	}
	defer e.call(2)
	var out []startApp
	for len(out) < 2000 {
		var o *comObj
		var n uint32
		if e.call(3, 1, ptr(&o), ptr(&n)) != 0 || o == nil {
			break
		}
		if s := (startApp{o.name(0), o.name(0x80018001)}); s.name != "" && s.id != "" {
			out = append(out, s)
		}
		o.call(2)
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].name) < strings.ToLower(out[j].name) })
	return out
}

func appPath(id string) string {
	if len(id) > 2 && id[1] == ':' || strings.HasPrefix(id, `\\`) {
		return id
	}
	return appsFolder + id
}

type foundApp struct {
	id, name, target string
	icon             *Buf
}

func findApp(id string) (f foundApp) {
	o := shellItem(appPath(id), &iidItem)
	if o == nil {
		return
	}
	defer o.call(2)
	f.id, f.name = id, o.name(0)
	if p := appPath(id); p == id {
		if _, err := os.Stat(p); err != nil {
			return foundApp{}
		}
		f.target = p
		f.name = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	} else if o2 := shellItem(p, &iidItem2); o2 != nil {
		var s *uint16
		if !failed(o2.call(17, ptr(&pkeyTarget), ptr(&s))) && s != nil {
			f.target = windows.UTF16PtrToString(s)
			call(pCoTaskMemFree, ptr(s))
		}
		o2.call(2)
	}
	f.icon = appIcon(appPath(id))
	return
}

// appIcon asks Windows for the program's icon and trims the clear space around it.
func appIcon(path string) *Buf {
	o := shellItem(path, &iidImage)
	if o == nil {
		return nil
	}
	defer o.call(2)
	var bmp uintptr
	const side = 256
	if failed(o.call(3, side|side<<32, 1|4, ptr(&bmp))) || bmp == 0 { // icon, not a preview; bigger is fine
		return nil
	}
	defer call(pDeleteObject, bmp)
	var d struct {
		Type, W, H, Stride int32
		Planes, Bits       uint16
		Pix                uintptr
	}
	if call(pGetObject, bmp, unsafe.Sizeof(d), ptr(&d)) == 0 || d.W <= 0 || d.H == 0 || d.W > 1024 {
		return nil
	}
	b := newBuf(int(d.W), max(int(d.H), -int(d.H)))
	dc := call(pCreateCompatibleDC, 0)
	defer call(pDeleteDC, dc)
	bi := &BITMAPINFO{Size: 40, Width: int32(b.W), Height: -int32(b.H), Planes: 1, BitCount: 32}
	if call(pGetDIBits, dc, bmp, 0, uintptr(b.H), ptr(&b.Pix[0]), ptr(bi), 0) == 0 {
		return nil
	}
	return trimIcon(b)
}

// iconLoop finds the two apps away from the window's thread.
func (a *App) iconLoop() {
	runtime.LockOSThread()
	call(pCoInitializeEx, 0, 2)
	for ids := range a.appKick {
		var o [2]foundApp
		for i, id := range ids {
			if id != "" {
				o[i] = findApp(id)
			}
		}
		a.mu.Lock()
		a.found = o
		a.mu.Unlock()
		call(pPostMessage, a.hwnd, wmApps, 0, 0)
	}
}

// openApp brings the app's window forward, or starts it.
func (a *App) openApp(i int) {
	f := a.apps[i]
	if f.id == "" {
		a.appMenu(i)
		return
	}
	launch(f)
}

func launch(f foundApp) {
	if h := windowOf(f); h != 0 {
		if call(pIsIconic, h) != 0 {
			call(pShowWindow, h, 9)
		}
		call(pSetForeground, h)
		return
	}
	call(pAllowForeg, ^uintptr(0)>>32)
	// Through Explorer, so that the app doesn't inherit the widget's administrator rights.
	exe := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
	windows.ShellExecute(0, nil, u16(exe), u16(`"`+appPath(f.id)+`"`), nil, 1)
}

// windowOf finds an open window that belongs to the app, topmost first.
func windowOf(f foundApp) uintptr {
	target := strings.ToLower(f.target)
	dir := strings.ToLower(filepath.Dir(f.target)) + `\`
	updater := false // apps that update themselves run from a folder inside their own
	if target != "" {
		_, err := os.Stat(dir + "update.exe")
		updater = err == nil
	}
	if strings.HasPrefix(dir, strings.ToLower(os.Getenv("SystemRoot"))+`\`) && !strings.HasSuffix(target, `\notepad.exe`) {
		target, updater = "", false // cmd.exe and the like stand for many different programs
	}
	for _, h := range windowsOf(0) {
		if call(pIsWindowVisible, h) == 0 || call(pTextLength, h) == 0 || call(pGetWindowLong, h, ^uintptr(19))&0x80 != 0 {
			continue
		}
		p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pidOf(h))
		if err != nil {
			continue
		}
		b := make([]uint16, 1024)
		n := uint32(len(b))
		path := ""
		if windows.QueryFullProcessImageName(p, 0, &b[0], &n) == nil {
			path = strings.ToLower(windows.UTF16ToString(b[:n]))
		}
		id := ""
		n = uint32(len(b))
		if has(pAppIDOf) && call(pAppIDOf, uintptr(p), ptr(&n), ptr(&b[0])) == 0 {
			id = windows.UTF16ToString(b)
		}
		windows.CloseHandle(p)
		if id != "" && strings.EqualFold(id, f.id) || path != "" && (path == target || updater && strings.HasPrefix(path, dir)) {
			return h
		}
	}
	return 0
}

// appMenu lets the user choose what button i opens.
func (a *App) appMenu(i int) {
	if id, _ := a.pickApp(a.apps[i]); id != "" {
		a.setApp(i, id)
	}
}

// pickApp offers the Start menu's programs and gives the chosen one's ID and name.
func (a *App) pickApp(now foundApp) (id, name string) {
	const first, browse, none = 100, 1, 2
	list := startApps()
	h := call(pCreatePopupMenu)
	add := func(m, id uintptr, s string) {
		f := uintptr(0)
		if id >= first && strings.EqualFold(list[id-first].id, now.id) {
			f = 8
		}
		call(pAppendMenu, m, f, id, ptr(u16(strings.ReplaceAll(s, "&", "&&"))))
	}
	head := tr("Choose an app", "앱 고르기")
	if n := now.name; n != "" {
		head = n
	}
	call(pAppendMenu, h, 2, 0, ptr(u16(strings.ReplaceAll(head, "&", "&&"))))
	call(pAppendMenu, h, 0x800, 0, 0)
	const each = 20
	for at := 0; at < len(list); at += each {
		end := min(at+each, len(list))
		sub := call(pCreatePopupMenu)
		for k := at; k < end; k++ {
			add(sub, uintptr(first+k), list[k].name)
		}
		call(pAppendMenu, h, 0x10, sub, ptr(u16(initial(list[at].name)+" – "+initial(list[end-1].name))))
	}
	if len(list) > 0 {
		call(pAppendMenu, h, 0x800, 0, 0)
	}
	add(h, browse, tr("Browse for a file…", "파일에서 찾기…"))
	k := a.popup(h)
	switch {
	case k == browse:
		if p := a.browse(); p != "" {
			return p, strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
	case k >= first && int(k-first) < len(list):
		return list[k-first].id, list[k-first].name
	}
	return "", ""
}

func (a *App) setApp(i int, id string) {
	a.set.Apps[i] = id
	a.saveSettings()
	a.askApps()
}

func (a *App) askApps() {
	select {
	case <-a.appKick: // a request nobody has taken yet is out of date
	default:
	}
	a.appKick <- a.set.Apps
}

func (a *App) browse() string {
	type openFile struct {
		Size                   uint32
		Owner, Inst            uintptr
		Filter, CustomFilter   *uint16
		MaxCustom, FilterIndex uint32
		File                   *uint16
		MaxFile                uint32
		FileTitle              *uint16
		MaxTitle               uint32
		Dir, Title             *uint16
		Flags                  uint32
		FileOff, ExtOff        uint16
		DefExt                 *uint16
		Data, Hook             uintptr
		Template               *uint16
		_                      uintptr
		_, FlagsEx             uint32
	}
	filter := append(windows.StringToUTF16(tr("Programs and shortcuts", "프로그램과 바로 가기")), windows.StringToUTF16("*.exe;*.lnk;*.url")...)
	filter = append(append(filter, windows.StringToUTF16(tr("All files", "모든 파일"))...), windows.StringToUTF16("*.*")...)
	filter = append(filter, 0)
	file := make([]uint16, 1024)
	o := &openFile{Filter: &filter[0], File: &file[0], MaxFile: uint32(len(file)), Title: u16(tr("Choose what this button opens", "이 버튼으로 열 파일 고르기")),
		Flags: 0x80000 | 0x1000 | 0x800 | 8 | 0x100000} // explorer look, file must exist, keep folder, don't follow .lnk
	o.Size = uint32(unsafe.Sizeof(*o))
	if call(pOpenFileName, ptr(o)) == 0 {
		return ""
	}
	return windows.UTF16ToString(file)
}
