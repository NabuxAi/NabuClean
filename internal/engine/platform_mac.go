//go:build darwin && mac

package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// What the shared code asks every system. The answers for Windows are in platform_windows.go.

const (
	anyCase        = true // a Mac keeps the letters as written but does not tell them apart
	closedPackages = true // a photo library or an app is one thing, not a folder to search
)

// The shared code knows places by the names Windows gives them; on a Mac they lead to what plays the same part.
var macPlaces = sync.OnceValue(func() map[string]string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	m := map[string]string{"SystemRoot": "/System", "SystemDrive": "", "ProgramFiles": "/Applications", "ProgramData": "/Library", "PUBLIC": "/Users/Shared", "TEMP": realPath(os.TempDir()), "TMP": ""}
	if filepath.IsAbs(home) {
		m["USERPROFILE"], m["LOCALAPPDATA"], m["APPDATA"] = home, filepath.Join(home, "Library"), filepath.Join(home, "Library", "Application Support")
	}
	return m
})

func init() {
	env = func(k string) string {
		if v, ok := macPlaces()[k]; ok {
			return v
		}
		return os.Getenv(k)
	}
}

func home(more ...string) string    { return dirOf("USERPROFILE", more...) }
func library(more ...string) string { return dirOf("LOCALAPPDATA", more...) }

// elevated: macOS lets this program see every folder of the user ("Full Disk Access"). There is no other kind of more
// power here: the program never runs as administrator.
var elevated = sync.OnceValue(func() bool {
	f, err := os.Open(library("Application Support", "com.apple.TCC", "TCC.db"))
	if err != nil {
		return false
	}
	return f.Close() == nil
})

func Elevated() bool { return elevated() }

// ---- what is never touched ----

var (
	// macOS itself, and what every user of this Mac shares
	systemRoots = []string{"/System", "/usr", "/bin", "/sbin", "/private", "/etc", "/var", "/tmp", "/cores", "/dev", "/opt", "/Library", "/Network", "/nix"}
	// in the user's own library: passwords, letters, calendars, settings
	keepsakes = []string{"Accounts", "AddressBook", "Application Scripts", "Autosave Information", "Calendars", "CloudStorage", "Containers", "Contacts", "Cookies", "Fonts", "Group Containers", "IdentityServices", "Keychains", "LaunchAgents", "Mail", "Messages", "Mobile Documents", "Notes", "Photos", "Preferences", "Reminders", "Safari", "Sharing", "Shortcuts"}
	homeKeeps = []string{".ssh", ".gnupg", ".Trash"}
)

func systemPlace(p string) bool {
	p = filepath.Clean(p)
	for _, r := range systemRoots {
		if within(p, r) {
			return true
		}
	}
	switch up := filepath.Dir(p); {
	case up == p || up == "/" || up == "/Volumes" || up == "/Users":
		return true
	case library() != "" && samePath(up, library()): // "Caches" as a whole, "Preferences" as a whole
		return true
	}
	for _, n := range keepsakes {
		if q := library(n); q != "" && within(p, q) {
			return true
		}
	}
	for _, n := range homeKeeps {
		if q := home(n); q != "" && within(p, q) {
			return true
		}
	}
	for d := filepath.Dir(p); d != "/" && d != "."; d = filepath.Dir(d) { // a part of an app or of a photo library
		if packages.MatchString(filepath.Base(d)) {
			return true
		}
	}
	return false
}

// remove deletes a file or an empty folder. A Mac would also delete what a program has open right now, so that is looked up.
func remove(p string) error {
	in, err := os.Lstat(p)
	if err != nil {
		return err
	}
	if t := in.Mode().Type(); t&(os.ModeSocket|os.ModeNamedPipe|os.ModeDevice|os.ModeCharDevice) != 0 || (in.Mode().IsRegular() && heldOpen(p)) {
		return errOpen
	}
	return os.Remove(p)
}

// ---- folders ----

const (
	flagDataless = 0x40000000 // SF_DATALESS: the content is only in iCloud
	pinnedMark   = "com.apple.fileprovider.pinned#PX"
)

// shut are places for which macOS asks the user a question at every start. Without the big permission nobody looks in there.
func shut(dir string) bool {
	return !elevated() && slices.ContainsFunc([]string{library("Containers"), library("Group Containers")}, func(p string) bool { return p != "" && within(dir, p) })
}

