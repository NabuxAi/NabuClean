package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")

	procFileOperation  = shell32.NewProc("SHFileOperationW")
	procQueryBin       = shell32.NewProc("SHQueryRecycleBinW")
	procEmptyBin       = shell32.NewProc("SHEmptyRecycleBinW")
	procKeyboardLayout = user32.NewProc("GetKeyboardLayoutList")
	procMemory         = kernel32.NewProc("GlobalMemoryStatusEx")
	procTick           = kernel32.NewProc("GetTickCount64")
)

var elevated = sync.OnceValue(func() bool { return windows.GetCurrentProcessToken().IsElevated() })

// Elevated tells whether the app runs with administrator rights.
func Elevated() bool { return elevated() }

func u16(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		p, _ = windows.UTF16PtrFromString("")
	}
	return p
}

func longPath(p string) string {
	buf := make([]uint16, 1024)
	n, err := windows.GetLongPathName(u16(p), &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// quiet prepares a helper program that must not open a window.
func quiet(c *exec.Cmd) *exec.Cmd {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

func system32(name string) string {
	d, err := windows.GetSystemDirectory()
	if err != nil {
		d = filepath.Join(env("SystemRoot"), "System32")
	}
	return filepath.Join(d, name)
}

func fileID(f *os.File) string {
	var in windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &in) != nil || in.NumberOfLinks < 2 {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x", in.VolumeSerialNumber, in.FileIndexHigh, in.FileIndexLow)
}

// heldOpen: some program has this file open.
func heldOpen(p string) bool {
	h, err := windows.CreateFile(u16(rawPath(p)), windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		windows.CloseHandle(h)
		return false
	}
	return err == windows.ERROR_SHARING_VIOLATION || err == windows.ERROR_LOCK_VIOLATION
}

// running: this program file is loaded right now. Windows lets nobody write into it then. Nothing is written here.
func running(p string) bool {
	h, err := windows.CreateFile(u16(rawPath(p)), windows.FILE_WRITE_DATA, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err == nil {
		windows.CloseHandle(h)
		return false
	}
	return err == windows.ERROR_SHARING_VIOLATION
}

// namesOf tells how many names (hard links) a file has.
func namesOf(p string) int {
	h, err := windows.CreateFile(u16(rawPath(p)), windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 1
	}
	defer windows.CloseHandle(h)
	var i windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(h, &i) != nil {
		return 1
	}
	return int(i.NumberOfLinks)
}

// programsAlive lists the files of all programs that run now and the paths in their command lines. It says no when
// Windows does not tell the command lines: then nobody knows what is in use, and nothing that may be is touched. The
// tests put their own list here.
var programsAlive = func() ([]string, bool) {
	aliveNow.Lock()
	defer aliveNow.Unlock()
	if time.Since(aliveNow.at) < 2*time.Second {
		return aliveNow.list, true
	}
	var l []string
	for _, p := range snapshot() {
		if f := imagePath(p.pid); f != "" {
			l = append(l, f)
		}
	}
	rows, err := ask(10*time.Second, `root\cimv2`, "SELECT CommandLine FROM Win32_Process", "CommandLine")
	if err != nil || len(rows) == 0 {
		return l, false
	}
	seen := map[string]bool{}
	for _, r := range rows {
		c, _ := r["CommandLine"].(string)
		for _, p := range pathsIn(c) {
			if p = filepath.Clean(p); seen[p] {
				continue
			}
			seen[p] = true
			l = append(l, p)
			if strings.Contains(p, "~") { // the short form of a path
				if q := longPath(p); q != "" {
					l = append(l, q)
				}
			}
		}
	}
	aliveNow.list, aliveNow.at = l, time.Now()
	return l, true
}

var aliveNow struct {
	sync.Mutex
	list []string
	at   time.Time
}

// runKeys gives the commands that the registry starts with Windows.
func runKeys() string {
	var s strings.Builder
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, p := range []string{`Software\Microsoft\Windows\CurrentVersion\Run`, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Run`} {
			k, err := registry.OpenKey(root, p, registry.QUERY_VALUE|registry.WOW64_64KEY)
			if err != nil {
				continue
			}
			names, _ := k.ReadValueNames(-1)
			for _, n := range names {
				if v, _, err := k.GetStringValue(n); err == nil {
					s.WriteString(expand(v) + "\n")
				}
			}
			k.Close()
		}
	}
	return s.String()
}

func known(id *windows.KNOWNFOLDERID) string {
	p, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return p
}

var userFolders = sync.OnceValue(func() []string {
	var l []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads, windows.FOLDERID_Pictures, windows.FOLDERID_Videos, windows.FOLDERID_Music} {
		if p := known(id); p != "" {
			l = append(l, p)
		}
	}
	return l
})

func downloadsFolder() string { return known(windows.FOLDERID_Downloads) }

var userFolder = func(id string) string {
	return known(map[string]*windows.KNOWNFOLDERID{"downloads": windows.FOLDERID_Downloads, "desktop": windows.FOLDERID_Desktop, "documents": windows.FOLDERID_Documents}[id])
}

// ownWindow is our own window when it is in front, so that questions from Windows appear over it.
func ownWindow() uintptr {
	h := windows.GetForegroundWindow()
	var pid uint32
	if h != 0 {
		_, _ = windows.GetWindowThreadProcessId(h, &pid)
	}
	if pid == uint32(os.Getpid()) {
		return uintptr(h)
	}
	return 0
}

// recycle moves one file or folder to the Recycle Bin. When a drive has no bin or the file does not fit, Windows
// itself asks before anything is deleted for good.
func recycle(p string) error {
	if len(p) >= windows.MAX_PATH {
		return errors.New("the path is too long for the Recycle Bin")
	}
	type operation struct {
		hwnd    uintptr
		fn      uint32
		from    *uint16
		to      *uint16
		flags   uint16
		aborted int32
		names   uintptr
		title   *uint16
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE) == nil {
		defer windows.CoUninitialize()
	}
	from, err := windows.UTF16FromString(p)
	if err != nil {
		return err
	}
	from = append(from, 0) // the list ends with two zeros
	const (
		foDelete          = 3
		fofSilent         = 0x4
		fofNoConfirmation = 0x10
		fofAllowUndo      = 0x40
		fofNoErrorUI      = 0x400
		fofNukeWarning    = 0x4000
	)
	op := operation{hwnd: ownWindow(), fn: foDelete, from: &from[0], flags: fofAllowUndo | fofNoConfirmation | fofNoErrorUI | fofSilent | fofNukeWarning}
	r, _, _ := procFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	runtime.KeepAlive(from)
	if r != 0 {
		return fmt.Errorf("the Recycle Bin refused it (code %d)", r)
	}
	if op.aborted != 0 {
		return errors.New("cancelled")
	}
	if exists(p) {
		return errors.New("it is still in use")
	}
	return nil
}

type bin struct {
	letter       string
	bytes, count int64
}

func (b bin) name() string { return b.letter + ":" }

// recycleBins asks every drive for its bin, all at once. A full bin takes a while to count and a dying drive may never
// answer, so the answers are collected later, and only for so long.
func recycleBins() (collect func(context.Context, time.Duration) []bin) {
	list := drives()
	found := make(chan *bin, len(list))
	for _, d := range list {
		go func() {
			var q struct {
				size  uint32
				bytes int64
				count int64
			}
			q.size = uint32(unsafe.Sizeof(q))
			if r, _, _ := procQueryBin.Call(uintptr(unsafe.Pointer(u16(d.ID))), uintptr(unsafe.Pointer(&q))); r == 0 {
				found <- &bin{d.Letter[:1], q.bytes, q.count}
			} else {
				found <- nil
			}
		}()
	}
	return func(ctx context.Context, limit time.Duration) []bin {
		var out []bin
		end := time.After(limit)
	loop:
		for range list {
			select {
			case b := <-found:
				if b != nil {
					out = append(out, *b)
				}
			case <-end:
				break loop
			case <-ctx.Done():
				break loop
			}
		}
		sort.Slice(out, func(i, k int) bool { return out[i].letter < out[k].letter })
		return out
	}
}

func emptyBin(letter string) error {
	r, _, _ := procEmptyBin.Call(ownWindow(), uintptr(unsafe.Pointer(u16(letter+`:\`))), 7) // no question, no window, no sound
	if r != 0 && uint32(r) != 0x8000ffff {
		return fmt.Errorf("the bin could not be emptied (code %x)", uint32(r))
	}
	return nil
}

func reveal(p string) error {
	if p == "" || !filepath.IsAbs(p) || strings.ContainsAny(p, "\"") {
		return errors.New("no such file")
	}
	for !exists(p) {
		q := filepath.Dir(p)
		if q == p {
			return errors.New("no such file")
		}
		p = q
	}
	c := exec.Command(filepath.Join(env("SystemRoot"), "explorer.exe"))
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + p + `"`}
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return nil
}

func openSettings(uri string) error {
	own := map[string][2]string{"nabuclean:devices": {"mmc.exe", "devmgmt.msc"}, "nabuclean:protection": {"SystemPropertiesProtection.exe", ""}, "nabuclean:search": {"control.exe", "srchadmin.dll"}}
	if t, ok := own[uri]; ok {
		return windows.ShellExecute(0, u16("open"), u16(system32(t[0])), u16(t[1]), nil, windows.SW_SHOWNORMAL)
	}
	if !slices.ContainsFunc([]string{"ms-settings:", "windowsdefender:", "ms-windows-store://pdp/", driverCatalogue}, func(p string) bool { return strings.HasPrefix(uri, p) }) {
		return errors.New("not a settings page")
	}
	return windows.ShellExecute(0, u16("open"), u16(uri), nil, nil, windows.SW_SHOWNORMAL)
}

// ---- drives ------------------------------------------------------------------------------------------

// Drive is one drive letter.
type Drive struct {
	ID     string `json:"id"`
	Letter string `json:"letter"`
	Label  string `json:"label"`
	Total  int64  `json:"total"`
	Free   int64  `json:"free"`
	Kind   string `json:"kind"`
	fs     string
	disk   int
}

var driveMemory = struct {
	sync.Mutex
	last map[string]Drive
	busy map[string]bool
}{last: map[string]Drive{}, busy: map[string]bool{}}

// drives lists the fixed and removable drives. A dying drive can take minutes to answer; nobody waits for it.
func drives() []Drive {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	m := &driveMemory
	found := make(chan Drive, 26)
	asked := 0
	var out []Drive
	m.Lock()
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		if t := windows.GetDriveType(u16(root)); t != windows.DRIVE_FIXED && t != windows.DRIVE_REMOVABLE {
			continue
		}
		if m.busy[root] {
			if d, ok := m.last[root]; ok {
				out = append(out, d)
			}
			continue
		}
		m.busy[root] = true
		asked++
		go func() {
			d, ok := askDrive(root)
			m.Lock()
			m.busy[root] = false
			if ok {
				m.last[root] = d
			} else {
				delete(m.last, root)
			}
			m.Unlock()
			found <- d
		}()
	}
	m.Unlock()
	end := time.After(2500 * time.Millisecond)
	for ; asked > 0; asked-- {
		select {
		case d := <-found:
			if d.ID != "" {
				out = append(out, d)
			}
		case <-end:
			asked = 1
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].ID < out[k].ID })
	return out
}

func askDrive(root string) (Drive, bool) {
	d := Drive{ID: root, Letter: root[:2], disk: -1}
	var free, total, all uint64
	if err := windows.GetDiskFreeSpaceEx(u16(root), &free, &total, &all); err != nil || total == 0 {
		return Drive{}, false
	}
	d.Free, d.Total = int64(all), int64(total)
	label, kind := make([]uint16, 128), make([]uint16, 64)
	if windows.GetVolumeInformation(u16(root), &label[0], uint32(len(label)), nil, nil, nil, &kind[0], uint32(len(kind))) == nil {
		d.Label, d.fs = windows.UTF16ToString(label), windows.UTF16ToString(kind)
	}
	d.Kind, d.disk = diskOf(root[:1])
	if d.Kind == "" {
		d.Kind = "HDD"
		if windows.GetDriveType(u16(root)) == windows.DRIVE_REMOVABLE {
			d.Kind = "USB"
		}
	}
	return d, true
}

// diskOf asks which physical disk a letter lives on and whether it has moving parts.
func diskOf(letter string) (kind string, disk int) {
	h, err := windows.CreateFile(u16(`\\.\`+letter+`:`), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return "", -1
	}
	defer windows.CloseHandle(h)
	disk = -1
	var n uint32
	out := make([]byte, 64)
	if windows.DeviceIoControl(h, 0x2D1080, nil, 0, &out[0], uint32(len(out)), &n, nil) == nil && n >= 12 { // IOCTL_STORAGE_GET_DEVICE_NUMBER
		disk = int(binary.LittleEndian.Uint32(out[4:]))
	}
	in := make([]byte, 12)
	binary.LittleEndian.PutUint32(in, 7) // StorageDeviceSeekPenaltyProperty
	if windows.DeviceIoControl(h, 0x2D1400, &in[0], uint32(len(in)), &out[0], uint32(len(out)), &n, nil) == nil && n >= 9 {
		if out[8] == 0 {
			kind = "SSD"
		} else {
			kind = "HDD"
		}
	}
	return kind, disk
}

// ---- about this PC ----------------------------------------------------------------------------------

// Info is what the window needs to know at the start.
type Info struct {
	Platform    string  `json:"platform"` // windows or mac
	OS          string  `json:"os"`
	Build       int     `json:"build"`
	Elevated    bool    `json:"elevated"`
	Transparent bool    `json:"transparent"`
	Version     string  `json:"version"`
	Lang        string  `json:"lang"`
	Drives      []Drive `json:"drives"`
}

const platform = "windows"

func (e *Engine) info() Info {
	v := windows.RtlGetVersion()
	in := Info{Platform: platform, OS: "Windows", Build: int(v.BuildNumber), Elevated: elevated(), Transparent: !e.Solid, Version: Version, Lang: Language(), Drives: drives()}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
		if s, _, err := k.GetStringValue("ProductName"); err == nil {
			if v.BuildNumber >= 22000 {
				s = strings.Replace(s, "Windows 10", "Windows 11", 1)
			}
			in.OS = s
		}
		k.Close()
	}
	if in.Drives == nil {
		in.Drives = []Drive{}
	}
	return in
}

// Language is fa when the user reads or types Persian on this PC, otherwise en.
func Language() string {
	if l, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil {
		for _, x := range l {
			if strings.HasPrefix(strings.ToLower(x), "fa") {
				return "fa"
			}
		}
	}
	list := make([]uintptr, 32)
	n, _, _ := procKeyboardLayout.Call(uintptr(len(list)), uintptr(unsafe.Pointer(&list[0])))
	for i := 0; i < int(n) && i < len(list); i++ {
		if list[i]&0xffff == 0x0429 {
			return "fa"
		}
	}
	return "en"
}

type memory struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
}

func memoryNow() memory {
	var m struct {
		size, load                                                uint32
		total, avail, page, availPage, virtual, availVirtual, ext uint64
	}
	m.size = uint32(unsafe.Sizeof(m))
	if r, _, _ := procMemory.Call(uintptr(unsafe.Pointer(&m))); r == 0 {
		return memory{}
	}
	return memory{int64(m.total), int64(m.total - m.avail)}
}

func uptime() int64 {
	r, _, _ := procTick.Call()
	return int64(r / 1000)
}

// clearDelivery empties the store of updates this PC shares with others.
func clearDelivery(ctx context.Context) error {
	c := quiet(exec.CommandContext(ctx, filepath.Join(env("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "Delete-DeliveryOptimizationCache -Force"))
	out, err := c.CombinedOutput()
	if err != nil {
		return errors.New(lastLine(string(out), err))
	}
	return nil
}
