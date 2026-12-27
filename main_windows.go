package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tSensor = 1
	tClock  = 2
	tBlink  = 3
	tAnim   = 4
	tSave   = 5
	tLayout = 6

	wmStats   = 0x8001
	wmTray    = 0x8002
	wmRebuild = 0x8003
	wmWall    = 0x8004
	wmHDR     = 0x8005
	wmApps    = 0x8006
	wmSky     = 0x8008
	wmHello   = 0x8009

	readEvery = 2000 // ms between readings
)

type Settings struct {
	Scale   float64               `json:"scale"`            // 1 fits the screen
	Monitor int                   `json:"monitor"`          // -1 picks the portrait screen, else the main one
	Cards   map[string][2]float64 `json:"cards,omitempty"`  // where the boxes were moved to
	Anchor  *Anchor               `json:"anchor,omitempty"` // where on the screen the group stays; a zero one is free
	Style   string                `json:"style,omitempty"`  // "glass" for plain numbers and bars, else dots
	Tiny    bool                  `json:"tiny,omitempty"`   // small text in dots too
	NoSky   bool                  `json:"no_weather,omitempty"`
	Place   *[2]float64           `json:"place,omitempty"` // latitude and longitude for the weather
	Hidden  []string              `json:"hidden,omitempty"`
	Apps    [2]string             `json:"apps"` // what the app buttons open; empty is the default
}

type App struct {
	v          View
	hwnd       uintptr
	thread     uint32
	dc, bmp    uintptr
	x0, y0     int32
	set        Settings
	dir        string
	wallKey    string
	wallTick   int
	icon       uintptr
	taskbarMsg uint32
	kick       chan struct{}
	mu         sync.Mutex
	latest     Stats
	quitting   bool
	drag       bool
	target     float64
	from       float64
	animT      time.Time
	dirty      bool
	minute     string
	cursors    [4]uintptr
	keepGoal   bool
	high       uint16
	inMenu     bool
	held       int  // the box being dragged, or -1
	group      bool // Shift moves every box
	grab       XY   // the pointer, from the held box's corner
	origin     [nCards]XY
	under      []byte // the picture without the held box
	last       Rect
	desk       Desktop
	wallKick   chan wallJob
	fresh      *wallDone
	ref        *Buf // small copy of the wallpaper in use
	mon        Monitor
	mons       []Monitor
	inst       uintptr
	tip        uintptr
	hdrKick    chan struct{}
	hdrFlip    atomic.Bool
	hdr        hdrState
	appKick    chan [2]string
	found      [2]foundApp
	apps       [2]foundApp
	skyKick    chan struct{}
	skyAt      atomic.Pointer[[2]float64] // nil while the weather is off
	skyNew     Sky
	first      bool // never run before
	late       bool // ignore a result that finishIME already kept
}

var app App

type wallJob struct {
	m      Monitor
	all    []Monitor
	ox, oy int
	w, h   int
	s      float64
	cards  []Rect
	key    string
	ref    *Buf
	self   uintptr
}

type wallDone struct {
	g    *Glass
	key  string
	ref  *Buf
	w, h int
	s    float64
}

// thumb keeps just enough of a picture to notice that it changed.
func thumb(b *Buf) *Buf {
	t := &Buf{W: 1440, H: 1}
	grid(b, func(i, _, _ int) { t.Pix = append(t.Pix, b.Pix[i:i+4]...) })
	return t
}

func changed(a, b *Buf) bool {
	if a == nil || b == nil || len(a.Pix) != len(b.Pix) {
		return true
	}
	d := 0
	for i := 0; i < len(a.Pix); i += 4 {
		d += diff(a.Pix[i:], b.Pix[i:])
	}
	return d*4/len(a.Pix) >= 2
}

// takeWant reports, once, that a screen copy is needed.
func (d *Desktop) takeWant() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	w := d.want
	d.want = false
	return w
}

// under gives the cards' places on the monitor, in pixels.
func under(cards []Rect, ox, oy int, s float64) []Rect {
	o := make([]Rect, len(cards))
	for i, c := range cards {
		o[i] = Rect{c.X*s + float64(ox), c.Y*s + float64(oy), c.W * s, c.H * s}
	}
	return o
}

// wallLoop watches the wallpaper away from the window's thread, so typing never waits for it.
func (a *App) wallLoop() {
	runtime.LockOSThread()
	call(pCoInitializeEx, 0, 2)
	for j := range a.wallKick {
		b, key := a.desk.Read(j.m, j.all, j.self, under(j.cards, j.ox, j.oy, j.s), false, j.key)
		if a.desk.takeWant() {
			call(pPostMessage, a.hwnd, 0x7E, 0, 0)
			continue
		}
		if b == nil {
			continue
		}
		t := thumb(b)
		if !changed(t, j.ref) {
			b = nil
			debug.FreeOSMemory()
			continue
		}
		g := NewGlass(b, j.ox, j.oy, j.w, j.h, j.s, j.cards)
		a.mu.Lock()
		a.fresh = &wallDone{g, key, t, j.w, j.h, j.s}
		a.mu.Unlock()
		call(pPostMessage, a.hwnd, wmWall, 0, 0)
	}
}

func (a *App) load() {
	a.dir = filepath.Join(os.Getenv("APPDATA"), appName)
	os.MkdirAll(a.dir, 0o755)
	a.set = Settings{Scale: 1, Monitor: -1, Style: "black", Tiny: true} // what a new user sees
	a.held = -1
	if b, err := os.ReadFile(filepath.Join(a.dir, "settings.json")); err == nil {
		a.set.Style, a.set.Tiny = "", false // what a file from before there were designs means
		json.Unmarshal(b, &a.set)
	} else {
		a.first = os.IsNotExist(err)
	}
	if a.set.Scale < .5 || a.set.Scale > 1.5 {
		a.set.Scale = 1
	}
	p := filepath.Join(a.dir, "memo.txt")
	if b, err := os.ReadFile(p); err == nil {
		s := strings.TrimPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "\ufeff")
		a.v.Memo.T = []rune(s)
		if st, err := os.Stat(p); err == nil && s != "" {
			a.v.Saved = st.ModTime()
		}
	}
	a.v.SetDesign(a.set.Style)
	a.v.Tiny, a.v.NoSky = a.set.Tiny, a.set.NoSky
	for _, n := range a.set.Hidden {
		for i := range cardName {
			if cardName[i] == n {
				a.v.Hidden[i] = true
			}
		}
	}
	if a.v.Hidden == allHidden {
		a.v.Hidden = [nCards]bool{}
	}
	a.v.Memo.Layout()
}

