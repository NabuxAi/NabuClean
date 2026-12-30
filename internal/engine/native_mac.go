//go:build darwin && mac

package engine

/*
#cgo CFLAGS: -mmacosx-version-min=13.0
#cgo LDFLAGS: -framework AppKit -framework Security -mmacosx-version-min=13.0
#include "native_mac.h"
*/
import "C"

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"runtime/cgo"
	"strings"
	"syscall"
	"unsafe"
)

func init() { C.nc_prepare() }

// asked calls something of macOS that takes one piece of text and may answer with another.
func asked(f func(*C.char) *C.char, arg string) string {
	a := C.CString(arg)
	defer C.free(unsafe.Pointer(a))
	return taken(f(a))
}

func taken(s *C.char) string {
	if s == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

func refused(f func(*C.char) *C.char, arg string) error {
	if s := asked(f, arg); s != "" {
		return errors.New(s)
	}
	return nil
}

// oneProcess is a process of this user.
type oneProcess struct {
	pid, parent  uint32
	bytes, nanos int64
	path         string
}

func processList() []oneProcess {
	var l *C.nc_proc
	n := int(C.nc_procs(&l))
	defer C.free(unsafe.Pointer(l))
	out := make([]oneProcess, 0, n)
	for i := range unsafe.Slice(l, n) {
		p := &unsafe.Slice(l, n)[i]
		out = append(out, oneProcess{uint32(p.pid), uint32(p.parent), int64(p.bytes), int64(p.nanos), C.GoString(&p.path[0])})
	}
	return out
}

func memoryNow() memory {
	var total, used C.int64_t
	if C.nc_memory(&total, &used) != 0 {
		return memory{}
	}
	return memory{int64(total), int64(used)}
}

// pictureFile gives the icon macOS shows for a file, as an address the window can use.
func pictureFile(path string) string {
	a := C.CString(path)
	defer C.free(unsafe.Pointer(a))
	var n C.int
	b := C.nc_icon(a, 64, &n)
	if b == nil {
		return ""
	}
	defer C.free(b)
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(C.GoBytes(b, n))
}

// bundle is what an app tells about itself.
type bundle struct{ ID, Version, Name, Exe string }

func bundleOf(path string) (b bundle) {
	_ = json.Unmarshal([]byte(asked(func(p *C.char) *C.char { return C.nc_bundle(p) }, path)), &b)
	return b
}

func appOf(id string) string {
	return asked(func(p *C.char) *C.char { return C.nc_app_of(p) }, id)
}

type openApp struct {
	Pid            uint32
	ID, Path, Name string
	Window         bool
}

func appsOpen() (l []openApp) {
	_ = json.Unmarshal([]byte(taken(C.nc_apps_open())), &l)
	return l
}

func askToQuit(pid uint32) bool { return C.nc_ask_to_quit(C.int32_t(pid)) == 1 }

// signer is the name in the certificate of a program, such as "Developer ID Application: Someone (ABCDE12345)".
func signer(path string) string {
	return asked(func(p *C.char) *C.char { return C.nc_signer(p) }, path)
}

// plist reads a property list; dates come as seconds.
func plist(b []byte) map[string]any {
	if len(b) == 0 {
		return nil
	}
	var m map[string]any
	_ = json.Unmarshal([]byte(taken(C.nc_plist(unsafe.Pointer(&b[0]), C.int(len(b))))), &m)
	return m
}

func plistFile(path string) map[string]any {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return plist(b)
}

func shownName(path string) string {
	return asked(func(p *C.char) *C.char { return C.nc_name(p) }, path)
}

// Language is fa when the user reads or types Persian on this Mac, otherwise en.
func Language() string {
	for _, l := range strings.Split(strings.ToLower(taken(C.nc_languages())), "\n") {
		if strings.HasPrefix(l, "fa") || strings.HasPrefix(l, "persian") {
			return "fa"
		}
	}
	return "en"
}

// a variable: the tests do not fill the real Trash
var toTrash = func(path string) error {
	return refused(func(p *C.char) *C.char { return C.nc_trash(p) }, path)
}

func evict(path string) error {
	return refused(func(p *C.char) *C.char { return C.nc_evict(p) }, path)
}

type copying struct {
	ctx  context.Context
	step func(int64)
}

//export ncCopyStep
func ncCopyStep(h C.uintptr_t, done C.int64_t) C.int {
	c := cgo.Handle(h).Value().(copying)
	if done > 0 {
		c.step(int64(done))
	}
	if c.ctx.Err() != nil {
		return 0
	}
	return 1
}

// copyNew copies a file with its times, rights and tags, and never onto something that is there already.
func copyNew(ctx context.Context, from, to string, step func(done int64)) error {
	a, b := C.CString(from), C.CString(to)
	defer C.free(unsafe.Pointer(a))
	defer C.free(unsafe.Pointer(b))
	h := cgo.NewHandle(copying{ctx, step})
	defer h.Delete()
	r := syscall.Errno(C.nc_copy(a, b, C.uintptr_t(h)))
	switch {
	case r == 0:
		if in, err := os.Lstat(to); err == nil {
			step(in.Size())
		}
		return nil
	case r == syscall.EEXIST:
		return errTaken
	case ctx.Err() != nil:
		_ = os.Remove(to)
		return ctx.Err()
	}
	return r
}
