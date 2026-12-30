//go:build !windows

package engine

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Stand-ins for the page "Windows", which exists nowhere else. On a Mac the page is not shown.

var errElsewhere = errors.New("only on Windows")

// testHeld says who holds a file in the tests: path to name.
var testHeld = map[string]string{}

func clearDelivery(context.Context) error { return errElsewhere }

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

func runKeys() string { return "" }

// namesOf tells how many names (hard links) a file has.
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