var allHidden = func() (h [nCards]bool) {
	for i := range h {
		h[i] = true
	}
	return
}()

// setHidden hides box i or shows it again. One box always stays.
func (a *App) setHidden(i int, hide bool) {
	v := &a.v
	was := v.Hidden
	v.Hidden[i] = hide
	if v.Hidden == allHidden || v.Hidden == was || a.dc == 0 {
		v.Hidden = was
		return
	}
	a.letGo()
	if i == cMemo && v.Focus {
		v.Hidden = was
		call(pSetFocus, 0) // saves what was written
		v.Hidden[i] = hide
	}
	a.set.Hidden = nil
	for k, h := range v.Hidden {
		if h {
			a.set.Hidden = append(a.set.Hidden, cardName[k])
		}
	}
	a.saveSettings()
	v.Place(a.set.Cards)
	a.settle()
}

func writeSafe(p string, b []byte) error {
	t := p + ".tmp"
	if err := os.WriteFile(t, b, 0o644); err != nil {
		return err
	}
	return os.Rename(t, p)
}

func (a *App) saveSettings() {
	b, _ := json.Marshal(a.set)
	writeSafe(filepath.Join(a.dir, "settings.json"), b)
}

func (a *App) saveMemo() {
	if !a.dirty {
		return
	}
	s := strings.ReplaceAll(string(a.v.Memo.T), "\n", "\r\n")
	if writeSafe(filepath.Join(a.dir, "memo.txt"), []byte(s)) == nil {
		a.dirty = false
		a.v.Saved = time.Now()
	}
}

func (a *App) pick() (Monitor, []Monitor) {
	ms := monitors()
	if len(ms) == 0 {
		return Monitor{}, nil
	}
	if a.set.Monitor >= 0 && a.set.Monitor < len(ms) {
		return ms[a.set.Monitor], ms
	}
	best := 0
	for i, m := range ms {
		if m.Primary {
			best = i
		}
	}
	for i, m := range ms {
		if m.Full.B-m.Full.T > m.Full.R-m.Full.L {
			best = i
			break
		}
	}
	return ms[best], ms
}

// layout rebuilds everything that depends on the screen or the wallpaper.
func (a *App) layout() {
	m, all := a.pick()
	if all == nil {
		return
	}
	v := &a.v
	fw, fh := float64(m.Full.R-m.Full.L), float64(m.Full.B-m.Full.T)
	ww, wh := float64(m.Work.R-m.Work.L), float64(m.Work.B-m.Work.T)
	S := math.Min(fw/1200, fh/1920) * a.set.Scale
	S = math.Min(S, math.Min(ww/1200, wh/1490)) // always keep the shortest memo on screen
	v.S = S
	W, H := int(ww), int(wh) // boxes may go anywhere, so the window spans the screen; clear parts let clicks through
	a.x0, a.y0 = m.Work.L, m.Work.T
	a.letGo()
	if W != v.W || H != v.H || a.dc == 0 {
		if a.dc != 0 {
			call(pDeleteDC, a.dc)
			call(pDeleteObject, a.bmp)
		}
		v.W, v.H = W, H
		a.dc = call(pCreateCompatibleDC, 0)
		bi := &BITMAPINFO{Size: 40, Width: int32(W), Height: -int32(H), Planes: 1, BitCount: 32}
		var bits unsafe.Pointer
		a.bmp = call(pCreateDIBSection, a.dc, ptr(bi), 0, ptr(&bits), 0, 0)
		if a.bmp == 0 || bits == nil {
			a.dc = 0
			return
		}
		call(pSelectObject, a.dc, a.bmp)
		v.Out = &Buf{W, H, unsafe.Slice((*byte)(bits), W*H*4)}
		v.Base = newBuf(W, H)
	}
	v.MemoH = memoMin
	v.Place(a.set.Cards)
	switch {
	case a.set.Anchor != nil:
		v.Anchor = *a.set.Anchor
	case a.set.Cards != nil: // arranged by an earlier version, which had no anchors
		v.Anchor = Anchor{}
	default:
		v.Anchor = v.Fit(Anchor{rowTop, colLeft})
	}
	v.Align()
	v.MemoH = v.Memo.Height(v.MemoLimit())
	v.Align()
	a.target = v.MemoH
	v.Memo.Reveal(v.MemoH)
	a.mon, a.mons = m, all
	var b *Buf
	k := ""
	if !surface.solid {
		b, k = a.desk.Read(m, all, a.hwnd, under(v.cards(), int(a.x0-m.Full.L), int(a.y0-m.Full.T), S), true, "")
	}
	if b == nil {
		b = newBuf(int(fw), int(fh))
	}
	a.wallKey, a.ref = k, thumb(b)
	v.Glass = NewGlass(b, int(a.x0-m.Full.L), int(a.y0-m.Full.T), W, H, S, v.cards())
	v.Recompose(0, 1e5)
	v.Now = time.Now()
	a.whole()
	call(pShowWindow, a.hwnd, 4)
	a.newTips()
	debug.FreeOSMemory()
}

func (a *App) push(y0, y1 int) {
	if a.dc == 0 || y1 <= y0 {
		return
	}
	blend := &[4]byte{0, 0, 255, 1}
	u := &ULWINFO{PtDst: &POINT{a.x0, a.y0}, PSize: &SIZE{int32(a.v.W), int32(a.v.H)}, HdcSrc: a.dc, PtSrc: &POINT{},
		Blend: blend, Flags: 2, PrcDirty: &RECT{0, int32(y0), int32(a.v.W), int32(y1)}}
	u.Size = uint32(unsafe.Sizeof(*u))
	call(pUpdateLayered, a.hwnd, ptr(u))
}

// whole redraws and shows everything.
func (a *App) whole() {
	if a.dc == 0 || a.held >= 0 {
		return
	}
	a.v.DrawAll(-1)
	if a.v.Edit {
		a.v.DrawEditBar()
	}
	a.push(0, a.v.H)
}

func (a *App) top() {
	if a.v.Edit {
		a.whole()
	} else if a.dc != 0 {
		a.push(a.v.DrawTop())
	}
}

func (a *App) keys() {
	if a.v.Edit {
		a.whole()
	} else if a.dc != 0 {
		a.push(a.v.DrawKeys())
	}
	a.newTips()
}

