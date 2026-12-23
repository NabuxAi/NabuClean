//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const windowClass = "NabuCleanWindow"

var (
	user32             = windows.NewLazySystemDLL("user32.dll")
	dwmapi             = windows.NewLazySystemDLL("dwmapi.dll")
	gdi32              = windows.NewLazySystemDLL("gdi32.dll")
	findWindow         = user32.NewProc("FindWindowW")
	setComposition     = user32.NewProc("SetWindowCompositionAttribute")
	systemParameters   = user32.NewProc("SystemParametersInfoW")
	dpiForSystem       = user32.NewProc("GetDpiForSystem")
	dwmSetAttribute    = dwmapi.NewProc("DwmSetWindowAttribute")
	dwmBlurBehind      = dwmapi.NewProc("DwmEnableBlurBehindWindow")
	createRectRgn      = gdi32.NewProc("CreateRectRgn")
	deleteObject       = gdi32.NewProc("DeleteObject")
	windowsBeforeBlur  = uint32(22621) // the first build that has a real "no backdrop"
	cornerPreference   = uintptr(33)
	borderColour       = uintptr(34)
	noClientRendering  = uintptr(2)
	colourNone         = uint32(0xFFFFFFFE)
	doNotRound         = uint32(1)
	renderingSwitchOff = uint32(1)
)

// clearEdges takes away everything Windows itself would draw around the window: frame, shadow, round corners and
// blur. The window brings its own glass edge and shadow, and the desktop shows through everywhere else.
func clearEdges() {
	class, _ := windows.UTF16PtrFromString(windowClass)
	h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(class)), 0)
	if h == 0 {
		return
	}
	set := func(what uintptr, v uint32) { _, _, _ = dwmSetAttribute.Call(h, what, uintptr(unsafe.Pointer(&v)), 4) }
	set(noClientRendering, renderingSwitchOff)
	set(cornerPreference, doNotRound)
	set(borderColour, colourNone)
	if _, _, build := windows.RtlGetNtVersionNumbers(); build&0xffff >= windowsBeforeBlur {
		return
	}
	accent := struct{ state, flags, colour, animation uint32 }{}
	data := struct {
		attribute uint32
		data      unsafe.Pointer
		size      uintptr
	}{19, unsafe.Pointer(&accent), unsafe.Sizeof(accent)}
	if setComposition.Find() == nil {
		_, _, _ = setComposition.Call(h, uintptr(unsafe.Pointer(&data)))
	}
	nothing, _, _ := createRectRgn.Call(0, 0, ^uintptr(0), ^uintptr(0))
	blur := struct {
		flags  uint32
		enable int32
		region uintptr
		max    int32
	}{3, 1, nothing, 0}
	_, _, _ = dwmBlurBehind.Call(h, uintptr(unsafe.Pointer(&blur)))
	_, _, _ = deleteObject.Call(nothing)
}

// fit makes the first size of the window smaller where the screen has no room for it.
func fit(w, h int) (int, int) {
	var r windows.Rect
	if ok, _, _ := systemParameters.Call(0x30, 0, uintptr(unsafe.Pointer(&r)), 0); ok == 0 {
		return w, h
	}
	dpi := 96.0
	if dpiForSystem.Find() == nil {
		if d, _, _ := dpiForSystem.Call(); d > 0 {
			dpi = float64(d)
		}
	}
	k := min(1, float64(r.Right-r.Left)*96/dpi/float64(w)*0.98, float64(r.Bottom-r.Top)*96/dpi/float64(h)*0.98)
	return int(float64(w) * k), int(float64(h) * k)
}

// start opens a program. With administrator rights Windows asks the user first.
func start(exe string, admin bool, args ...string) error {
	if !admin {
		return exec.Command(exe, args...).Start()
	}
	for i, a := range args {
		args[i] = windows.EscapeArg(a)
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	line, err := windows.UTF16PtrFromString(strings.Join(args, " "))
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, line, nil, windows.SW_SHOWNORMAL)
}

func waitFor(pid uint32, limit time.Duration) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_, _ = windows.WaitForSingleObject(h, uint32(limit.Milliseconds()))
}

func fail(err error) {
	text, _ := windows.UTF16PtrFromString(err.Error())
	title, _ := windows.UTF16PtrFromString("NabuClean")
	_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR)
	os.Exit(1)
}
