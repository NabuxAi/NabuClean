//go:build darwin && mac

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var upkeep = []chore{{"dns", false, false}, {"icons", false, false}, {"explorer", false, false}}

func taskFits(string) bool { return true }

func runTask(ctx context.Context, _ *reporter, id string) (err error) {
	switch id {
	case "dns": // macOS itself asks for the password
		_, err = tool(ctx, "/usr/bin/osascript", "-e", `do shell script "/usr/bin/dscacheutil -flushcache; /usr/bin/killall -HUP mDNSResponder" with administrator privileges`)
	case "icons":
		_, err = tool(ctx, "/usr/bin/qlmanage", "-r", "cache")
	case "explorer":
		_, err = tool(ctx, "/usr/bin/killall", "Finder")
	default:
		err = errUnknown
	}
	return err
}

// ---- what starts by itself ----

type startupEntry struct {
	Startup
	label string
}

var serviceLabel = regexp.MustCompile(`^[A-Za-z0-9@._+-]+$`)

func startupEntries(context.Context, *reporter) []startupEntry {
	me := "gui/" + strconv.Itoa(os.Getuid())
	mine, theirs := switchedOff(me), switchedOff("system")
	var l []startupEntry
	for _, dir := range []string{home("Library", "LaunchAgents"), "/Library/LaunchAgents", "/Library/LaunchDaemons"} {
		list, _ := readDir(dir)
		for _, x := range list {
			if x.dir || !strings.HasSuffix(x.name, ".plist") {
				continue
			}
			m := plistFile(x.path)
			label, _ := m["Label"].(string)
			if !serviceLabel.MatchString(label) {
				continue
			}
			daemon := dir == "/Library/LaunchDaemons"
			off := mine
			if daemon {
				off = theirs
			}
			command := commandOf(m)
			s := startupEntry{label: label, Startup: Startup{ID: x.path, Name: label, Command: strings.Join(command, " "), Path: x.path, Locked: daemon}}
			disabled, said := off[label]
			if !said {
				disabled, _ = m["Disabled"].(bool)
			}
			s.Enabled = !disabled
			if len(command) > 0 {
				exe := command[0]
				s.Missing = filepath.IsAbs(exe) && !exists(exe)
				if app := outerApp(exe); app != "" && exists(app) {
					s.Name, s.Icon = shownApp(app), iconOf(app)
				}
				if s.Publisher = company(signer(exe)); s.Publisher == "" {
					s.Publisher = label
				}
			}
			l = append(l, s)
		}
	}
	sort.SliceStable(l, func(i, k int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[k].Name) })
	return l
}

func commandOf(m map[string]any) []string {
	var l []string
	if p, ok := m["Program"].(string); ok && p != "" {
		l = append(l, p)
	}
	if a, ok := m["ProgramArguments"].([]any); ok {
		for i, x := range a {
			if s, ok := x.(string); ok && !(i == 0 && len(l) > 0) {
				l = append(l, s)
			}
		}
	}
	return l
}

var offLine = regexp.MustCompile(`"([^"]+)" => (disabled|enabled|true|false)`)

// switchedOff tells which services somebody has switched off or on by hand.
func switchedOff(domain string) map[string]bool {
	out, _ := toolFor(10*time.Second, "/bin/launchctl", "print-disabled", domain)
	return parseDisabled(out)
}

func parseDisabled(out string) map[string]bool {
	m := map[string]bool{}
	for _, x := range offLine.FindAllStringSubmatch(out, -1) {
		m[x[1]] = x[2] == "disabled" || x[2] == "true"
	}
	return m
}

// turn decides about the next start of the Mac. What runs now goes on.
func (s startupEntry) turn(on bool) error {
	what := "disable"
	if on {
		what = "enable"
	}
	_, err := toolFor(10*time.Second, "/bin/launchctl", what, "gui/"+strconv.Itoa(os.Getuid())+"/"+s.label)
	return err
}

// ---- what runs now ----

func outerApp(path string) string {
	if i := strings.Index(strings.ToLower(path)+"/", ".app/"); i > 0 {
		return path[:i+4]
	}
	return ""
}

func shownApp(app string) string {
	n := shownName(app)
	if isApp(n) {
		n = n[:len(n)-4]
	}
	return n
}

// groupOf names the app or tool a process belongs to.
func groupOf(path string) Process {
	g := Process{ID: strings.ToLower(path), Name: filepath.Base(path), Path: path}
	if app := outerApp(path); app != "" {
		g.ID, g.Path, g.Name = strings.ToLower(app), app, shownApp(app)
	}
	g.Icon = iconOf(g.Path)
	for _, r := range []string{"/System", "/usr/libexec", "/usr/sbin", "/usr/bin", "/bin", "/sbin", "/Library/Apple"} {
		g.System = g.System || (within(g.Path, r) && !within(g.Path, "/System/Applications"))
	}
	return g
}

func processes(ctx context.Context, _ *reporter) ([]Process, map[string][]uint32) {
	first, start := map[uint32]int64{}, time.Now()
	for _, p := range processList() {
		first[p.pid] = p.nanos
	}
	select {
	case <-time.After(700 * time.Millisecond):
	case <-ctx.Done():
		return nil, nil
	}
	list, gap := processList(), float64(time.Since(start).Nanoseconds())
	by, parts := map[string]*Process{}, map[string][]uint32{}
	names := map[string]string{} // path of a process -> its group
	for _, p := range list {
		if p.pid == uint32(os.Getpid()) {
			continue
		}
		id := names[p.path]
		if id == "" {
			g := groupOf(p.path)
			id = g.ID
			names[p.path] = id
			if by[id] == nil {
				by[id] = &g
			}
		}
		g := by[id]
		g.Bytes += p.bytes
		g.Count++
		if was, ok := first[p.pid]; ok {
			g.CPU += float64(p.nanos-was) / gap * 100
		}
		parts[id] = append(parts[id], p.pid)
	}
	out := []Process{}
	for _, g := range by {
		if g.System && g.Bytes < 50<<20 {
			delete(parts, g.ID)
			continue
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].Bytes > out[k].Bytes })
	return out, parts
}

// quitAll asks an app to end, as "Quit" in its menu does: it may still ask whether to save. Tools without a window get
// the usual signal. Nothing is ever killed.
func quitAll(id string, pids []uint32) error {
	now := map[uint32]string{}
	for _, p := range processList() {
		now[p.pid] = p.path
	}
	var mine []uint32
	for _, pid := range pids { // the number may belong to somebody else by now
		if g := groupOf(now[pid]); now[pid] != "" && g.ID == id && !g.System && pid != uint32(os.Getpid()) {
			mine = append(mine, pid)
		}
	}
	if len(mine) == 0 {
		return errUnknown
	}
	faces := false
	for _, a := range appsOpen() {
		for _, pid := range mine {
			if a.Pid == pid && strings.EqualFold(a.Path, id) {
				faces = askToQuit(pid) || faces
			}
		}
	}
	if !faces {
		for _, pid := range mine {
			_ = syscall.Kill(int(pid), syscall.SIGTERM)
		}
	}
	for range 40 {
		time.Sleep(200 * time.Millisecond)
		alive := false
		for _, pid := range mine {
			alive = alive || syscall.Kill(int(pid), 0) == nil
		}
		if !alive {
			return nil
		}
	}
	return errors.New("still running")
}