func (a *App) memo() {
	if a.v.Edit {
		a.whole()
	} else if a.dc != 0 {
		a.push(a.v.DrawMemo())
	}
}

// edited runs after every change to the memo's text.
func (a *App) edited(text bool) {
	v := &a.v
	if text {
		a.dirty = true
		call(pSetTimer, a.hwnd, tSave, 700, 0)
	}
	v.Blink = true
	if v.Focus {
		call(pSetTimer, a.hwnd, tBlink, 530, 0)
	}
	h := v.Memo.Height(v.MemoLimit())
	v.Memo.Reveal(h)
	if h != a.target && v.Anchor.Row == rowBottom {
		a.settle() // every box moves, so do it in one step rather than redraw them all for each frame
		a.placeIME()
		return
	}
	if h != a.target {
		a.from, a.target, a.animT = v.MemoH, h, time.Now()
		call(pSetTimer, a.hwnd, tAnim, 15, 0)
	}
	a.memo()
	a.placeIME()
}

func (a *App) anim() {
	v := &a.v
	if v.Hidden[cMemo] {
		call(pKillTimer, a.hwnd, tAnim)
		return
	}
	t := math.Min(1, time.Since(a.animT).Seconds()/.22)
	e := 1 - math.Pow(1-t, 3)
	old := v.MemoH
	v.MemoH = a.from + (a.target-a.from)*e
	if t >= 1 {
		v.MemoH = a.target
		call(pKillTimer, a.hwnd, tAnim)
	}
	lo := v.memoRect().Y
	hi := lo + math.Max(old, v.MemoH) + shadowR + 2
	v.Recompose(lo, hi)
	y0, y1 := v.Gaps(lo, hi, cMemo)
	v.DrawMemo()
	a.push(y0, y1)
}

// settle fits the memo to its place, then redraws glass and content after boxes have moved.
func (a *App) settle() {
	v := &a.v
	call(pKillTimer, a.hwnd, tAnim)
	v.MemoH = v.Memo.Height(v.MemoLimit())
	v.Align()
	a.target = v.MemoH
	v.Memo.Reveal(v.MemoH)
	v.Glass.Relight(v.cards(), v.S)
	v.Recompose(0, 1e5)
	a.whole()
	a.newTips()
}

func (a *App) edit(on bool) {
	if a.dc == 0 || a.v.Edit == on {
		return
	}
	a.letGo()
	if on {
		call(pSetFocus, 0)
	}
	a.v.Edit = on
	if on { // so that Esc works
		call(pSetForeground, a.hwnd)
		call(pSetFocus, a.hwnd)
	} else {
		call(pSetFocus, 0)
	}
	a.settle()
}

// letGo drops the held box where it was picked up.
func (a *App) letGo() {
	if a.held >= 0 {
		a.v.Pos = a.origin
		a.held, a.under = -1, nil
		call(pReleaseCapture)
	}
}

func (a *App) editDown(x, y float64, shift bool) {
	v := &a.v
	_, reset, done := v.editBar()
	switch {
	case done.Has(x, y):
		a.edit(false)
		return
	case reset.Has(x, y):
		v.Place(nil)
		v.Anchor = v.Fit(Anchor{rowTop, colLeft})
		a.set.Cards, a.set.Anchor = nil, nil
		a.saveSettings()
		a.settle()
		return
	}
	for i, r := range v.cards() {
		if r.Has(x, y) {
			v.DrawAll(i)
			a.under = append(a.under[:0], v.Out.Pix...)
			a.origin, a.grab, a.group = v.Pos, XY{x - r.X, y - r.Y}, shift
			a.last = r
			a.held = i
			call(pSetCapture, a.hwnd)
			a.editMove(x, y)
			return
		}
	}
}

func (a *App) editMove(x, y float64) {
	v := &a.v
	p := XY{x - a.grab.X, y - a.grab.Y}
	if a.group {
		old := v.Pos
		v.Pos = a.origin
		v.ShiftAll(p.X-a.origin[a.held].X, p.Y-a.origin[a.held].Y)
		if v.Pos != old || len(a.under) > 0 {
			a.under = a.under[:0]
			v.Recompose(0, 1e5)
			v.DrawAll(-1)
			a.push(0, v.H)
		}
		return
	}
	v.Pos[a.held] = v.Snap(a.held, p)
	r := v.rect(a.held)
	lo := max(0, int((math.Min(r.Y, a.last.Y)-shadowR)*v.S)-1)
	hi := min(v.H, int((math.Max(r.Y+r.H, a.last.Y+a.last.H)+shadowR)*v.S)+2)
	copy(v.Out.Pix[lo*v.W*4:hi*v.W*4], a.under[lo*v.W*4:hi*v.W*4])
	v.Glass.Over(v.Out, r, v.S)
	v.content(a.held)
	a.last = r
	a.push(lo, hi)
}

func (a *App) editUp() {
	v := &a.v
	i := a.held
	a.held, a.under = -1, nil
	call(pReleaseCapture)
	if !a.group {
		v.Drop(i, a.origin[i])
	}
	if now := v.Pos; now != a.origin {
		v.Pos = a.origin
		was := v.bounds()
		v.Pos = now
		b := v.bounds()
		if math.Abs(b.X-was.X)+math.Abs(b.Y-was.Y)+math.Abs(b.W-was.W)+math.Abs(b.H-was.H) > 4 {
			v.Anchor = Anchor{} // the group itself moved, so it stays exactly where it was put
		}
		k := v.Anchor
		a.set.Cards, a.set.Anchor = v.Positions(), &k
		a.saveSettings()
	}
	a.settle()
	debug.FreeOSMemory()
}

func (a *App) clock(force bool) {
	n := time.Now()
	if k := n.Format("02 15:04"); force || k != a.minute {
		a.minute = k
		a.v.Now = n
		a.top()
	}
	call(pSetTimer, a.hwnd, tClock, uintptr(60000-(n.Second()*1000+n.Nanosecond()/1e6)+20), 0)
}

func (a *App) togglePause() {
	a.v.Paused = !a.v.Paused
	a.top()
	a.tray(1)
	if !a.v.Paused {
		a.ask()
	}
}

func (a *App) ask() {
	select {
	case a.kick <- struct{}{}:
	default:
	}
}

