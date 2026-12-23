//go:build !windows

package engine

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Stand-ins for everything only Windows can do, so that the rest can be run and tested anywhere.

var errElsewhere = errors.New("only on Windows")

func elevated() bool          { return os.Getenv("NC_ADMIN") != "" }
func Elevated() bool          { return elevated() }
func longPath(string) string  { return "" }
func fileID(*os.File) string  { return "" }
func heldOpen(p string) bool  { return exists(p + ".held") }
func iconOf(string) string    { return "" }
func appIcon(string) string   { return "" }
func downloadsFolder() string { return dirOf("USERPROFILE", "Downloads") }

// a variable, as on Windows: the tests put their own folders here
var userFolders = func() []string {
	var l []string
	for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music"} {
		if p := dirOf("USERPROFILE", n); p != "" {
			l = append(l, p)
		}
	}
	return l
}

// recycle moves into a folder next to the data, which plays the Recycle Bin.
func recycle(p string) error {
	bin := os.Getenv("NC_BIN")
	if bin == "" {
		return errElsewhere
	}
	_ = os.MkdirAll(bin, 0o755)
	return os.Rename(p, filepath.Join(bin, time.Now().Format("150405.000000000")+"-"+filepath.Base(p)))
}

type bin struct {
	letter       string
	bytes, count int64
}

func running(string) bool     { return false }
func programsAlive() []string { return nil }

func recycleBins() func(context.Context, time.Duration) []bin {
	b := bin{letter: "C"}
	b.bytes, b.count = treeSize(context.Background(), os.Getenv("NC_BIN"))
	return func(context.Context, time.Duration) []bin {
		if b.bytes == 0 {
			return nil
		}
		return []bin{b}
	}
}
func emptyBin(string) error                                      { return os.RemoveAll(os.Getenv("NC_BIN")) }
func clearDelivery(context.Context) error                        { return errElsewhere }
func reveal(string) error                                        { return errElsewhere }
func openSettings(string) error                                  { return errElsewhere }
func usedSpace(string) int64                                     { return 0 }
func fastTree(context.Context, *reporter, string) (*tree, error) { return nil, errSlowWay }

// Drive is one drive letter.
type Drive struct {
	ID     string `json:"id"`
	Letter string `json:"letter"`
	Label  string `json:"label"`
	Total  int64  `json:"total"`
	Free   int64  `json:"free"`
	Kind   string `json:"kind"`
	fs     string
}

func drives() []Drive {
	return []Drive{{ID: os.Getenv("NC_ROOT"), Letter: "/", Label: "Test", Total: 100 << 30, Free: 40 << 30, Kind: "SSD", fs: "NTFS"}}
}

// Info is what the window needs to know at the start.
type Info struct {
	OS          string  `json:"os"`
	Build       int     `json:"build"`
	Elevated    bool    `json:"elevated"`
	Transparent bool    `json:"transparent"`
	Version     string  `json:"version"`
	Lang        string  `json:"lang"`
	Drives      []Drive `json:"drives"`
}

func (e *Engine) info() Info {
	return Info{OS: "Test", Build: 1, Elevated: elevated(), Transparent: !e.Solid, Version: Version, Lang: "en", Drives: drives()}
}

func region() string { return os.Getenv("NC_REGION") }
func hide(string)    {}
func (e *Engine) facts() Facts {
	return Facts{Version: Version, Windows: "Test", Build: "1.1", CPU: "Test CPU", Cores: 4, Threads: 8, Memory: 16, Graphics: []string{"Test GPU"}, Drives: []FactDrive{{"nvme", 512}}, Screen: "1920x1080", Scale: 100, Lang: "en", Region: region()}
}

type memory struct {
	Total int64 `json:"total"`
	Used  int64 `json:"used"`
}

func memoryNow() memory { return memory{} }
func uptime() int64     { return 0 }

func guards() []guard {
	return []guard{{"test", func(p *Protection, mu *sync.Mutex) {
		mu.Lock()
		defer mu.Unlock()
		p.Checks = append(p.Checks, Check{ID: "firewall", State: "ok"}, Check{ID: "reboot", State: "warn"})
	}}}
}
func recentLinks() []entry                              { return nil }
func quickScan(context.Context, *reporter) (int, error) { return 0, errElsewhere }
func removeThreats(context.Context) error               { return errElsewhere }
func taskFits(string) bool                              { return true }
func runTask(_ context.Context, _ *reporter, id string) error {
	if strings.HasPrefix(id, "s") {
		return errElsewhere
	}
	return nil
}

type startupEntry struct{ Startup }

func startupEntries() []startupEntry { return nil }
func (startupEntry) turn(bool) error { return errElsewhere }
func processes(context.Context, *reporter) ([]Process, map[string][]uint32) {
	return []Process{}, nil
}
func quitAll(string, []uint32) error                { return errElsewhere }
func programs() []program                           { return nil }
func findUpdates(context.Context) ([]Update, error) { return nil, nil }
func installUpdate(context.Context, string) error   { return errElsewhere }
func startUninstaller(string) error                 { return errElsewhere }
func syncRoots() []CloudAccount                     { return nil }
func setOnlineOnly(string) error                    { return errElsewhere }
func isOnlineOnly(string) bool                      { return false }

var _ = exec.Command
