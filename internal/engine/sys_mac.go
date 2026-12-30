//go:build darwin && mac

package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// tool runs a small program of macOS and gives what it printed.
func tool(ctx context.Context, name string, args ...string) (string, error) {
	c := exec.CommandContext(ctx, name, args...)
	var out, bad bytes.Buffer
	c.Stdout, c.Stderr = &out, &bad
	err := c.Run()
	if err != nil {
		if s := strings.TrimSpace(bad.String()); s != "" {
			l := strings.Split(s, "\n")
			err = errors.New(l[len(l)-1])
		}
	}
	return out.String(), err
}

func toolFor(limit time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	return tool(ctx, name, args...)
}

// ---- the user's folders ----

func downloadsFolder() string { return home("Downloads") }

var userFolder = func(id string) string {
	return map[string]string{"downloads": home("Downloads"), "desktop": home("Desktop"), "documents": home("Documents")}[id]
}

var userFolders = func() []string {
	var l []string
	for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Movies", "Music"} {
		if p := home(n); p != "" {
			l = append(l, p)
		}
	}
	return l
}

// ---- pictures ----

var pictures sync.Map

func iconOf(p string) string {
	if p == "" {
		return ""
	}
	if s, ok := pictures.Load(p); ok {
		return s.(string)
	}
	s := pictureFile(p)
	pictures.Store(p, s)
	return s
}

// ---- the Trash ----

