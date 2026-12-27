package main

import (
	"bytes"
	"encoding/xml"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type Sensors struct {
	cpuName, gpuName string
	idle, busy       uint64
	pdhQ, pdhC       uintptr
	pdhGet, pdhFmt   *windows.LazyProc

	nv         uintptr // GPU handle
	nvml       *windows.LazyDLL
	pio        windows.Handle
	pciMutex   windows.Handle
	pioTried   time.Time
	energyUnit float64
	lastE      uint32
	lastT      time.Time
	drives     []Drive
	drivesAt   time.Time
	installed  float64
}

var (
	reCPU  = regexp.MustCompile(`(?i)\((r|tm|c)\)|\bAMD\b|\bIntel\b|\bCPU\b|\bProcessor\b|\b\d+-Core\b|\bwith\b.*$|@.*$|\b1[1-9]th Gen\b`)
	reGPU  = regexp.MustCompile(`(?i)\((r|tm|c)\)|\bNVIDIA\b|\bGeForce\b|\bGraphics\b`)
	reGaps = regexp.MustCompile(`\s+`)
)

func short(re *regexp.Regexp, s string) string {
	return strings.TrimSpace(reGaps.ReplaceAllString(re.ReplaceAllString(s, " "), " "))
}

func NewSensors() *Sensors {
	s := &Sensors{}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE); err == nil {
		n, _, _ := k.GetStringValue("ProcessorNameString")
		s.cpuName = short(reCPU, n)
		k.Close()
	}
	var kb uint64
	if has(pInstalledMemory) && call(pInstalledMemory, ptr(&kb)) != 0 {
		s.installed = float64(kb) / (1 << 20)
	}
	s.openPDH()
	s.openNVML()
	s.openPawn()
	s.cpu()
	return s
}

// The counter Task Manager shows; falls back to plain busy time.
func (s *Sensors) openPDH() {
	d := windows.NewLazySystemDLL("pdh.dll")
	open, add := d.NewProc("PdhOpenQueryW"), d.NewProc("PdhAddEnglishCounterW")
	s.pdhGet, s.pdhFmt = d.NewProc("PdhCollectQueryData"), d.NewProc("PdhGetFormattedCounterValue")
	if !has(open) || !has(add) || !has(s.pdhGet) || !has(s.pdhFmt) {
		return
	}
	var q, c uintptr
	if call(open, 0, 0, ptr(&q)) != 0 {
		return
	}
	if call(add, q, ptr(u16(`\Processor Information(_Total)\% Processor Utility`)), 0, ptr(&c)) != 0 {
		return
	}
	s.pdhQ, s.pdhC = q, c
}

func (s *Sensors) cpu() float64 {
	var i, k, u uint64
	call(pGetSystemTimes, ptr(&i), ptr(&k), ptr(&u))
	total := k + u
	pct := -1.0
	if dt := total - s.busy; s.busy != 0 && dt > 0 {
		pct = 100 * (1 - float64(i-s.idle)/float64(dt))
	}
	s.idle, s.busy = i, total
	if s.pdhQ != 0 && uint32(call(s.pdhGet, s.pdhQ)) == 0 {
		var v struct {
			Status uint32
			_      uint32
			F      float64
		}
		if uint32(call(s.pdhFmt, s.pdhC, 0x200, 0, ptr(&v))) == 0 && v.Status <= 1 {
			pct = v.F
		}
	}
	return math.Min(pct, 100)
}

func (s *Sensors) openNVML() {
	d := windows.NewLazySystemDLL("nvml.dll")
	if d.Load() != nil {
		return
	}
	if call(d.NewProc("nvmlInit_v2")) != 0 {
		return
	}
	var h uintptr
	if call(d.NewProc("nvmlDeviceGetHandleByIndex_v2"), 0, ptr(&h)) != 0 {
		return
	}
	s.nvml, s.nv = d, h
	b := make([]byte, 96)
	if call(d.NewProc("nvmlDeviceGetName"), h, ptr(&b[0]), 96) == 0 {
		s.gpuName = short(reGPU, windows.ByteSliceToString(b))
	}
}

