package engine

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procExtractIcons = user32.NewProc("PrivateExtractIconsW")
	procDestroyIcon  = user32.NewProc("DestroyIcon")
	procIconInfo     = user32.NewProc("GetIconInfo")
	procGetDC        = user32.NewProc("GetDC")
	procReleaseDC    = user32.NewProc("ReleaseDC")
	procDIBits       = gdi32.NewProc("GetDIBits")
	procDeleteObject = gdi32.NewProc("DeleteObject")
)

const iconSize = 48

var iconMemory = struct {
	sync.Mutex
	m map[string]string
}{m: map[string]string{}}

// iconOf gives the picture of a program as a data address, or "" when it has none. where may carry an index as in
// `C:\App\app.exe,3`.
func iconOf(where string) string {
	where = strings.TrimSpace(where)
	if where == "" {
		return ""
	}
	index := 0
	if i := strings.LastIndex(where, ","); i > 2 {
		if n, err := strconv.Atoi(strings.TrimSpace(where[i+1:])); err == nil {
			index, where = n, where[:i]
		}
	}
	where = expand(strings.Trim(where, `" `))
	if !filepath.IsAbs(where) || strings.HasPrefix(where, `\\`) {
		return ""
	}
	key := strings.ToLower(where) + "," + strconv.Itoa(index)
	iconMemory.Lock()
	s, ok := iconMemory.m[key]
	iconMemory.Unlock()
	if ok {
		return s
	}
	s = readIcon(where, index)
	if s == "" && index != 0 {
		s = readIcon(where, 0)
	}
	iconMemory.Lock()
	iconMemory.m[key] = s
	iconMemory.Unlock()
	return s
}

func readIcon(file string, index int) string {
	if !exists(file) {
		return ""
	}
	var icon uintptr
	var id uint32
	n, _, _ := procExtractIcons.Call(uintptr(unsafe.Pointer(u16(file))), uintptr(index), iconSize, iconSize, uintptr(unsafe.Pointer(&icon)), uintptr(unsafe.Pointer(&id)), 1, 0)
	if n == 0 || uint32(n) == 0xffffffff || icon == 0 {
		return ""
	}
	defer procDestroyIcon.Call(icon)
	var in struct {
		isIcon      int32
		x, y        uint32
		mask, color uintptr
	}
	if r, _, _ := procIconInfo.Call(icon, uintptr(unsafe.Pointer(&in))); r == 0 {
		return ""
	}
	defer procDeleteObject.Call(in.mask)
	if in.color == 0 {
		return ""
	}
	defer procDeleteObject.Call(in.color)
	pix := bitmap(in.color)
	if pix == nil {
		return ""
	}
	seen := false
	for i := 3; i < len(pix); i += 4 {
		if pix[i] != 0 {
			seen = true
			break
		}
	}
	if !seen { // an old icon: the see-through part is in a second picture
		mask := bitmap(in.mask)
		for i := 0; i < len(pix); i += 4 {
			if mask == nil || mask[i] == 0 {
				pix[i+3] = 255
			}
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			p := pix[(y*iconSize+x)*4:]
			img.SetNRGBA(x, y, color.NRGBA{R: p[2], G: p[1], B: p[0], A: p[3]})
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}

func bitmap(h uintptr) []byte {
	runtime.LockOSThread() // Windows wants the drawing area back from the thread that took it
	defer runtime.UnlockOSThread()
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer procReleaseDC.Call(0, dc)
	head := struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		compression   uint32
		imageSize     uint32
		xp, yp        int32
		used, needed  uint32
		colors        [4]uint32
	}{size: 40, width: iconSize, height: -iconSize, planes: 1, bits: 32}
	pix := make([]byte, iconSize*iconSize*4)
	if r, _, _ := procDIBits.Call(dc, h, 0, iconSize, uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&head)), 0); r == 0 {
		return nil
	}
	return pix
}

func expand(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	if v, err := registry.ExpandString(s); err == nil {
		return v
	}
	return s
}

