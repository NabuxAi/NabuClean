package engine

import (
	"os"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The part of Windows that installers use to find out which programs have to close.
var (
	rstrtmgr       = windows.NewLazySystemDLL("rstrtmgr.dll")
	procRmStart    = rstrtmgr.NewProc("RmStartSession")
	procRmRegister = rstrtmgr.NewProc("RmRegisterResources")
	procRmList     = rstrtmgr.NewProc("RmGetList")
	procRmEnd      = rstrtmgr.NewProc("RmEndSession")
	procFileInfo   = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtQueryInformationFile")
)

type rmProcess struct { // RM_PROCESS_INFO
	pid         uint32
	started     windows.Filetime
	app         [256]uint16
	service     [64]uint16
	kind        uint32
	status      uint32
	session     uint32
	restartable int32
}

// usersOf gives the programs that have one of these files open.
func usersOf(files []string) ([]rmProcess, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if err := procRmStart.Find(); err != nil {
		return nil, err
	}
	var session uint32
	var key [33]uint16
	if r, _, _ := procRmStart.Call(uintptr(unsafe.Pointer(&session)), 0, uintptr(unsafe.Pointer(&key[0]))); r != 0 {
		return nil, windows.Errno(r)
	}
	defer procRmEnd.Call(uintptr(session))
	names := make([]*uint16, len(files))
	for i, f := range files {
		names[i] = u16(f)
	}
	if r, _, _ := procRmRegister.Call(uintptr(session), uintptr(len(names)), uintptr(unsafe.Pointer(&names[0])), 0, 0, 0, 0); r != 0 {
		return nil, windows.Errno(r)
	}
	size := uint32(16)
	for range 5 {
		l := make([]rmProcess, size)
		need, got, why := uint32(0), size, uint32(0)
		r, _, _ := procRmList.Call(uintptr(session), uintptr(unsafe.Pointer(&need)), uintptr(unsafe.Pointer(&got)), uintptr(unsafe.Pointer(&l[0])), uintptr(unsafe.Pointer(&why)))
		if r == 0 {
			return l[:got], nil
		}
		if windows.Errno(r) != windows.ERROR_MORE_DATA {
			return nil, windows.Errno(r)
		}
		size = need + 8
	}
	return nil, windows.ERROR_MORE_DATA
}

// usersOfDir asks the file system itself, because the way above knows files only. A console that stands in a folder
// holds it as well.
func usersOfDir(dir string) []uint32 {
	h, err := windows.CreateFile(u16(rawPath(dir)), windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(h)
	var io windows.IO_STATUS_BLOCK
	buf := make([]uintptr, 512) // the number of processes, then their ids
	const processIDsUsingFile = 47
	if r, _, _ := procFileInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&io)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))*unsafe.Sizeof(buf[0]), processIDsUsingFile); r != 0 {
		return nil
	}
	n := int(*(*uint32)(unsafe.Pointer(&buf[0])))
	var out []uint32
	for _, id := range buf[1:min(n+1, len(buf))] {
		out = append(out, uint32(id))
	}
	return out
}

func heldBySomebody(files, dirs []string) ([]Holder, map[string][]uint32, error) {
	var out []Holder
	parts := map[string][]uint32{}
	mine := uint32(os.Getpid())
	add := func(pid uint32, name string, service, system bool) {
		if pid == mine || pid < 8 {
			return
		}
		file := imagePath(pid)
		id := strings.ToLower(file)
		if id == "" {
			id = "pid:" + strings.ToLower(name)
		}
		if slices.Contains(parts[id], pid) {
			return
		}
		parts[id] = append(parts[id], pid)
		if i := slices.IndexFunc(out, func(h Holder) bool { return h.ID == id }); i >= 0 {
			out[i].Count++
			return
		}
		h := Holder{ID: id, Name: name, Path: file, Count: 1, Service: service, System: system || file == ""}
		if file != "" {
			if n, _ := described(file); n != "" {
				h.Name = n
			}
			h.Icon = iconOf(file)
			low := strings.ToLower(file)
			h.System = h.System || (within(low, strings.ToLower(env("SystemRoot"))) && !strings.HasSuffix(low, `\cmd.exe`) && !strings.HasSuffix(low, `\powershell.exe`) && !strings.HasSuffix(low, `\notepad.exe`))
		}
		if h.Name != "" {
			out = append(out, h)
		}
	}
	var failed error
	for l := files; len(l) > 0; {
		n := min(len(l), 1000)
		users, err := usersOf(l[:n])
		if err != nil {
			failed = err
		}
		for _, p := range users {
			// 3 a service, 1000 a part of Windows that cannot be closed
			add(p.pid, windows.UTF16ToString(p.app[:]), p.kind == 3, p.kind == 1000)
		}
		l = l[n:]
	}
	names := map[uint32]string{}
	for _, d := range dirs {
		for _, pid := range usersOfDir(d) {
			if len(names) == 0 {
				for _, p := range snapshot() {
					names[p.pid] = strings.TrimSuffix(p.name, ".exe")
				}
			}
			add(pid, names[pid], false, false)
		}
	}
	if len(out) > 0 {
		failed = nil
	}
	return out, parts, failed
}