func (a *App) sensorLoop() {
	runtime.LockOSThread()
	s := NewSensors()
	time.Sleep(300 * time.Millisecond)
	for {
		o := s.Read()
		a.mu.Lock()
		a.latest = o
		a.mu.Unlock()
		call(pPostMessage, a.hwnd, wmStats, 0, 0)
		<-a.kick
	}
}

// skyLoop asks for the weather now and then. It looks at the clock every minute, so that a PC that
// has been asleep gets fresh weather soon after it wakes.
func (a *App) skyLoop() {
	var next time.Time
	var last [2]float64
	t := time.NewTicker(time.Minute)
	for {
		at := a.skyAt.Load()
		if at != nil && *at != last {
			next, last = time.Time{}, *at
		}
		if n := time.Now().Round(0); at != nil && !n.Before(next) {
			s, err := fetchSky(*at)
			if err != nil {
				next = n.Add(skyRetry)
			} else if a.skyAt.Load() == at { // else another place was chosen meanwhile
				next = n.Add(skyEvery)
				a.mu.Lock()
				a.skyNew = s
				a.mu.Unlock()
				call(pPostMessage, a.hwnd, wmSky, 0, 0)
			}
		}
		select {
		case <-a.skyKick:
		case <-t.C:
		}
	}
}

// setSky shows the weather of a place, or none if at is nil.
func (a *App) setSky(at *[2]float64) {
	a.set.NoSky = at == nil
	a.v.NoSky = a.set.NoSky
	if at != nil {
		if old := a.skyAt.Load(); old == nil || *old != *at {
			a.v.Sky = Sky{} // of the place before
		}
		p := *at
		a.set.Place, at = &p, &p
	}
	a.skyAt.Store(at)
	a.saveSettings()
	a.top()
	select {
	case a.skyKick <- struct{}{}:
	default:
	}
}