// recycle moves one file or folder to the Trash. For what belongs to the administrator, such as an app from the App
// Store, the Finder is asked: it brings the question for the password by itself.
func recycle(p string) error {
	err := toTrash(p)
	if err == nil || !exists(p) {
		return nil
	}
	if unix.Access(filepath.Dir(p), unix.W_OK) == nil && !strings.HasSuffix(p, ".app") {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	const script = `on run argv
tell application "Finder" to delete (POSIX file (item 1 of argv) as alias)
end run`
	if _, e2 := tool(ctx, "/usr/bin/osascript", "-e", script, p); e2 != nil {
		return err
	}
	if exists(p) {
		return errors.New("it is still there")
	}
	return nil
}

type bin struct {
	letter       string // the folder of this Trash
	bytes, count int64
}

func (b bin) name() string {
	if v := strings.TrimPrefix(b.letter, "/Volumes/"); v != b.letter {
		v, _, _ = strings.Cut(v, "/")
		return v
	}
	return ""
}

func trashFolders() []string {
	l := []string{home(".Trash")}
	for _, d := range drives() {
		if d.ID != "/" {
			l = append(l, filepath.Join(d.ID, ".Trashes", strconv.Itoa(os.Getuid())))
		}
	}
	return l
}

// recycleBins counts what is in the Trash. macOS shows it only to programs that may see the whole disk.
func recycleBins() func(context.Context, time.Duration) []bin {
	return func(ctx context.Context, limit time.Duration) []bin {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		var out []bin
		for _, p := range trashFolders() {
			list, err := readDir(p)
			if err != nil {
				continue
			}
			b := bin{letter: p}
			for _, x := range list {
				if x.name == ".DS_Store" {
					continue
				}
				n, c := treeSize(ctx, x.path)
				b.bytes += n
				b.count += c
			}
			out = append(out, b)
		}
		return out
	}
}

func emptyBin(dir string) error {
	known := false
	for _, p := range trashFolders() {
		known = known || p == dir
	}
	if !known {
		return errUnknown
	}
	left := 0
	wipe(context.Background(), dir, false, false, nil, func(entry) {}, func(string) { left++ })
	if left > 0 {
		return errors.New(strconv.Itoa(left) + " files in the Trash are open or locked")
	}
	return nil
}

// ---- showing things ----

func reveal(p string) error {
	if !filepath.IsAbs(p) {
		return errors.New("no such file")
	}
	for !exists(p) {
		q := filepath.Dir(p)
		if q == p {
			return errors.New("no such file")
		}
		p = q
	}
	_, err := toolFor(20*time.Second, "/usr/bin/open", "-R", p)
	return err
}

const settingsPage = "x-apple.systempreferences:"

// FullAccessPage is where the user lets this program see every folder.
const FullAccessPage = settingsPage + "com.apple.preference.security?Privacy_AllFiles"

func openSettings(uri string) error {
	if !strings.HasPrefix(uri, settingsPage) {
		return errors.New("not a settings page")
	}
	_, err := toolFor(20*time.Second, "/usr/bin/open", uri)
	return err
}

// ---- drives ----

// Drive is one volume.
type Drive struct {
	ID     string `json:"id"`
	Letter string `json:"letter"`
	Label  string `json:"label"`
	Total  int64  `json:"total"`
	Free   int64  `json:"free"`
	Kind   string `json:"kind"`
	fs     string
}

// drives lists the main volume and what the user has plugged in. Mounted disk images and helpers of macOS are no drives.
func drives() []Drive {
	var l []Drive
	for _, s := range mounts() {
		at, from, fs := unix.ByteSliceToString(s.Mntonname[:]), unix.ByteSliceToString(s.Mntfromname[:]), unix.ByteSliceToString(s.Fstypename[:])
		if s.Flags&unix.MNT_LOCAL == 0 || !strings.HasPrefix(from, "/dev/") || s.Blocks == 0 {
			continue
		}
		if at != "/" && (filepath.Dir(at) != "/Volumes" || s.Flags&(unix.MNT_DONTBROWSE|unix.MNT_RDONLY) != 0) {
			continue
		}
		d := Drive{ID: at, Letter: at, Label: shownName(at), Total: int64(s.Blocks) * int64(s.Bsize), Free: int64(s.Bavail) * int64(s.Bsize), Kind: "SSD", fs: fs}
		if at != "/" {
			d.Letter = filepath.Base(at)
			d.Kind = "USB"
		}
		l = append(l, d)
	}
	if l == nil {
		l = []Drive{}
	}
	return l
}

func usedSpace(root string) int64 {
	for _, d := range drives() {
		if d.ID == root {
			return d.Total - d.Free
		}
	}
	return 0
}

func fastTree(context.Context, *reporter, string) (*tree, error) { return nil, errSlowWay }

// ---- about this Mac ----

// Info is what the window needs to know at the start.
type Info struct {
	Platform    string  `json:"platform"`
	OS          string  `json:"os"`
	Build       int     `json:"build"`
	Elevated    bool    `json:"elevated"`
	Transparent bool    `json:"transparent"`
	Version     string  `json:"version"`
	Lang        string  `json:"lang"`
	Drives      []Drive `json:"drives"`
}

const platform = "mac"

func (e *Engine) info() Info {
	return Info{Platform: platform, OS: "macOS " + macVersion(), Elevated: elevated(), Transparent: false, Version: Version, Lang: Language(), Drives: drives()}
}

func macVersion() string {
	v, _ := unix.Sysctl("kern.osproductversion")
	return v
}

func (e *Engine) facts() Facts {
	cpu, _ := unix.Sysctl("machdep.cpu.brand_string")
	return Facts{Version: Version, Windows: "macOS", Build: macVersion(), CPU: cpu, Memory: int(memoryNow().Total >> 30), Lang: Language()}
}

type memory struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
}

func uptime() int64 {
	t, err := unix.SysctlTimeval("kern.boottime")
	if err != nil {
		return 0
	}
	return time.Now().Unix() - t.Sec
}

// ---- iCloud ----

func syncRoots() []CloudAccount {
	docs := library("Mobile Documents", "com~apple~CloudDocs")
	if docs == "" || !isDir(docs) {
		return nil
	}
	l := []CloudAccount{{ID: "icloud", Name: "iCloud Drive", Path: docs}}
	for _, n := range []string{"Desktop", "Documents"} { // with "Desktop & Documents" on, these two lie in iCloud as well
		if isLink(filepath.Join(docs, n)) && isDir(home(n)) && exists(filepath.Join(docs, n)) {
			l = append(l, CloudAccount{ID: "icloud-" + strings.ToLower(n), Name: shownName(home(n)), Path: home(n)})
		}
	}
	return l
}

func setOnlineOnly(p string) error { return evict(p) }

func isOnlineOnly(p string) bool {
	in, err := os.Lstat(p)
	return err == nil && toEntry(p, in).cloud
}
