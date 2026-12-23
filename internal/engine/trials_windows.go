package engine

import (
	"context"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Trials are tries on files of our own, and otherwise only by reading, whether this Windows does what the program expects
// of it. They are a part of the self-test.
func Trials(dir string) []Trial {
	_ = os.MkdirAll(dir, 0o700)
	say := func(name string, do func() error) Trial {
		return Trial{name, func() string {
			if err := do(); err != nil {
				return err.Error()
			}
			return "ok"
		}}
	}
	return []Trial{
		say("squeeze", func() error { return trySqueeze(filepath.Join(dir, "try.bin")) }),
		say("disk", func() error { return tryDisk(filepath.Join(dir, "try.vhdx")) }),
		say("names", tryNames),
		{"holders", func() string {
			h, err := New(dir, func(Event) {}).holders(filepath.Join(env("LOCALAPPDATA"), `Microsoft\Windows\Explorer`))
			if err != nil {
				return err.Error()
			}
			out := ""
			for _, x := range h.Holders {
				out += x.Name + "; "
			}
			return out
		}},
	}
}

// tryDisk makes a small disk, gives its empty parts back and takes it away again.
func tryDisk(p string) error {
	_ = os.Remove(p)
	defer os.Remove(p)
	kind := struct {
		device uint32
		vendor windows.GUID
	}{3, vendorMS}
	size := struct {
		version       uint32
		id            windows.GUID
		_             uint32
		most          uint64
		block, sector uint32
		parent, from  *uint16
	}{version: 1, most: 64 << 20, sector: 512}
	create := virtdisk.NewProc("CreateVirtualDisk")
	if err := create.Find(); err != nil {
		return err
	}
	if inWine() { // it is there, but ends the program
		return windows.ERROR_CALL_NOT_IMPLEMENTED
	}
	var h windows.Handle
	const all = 0x003f0000
	if n, _, _ := create.Call(uintptr(unsafe.Pointer(&kind)), uintptr(unsafe.Pointer(u16(p))), all, 0, 0, 0, uintptr(unsafe.Pointer(&size)), 0, uintptr(unsafe.Pointer(&h))); n != 0 {
		return windows.Errno(n)
	}
	windows.CloseHandle(h)
	r := newReporter("try", func(Event) {})
	defer r.close()
	return compactDisk(context.Background(), r, p)
}

// tryNames reads the name servers of the network card the way they would be written.
func tryNames() error {
	a, ok := mainAdapter()
	if !ok {
		return windows.ERROR_NO_NETWORK
	}
	id, err := windows.GUIDFromString(a.guid)
	if err != nil {
		return err
	}
	s := nameSettings{version: 1, flags: 0x2}
	get, free := iphlpapi.NewProc("GetInterfaceDnsSettings"), iphlpapi.NewProc("FreeInterfaceDnsSettings")
	if err := get.Find(); err != nil {
		return err
	}
	if n, _, _ := get.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&s))); n != 0 {
		return windows.Errno(n)
	}
	defer free.Call(uintptr(unsafe.Pointer(&s)))
	if got := windows.UTF16PtrToString(s.servers); got != a.set4 {
		return windows.ERROR_INVALID_DATA
	}
	return nil
}
