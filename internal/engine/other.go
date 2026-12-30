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
	"syscall"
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

// variables, as on Windows: the tests put their own folders here
var userFolder = func(id string) string {
	return map[string]string{"downloads": downloadsFolder(), "desktop": dirOf("USERPROFILE", "Desktop"), "documents": dirOf("USERPROFILE", "Documents")}[id]
}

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

// moveNew never replaces anything.
func moveNew(from, to string) error {
	if testVolume(from) != testVolume(filepath.Dir(to)) {
		return errOtherDrive
	}
	if exists(to) {
		return errTaken
	}
	return os.Rename(from, to)
}

func copyNew(ctx context.Context, from, to string, step func(done int64)) error {
	in, err := os.Stat(from)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, in.Mode().Perm())
	if errors.Is(err, os.ErrExist) {
		return errTaken
	}
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if e2 := f.Close(); err == nil {
		err = e2
	}
	step(int64(len(b)))
	_ = os.Chtimes(to, in.ModTime(), in.ModTime())
	return errors.Join(err, ctx.Err())
}

func heldBy(err error) bool { return errors.Is(err, os.ErrPermission) }

type bin struct {
	letter       string
	bytes, count int64
}

func running(string) bool { return false }

var programsAlive = func() ([]string, bool) { return nil, true } // the tests say what "runs"

func runKeys() string { return "" }

func namesOf(p string) int {
	in, err := os.Stat(p)
	if err != nil {
		return 1
	}
	if s, ok := in.Sys().(*syscall.Stat_t); ok {
		return int(s.Nlink)
	}
	return 1
}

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

func startupEntries(context.Context, *reporter) []startupEntry { return nil }
func (startupEntry) turn(bool) error                           { return errElsewhere }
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

func events(string, string, int) ([]string, error) { return nil, errElsewhere }
func faces(context.Context, []string, time.Duration, func(string)) map[string]face {
	return nil
}

type face struct{ name, maker, icon string }

// a network card for the tests
const canPlayNetwork = true

var testNet adapter

func playNetwork(a adapter)        { testNet = a }
func mainAdapter() (adapter, bool) { return testNet, testNet.name != "" }
func flushNames()                  {}
func setServers(_, list string, six bool) error {
	if !six {
		if testNet.set4 = list; list != "" {
			testNet.four = strings.Split(list, ",")
		}
	}
	return nil
}

// testHeld says who holds a file in the tests: path to name.
var testHeld = map[string]string{}

func heldBySomebody(files, dirs []string) ([]Holder, map[string][]uint32, error) {
	var l []Holder
	parts := map[string][]uint32{}
	for _, f := range append(files, dirs...) {
		if n := testHeld[f]; n != "" {
			if len(parts[n]) == 0 {
				l = append(l, Holder{ID: n, Name: n, Count: 1, System: n == "System"})
			}
			parts[n] = append(parts[n], uint32(1000+len(parts[n])))
		}
	}
	return l, parts, nil
}

// for the tests: files that are kept packed take a third of their length
var (
	testSqueezed = map[string]bool{}
	testSqueeze  sync.Mutex
)

func programFolders() []candidate { return nil }
func runningFolders() []string    { return nil }
func pictureOf(candidate) string  { return "" }
func squeezeFile(p string) error {
	if strings.HasSuffix(p, ".busy") {
		return errOpen
	}
	testSqueeze.Lock()
	defer testSqueeze.Unlock()
	testSqueezed[p] = true
	return nil
}
func unpackFile(p string) error {
	testSqueeze.Lock()
	defer testSqueeze.Unlock()
	if !testSqueezed[p] {
		return errNoUse
	}
	delete(testSqueezed, p)
	return nil
}
func realSize(p string) int64 {
	in, err := os.Stat(p)
	if err != nil {
		return 0
	}
	testSqueeze.Lock()
	defer testSqueeze.Unlock()
	if testSqueezed[p] {
		return in.Size() / 3
	}
	return in.Size()
}

func dropDriver(context.Context, *reporter, string) error          { return errElsewhere }
func shrinkDisk(context.Context, *reporter, string) (int64, error) { return 0, errElsewhere }
func hibernation(context.Context, *reporter, bool) error           { return nil }

func (e *Engine) hiddenSpace(context.Context, *reporter) []Hidden { return []Hidden{} }

// Trials belongs to the self-test in Windows.
func Trials(string) []Trial { return nil }

func brokenDevices() []Device              { return []Device{} }
func menuItems(context.Context) []MenuItem { return []MenuItem{} }
func regTidy(bool, string)                 {}

func windowsBuild() int { return 26300 }
func tellWindows()      {}
func copilotGone() bool { return !regHas(true, "copilot") }
func turnCopilot(on bool) error {
	if !on {
		return errElsewhere
	}
	return regDrop(true, "copilot")
}

// a registry for the tests: places are written as in Windows, small letters only
var testReg = struct {
	sync.Mutex
	m map[string]any
}{m: map[string]any{}}

func regPlace(user bool, path, name string) string {
	return strings.ToLower(map[bool]string{true: "user", false: "pc"}[user] + `\` + path + `|` + name)
}
func regRead(user bool, path, name string) (any, bool) {
	testReg.Lock()
	defer testReg.Unlock()
	v, ok := testReg.m[regPlace(user, path, name)]
	return v, ok
}
func regWrite(user bool, path, name string, v any) error {
	testReg.Lock()
	defer testReg.Unlock()
	if _, ok := testReg.m[regPlace(user, path, "locked")]; ok {
		return nil // Windows sometimes says yes and does nothing
	}
	testReg.m[regPlace(user, path, name)] = v
	return nil
}
func regDelete(user bool, path, name string) error {
	testReg.Lock()
	defer testReg.Unlock()
	delete(testReg.m, regPlace(user, path, name))
	return nil
}
func regHas(user bool, path string) bool   { _, ok := regRead(user, path, ""); return ok }
func regMake(user bool, path string) error { return regWrite(user, path, "", "") }
func regDrop(user bool, path string) error { return regDelete(user, path, "") }

var _ = exec.Command
