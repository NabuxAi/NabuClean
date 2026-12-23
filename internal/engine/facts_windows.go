package engine

import (
	"fmt"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procGeoName        = kernel32.NewProc("GetUserDefaultGeoName")
	procInstalled      = kernel32.NewProc("GetPhysicallyInstalledSystemMemory")
	procPower          = kernel32.NewProc("GetSystemPowerStatus")
	procDisplay        = user32.NewProc("EnumDisplaySettingsW")
	procDPI            = user32.NewProc("GetDpiForSystem")
	currentVersionPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
)

// facts looks up what kind of PC this is. Nothing here belongs to a person: no names, no numbers of devices.
func (e *Engine) facts() Facts {
	in := e.info()
	f := Facts{Version: Version, Windows: in.OS, Build: fmt.Sprint(in.Build), Threads: runtime.NumCPU(), Lang: in.Lang, Region: region(), Laptop: hasBattery(), Graphics: []string{}, Drives: []FactDrive{}}
	e.mu.Lock()
	if e.settings.Lang != "" {
		f.Lang = e.settings.Lang
	}
	e.mu.Unlock()
	if n, ok := regNumber(registry.LOCAL_MACHINE, currentVersionPath, "UBR"); ok {
		f.Build = fmt.Sprintf("%d.%d", in.Build, n)
	}
	f.CPU = strings.TrimSpace(regText(registry.LOCAL_MACHINE, `HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString"))
	if l, err := ask(8*time.Second, `root\cimv2`, "SELECT NumberOfCores FROM Win32_Processor", "NumberOfCores"); err == nil {
		for _, r := range l {
			f.Cores += int(number(r["NumberOfCores"]))
		}
	}
	f.Memory = memoryGB()
	if l, err := ask(8*time.Second, `root\cimv2`, "SELECT Name FROM Win32_VideoController", "Name"); err == nil {
		for _, r := range l {
			if n := text(r["Name"]); n != "" && !strings.HasPrefix(n, "Microsoft ") && len(f.Graphics) < 4 {
				f.Graphics = append(f.Graphics, n)
			}
		}
	}
	if l, err := ask(8*time.Second, `root\Microsoft\Windows\Storage`, "SELECT MediaType, BusType, Size FROM MSFT_PhysicalDisk", "MediaType", "BusType", "Size"); err == nil {
		for _, r := range l {
			d := FactDrive{Size: int(number(r["Size"]) / 1e9)}
			if d.Size == 0 {
				continue // an empty card reader
			}
			switch bus, media := number(r["BusType"]), number(r["MediaType"]); {
			case bus == 7:
				d.Kind = "usb"
			case bus == 17:
				d.Kind = "nvme"
			case media == 4:
				d.Kind = "ssd"
			case media == 3:
				d.Kind = "hdd"
			}
			f.Drives = append(f.Drives, d)
		}
	}
	f.Screen, f.Scale = screen()
	return f
}

// region is the country chosen in Windows, IR for example.
func region() string {
	if procGeoName.Find() != nil {
		return ""
	}
	b := make([]uint16, 16)
	if n, _, _ := procGeoName.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); n == 0 {
		return ""
	}
	if s := strings.ToUpper(windows.UTF16ToString(b)); len(s) == 2 {
		return s
	}
	return ""
}

func memoryGB() int {
	var kb uint64
	if r, _, _ := procInstalled.Call(uintptr(unsafe.Pointer(&kb))); r != 0 && kb > 0 {
		return int((kb + 1<<19) >> 20)
	}
	return int((memoryNow().Total + 1<<29) >> 30)
}

func hasBattery() bool {
	var s struct {
		line, battery, percent, flag byte
		left, full                   uint32
	}
	r, _, _ := procPower.Call(uintptr(unsafe.Pointer(&s)))
	return r != 0 && s.battery != 255 && s.battery&128 == 0
}

func screen() (size string, scale int) {
	// DEVMODEW: the size of the structure stands at byte 68, width and height of the picture at 172 and 176
	var mode [220]byte
	*(*uint16)(unsafe.Pointer(&mode[68])) = uint16(len(mode))
	if r, _, _ := procDisplay.Call(0, 0xFFFFFFFF, uintptr(unsafe.Pointer(&mode[0]))); r != 0 {
		size = fmt.Sprintf("%dx%d", *(*uint32)(unsafe.Pointer(&mode[172])), *(*uint32)(unsafe.Pointer(&mode[176])))
	}
	if procDPI.Find() == nil {
		if d, _, _ := procDPI.Call(); d > 0 {
			scale = int(d) * 100 / 96
		}
	}
	return size, scale
}

func hide(p string) {
	if n, err := windows.GetFileAttributes(u16(p)); err == nil {
		_ = windows.SetFileAttributes(u16(p), n|windows.FILE_ATTRIBUTE_HIDDEN)
	}
}
