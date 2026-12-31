package engine

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	setupapi       = windows.NewLazySystemDLL("setupapi.dll")
	procInfStore   = setupapi.NewProc("SetupGetInfDriverStoreLocationW")
	virtdisk       = windows.NewLazySystemDLL("virtdisk.dll")
	procOpenDisk   = virtdisk.NewProc("OpenVirtualDisk")
	procCompact    = virtdisk.NewProc("CompactVirtualDisk")
	procDiskWork   = virtdisk.NewProc("GetVirtualDiskOperationProgress")
	procStandard   = kernel32.NewProc("GetCompressedFileSizeW")
	linuxKey       = `Software\Microsoft\Windows\CurrentVersion\Lxss`
	vendorMS       = windows.GUID{Data1: 0xec984aec, Data2: 0xa0f9, Data3: 0x47e9, Data4: [8]byte{0x90, 0x1f, 0x71, 0x41, 0x5a, 0x66, 0x34, 0x5b}}
	errDockerAwake = errors.New("a program still uses this disk")
)

// hiddenSpace looks for space that only Windows itself can give back.
func (e *Engine) hiddenSpace(ctx context.Context, r *reporter) []Hidden {
	var mu sync.Mutex
	out := []Hidden{}
	put := func(h Hidden) { mu.Lock(); out = append(out, h); mu.Unlock() }
	note := map[string]bool{}
	e.load("hidden.json", &note)
	var wg sync.WaitGroup
	for _, f := range []func(){
		func() { packedDrivers(ctx, r, put) },
		func() { linuxDisks(r, put) },
		func() { sleepFile(note["sleep"], put) },
		func() { onlyShown(put) },
	} {
		wg.Add(1)
		go func() { defer wg.Done(); f() }()
	}
	wg.Wait()
	sortHidden(out)
	return out
}