func (s *Sensors) gpu(o *Stats) {
	o.GPUName = s.gpuName
	if s.nv == 0 {
		return
	}
	var u [2]uint32
	if call(s.nvml.NewProc("nvmlDeviceGetUtilizationRates"), s.nv, ptr(&u[0])) == 0 {
		o.GPU = float64(u[0])
	}
	var m [3]uint64
	if call(s.nvml.NewProc("nvmlDeviceGetMemoryInfo"), s.nv, ptr(&m[0])) == 0 {
		o.VRAMTotal, o.VRAMUsed = math.Round(float64(m[0])/(1<<30)), float64(m[2])/(1<<30)
	}
	var t, p uint32
	if call(s.nvml.NewProc("nvmlDeviceGetTemperature"), s.nv, 0, ptr(&t)) == 0 {
		o.GPUTemp = float64(t)
	}
	if call(s.nvml.NewProc("nvmlDeviceGetPowerUsage"), s.nv, ptr(&p)) == 0 {
		o.GPUPower = float64(p) / 1000
	}
}

// PawnIO: a signed driver the user installs; this loads its AMD register-reading module.
func (s *Sensors) openPawn() {
	s.pioTried = time.Now()
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, registry.QUERY_VALUE)
	if err != nil {
		return
	}
	id, _, _ := k.GetStringValue("VendorIdentifier")
	k.Close()
	if id != "AuthenticAMD" {
		return
	}
	h, err := windows.CreateFile(u16(`\\?\GLOBALROOT\Device\PawnIO`), windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return
	}
	bin, _ := assets.ReadFile("assets/AMDFamily17.bin")
	var n uint32
	if windows.DeviceIoControl(h, 41394<<16|0x821<<2, &bin[0], uint32(len(bin)), nil, 0, &n, nil) != nil {
		windows.CloseHandle(h)
		return
	}
	s.pio = h
	s.pciMutex, _ = windows.CreateMutex(nil, false, u16(`Global\Access_PCI`))
	if v, ok := s.exec("ioctl_read_msr", 0xC0010299); ok {
		s.energyUnit = math.Pow(.5, float64(v>>8&0x1f))
	}
}

func (s *Sensors) exec(fn string, arg uint64) (uint64, bool) {
	var in [40]byte
	copy(in[:31], fn)
	*(*uint64)(unsafe.Pointer(&in[32])) = arg
	var out uint64
	var n uint32
	err := windows.DeviceIoControl(s.pio, 41394<<16|0x841<<2, &in[0], 40, (*byte)(unsafe.Pointer(&out)), 8, &n, nil)
	return out, err == nil && n == 8
}

func (s *Sensors) cpuPhysical(o *Stats) {
	if s.pio == 0 {
		if time.Since(s.pioTried) > 30*time.Second { // the driver may have just been installed
			s.openPawn()
		}
		if s.pio == 0 {
			return
		}
	}
	ok := true
	if s.pciMutex != 0 { // shared with other monitoring tools
		e, _ := windows.WaitForSingleObject(s.pciMutex, 50)
		ok = e == windows.WAIT_OBJECT_0 || e == windows.WAIT_ABANDONED
	}
	if ok {
		v, got := s.exec("ioctl_read_smn", 0x00059800)
		if s.pciMutex != 0 {
			windows.ReleaseMutex(s.pciMutex)
		}
		if got {
			t := float64(uint32(v)>>21) * .125
			if v&0x80000 != 0 || v&0x30000 == 0x30000 {
				t -= 49
			}
			if t > 0 && t < 130 {
				o.CPUTemp = t
			}
		}
	}
	if v, got := s.exec("ioctl_read_msr", 0xC001029B); got && s.energyUnit > 0 {
		now, e := time.Now(), uint32(v)
		if dt := now.Sub(s.lastT).Seconds(); !s.lastT.IsZero() && dt > .2 && dt < 60 {
			if w := float64(e-s.lastE) * s.energyUnit / dt; w < 1000 {
				o.CPUPower = w
			}
		}
		s.lastE, s.lastT = e, now
	}
}

func (s *Sensors) readDrives() []Drive {
	if s.drives != nil && time.Since(s.drivesAt) < time.Minute {
		return s.drives
	}
	var out []Drive
	mask, _ := windows.GetLogicalDrives()
	for i := 0; i < 26; i++ {
		if mask>>i&1 == 0 {
			continue
		}
		p := u16(string(rune('A'+i)) + `:\`)
		if windows.GetDriveType(p) != windows.DRIVE_FIXED {
			continue
		}
		var free, total, all uint64
		if windows.GetDiskFreeSpaceEx(p, &free, &total, &all) == nil && total > 0 {
			out = append(out, Drive{string(rune('A' + i)), total - all, total})
		}
	}
	s.drives, s.drivesAt = out, time.Now()
	return out
}

func (s *Sensors) Read() Stats {
	o := emptyStats()
	o.CPUName = s.cpuName
	o.CPU = s.cpu()
	var m struct {
		Len, Load   uint32
		Total, Free uint64
		_           [5]uint64
	}
	m.Len = uint32(unsafe.Sizeof(m))
	if call(pMemoryStatus, ptr(&m)) != 0 {
		o.RAMReported = float64(m.Total) / (1 << 30)
		o.RAMUsed = float64(m.Total-m.Free) / (1 << 30)
		o.RAMTotal = s.installed
		if o.RAMTotal < o.RAMReported*.9 {
			o.RAMTotal = math.Round(o.RAMReported)
		}
	}
	s.gpu(&o)
	s.cpuPhysical(&o)
	o.Drives = s.readDrives()
	return o
}

func pawnInstalled() bool {
	for _, f := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\PawnIO`, registry.QUERY_VALUE|f); err == nil {
			k.Close()
			return true
		}
	}
	return false
}

