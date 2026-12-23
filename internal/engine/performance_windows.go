package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procFlushDNS     = windows.NewLazySystemDLL("dnsapi.dll").NewProc("DnsFlushResolverCache")
	procChangeNotify = shell32.NewProc("SHChangeNotify")
	procPostMessage  = user32.NewProc("PostMessageW")
	procGetWindow    = user32.NewProc("GetWindow")
	procFindWindow   = user32.NewProc("FindWindowW")
)

func storeCache() string {
	return dirOf("LOCALAPPDATA", "Packages", "Microsoft.WindowsStore_8wekyb3d8bbwe", "LocalCache")
}

func taskFits(id string) bool {
	switch id {
	case "sigs":
		return defender() != ""
	case "store":
		return isDir(storeCache())
	case "icons":
		return exists(system32("ie4uinit.exe"))
	}
	return true
}

func runTask(ctx context.Context, r *reporter, id string) error {
	switch id {
	case "dns":
		if ok, _, _ := procFlushDNS.Call(); ok == 0 {
			return tool(ctx, r, "ipconfig.exe", "/flushdns")
		}
		return nil
	case "trim":
		args := []string{}
		for _, d := range drives() {
			if d.Kind == "SSD" && d.fs == "NTFS" {
				args = append(args, d.Letter)
			}
		}
		if len(args) == 0 {
			return errors.New("no solid-state drive")
		}
		defer creep(ctx, r, 15*time.Second)()
		return tool(ctx, r, "defrag.exe", append(args, "/L")...)
	case "icons":
		if err := tool(ctx, r, "ie4uinit.exe", "-show"); err != nil {
			return err
		}
		procChangeNotify.Call(0x08000000, 0, 0, 0)
		return nil
	case "sigs":
		exe := defender()
		if exe == "" {
			return errors.New("Windows Defender was not found")
		}
		defer creep(ctx, r, 25*time.Second)()
		out, err := quiet(exec.CommandContext(ctx, exe, "-SignatureUpdate")).CombinedOutput()
		if err != nil {
			return errors.New(lastLine(string(out), err))
		}
		return nil
	case "store":
		wipe(ctx, storeCache(), false, true, nil, func(x entry) { r.bytes.Add(x.size) }, func(string) { r.skipped.Add(1) })
		return ctx.Err()
	case "component":
		return tool(ctx, r, "Dism.exe", "/Online", "/Cleanup-Image", "/StartComponentCleanup")
	case "sfc":
		return tool(ctx, r, "sfc.exe", "/scannow")
	case "explorer":
		return restartExplorer(ctx)
	}
	return errUnknown
}

// tool runs a program of Windows without a window and follows the percentage it prints.
func tool(ctx context.Context, r *reporter, name string, args ...string) error {
	c := quiet(exec.CommandContext(ctx, system32(name), args...))
	w := &follower{r: r}
	c.Stdout, c.Stderr = w, w
	err := c.Run()
	if err == nil {
		return nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 3010 { // done, Windows wants a restart
		return nil
	}
	return errors.New(lastLine(w.String(), err))
}

type follower struct {
	r   *reporter
	mu  sync.Mutex
	buf []byte
}

func (f *follower) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.buf = append(f.buf, bytes.ReplaceAll(p, []byte{0}, nil)...) // some tools write two bytes per letter
	if len(f.buf) > 16384 {
		f.buf = f.buf[len(f.buf)-8192:]
	}
	if v, ok := percentIn(string(f.buf)); ok {
		f.r.part(v)
	}
	return len(p), nil
}
func (f *follower) String() string { f.mu.Lock(); defer f.mu.Unlock(); return string(f.buf) }

func restartExplorer(ctx context.Context) error {
	exe := filepath.Join(env("SystemRoot"), "explorer.exe")
	mine := uint32(0)
	_ = windows.ProcessIdToSessionId(uint32(os.Getpid()), &mine)
	shell := func() uint32 {
		h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(u16("Shell_TrayWnd"))), 0)
		var pid uint32
		if h != 0 {
			_, _ = windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		}
		return pid
	}
	old := shell()
	if old != 0 {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, old)
		if err != nil {
			return err
		}
		err = windows.TerminateProcess(h, 1)
		if err == nil {
			_, _ = windows.WaitForSingleObject(h, 4000)
		}
		windows.CloseHandle(h)
		if err != nil {
			return err
		}
	}
	for i := 0; i < 24; i++ { // Windows brings its desktop back by itself
		time.Sleep(250 * time.Millisecond)
		if p := shell(); p != 0 && p != old {
			return nil
		}
	}
	c := exec.Command(exe)
	if err := c.Start(); err != nil {
		return err
	}
	go c.Wait()
	return ctx.Err()
}

// ---- programs that start with Windows ----------------------------------------------------------------

type startupEntry struct {
	Startup
	root     registry.Key
	approved string // key with the on/off switch
	value    string
}

const approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\`

func startupEntries(ctx context.Context, r *reporter) []startupEntry {
	var out []startupEntry
	add := func(root registry.Key, where, approved, value, command string, admin bool) {
		file, _ := commandFile(command)
		s := startupEntry{root: root, approved: approvedKey + approved, value: value, Startup: Startup{ID: where + "|" + value, Name: strings.TrimSuffix(value, ".lnk"), Command: command, Enabled: true, Locked: admin && !elevated()}}
		target := file
		if strings.EqualFold(filepath.Ext(file), ".lnk") {
			if t := linkTarget(file); t != "" {
				target = t
			}
		}
		if !filepath.IsAbs(target) {
			if p, err := exec.LookPath(target); err == nil {
				target = p
			}
		}
		if filepath.IsAbs(target) {
			s.Path = target
			s.Missing = !exists(target)
		}
		if k, err := registry.OpenKey(root, s.approved, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
			if b, _, err := k.GetBinaryValue(value); err == nil && len(b) > 0 {
				s.Enabled = b[0]&1 == 0
			}
			k.Close()
		}
		out = append(out, s)
	}
	run := func(root registry.Key, where, key, approved string, view uint32, admin bool) {
		k, err := registry.OpenKey(root, key, registry.QUERY_VALUE|view)
		if err != nil {
			return
		}
		defer k.Close()
		names, _ := k.ReadValueNames(-1)
		for _, n := range names {
			if v, _, err := k.GetStringValue(n); err == nil && n != "" && strings.TrimSpace(v) != "" {
				add(root, where, approved, n, v, admin)
			}
		}
	}
	const key = `Software\Microsoft\Windows\CurrentVersion\Run`
	run(registry.CURRENT_USER, "user", key, "Run", registry.WOW64_64KEY, false)
	run(registry.LOCAL_MACHINE, "pc", key, "Run", registry.WOW64_64KEY, true)
	run(registry.LOCAL_MACHINE, "pc32", key, "Run32", registry.WOW64_32KEY, true)
	folder := func(dir string, root registry.Key, where string, admin bool) {
		list, err := readDir(dir)
		if err != nil {
			return
		}
		for _, x := range list {
			if !x.dir && !strings.EqualFold(x.name, "desktop.ini") {
				add(root, where, "StartupFolder", x.name, `"`+x.path+`"`, admin)
			}
		}
	}
	folder(known(windows.FOLDERID_Startup), registry.CURRENT_USER, "folder", false)
	folder(known(windows.FOLDERID_CommonStartup), registry.LOCAL_MACHINE, "pcfolder", true)
	var files []string
	for _, s := range out {
		if !s.Missing {
			files = append(files, s.Path)
		}
	}
	all := faces(ctx, files, 8*time.Second, r.on)
	for i := range out {
		s := &out[i]
		f := all[strings.ToLower(s.Path)]
		s.Publisher, s.Icon = f.maker, f.icon
		switch strings.ToLower(filepath.Base(s.Path)) {
		case "cmd.exe", "powershell.exe", "wscript.exe", "rundll32.exe", "update.exe": // they only start something else
		default:
			if f.name != "" {
				s.Name = f.name
			}
		}
	}
	sort.SliceStable(out, func(i, k int) bool {
		if out[i].Enabled != out[k].Enabled {
			return out[i].Enabled
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[k].Name)
	})
	return out
}

// turn flips the same switch the Task Manager uses. The entry itself stays, so it can always be turned on again.
func (s startupEntry) turn(on bool) error {
	k, _, err := registry.CreateKey(s.root, s.approved, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	b := make([]byte, 12)
	b[0] = 2
	if !on {
		b[0] = 3
		var now windows.Filetime
		windows.GetSystemTimeAsFileTime(&now)
		binary.LittleEndian.PutUint32(b[4:], now.LowDateTime)
		binary.LittleEndian.PutUint32(b[8:], now.HighDateTime)
	}
	return k.SetBinaryValue(s.value, b)
}

// linkTarget reads where a shortcut points to, straight from the file.
func linkTarget(file string) string {
	b, err := os.ReadFile(file)
	if err != nil || len(b) < 0x4c || len(b) > 1<<20 || binary.LittleEndian.Uint32(b) != 0x4c {
		return ""
	}
	flags := binary.LittleEndian.Uint32(b[0x14:])
	at := 0x4c
	if flags&1 != 0 { // a list of shell ids comes first
		if at+2 > len(b) {
			return ""
		}
		at += 2 + int(binary.LittleEndian.Uint16(b[at:]))
	}
	if flags&2 == 0 || at+0x1c > len(b) {
		return ""
	}
	info := b[at:]
	head := binary.LittleEndian.Uint32(info[4:])
	if head >= 0x24 && len(info) >= 0x24 {
		if o := int(binary.LittleEndian.Uint32(info[0x1c:])); o > 0 && o+2 < len(info) {
			var u []uint16
			for i := o; i+1 < len(info); i += 2 {
				c := binary.LittleEndian.Uint16(info[i:])
				if c == 0 {
					break
				}
				u = append(u, c)
			}
			return windows.UTF16ToString(append(u, 0))
		}
	}
	if o := int(binary.LittleEndian.Uint32(info[0x10:])); o > 0 && o < len(info) {
		if n := bytes.IndexByte(info[o:], 0); n > 0 {
			return string(info[o : o+n])
		}
	}
	return ""
}

// ---- running apps ------------------------------------------------------------------------------------

type rawProcess struct {
	pid, parent, session uint32
	name                 string
	bytes, ticks         int64
}

func snapshot() []rawProcess {
	size := uint32(1 << 20)
	for i := 0; i < 6; i++ {
		words := make([]uint64, size/8)
		var need uint32
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&words[0]), size, &need)
		if err != nil {
			size = max(size*2, need+65536)
			continue
		}
		var out []rawProcess
		at := uintptr(unsafe.Pointer(&words[0]))
		for {
			p := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Pointer(at)) //nolint:govet // inside words
			x := rawProcess{pid: uint32(p.UniqueProcessID), parent: uint32(p.InheritedFromUniqueProcessID), session: p.SessionID, bytes: p.WorkingSetPrivateSize, ticks: p.UserTime + p.KernelTime}
			if x.bytes == 0 {
				x.bytes = int64(p.PrivatePageCount)
			}
			if p.ImageName.Buffer != nil {
				x.name = p.ImageName.String()
			}
			out = append(out, x)
			if p.NextEntryOffset == 0 {
				break
			}
			at += uintptr(p.NextEntryOffset)
		}
		return out
	}
	return nil
}

func imagePath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// processes measures twice, half a second apart, and puts all parts of an app into one line.
func processes(ctx context.Context, r *reporter) ([]Process, map[string][]uint32) {
	first := map[uint32]int64{}
	t0 := time.Now()
	for _, p := range snapshot() {
		first[p.pid] = p.ticks
	}
	select {
	case <-ctx.Done():
	case <-time.After(650 * time.Millisecond):
	}
	list := snapshot()
	span := float64(time.Since(t0)/100) * float64(windows.GetActiveProcessorCount(windows.ALL_PROCESSOR_GROUPS))
	mine := uint32(os.Getpid())
	win := strings.ToLower(env("SystemRoot"))
	parts := map[string][]uint32{}
	by := map[string]*Process{}
	for _, p := range list {
		if p.pid < 8 || p.pid == mine || p.name == "" {
			continue
		}
		file := imagePath(p.pid)
		id := strings.ToLower(file)
		if id == "" {
			id = strings.ToLower(p.name)
		}
		x := by[id]
		if x == nil {
			x = &Process{ID: id, Name: strings.TrimSuffix(p.name, ".exe"), Path: file}
			low := strings.ToLower(p.name)
			x.System = file == "" || p.session == 0 || (within(id, win) && low != "notepad.exe" && low != "mspaint.exe") || low == "msedgewebview2.exe" || low == "explorer.exe" || strings.Contains(id, `\windows defender\`)
			by[id] = x
		}
		x.Bytes += p.bytes
		x.Count++
		if was, ok := first[p.pid]; ok && span > 0 {
			x.CPU += float64(p.ticks-was) * 100 / span
		}
		parts[id] = append(parts[id], p.pid)
	}
	var out []Process
	for _, x := range by {
		if x.Bytes >= 30<<20 {
			out = append(out, *x)
		}
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Bytes > out[k].Bytes })
	if len(out) > 60 {
		out = out[:60]
	}
	var files []string
	for _, x := range out {
		files = append(files, x.Path)
	}
	all := faces(ctx, files, 8*time.Second, r.on)
	for i := range out {
		x := &out[i]
		f := all[strings.ToLower(x.Path)]
		if x.Icon = f.icon; f.name != "" && len(f.name) < 60 {
			x.Name = f.name
		}
		x.CPU = float64(int(x.CPU*10+0.5)) / 10
	}
	if out == nil {
		out = []Process{}
	}
	return out, parts
}

// quitAll asks an app to close and, when it does not listen within a few seconds, ends it.
func quitAll(id string, pids []uint32) error {
	want := map[uint32]bool{}
	for _, p := range pids {
		if f := strings.ToLower(imagePath(p)); f == id && p != uint32(os.Getpid()) { // a number may belong to somebody else by now
			want[p] = true
		}
	}
	if len(want) == 0 {
		return nil
	}
	cb := windows.NewCallback(func(h uintptr, _ uintptr) uintptr {
		var pid uint32
		_, _ = windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
		if want[pid] && windows.IsWindowVisible(windows.HWND(h)) {
			if owner, _, _ := procGetWindow.Call(h, 4); owner == 0 {
				procPostMessage.Call(h, 0x10, 0, 0) // please close
			}
		}
		return 1
	})
	_ = windows.EnumWindows(cb, nil)
	alive := func() []uint32 {
		var l []uint32
		for p := range want {
			if strings.ToLower(imagePath(p)) == id {
				l = append(l, p)
			}
		}
		return l
	}
	for i := 0; i < 16; i++ {
		if len(alive()) == 0 {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	var last error
	for _, p := range alive() {
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, p)
		if err != nil {
			last = err
			continue
		}
		if err := windows.TerminateProcess(h, 1); err != nil {
			last = err
		}
		windows.CloseHandle(h)
	}
	return last
}