func infStore(inf string) string {
	var buf [windows.MAX_PATH]uint16
	if n, _, _ := procInfStore.Call(uintptr(unsafe.Pointer(u16(inf))), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// driversInUse gives the names of all packs that parts of the PC work with, plugged in or not.
func driversInUse() map[string]bool {
	used := map[string]bool{}
	const key = `SYSTEM\CurrentControlSet\Control\Class`
	names := func(p string) []string {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE, p, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
		if err != nil {
			return nil
		}
		defer k.Close()
		l, _ := k.ReadSubKeyNames(-1)
		return l
	}
	for _, c := range names(key) {
		for _, n := range names(key + `\` + c) {
			if inf := regText(registry.LOCAL_MACHINE, key+`\`+c+`\`+n, "InfPath"); inf != "" {
				used[strings.ToLower(inf)] = true
			}
		}
	}
	return used
}

func packedDrivers(ctx context.Context, r *reporter, put func(Hidden)) {
	files, _ := filepath.Glob(filepath.Join(env("SystemRoot"), "INF", "oem*.inf"))
	var l []driverPack
	for _, f := range files {
		if ctx.Err() != nil {
			return
		}
		r.on(f)
		b, err := os.ReadFile(f)
		if err != nil || len(b) > 32<<20 {
			continue
		}
		p := readInf(b)
		p.inf, p.file = filepath.Base(f), infStore(f)
		if p.file == "" {
			continue
		}
		p.original = filepath.Base(p.file)
		if in, err := os.Stat(f); err == nil {
			p.added = in.ModTime()
		}
		l = append(l, p)
	}
	used := driversInUse()
	if len(used) == 0 { // then we do not know what is needed
		return
	}
	store := filepath.Join(env("SystemRoot"), `System32\DriverStore\FileRepository`)
	old, newest := oldDrivers(l, used)
	for _, p := range old {
		dir := filepath.Dir(p.file)
		if !within(dir, store) || samePath(dir, store) {
			continue
		}
		r.on(dir)
		size, _ := treeSize(ctx, dir)
		put(Hidden{ID: "drv:" + p.inf, Kind: "driver", Name: p.maker, Detail: p.class + " · " + p.original, Path: dir, Bytes: size, Size: size, Time: p.date.Unix(), Locked: !elevated(),
			// a fresh driver may turn out to be bad, and then the one before it is wanted back
			Want: clock().Sub(newest[p.inf].added) > 14*day})
	}
}

func dropDriver(ctx context.Context, r *reporter, inf string) error {
	if !strings.HasPrefix(strings.ToLower(inf), "oem") || strings.ContainsAny(inf, `\/ "`) {
		return errUnknown
	}
	return tool(ctx, r, "pnputil.exe", "/delete-driver", inf) // without /force Windows keeps it when something uses it
}

func realSize(p string) int64 {
	var high uint32
	low, _, err := procStandard.Call(uintptr(unsafe.Pointer(u16(longPath(p)))), uintptr(unsafe.Pointer(&high)))
	if uint32(low) == 0xffffffff && err != windows.ERROR_SUCCESS {
		if in, err := os.Stat(p); err == nil {
			return in.Size()
		}
		return 0
	}
	return int64(high)<<32 | int64(uint32(low))
}

func linuxDisks(r *reporter, put func(Hidden)) {
	seen := map[string]bool{}
	add := func(kind, name, file string) {
		file = strings.TrimPrefix(file, `\\?\`)
		k := strings.ToLower(file)
		if seen[k] || !exists(file) {
			return
		}
		seen[k] = true
		r.on(file)
		h := Hidden{ID: "disk:" + k, Kind: kind, Name: name, Path: file, Size: realSize(file), Locked: !elevated()}
		h.Busy = heldOpen(file)
		if f, err := os.Open(file); err == nil {
			if used, _, err := linuxDisk(f); err == nil {
				h.Bytes = max(0, h.Size-used)
			}
			f.Close()
		}
		if h.Bytes < 200<<20 { // nothing worth the trouble, or it cannot be told now
			if h.Size < 1<<30 || !h.Busy {
				return
			}
			h.Bytes = 0
		}
		put(h)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, linuxKey, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err == nil {
		l, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, id := range l {
			p := linuxKey + `\` + id
			name, dir := regText(registry.CURRENT_USER, p, "DistributionName"), regText(registry.CURRENT_USER, p, "BasePath")
			if dir == "" {
				continue
			}
			kind := "linux"
			if strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
				kind = "docker"
			}
			add(kind, name, filepath.Join(dir, cmp.Or(regText(registry.CURRENT_USER, p, "VhdFileName"), "ext4.vhdx")))
		}
	}
	for _, f := range []string{`Docker\wsl\disk\docker_data.vhdx`, `Docker\wsl\data\ext4.vhdx`} {
		add("docker", "Docker", filepath.Join(env("LOCALAPPDATA"), f))
	}
}

// shrinkDisk ends Linux and gives the empty parts of its disk back to Windows.
func shrinkDisk(ctx context.Context, r *reporter, file string) (int64, error) {
	before := realSize(file)
	if wsl := system32("wsl.exe"); exists(wsl) {
		c, cancel := context.WithTimeout(ctx, time.Minute)
		_ = tool(c, r, "wsl.exe", "--shutdown")
		cancel()
	}
	for i := 0; heldOpen(file); i++ {
		if i == 40 {
			return 0, errDockerAwake
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if err := compactDisk(ctx, r, file); err != nil {
		return 0, err
	}
	return max(0, before-realSize(file)), nil
}

func compactDisk(ctx context.Context, r *reporter, file string) error {
	if err := procCompact.Find(); err != nil {
		return err
	}
	kind := struct {
		device uint32
		vendor windows.GUID
	}{3, vendorMS} // a .vhdx
	var h windows.Handle
	const mayWork = 0x00200000
	if n, _, _ := procOpenDisk.Call(uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(u16(file))), mayWork, 0, 0, uintptr(unsafe.Pointer(&h))); n != 0 {
		return windows.Errno(n)
	}
	defer windows.CloseHandle(h)
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	work := &windows.Overlapped{HEvent: ev}
	n, _, _ := procCompact.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(work)))
	if n == 0 {
		return nil
	}
	if windows.Errno(n) != windows.ERROR_IO_PENDING {
		return windows.Errno(n)
	}
	stopped := false
	for {
		var p struct {
			status     uint32
			now, whole uint64
		}
		if n, _, _ := procDiskWork.Call(uintptr(h), uintptr(unsafe.Pointer(work)), uintptr(unsafe.Pointer(&p))); n != 0 {
			return windows.Errno(n)
		}
		if windows.Errno(p.status) != windows.ERROR_IO_PENDING {
			if stopped {
				return ctx.Err()
			}
			if p.status != 0 {
				return windows.Errno(p.status)
			}
			return nil
		}
		if p.whole > 0 {
			r.part(float64(p.now) / float64(p.whole))
		}
		if ctx.Err() != nil && !stopped {
			stopped = true
			_ = windows.CancelIoEx(h, work)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// sleepFile: Windows keeps a file as big as a good part of the memory, to put the PC to sleep without power.
func sleepFile(ours bool, put func(Hidden)) {
	if hasBattery() { // a laptop needs it: it saves the work when the battery is empty
		return
	}
	file := env("SystemDrive") + `\hiberfil.sys`
	on, known := regNumber(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Power`, "HibernateEnabled")
	in, err := os.Lstat(file)
	switch {
	case err == nil && in.Size() > 0:
		put(Hidden{ID: "sleep", Kind: "sleep", Path: file, Bytes: in.Size(), Size: in.Size(), Locked: !elevated()})
	case ours && known && on == 0:
		put(Hidden{ID: "sleep", Kind: "sleep", Again: true, Locked: !elevated()})
	}
}

func hibernation(ctx context.Context, r *reporter, on bool) error {
	return tool(ctx, r, "powercfg.exe", "/hibernate", map[bool]string{true: "on", false: "off"}[on])
}

// onlyShown are the big ones that are better left to Windows' own windows.
func onlyShown(put func(Hidden)) {
	m := memoryNow()
	page := env("SystemDrive") + `\pagefile.sys`
	if in, err := os.Lstat(page); err == nil {
		won := int64(0)
		if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
			if l, _, err := k.GetStringsValue("PagingFiles"); err == nil {
				won = pageAfterRestart(l, env("SystemDrive"), in.Size())
			}
			k.Close()
		}
		if won < 1<<30 {
			won = 0
		}
		if won > 0 || in.Size() > max(16<<30, m.Total) {
			put(Hidden{ID: "page", Kind: "page", Path: page, Bytes: won, Size: in.Size(), Fixed: true, Restart: won > 0})
		}
	}
	for _, f := range []string{"Windows.db", "Windows.edb"} {
		p := filepath.Join(env("ProgramData"), `Microsoft\Search\Data\Applications\Windows`, f)
		if in, err := os.Lstat(p); err == nil && in.Size() > 2<<30 {
			put(Hidden{ID: "search", Kind: "search", Path: p, Size: in.Size(), Fixed: true})
		}
	}
	if elevated() {
		l, err := ask(6*time.Second, `root\cimv2`, "SELECT UsedSpace FROM Win32_ShadowStorage", "UsedSpace")
		sum := int64(0)
		for _, x := range l {
			sum += number(x["UsedSpace"])
		}
		if err == nil && sum > 1<<30 {
			put(Hidden{ID: "restore", Kind: "restore", Size: sum, Fixed: true})
		}
	}
}