func readDir(dir string) ([]entry, error) {
	if shut(dir) {
		return nil, os.ErrPermission
	}
	list, err := os.ReadDir(dir)
	out := make([]entry, 0, len(list))
	docs := library("Mobile Documents")
	cloudy := docs != "" && within(dir, docs)
	for _, d := range list {
		in, e2 := d.Info()
		if e2 != nil {
			continue
		}
		x := toEntry(filepath.Join(dir, d.Name()), in)
		if cloudy && !x.dir && !x.cloud {
			n, e3 := unix.Lgetxattr(x.path, pinnedMark, nil)
			x.pin = e3 == nil && n > 0
		}
		out = append(out, x)
	}
	if len(out) > 0 {
		err = nil
	}
	return out, err
}

func toEntry(path string, in os.FileInfo) entry {
	e := entry{path: path, name: in.Name(), size: in.Size(), full: in.Size(), mtime: in.ModTime(), dir: in.IsDir(), link: in.Mode()&os.ModeSymlink != 0}
	e.live = in.Mode()&(os.ModeSocket|os.ModeNamedPipe) != 0
	if st, ok := in.Sys().(*syscall.Stat_t); ok {
		e.id = st.Ino
		e.born = time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
		e.cloud = st.Flags&flagDataless != 0
		e.size = min(e.size, st.Blocks*512) // packed files and files with holes take less room than their length
	}
	if e.dir {
		e.link = e.link || mounted(path)
	}
	if e.dir || !in.Mode().IsRegular() {
		e.size, e.full = 0, 0
	}
	return e
}

func holdDir(dir string, follow bool) (release func(), err error) {
	in, err := os.Lstat(dir)
	if err == nil && follow {
		in, err = os.Stat(dir)
	}
	if err == nil && !in.IsDir() {
		err = errLink
	}
	return func() {}, err
}

func realPath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

// ---- volumes ----

func mounts() []unix.Statfs_t {
	n, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil || n == 0 {
		return nil
	}
	l := make([]unix.Statfs_t, n+8)
	if n, err = unix.Getfsstat(l, unix.MNT_NOWAIT); err != nil {
		return nil
	}
	return l[:n]
}

// mounted: another volume hangs in here. "/System/Volumes/Data" shows everything of the main volume a second time.
func mounted(dir string) bool { return mountPoints()[dir] }

var mountPoints = everyFew(func() map[string]bool {
	m := map[string]bool{}
	for _, s := range mounts() {
		m[unix.ByteSliceToString(s.Mntonname[:])] = true
	}
	return m
})

func volumeName(p string) string {
	if v := testVolume(p); v != "" {
		return v
	}
	var st unix.Stat_t
	for unix.Stat(p, &st) != nil {
		if filepath.Dir(p) == p {
			return ""
		}
		p = filepath.Dir(p)
	}
	return strconv.Itoa(int(st.Dev))
}

func freeOn(p string) int64 {
	var s unix.Statfs_t
	if unix.Statfs(p, &s) != nil {
		return -1
	}
	return int64(s.Bavail) * int64(s.Bsize)
}

func fileID(f *os.File) string {
	in, err := f.Stat()
	if err != nil {
		return ""
	}
	st, ok := in.Sys().(*syscall.Stat_t)
	if !ok || st.Nlink < 2 {
		return ""
	}
	return fmt.Sprintf("%x-%x", st.Dev, st.Ino)
}

// moveNew gives a file or folder another name or place on the same volume. It never replaces anything.
func moveNew(from, to string) error {
	if testVolume(from) != testVolume(filepath.Dir(to)) {
		return errOtherDrive
	}
	switch err := unix.RenamexNp(from, to, unix.RENAME_EXCL); err {
	case unix.EXDEV:
		return errOtherDrive
	case unix.EEXIST:
		return errTaken
	case unix.ENOTSUP: // a stick formatted for Windows does not know the safe way
		if exists(to) {
			return errTaken
		}
		return os.Rename(from, to)
	default:
		return err
	}
}

// ---- windows places without a meaning here ----

func longPath(string) string { return "" }
func hide(string)            {}
func region() string         { return "" }