// guide opens the instructions in the browser.
func (a *App) guide() {
	name := tr("guide-en.html", "guide-ko.html")
	b, _ := assets.ReadFile("assets/" + name)
	p := filepath.Join(a.dir, name)
	if writeSafe(p, b) != nil {
		return
	}
	call(pAllowForeg, 0xFFFFFFFF)
	// Through Explorer, so that the browser doesn't inherit the widget's administrator rights.
	windows.ShellExecute(0, nil, u16(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")), u16(`"`+p+`"`), nil, 1)
}

// hello greets a new user, once.
func (a *App) hello() {
	if a.message(tr("The widget is on your desktop.\n\nRight-click any box, or the icon by the clock, for every setting: design, position, size, weather and more.\n\nOpen the guide now?",
		"위젯이 바탕화면에 나왔어요.\n\n박스나 시계 옆 트레이 아이콘을 우클릭하면 디자인, 위치, 크기, 날씨 같은 설정이 모두 나와요.\n\n지금 사용법을 볼까요?"), 0x44) == 6 {
		a.guide()
	}
}

func (a *App) tray(op uintptr) {
	n := &NOTIFYICONDATA{Hwnd: a.hwnd, ID: 1, Flags: 1 | 2 | 4, CB: wmTray, Icon: a.icon}
	n.Size = uint32(unsafe.Sizeof(*n))
	tip := "Glass Widget"
	if a.v.Paused {
		tip += tr(" (paused)", " (일시중지)")
	}
	copy(n.Tip[:], utf16.Encode([]rune(tip)))
	call(pNotifyIcon, op, ptr(n))
}

func (a *App) message(s string, flags uintptr) uintptr {
	return call(pMessageBox, 0, ptr(u16(s)), ptr(u16("Glass Widget")), flags|0x10000)
}

// popup shows a menu at the pointer, destroys it, and returns the choice.
func (a *App) popup(h uintptr) uintptr {
	var p POINT
	call(pGetCursorPos, ptr(&p))
	a.inMenu = true
	call(pSetForeground, a.hwnd)
	id := call(pTrackPopupMenu, h, 0x100|2, uintptr(p.X), uintptr(p.Y), 0, a.hwnd, 0)
	a.inMenu = false
	if !a.v.Focus {
		call(pSetFocus, 0)
	}
	call(pPostMessage, a.hwnd, 0, 0, 0)
	call(pDestroyMenu, h)
	return id
}

// menu is for box on, or for the tray icon if it is -1.
func (a *App) menu(on int) {
	h := call(pCreatePopupMenu)
	sz := call(pCreatePopupMenu)
	add := func(m uintptr, id uintptr, s string, on bool) {
		f := uintptr(0)
		if on {
			f = 8
		}
		call(pAppendMenu, m, f, id, ptr(u16(s)))
	}
	line := func(m uintptr) { call(pAppendMenu, m, 0x800, 0, 0) }
	list := func(sub uintptr, s string) { call(pAppendMenu, h, 0x10, sub, ptr(u16(s))) }

	add(h, 7, tr("How to use", "사용법 보기"), false)
	line(h)

	look := call(pCreatePopupMenu)
	for i, d := range designs {
		add(look, uintptr(70+i), tr(d.en, d.ko), a.v.Design == d.key)
	}
	line(look)
	f := uintptr(0)
	if !a.v.Dots {
		f = 1
	} else if a.v.Tiny {
		f = 8
	}
	call(pAppendMenu, look, f, 75, ptr(u16(tr("Small text in dots too", "작은 글씨도 도트"))))
	list(look, tr("Design", "디자인"))
	spots := a.v.Spots()
	at := call(pCreatePopupMenu)
	for i, s := range spots {
		add(at, uintptr(30+i), s.Name, a.v.Anchor == s.At)
	}
	list(at, tr("Position", "위치"))
	for i, k := range []float64{1, .9, .8, .7} {
		add(sz, uintptr(10+i), itoa(int(k*100+.5))+"%", math.Abs(a.set.Scale-k) < .01)
	}
	list(sz, tr("Size", "크기"))
	if len(monitors()) > 1 {
		add(h, 2, tr("Move to next screen", "다음 모니터로 옮기기"), false)
	}
	line(h)

	left := 0
	for _, x := range a.v.Hidden {
		if !x {
			left++
		}
	}
	show := call(pCreatePopupMenu)
	for i, x := range a.v.Hidden {
		f := uintptr(8)
		if x {
			f = 0
		} else if left == 1 {
			f |= 1 // the last one can't go
		}
		call(pAppendMenu, show, f, uintptr(50+i), ptr(u16(cardTitle(i))))
	}
	list(show, tr("Show boxes", "박스 표시"))
	if on >= 0 && left > 1 {
		add(h, uintptr(50+on), tr("Hide “"+cardTitle(on)+"”", "‘"+cardTitle(on)+"’ 박스 숨기기"), false)
	}
	add(h, 6, tr("Arrange boxes", "박스 배치 바꾸기"), a.v.Edit)
	line(h)

	sky := call(pCreatePopupMenu)
	now := skyPlace(a.set.Place)
	add(sky, 8, tr("Off", "표시 안 함"), a.v.NoSky || now == nil)
	line(sky)
	known := now == nil
	far := call(pCreatePopupMenu)
	for i, p := range places {
		m := sky
		if i >= inKorea == korean { // the other places are one step further
			m = far
		}
		here := now != nil && *now == p.at
		known = known || here
		add(m, uintptr(200+i), tr(p.en, p.ko), here && !a.v.NoSky)
	}
	if !known {
		add(sky, 9, tr("Place from settings.json", "직접 넣은 위치"), !a.v.NoSky)
	}
	line(sky)
	call(pAppendMenu, sky, 0x10, far, ptr(u16(tr("Korea", "해외"))))
	list(sky, tr("Weather", "날씨"))
	if a.v.Paused {
		add(h, 1, tr("Resume readings", "측정 다시 시작"), false)
	} else {
		add(h, 1, tr("Pause readings", "측정 일시중지"), false)
	}
	if a.v.Stats.CPUTemp < 0 {
		add(h, 4, tr("Turn on CPU temperature and power…", "CPU 온도와 전력 켜기…"), false)
	}
	if !surface.solid {
		add(h, 5, tr("Refresh glass", "유리 효과 새로고침"), false)
	}
	auto := autostartOn()
	add(h, 3, tr("Start with Windows", "Windows 시작 시 자동 실행"), auto)
	line(h)
	add(h, 99, tr("Quit", "종료"), false)
	switch id := a.popup(h); id {
	case 1:
		a.togglePause()
	case 2:
		m, all := a.pick()
		for i := range all {
			if all[i].ID == m.ID {
				a.set.Monitor = (i + 1) % len(all)
				break
			}
		}
		a.saveSettings()
		a.layout()
	case 3:
		if err := setAutostart(!auto); err != nil {
			a.message(tr("Windows didn't allow that change. Right-click GlassWidget.exe, choose “Run as administrator”, and try again.", "Windows가 변경을 허용하지 않았어요. GlassWidget.exe를 우클릭해서 ‘관리자 권한으로 실행’을 누른 뒤 다시 해보세요."), 0x30)
		}
	case 4:
		a.enableCPU()
	case 5:
		a.desk.mu.Lock()
		a.desk.good, a.desk.settled = "", false
		a.desk.mu.Unlock()
		a.layout()
	case 6:
		a.edit(!a.v.Edit)
	case 70, 71, 72, 73, 74:
		if a.dc == 0 {
			break
		}
		a.set.Style = designs[id-70].key
		was := surface.solid
		a.v.SetDesign(a.set.Style)
		a.saveSettings()
		if was && !surface.solid {
			a.layout() // the wallpaper wasn't read for black boxes
		} else {
			a.settle()
		}
	case 75:
		a.set.Tiny = !a.set.Tiny
		a.v.Tiny = a.set.Tiny
		a.saveSettings()
		a.whole()
	case 7:
		a.guide()
	case 8:
		a.setSky(nil)
	case 9:
		a.setSky(a.set.Place)
	case 99:
		a.quitting = true
		call(pDestroyWindow, a.hwnd)
	case 50, 51, 52, 53, 54, 55, 56, 57:
		i := int(id) - 50
		a.setHidden(i, !a.v.Hidden[i])
	case 30, 31, 32, 33, 34, 35, 36:
		if int(id)-30 < len(spots) {
			k := spots[id-30].At
			a.v.Anchor, a.set.Anchor = k, &k
			a.settle()
			if a.set.Cards != nil && a.v.Hidden == [nCards]bool{} {
				a.set.Cards = a.v.Positions()
			}
			a.saveSettings()
		}
	case 10, 11, 12, 13:
		a.set.Scale = []float64{1, .9, .8, .7}[id-10]
		a.saveSettings()
		a.layout()
	default:
		if i := int(id) - 200; i >= 0 && i < len(places) {
			a.setSky(&places[i].at)
		}
	}
}

func (a *App) enableCPU() {
	switch {
	case !pawnInstalled():
		if a.message(tr("Windows doesn't share CPU temperature or power by itself. A small signed driver called PawnIO is needed.\n\nOpen its website (pawnio.eu)? After installing it, choose this menu item again.", "Windows는 CPU 온도와 전력을 알려주지 않아서 PawnIO라는 작은 서명된 드라이버가 필요해요.\n\n웹사이트(pawnio.eu)를 열까요? 설치한 뒤 이 메뉴를 다시 눌러주세요."), 0x41) == 1 {
			windows.ShellExecute(0, u16("open"), u16("https://pawnio.eu/"), nil, nil, 1)
		}
	case !elevated():
		if a.message(tr("Reading the CPU sensor needs administrator rights. Restart the widget as administrator?\n\nThen turn on “Start with Windows”, and it will start this way by itself.", "CPU 센서를 읽으려면 관리자 권한이 필요해요. 위젯을 관리자 권한으로 다시 시작할까요?\n\n그다음 ‘Windows 시작 시 자동 실행’을 켜면 다음부터는 알아서 이렇게 시작해요."), 0x41) == 1 {
			exe, _ := os.Executable()
			a.saveMemo()
			if windows.ShellExecute(0, u16("runas"), u16(exe), u16("-wait"), nil, 1) == nil {
				a.quitting = true
				call(pDestroyWindow, a.hwnd)
			}
		}
	default:
		a.message(tr("The driver is installed, but this CPU's sensor didn't answer. If you installed PawnIO just now, wait half a minute or restart Windows. Only AMD Ryzen CPUs are supported.", "드라이버는 설치되어 있는데 CPU 센서가 응답하지 않아요. PawnIO를 방금 설치했다면 30초쯤 기다리거나 Windows를 다시 시작해 보세요. AMD Ryzen CPU만 지원해요."), 0x40)
	}
}

func (a *App) pt(l uintptr) (float64, float64) {
	return float64(lo(l)) / a.v.S, float64(hi(l)) / a.v.S
}

func (a *App) cursorAt() (float64, float64) {
	var p POINT
	call(pGetCursorPos, ptr(&p))
	return float64(p.X-a.x0) / a.v.S, float64(p.Y-a.y0) / a.v.S
}

func (a *App) memoHit(x, y float64) int {
	return a.v.Memo.Hit(x-a.v.memoRect().X-inset, y-a.v.memoRect().Y-memoTop)
}

func (a *App) finishIME() {
	if len(a.v.Memo.Comp) > 0 {
		c := call(pImmGetContext, a.hwnd)
		call(pImmNotify, c, 0x15, 1, 0)
		call(pImmReleaseContext, a.hwnd, c)
	}
	if t := a.v.Memo.Comp; len(t) > 0 { // the IME didn't hand it over in time: keep the syllable
		a.v.Memo.Comp = nil
		a.v.Memo.Insert(string(t))
		a.late = true
		a.edited(true)
	}
}

func (a *App) placeIME() {
	if !a.v.Focus {
		return
	}
	c := call(pImmGetContext, a.hwnd)
	if c == 0 {
		return
	}
	x, y := a.v.Memo.CaretXY()
	S := a.v.S
	r := a.v.memoRect()
	p := POINT{int32((r.X + inset + x) * S), int32((r.Y + memoTop + y) * S)}
	call(pImmSetComposition, c, ptr(&COMPOSITIONFORM{Style: 2, Pos: p}))
	call(pImmSetCandidate, c, ptr(&CANDIDATEFORM{Style: 0x80, Pos: p, Area: RECT{p.X, p.Y, p.X + 2, p.Y + int32(memoLine*S)}}))
	call(pImmReleaseContext, a.hwnd, c)
}

func (a *App) imeString(c uintptr, kind uintptr) string {
	n := int32(call(pImmGetString, c, kind, 0, 0))
	if n <= 0 {
		return ""
	}
	b := make([]uint16, n/2)
	call(pImmGetString, c, kind, ptr(&b[0]), uintptr(n))
	return string(utf16.Decode(b))
}

func key(vk uintptr) bool { return call(pGetKeyState, vk)&0x8000 != 0 }

func (a *App) keydown(vk uintptr) {
	m := &a.v.Memo
	ctrl, shift := key(0x11), key(0x10)
	keep := false
	text := false
	switch vk {
	case 0x25, 0x27:
		d := 1
		if vk == 0x25 {
			d = -1
		}
		m.Move(d, ctrl, shift)
	case 0x26:
		m.MoveRow(-1, shift, a.keepGoal)
		keep = true
	case 0x28:
		m.MoveRow(1, shift, a.keepGoal)
		keep = true
	case 0x21, 0x22:
		d := int(m.view(a.target)/memoLine) - 1
		if vk == 0x21 {
			d = -d
		}
		for i := 0; i != d; i += d / max(d, -d) {
			m.MoveRow(d/max(d, -d), shift, i != 0 || a.keepGoal)
		}
		keep = true
	case 0x24:
		m.Edge(false, ctrl, shift)
	case 0x23:
		m.Edge(true, ctrl, shift)
	case 0x08:
		text = m.Delete(-1, ctrl)
	case 0x2E:
		text = m.Delete(1, ctrl)
	case 0x1B:
		call(pSetFocus, 0)
		return
	default:
		if !ctrl || key(0x12) {
			return
		}
		s, e := m.Range()
		switch vk {
		case 'A':
			m.Sel, m.Pos = 0, len(m.T)
			a.v.Blink = true
			a.memo()
			return
		case 'C', 'X':
			if s != e {
				clipSet(a.hwnd, strings.ReplaceAll(string(m.T[s:e]), "\n", "\r\n"))
				if vk == 'X' {
					text = m.Delete(1, false)
				}
			}
		case 'V':
			m.Insert(strings.ReplaceAll(clipGet(a.hwnd), "\r\n", "\n"))
			text = true
		case 'Z':
			if shift {
				text = m.Redo()
			} else {
				text = m.Undo()
			}
		case 'Y':
			text = m.Redo()
		default:
			return
		}
	}
	a.keepGoal = keep
	a.edited(text)
}

func (a *App) hover(x, y float64) {
	if k := a.v.keyAt(x, y); k != a.v.KeyHover {
		a.v.KeyHover = k
		a.keys()
	}
}

// press does what button i, counted from 1, is for.
func (a *App) press(i int) {
	switch i {
	case onCard + cCPU, onCard + cGPU, onCard + cRAM:
		windows.ShellExecute(0, nil, u16("taskmgr.exe"), nil, nil, 1)
		return
	case onCard + cDrive:
		call(pAllowForeg, 0xFFFFFFFF)
		if p, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0); err == nil { // wherever it was moved to
			windows.ShellExecute(0, nil, u16(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")), u16(`"`+p+`"`), nil, 1)
		}
		return
	}
	switch i - 1 {
	case kHDR:
		if a.v.HDR == hdrNone {
			a.message(tr("Windows reports no screen with HDR. If yours has it, check that it is turned on in the screen's own menu.", "HDR을 쓸 수 있는 모니터를 찾지 못했어요. HDR 모니터라면 모니터 자체 메뉴에서 HDR이 켜져 있는지 확인해 주세요."), 0x40)
			return
		}
		a.askHDR(true)
	case kBlack:
		a.openBlack()
	case kApp1, kApp2:
		a.openApp(i - 1 - kApp1)
	}
}

func wndProc(h uintptr, msg uint32, w, l uintptr) uintptr {
	a := &app
	v := &a.v
	m := &v.Memo
	if v.Edit {
		switch msg {
		case 0x21: // WM_MOUSEACTIVATE: keep the keyboard, for Esc
			return 1
		case 0x20: // WM_SETCURSOR
			if lo(l) == 1 {
				x, y := a.cursorAt()
				_, p, q := v.editBar()
				i := 0
				if p.Has(x, y) || q.Has(x, y) {
					i = 1
				} else {
					for _, r := range v.cards() {
						if r.Has(x, y) {
							i = 3
						}
					}
				}
				call(pSetCursor, a.cursors[i])
				return 1
			}
		case 0x201, 0x203:
			x, y := a.pt(l)
			a.editDown(x, y, w&4 != 0)
			return 0
		case 0x200:
			if a.held >= 0 {
				x, y := a.pt(l)
				a.editMove(x, y)
			}
			return 0
		case 0x202:
			if a.held >= 0 {
				a.editUp()
			}
			return 0
		case 0x215: // capture lost before the button came up
			if a.held >= 0 {
				a.v.Pos = a.origin
				a.held, a.under = -1, nil
				a.settle()
			}
			return 0
		case 0x100:
			if w == 0x1B || w == 0x0D {
				a.edit(false)
			}
			return 0
		case 0x07, 0x08, 0x102, 0x10D, 0x10E, 0x10F, 0x20A, 0x2A3:
			return 0
		}
	}
	switch msg {
	case 0x46: // WM_WINDOWPOSCHANGING: stay behind every other window
		p := *(**WINDOWPOS)(unsafe.Pointer(&l))
		p.After = 1
		p.Flags &^= 4
	case 0x21: // WM_MOUSEACTIVATE
		x, y := a.cursorAt()
		if v.memoRect().Has(x, y) {
			return 1
		}
		return 3
	case 0x20: // WM_SETCURSOR
		if lo(l) == 1 {
			x, y := a.cursorAt()
			i := 0
			if v.target(x, y) > 0 {
				i = 1
			} else if v.memoRect().Has(x, y) {
				i = 2
			}
			call(pSetCursor, a.cursors[i])
			return 1
		}
	case 0x201, 0x203: // button down, double click
		x, y := a.pt(l)
		if !v.memoRect().Has(x, y) {
			if v.Focus {
				call(pSetFocus, 0)
			}
			if k := v.target(x, y); k > 0 && msg == 0x201 { // a double click counts once

				v.KeyDown = k
				call(pSetCapture, h)
				if k <= nKeys {
					v.KeyHover = k
					a.keys()
				}
			}
			return 0
		}
		a.finishIME()
		call(pSetFocus, h)
		p := a.memoHit(x, y)
		if msg == 0x203 {
			m.moveTo(m.word(min(p+1, len(m.T)), -1), false)
			e := m.Pos
			for e < len(m.T) && m.T[e] != ' ' && m.T[e] != '\n' {
				e++
			}
			m.moveTo(e, true)
		} else {
			m.moveTo(p, key(0x10))
			a.drag = true
			call(pSetCapture, h)
		}
		a.keepGoal = false
		a.edited(false)
		return 0
	case 0x200: // mouse move
		x, y := a.pt(l)
		if a.drag {
			if p := a.memoHit(x, y); p != m.Pos {
				m.moveTo(p, true)
				a.edited(false)
			}
			return 0
		}
		a.hover(x, y)
		call(pTrackMouseEvent, ptr(&TRACKMOUSE{24, 2, h, 0}))
		return 0
	case 0x2A3: // mouse leave
		a.hover(-1, -1)
	case 0x202: // button up
		if a.drag {
			a.drag = false
			call(pReleaseCapture)
		} else if k := v.KeyDown; k > 0 {
			call(pReleaseCapture) // clears KeyDown
			x, y := a.pt(l)
			a.hover(x, y)
			if v.target(x, y) == k {
				a.press(k)
			}
		}
		return 0
	case 0x215: // capture lost
		a.drag = false
		if v.KeyDown > 0 {
			v.KeyDown = 0
			a.keys()
		}
	case 0x205: // right button up
		x, y := a.pt(l)
		if k := v.keyAt(x, y) - 1; k == kApp1 || k == kApp2 {
			a.appMenu(k - kApp1)
			return 0
		}
		for i, r := range v.cards() {
			if r.Has(x, y) {
				a.menu(i)
				return 0
			}
		}
		a.menu(-1)
		return 0
	case 0x20A: // wheel
		x, y := a.cursorAt()
		if v.memoRect().Has(x, y) && m.maxScroll(v.MemoH) > 0 {
			m.ScrollBy(-float64(hi(w))/120*memoLine*2, v.MemoH)
			a.memo()
		}
		return 0
	case 0x07: // focus
		if a.inMenu {
			return 0
		}
		v.Focus, v.Blink = true, true
		call(pSetTimer, h, tBlink, 530, 0)
		a.memo()
		a.placeIME()
		return 0
	case 0x08: // focus lost
		a.finishIME()
		m.Comp = nil
		m.Layout()
		v.Focus = false
		m.Sel = m.Pos
		call(pKillTimer, h, tBlink)
		a.saveMemo()
		a.memo()
		return 0
	case 0x100: // key down
		a.keydown(w)
		return 0
	case 0x102: // char
		c := uint16(w)
		if c == '\r' {
			c = '\n'
		}
		if c != '\n' && c < 32 || c == 127 || c == '\n' && key(0x11) {
			return 0
		}
		if c >= 0xD800 && c < 0xDC00 {
			a.high = c
			return 0
		}
		r := rune(c)
		if c >= 0xDC00 && c < 0xE000 {
			r = utf16.DecodeRune(rune(a.high), r)
		}
		m.Insert(string(r))
		a.keepGoal = false
		a.edited(true)
		return 0
	case 0x281: // WM_IME_SETCONTEXT: the memo draws the composition itself
		l &^= 0x80000000
	case 0x10D: // composition starts
		a.late = false
		if s, e := m.Range(); s != e {
			m.Delete(1, false)
			a.edited(true)
		}
		a.placeIME()
		return 0
	case 0x10F: // composition changes
		c := call(pImmGetContext, h)
		done := false
		if l&0x800 != 0 && !a.late {
			s := a.imeString(c, 0x800)
			m.Comp = nil
			m.Insert(s)
			done = true
		}
		m.Comp = nil
		if l&8 != 0 {
			m.Comp = []rune(a.imeString(c, 8))
		}
		call(pImmReleaseContext, h, c)
		m.Layout()
		a.edited(done)
		return 0
	case 0x10E: // composition ends
		m.Comp = nil
		m.Layout()
		a.edited(false)
		return 0
	case 0x113: // timers
		switch w {
		case tSensor:
			a.askHDR(false)
			if !v.Paused {
				a.ask()
			}
			if a.wallTick++; a.wallTick%3 == 0 && !surface.solid && !v.Paused && len(black) == 0 && a.dc != 0 {
				j := wallJob{a.mon, a.mons, int(a.x0 - a.mon.Full.L), int(a.y0 - a.mon.Full.T), v.W, v.H, v.S, v.cards(), a.wallKey, a.ref, h}
				select {
				case a.wallKick <- j:
				default:
				}
			}
			a.clock(false)
		case tClock:
			a.clock(false)
		case tBlink:
			v.Blink = !v.Blink
			a.memo()
		case tAnim:
			a.anim()
		case tSave:
			call(pKillTimer, h, tSave)
			a.saveMemo()
			a.memo()
		case tLayout:
			call(pKillTimer, h, tLayout)
			a.layout()
		}
		return 0
	case wmStats:
		if !v.Paused || v.Stats.CPUName == "" {
			a.mu.Lock()
			v.Stats = a.latest
			a.mu.Unlock()
			a.top()
		}
		return 0
	case wmWall:
		a.mu.Lock()
		f := a.fresh
		a.fresh = nil
		a.mu.Unlock()
		if f != nil && a.held < 0 && f.w == v.W && f.h == v.H && f.s == v.S && a.dc != 0 {
			v.Glass, a.wallKey, a.ref = f.g, f.key, f.ref
			v.Recompose(0, 1e5)
			a.whole()
			debug.FreeOSMemory()
		}
		return 0
	case wmSky:
		a.mu.Lock()
		v.Sky = a.skyNew
		a.mu.Unlock()
		a.top()
		return 0
	case wmHello:
		a.hello()
		return 0
	case wmHDR:
		a.mu.Lock()
		o := a.hdr
		a.mu.Unlock()
		if o.state != v.HDR {
			v.HDR = o.state
			a.keys()
		}
		if o.fail {
			a.message(tr("Windows didn't switch HDR. Try it once in Settings > System > Display.", "HDR을 바꾸지 못했어요. 설정 > 시스템 > 디스플레이에서 한 번 직접 바꿔보세요."), 0x30)
		}
		return 0
	case wmApps:
		a.mu.Lock()
		a.apps = a.found
		a.mu.Unlock()
		for i, f := range a.apps {
			v.Apps[i], v.shrunk[i], v.Name[i] = f.icon, nil, f.name
		}
		a.keys()
		return 0
	case wmTray:
		switch lo(l) {
		case 0x205:
			a.menu(-1)
		}
		return 0
	case 0x7E, 0x1A, 0x2E0: // display, setting, DPI change
		a.askHDR(false)
		call(pSetTimer, h, tLayout, 500, 0)
	case 0x11, 0x16: // Windows is shutting down
		a.saveMemo()
	case 0x02: // destroyed
		a.saveMemo()
		a.tray(2)
		closeBlack()
		if a.quitting {
			call(pPostQuitMessage, 0)
		} else { // Explorer restarted and took its child windows with it
			go func() {
				time.Sleep(3 * time.Second)
				call(pPostThreadMessage, uintptr(a.thread), wmRebuild, 0, 0)
			}()
		}
		return 0
	}
	if a.taskbarMsg != 0 && msg == a.taskbarMsg {
		a.tray(0)
		return 0
	}
	return call(pDefWindowProc, h, uintptr(msg), w, l)
}

func (a *App) create(inst uintptr) {
	owner := call(pFindWindow, ptr(u16("Progman")), 0) // stays visible after Win+D
	const ex = 0x80000 | 0x80                          // layered, not in Alt+Tab
	a.hwnd = call(pCreateWindowEx, ex, ptr(u16(appName)), ptr(u16("Glass Widget")), 0x80000000, 0, 0, 10, 10, owner, 0, inst, 0)
	if a.hwnd == 0 {
		a.hwnd = call(pCreateWindowEx, ex, ptr(u16(appName)), ptr(u16("Glass Widget")), 0x80000000, 0, 0, 10, 10, 0, 0, inst, 0)
	}
	a.layout()
	a.makeTips()
	a.tray(0)
	call(pSetTimer, a.hwnd, tSensor, readEvery, 0)
	a.clock(true)
}

func main() {
	runtime.LockOSThread()
	debug.SetGCPercent(40)
	runtime.GOMAXPROCS(min(runtime.NumCPU(), 8))
	wait := len(os.Args) > 1 && os.Args[1] == "-wait"
	for i := 0; ; i++ {
		h, err := windows.CreateMutex(nil, false, u16(`Local\GlassWidgetRunning`))
		if err != windows.ERROR_ALREADY_EXISTS {
			break
		}
		windows.CloseHandle(h)
		if !wait || i > 40 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	if has(pSetDpiAwareness) {
		call(pSetDpiAwareness, ^uintptr(3)) // per monitor, v2
	}
	call(pCoInitializeEx, 0, 2)
	korean = call(pUILanguage)&0x3ff == 0x12
	a := &app
	a.thread = windows.GetCurrentThreadId()
	a.kick = make(chan struct{}, 1)
	a.v.Stats = emptyStats()
	a.load()
	a.desk.Dir = a.dir
	a.wallKick = make(chan wallJob)
	a.hdrKick = make(chan struct{}, 1)
	a.skyKick = make(chan struct{}, 1)
	a.appKick = make(chan [2]string, 1)
	a.v.HDR = hdrNone
	var hm windows.Handle
	windows.GetModuleHandleEx(0, nil, &hm)
	inst := uintptr(hm)
	a.inst = inst
	a.icon = call(pLoadImage, inst, 1, 1, 0, 0, 0x40)
	for i, id := range []uintptr{32512, 32649, 32513, 32646} {
		a.cursors[i] = call(pLoadCursor, 0, id)
	}
	wc := &WNDCLASSEX{Style: 8, WndProc: syscall.NewCallback(wndProc), Instance: inst, Icon: a.icon, Cursor: a.cursors[0], ClassName: u16(appName)}
	wc.Size = uint32(unsafe.Sizeof(*wc))
	call(pRegisterClassEx, ptr(wc))
	a.taskbarMsg = uint32(call(pRegisterMessage, ptr(u16("TaskbarCreated"))))
	registerBlack(inst)
	a.create(inst)
	go a.sensorLoop()
	go a.hdrLoop()
	go a.iconLoop()
	a.askHDR(false)
	a.askApps()
	go a.wallLoop()
	if !a.set.NoSky {
		a.skyAt.Store(skyPlace(a.set.Place))
	}
	go a.skyLoop()
	go refreshInstalled()
	if a.first {
		a.saveSettings()
		call(pPostMessage, a.hwnd, wmHello, 0, 0)
	}
	msg := new(MSG)
	for int32(call(pGetMessage, ptr(msg), 0, 0, 0)) > 0 {
		if msg.Hwnd == 0 && msg.Message == wmRebuild {
			a.create(inst)
			continue
		}
		call(pTranslateMessage, ptr(msg))
		call(pDispatchMessage, ptr(msg))
	}
}