// described reads the name and the maker a program file gives itself.
func described(file string) (name, maker string) {
	var zero windows.Handle
	n, err := windows.GetFileVersionInfoSize(file, &zero)
	if err != nil || n == 0 {
		return "", ""
	}
	buf := make([]byte, n)
	if windows.GetFileVersionInfo(file, 0, n, unsafe.Pointer(&buf[0])) != nil {
		return "", ""
	}
	var lang *[2]uint16
	var size uint32
	codes := []string{"040904b0", "040904e4", "000004b0"}
	if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\VarFileInfo\Translation`, unsafe.Pointer(&lang), &size) == nil && size >= 4 && lang != nil {
		codes = append([]string{hex4(lang[0]) + hex4(lang[1])}, codes...)
	}
	read := func(what string) string {
		for _, c := range codes {
			var p *uint16
			if windows.VerQueryValue(unsafe.Pointer(&buf[0]), `\StringFileInfo\`+c+`\`+what, unsafe.Pointer(&p), &size) == nil && size > 1 && p != nil {
				if s := strings.TrimSpace(windows.UTF16ToString(unsafe.Slice(p, size))); s != "" {
					return s
				}
			}
		}
		return ""
	}
	name, maker = read("FileDescription"), read("CompanyName")
	if name == "" {
		name = read("ProductName")
	}
	return name, maker
}

// face is what a program file shows of itself.
type face struct{ name, maker, icon string }

var faceMemory = struct {
	sync.Mutex
	m map[string]face
}{m: map[string]face{}}

// faces asks many program files for their name, maker and picture. Windows looks a file over for viruses when it is
// opened, which can take a second each on a busy PC. So a few are opened side by side, and nobody waits longer than the
// limit. What comes later is known the next time. The answers are found under the path in small letters.
func faces(ctx context.Context, files []string, limit time.Duration, seen func(string)) map[string]face {
	type answer struct {
		key string
		face
	}
	out := map[string]face{}
	var ask []string
	faceMemory.Lock()
	for _, f := range files {
		k := strings.ToLower(f)
		if _, twice := out[k]; twice || f == "" {
			continue
		}
		x, known := faceMemory.m[k]
		if out[k] = x; !known {
			ask = append(ask, f)
		}
	}
	faceMemory.Unlock()
	c, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	found := make(chan answer, len(ask))
	gate := make(chan struct{}, 8)
	go func() {
		for _, f := range ask {
			select {
			case gate <- struct{}{}:
			case <-c.Done():
				return
			}
			go func() {
				defer func() { <-gate }()
				a := answer{key: strings.ToLower(f)}
				a.name, a.maker = described(f)
				a.icon = iconOf(f)
				faceMemory.Lock()
				faceMemory.m[a.key] = a.face
				faceMemory.Unlock()
				found <- a
			}()
		}
	}()
	for range ask {
		select {
		case a := <-found:
			out[a.key] = a.face
			seen(a.key)
		case <-c.Done():
			return out
		}
	}
	return out
}

func hex4(v uint16) string {
	s := strconv.FormatUint(uint64(v), 16)
	return strings.Repeat("0", 4-len(s)) + s
}

// commandFile takes the program file out of a command line, whether it is quoted or not.
func commandFile(cmd string) (file, args string) {
	cmd = strings.TrimSpace(expand(cmd))
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : i+1], strings.TrimSpace(cmd[i+2:])
		}
		return strings.Trim(cmd, `"`), ""
	}
	for i := 0; i <= len(cmd); i++ {
		if i < len(cmd) && cmd[i] != ' ' {
			continue
		}
		for _, f := range []string{cmd[:i], cmd[:i] + ".exe"} {
			if filepath.IsAbs(f) && exists(f) && !isDir(f) {
				return f, strings.TrimSpace(cmd[i:])
			}
		}
	}
	if i := strings.IndexByte(cmd, ' '); i > 0 {
		return cmd[:i], strings.TrimSpace(cmd[i:])
	}
	return cmd, ""
}
