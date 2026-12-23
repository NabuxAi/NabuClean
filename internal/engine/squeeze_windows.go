package engine

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procSmaller = windows.NewLazySystemDLL("wofutil.dll").NewProc("WofSetFileDataLocation")

// inWine: the program also starts in a copy of Windows for other systems.
func inWine() bool {
	return windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
}

func openShared(p string, access uint32) (windows.Handle, error) {
	h, err := windows.CreateFile(u16(longPath(p)), access, windows.FILE_SHARE_READ|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_SEQUENTIAL_SCAN, 0)
	if err == windows.ERROR_SHARING_VIOLATION {
		err = errOpen
	}
	return h, err
}

// squeezeFile lets Windows keep a file packed. It is the way Windows itself uses for its own files on small drives.
func squeezeFile(p string) error {
	if err := procSmaller.Find(); err != nil {
		return err
	}
	if inWine() { // which would end the whole program at this call
		return errNoUse
	}
	h, err := openShared(p, windows.GENERIC_READ)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	how := struct{ algorithm, flags uint32 }{3, 0} // XPRESS16K: well packed and quick to read
	const byFile = 2
	switch r, _, _ := procSmaller.Call(uintptr(h), byFile, uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how)); uint32(r) {
	case 0:
		return nil
	case 0x80070158: // ERROR_COMPRESSION_NOT_BENEFICIAL
		return errNoUse
	case 0x80070020:
		return errOpen
	default:
		return windows.Errno(uint32(r) & 0xffff)
	}
}

// unpackFile makes a file as big as it was.
func unpackFile(p string) error {
	const deleteBacking = 0x90314
	var err error
	for _, access := range []uint32{windows.GENERIC_READ, windows.GENERIC_READ | windows.GENERIC_WRITE} {
		var h windows.Handle
		if h, err = openShared(p, access); err != nil {
			return err
		}
		var n uint32
		err = windows.DeviceIoControl(h, deleteBacking, nil, 0, nil, 0, &n, nil)
		windows.CloseHandle(h)
		if err == nil {
			return nil
		}
		if errors.Is(err, windows.Errno(342)) || errors.Is(err, windows.ERROR_INVALID_FUNCTION) { // it is not packed
			return errNoUse
		}
	}
	return err
}

func pictureOf(c candidate) string {
	if s := iconOf(c.picture); s != "" {
		return s
	}
	return iconOf(biggestProgram(c.path))
}

func runningFolders() []string {
	var l []string
	for _, p := range snapshot() {
		if f := imagePath(p.pid); f != "" {
			l = append(l, f)
		}
	}
	return l
}

var (
	steamFolder = regexp.MustCompile(`"path"\s+"([^"]+)"`)
	steamName   = regexp.MustCompile(`"name"\s+"([^"]+)"`)
	steamDir    = regexp.MustCompile(`"installdir"\s+"([^"]+)"`)
	steamSize   = regexp.MustCompile(`"SizeOnDisk"\s+"(\d+)"`)
)

// programFolders lists programs with a folder of their own, and the games of Steam and Epic.
func programFolders() []candidate {
	var l []candidate
	good := map[string]bool{}
	for _, d := range drives() {
		if d.fs == "NTFS" && d.Kind != "USB" {
			good[strings.ToLower(d.Letter[:1])] = true
		}
	}
	add := func(c candidate) {
		c.path = filepath.Clean(c.path)
		if len(c.path) > 4 && c.path[1] == ':' && good[strings.ToLower(c.path[:1])] && !within(c.path, env("SystemRoot")) && isDir(c.path) {
			l = append(l, c)
		}
	}
	steam := strings.ReplaceAll(regText(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"), "/", `\`)
	if steam != "" {
		libraries := []string{steam}
		if b, err := os.ReadFile(filepath.Join(steam, `steamapps\libraryfolders.vdf`)); err == nil {
			for _, m := range steamFolder.FindAllStringSubmatch(string(b), -1) {
				libraries = append(libraries, strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
		for _, lib := range libraries {
			files, _ := filepath.Glob(filepath.Join(lib, "steamapps", "appmanifest_*.acf"))
			for _, f := range files {
				b, err := os.ReadFile(f)
				if err != nil {
					continue
				}
				n, d := steamName.FindSubmatch(b), steamDir.FindSubmatch(b)
				if n != nil && d != nil && !strings.ContainsAny(string(d[1]), `\/:`) {
					c := candidate{name: string(n[1]), path: filepath.Join(lib, `steamapps\common`, string(d[1])), game: true}
					if s := steamSize.FindSubmatch(b); s != nil {
						c.size, _ = strconv.ParseInt(string(s[1]), 10, 64)
					}
					add(c)
				}
			}
		}
	}
	files, _ := filepath.Glob(filepath.Join(env("ProgramData"), `Epic\EpicGamesLauncher\Data\Manifests\*.item`))
	for _, f := range files {
		var m struct{ DisplayName, InstallLocation string }
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &m) == nil && m.DisplayName != "" {
			add(candidate{name: m.DisplayName, path: strings.ReplaceAll(m.InstallLocation, "/", `\`), game: true})
		}
	}
	for _, p := range programs() {
		if p.Path != "" {
			add(candidate{name: p.Name, path: p.Path, picture: p.picture, size: p.Bytes})
		}
	}
	return l
}