func elevated() bool { return windows.GetCurrentProcessToken().IsElevated() }

const appName = "GlassWidget"

func autostartOn() bool {
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if _, _, err := k.GetStringValue(appName); err == nil {
			return true
		}
	}
	return hidden("schtasks.exe", `/query /tn `+appName) == nil
}

// setAutostart uses a logon task when elevated, so CPU sensors work without a prompt at each
// start. That copy lives in Program Files, where only an administrator can replace it.
func setAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	k.DeleteValue(appName)
	if !on {
		if hidden("schtasks.exe", `/query /tn `+appName) == nil {
			return hidden("schtasks.exe", `/delete /f /tn `+appName)
		}
		return nil
	}
	if !elevated() {
		return k.SetStringValue(appName, `"`+exe+`"`)
	}
	dir := filepath.Join(os.Getenv("ProgramFiles"), appName)
	dst := filepath.Join(dir, appName+".exe")
	if !strings.EqualFold(dst, exe) {
		b, err := os.ReadFile(exe)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err = os.WriteFile(dst, b, 0o755); err != nil {
			return err
		}
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	var q strings.Builder
	xml.EscapeText(&q, []byte(dst))
	sid := u.User.Sid.String()
	doc := `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
<Triggers><LogonTrigger><Enabled>true</Enabled><UserId>` + sid + `</UserId></LogonTrigger></Triggers>
<Principals><Principal id="A"><UserId>` + sid + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
<Settings><MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy><DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries><StopIfGoingOnBatteries>false</StopIfGoingOnBatteries><ExecutionTimeLimit>PT0S</ExecutionTimeLimit></Settings>
<Actions Context="A"><Exec><Command>` + q.String() + `</Command></Exec></Actions>
</Task>`
	b := []byte{0xff, 0xfe}
	for _, c := range utf16.Encode([]rune(doc)) {
		b = append(b, byte(c), byte(c>>8))
	}
	f := filepath.Join(dir, "task.xml")
	if err = os.WriteFile(f, b, 0o644); err != nil {
		return err
	}
	defer os.Remove(f)
	return hidden("schtasks.exe", `/create /f /tn `+appName+` /xml "`+f+`"`)
}

// refreshInstalled brings the Program Files copy that starts at logon up to this version. If the
// widget was set to start without administrator rights but has them now, it will start with them.
func refreshInstalled() {
	exe, err := os.Executable()
	if elevated() {
		if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE); err == nil {
			_, _, err = k.GetStringValue(appName)
			k.Close()
			if err == nil {
				if setAutostart(true) != nil {
					if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE); err == nil {
						if exe, err := os.Executable(); err == nil {
							k.SetStringValue(appName, `"`+exe+`"`)
						}
						k.Close()
					}
				}
				return
			}
		}
	}
	dst := filepath.Join(os.Getenv("ProgramFiles"), appName, appName+".exe")
	if err != nil || !elevated() || strings.EqualFold(exe, dst) {
		return
	}
	old, err := os.ReadFile(dst)
	if err != nil {
		return
	}
	if b, err := os.ReadFile(exe); err == nil && !bytes.Equal(old, b) {
		os.WriteFile(dst, b, 0o755)
	}
}

func hidden(exe, args string) error {
	p := &os.ProcAttr{Sys: &syscall.SysProcAttr{HideWindow: true, CmdLine: exe + " " + args}}
	pr, err := os.StartProcess(os.Getenv("SystemRoot")+`\System32\`+exe, nil, p)
	if err != nil {
		return err
	}
	st, err := pr.Wait()
	if err == nil && !st.Success() {
		return syscall.Errno(1)
	}
	return err
}
