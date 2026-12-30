package engine

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// This file finds what piles up on the PC of somebody who tries and builds many programs: installers that were run long
// ago, old versions beside the new one, and the packages of projects nobody has opened for weeks.

// ---- caches a program runs from ---------------------------------------------------------------------------

// heldParts gives the folders of a cache that stay because a program runs from them, so that the rest can go. depth
// says how far below the cache one independent part lies.
func heldParts(dir string, depth int, alive []string) []string {
	var hold []string
	add := func(p string) bool {
		for _, h := range hold {
			if samePath(h, p) {
				return false
			}
		}
		hold = append(hold, p)
		return true
	}
	roots := []string{filepath.Clean(dir)}
	if real := realPath(dir); real != "" && !samePath(real, roots[0]) {
		roots = append(roots, real)
	}
	for _, p := range alive {
		for _, r := range roots {
			if !within(p, r) || samePath(p, r) {
				continue
			}
			rel := strings.Split(strings.TrimLeft(filepath.Clean(p)[len(r):], `\/`), string(filepath.Separator))
			add(filepath.Join(append([]string{roots[0]}, rel[:min(depth, len(rel))]...)...))
		}
	}
	if len(hold) == 0 || depth < 2 {
		return hold
	}
	// an environment of Python may lean on another one of the same cache and names it in these files
	var parts []entry
	top, _ := readDir(dir)
	for _, x := range top {
		if x.dir && !x.link {
			l, _ := readDir(x.path)
			parts = append(parts, l...)
		}
	}
	for i := 0; i < len(hold); i++ {
		said := leansOn(hold[i])
		for _, x := range parts {
			if x.dir && len(x.name) >= 6 && strings.Contains(said, x.name) {
				add(x.path)
			}
		}
	}
	return hold
}

func leansOn(dir string) string {
	files := []string{filepath.Join(dir, "pyvenv.cfg")}
	for _, g := range []string{filepath.Join(dir, "Lib", "site-packages", "*.pth"), filepath.Join(dir, "lib", "python*", "site-packages", "*.pth"), filepath.Join(dir, "*.pth")} {
		l, _ := filepath.Glob(g)
		files = append(files, l...)
	}
	var s strings.Builder
	for _, f := range files {
		if in, err := os.Stat(f); err != nil || in.Size() > 1<<20 {
			continue
		}
		b, _ := os.ReadFile(f)
		s.Write(b)
		s.WriteByte('\n')
	}
	return s.String()
}

var drivePath = regexp.MustCompile(`(?i)[a-z]:[\\/]`)

// pathsIn takes the paths out of a command line. node.exe and python.exe lie somewhere else than the program they run:
// only here stands whose files they need.
func pathsIn(cmd string) []string {
	var l []string
	for at := 0; at < len(cmd); {
		m := drivePath.FindStringIndex(cmd[at:])
		if m == nil {
			break
		}
		from := at + m[0]
		end := `"` // a path in quotes may have spaces in it
		if from == 0 || cmd[from-1] != '"' {
			end = " \"\t"
		}
		to := strings.IndexAny(cmd[from:], end)
		if to < 0 {
			to = len(cmd) - from
		}
		l = append(l, strings.TrimRight(cmd[from:from+to], `'^,;)`))
		at = from + max(to, m[1]-m[0])
	}
	return l
}

// awake tells whether a program runs from below dir now.
func awake(dir string, alive []string) bool {
	return slices.ContainsFunc(alive, func(p string) bool { return within(p, dir) })
}

// ---- files with several names ----------------------------------------------------------------------------

// smallFile: below this size nobody asks how many names a file has. That would take long and change little.
const smallFile = 256 << 10

// shared counts files that have more than one name, as uv, pnpm and bun make them: their room only comes back when the
// last name is gone.
type shared struct {
	mu   sync.Mutex
	seen map[uint64]*sharedFile
}

type sharedFile struct {
	size  int64
	found int
	names int
}

func (l *shared) add(x entry) {
	if x.id == 0 {
		x.id = uint64(len(x.path))<<32 ^ uint64(fnv32(x.path))
	}
	names := 1
	if x.size >= smallFile {
		names = namesOf(x.path)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[uint64]*sharedFile{}
	}
	f := l.seen[x.id]
	if f == nil {
		f = &sharedFile{size: x.size, names: names}
		l.seen[x.id] = f
	}
	f.found++
}

func (l *shared) bytes() (n int64) {
	for _, f := range l.seen {
		if f.found >= f.names {
			n += f.size
		}
	}
	return n
}

func fnv32(s string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return h.Sum32()
}

// ---- installers of updates --------------------------------------------------------------------------------

// updaterSpots: programs built with Electron keep the installer of their last update, and a new one that waits, in a
// folder of its own beside their data. Without it the next update is downloaded in full.
func updaterSpots(local string) []spot {
	list, err := readDir(local)
	if err != nil {
		return nil
	}
	var s []spot
	for _, p := range list {
		if !p.dir || p.link || !strings.HasSuffix(strings.ToLower(p.name), "-updater") {
			continue
		}
		for _, n := range []string{"installer.exe", "package.7z"} {
			if f := filepath.Join(p.path, n); exists(f) {
				s = append(s, spot{dir: f, file: true})
			}
		}
		if q := filepath.Join(p.path, "pending"); isDir(q) {
			s = append(s, spot{dir: q, age: tempAge})
		}
	}
	for _, n := range []string{"updates", "updates_v2"} { // Ollama keeps the whole installer, two gigabytes of it
		if q := filepath.Join(local, "Ollama", n); isDir(q) {
			s = append(s, spot{dir: q, age: tempAge})
		}
	}
	return s
}

// ---- old versions beside the new one ----------------------------------------------------------------------

var versionName = regexp.MustCompile(`(?i)^(?:app-|v)?(\d+(?:\.\d+)+)(?:[-.]?(alpha|beta|rc|pre|dev|preview)[-.]?(\d*))?$`)

// managers keep several versions on purpose: the user switches between them.
var managers = regexp.MustCompile(`(?i)nvm|fnm|nvs|volta|node|pyenv|python|rbenv|ruby|sdkman|jabba|java|jdk|jenv|goenv|rustup|dotnet|phpenv|php|sdk|asdf|mise|wsl`)

type version struct {
	entry
	n []int
}

// readVersion turns 1.4.0-beta.2 into numbers that can be compared: a version that is finished is newer than its trials.
func readVersion(name string) []int {
	m := versionName.FindStringSubmatch(name)
	if m == nil {
		return nil
	}
	n := make([]int, 6)
	for i, x := range strings.Split(m[1], ".") {
		if i == 4 {
			break
		}
		n[i], _ = strconv.Atoi(x)
	}
	n[4] = map[string]int{"": 9, "rc": 4, "beta": 3, "preview": 2, "pre": 2, "alpha": 1, "dev": 0}[strings.ToLower(m[2])]
	n[5], _ = strconv.Atoi(m[3])
	return n
}

// oldVersions gives the versions of one program that a newer one beside them has taken the place of. The newest stays,
// and so does every one that runs now or that Windows starts by itself. starts is everything Windows says about that.
func oldVersions(dir string, alive []string, starts func() string) []version {
	if managers.MatchString(filepath.Base(dir)) {
		return nil
	}
	list, err := readDir(dir)
	if err != nil {
		return nil
	}
	var l []version
	for _, x := range list {
		if n := readVersion(x.name); n != nil && x.dir && !x.link {
			l = append(l, version{x, n})
		}
	}
	if len(l) < 2 {
		return nil
	}
	slices.SortFunc(l, func(a, b version) int {
		return cmp.Or(slices.Compare(b.n, a.n), b.mtime.Compare(a.mtime), cmp.Compare(a.name, b.name))
	})
	return slices.DeleteFunc(l[1:], func(v version) bool {
		return awake(v.path, alive) || strings.Contains(starts(), strings.ToLower(v.path+string(filepath.Separator)))
	})
}

// textIn gives the readable text of a shortcut in small letters. Its paths stand in there in one of two ways.
func textIn(b []byte) string {
	var s strings.Builder
	s.Write(bytes.ToLower(b))
	for _, from := range []int{0, 1} {
		u := make([]uint16, 0, len(b)/2)
		for i := from; i+1 < len(b); i += 2 {
			u = append(u, binary.LittleEndian.Uint16(b[i:]))
		}
		s.WriteByte('\n')
		s.WriteString(strings.ToLower(string(utf16.Decode(u))))
	}
	return s.String()
}

// startFolder gives the text of everything in a folder whose content starts with Windows.
func startFolder(dir string) string {
	var s strings.Builder
	l, _ := readDir(dir)
	for _, x := range l {
		if x.dir || x.size > 1<<20 {
			continue
		}
		if b, err := os.ReadFile(x.path); err == nil {
			s.WriteString(textIn(b))
			s.WriteByte('\n')
		}
	}
	return s.String()
}

// ---- projects nobody works on ------------------------------------------------------------------------------

// idleAge: a project counts as asleep when nothing at its top and nothing of its git has changed for this long.
const idleAge = 30 * day

// rebuildable is a part of a project that one command brings back, with the files that prove it.
type rebuildable struct {
	dir   string
	proof []string
}

var rebuilt = []rebuildable{
	{"node_modules", []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "bun.lock", "bun.lockb", "npm-shrinkwrap.json"}},
	{".next", []string{"next.config.js", "next.config.mjs", "next.config.ts"}},
	{".nuxt", []string{"nuxt.config.js", "nuxt.config.ts"}},
	{"target", []string{"Cargo.lock"}},
	{".dart_tool", []string{"pubspec.lock"}},
	{".gradle", []string{"settings.gradle", "settings.gradle.kts"}},
}

func isRebuilt(name string) bool {
	return slices.ContainsFunc(rebuilt, func(r rebuildable) bool { return strings.EqualFold(r.dir, name) })
}

func isPart(name string) bool {
	return slices.Contains([]string{"apps", "packages", "services"}, strings.ToLower(name))
}

type idleProject struct {
	name, path string
	last       time.Time
	spots      []spot
}

// idleProjects looks for them in the folders of the user, a few levels deep. It never enters a package folder, a hidden
// folder or AppData.
func idleProjects(home string, skip func(string) bool, alive []string) []idleProject {
	var out []idleProject
	var look func(dir string, depth int, repo time.Time)
	look = func(dir string, depth int, repo time.Time) {
		list, err := readDir(dir)
		if err != nil || skip(dir) {
			return
		}
		have := map[string]entry{}
		for _, x := range list {
			have[strings.ToLower(x.name)] = x
		}
		if _, ok := have[".git"]; ok { // a part of a bigger project sleeps only when the whole of it does
			if t := lastWork(dir, list); t.After(repo) {
				repo = t
			}
		}
		p := idleProject{name: filepath.Base(dir), path: dir}
		for _, r := range rebuilt {
			x, ok := have[r.dir]
			if !ok || !x.dir || x.link || x.cloud || skip(x.path) {
				continue
			}
			if !slices.ContainsFunc(r.proof, func(n string) bool { f, ok := have[strings.ToLower(n)]; return ok && !f.dir }) {
				continue
			}
			if awake(dir, alive) {
				continue
			}
			p.spots = append(p.spots, spot{dir: x.path, self: true, links: true, asleep: dir})
		}
		if len(p.spots) > 0 {
			if p.last = lastWork(dir, list); repo.After(p.last) {
				p.last = repo
			}
			if up := filepath.Base(filepath.Dir(dir)); depth < 5 && isPart(up) { // apps\web says little, whose web is it
				p.name = filepath.Base(filepath.Dir(filepath.Dir(dir))) + " · " + p.name
			}
			if clock().Sub(p.last) > idleAge {
				out = append(out, p)
			}
		}
		if depth == 0 {
			return
		}
		for _, x := range list {
			n := strings.ToLower(x.name)
			if !x.dir || x.link || x.cloud || strings.HasPrefix(n, ".") || n == "appdata" || n == "vendor" || isRebuilt(n) {
				continue
			}
			look(x.path, depth-1, repo)
		}
	}
	look(home, 5, time.Time{})
	return out
}

// lastWork is the day somebody last did something in a project: changed a file at its top or one level below, or used git.
func lastWork(dir string, list []entry) time.Time {
	var last time.Time
	see := func(t time.Time) {
		if t.After(last) {
			last = t
		}
	}
	for _, x := range list {
		if isRebuilt(x.name) {
			continue
		}
		see(x.mtime)
		if x.dir && !x.link && !x.cloud {
			l, _ := readDir(x.path)
			for _, y := range l {
				if !isRebuilt(y.name) {
					see(y.mtime)
				}
			}
		}
	}
	git := filepath.Join(dir, ".git")
	if b, err := os.ReadFile(git); err == nil { // a second working folder of the same git names the place of its own notes
		if to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:"); ok {
			if git = filepath.FromSlash(strings.TrimSpace(to)); !filepath.IsAbs(git) {
				git = filepath.Join(dir, git)
			}
		}
	}
	for _, n := range []string{"HEAD", "index", "FETCH_HEAD", "COMMIT_EDITMSG", filepath.Join("logs", "HEAD")} {
		if in, err := os.Stat(filepath.Join(git, n)); err == nil {
			see(in.ModTime())
		}
	}
	return last
}

// ---- a page file that waits for a restart -------------------------------------------------------------------

// pageAfterRestart tells how much smaller the page file of a drive will be after the next start. Windows writes a new
// size down at once but only follows it when it starts; until then the big file stays. lines are its own notes, such as
// "c:\pagefile.sys 12288 12288" (megabytes, 0 0 when Windows chooses the size).
func pageAfterRestart(lines []string, drive string, size int64) int64 {
	other := false
	for _, l := range lines {
		f := strings.Fields(strings.ToLower(l))
		if len(f) == 0 {
			continue
		}
		if strings.HasPrefix(f[0], "?:") { // Windows chooses everything itself
			return 0
		}
		if !strings.HasPrefix(f[0], strings.ToLower(drive)) {
			other = true
			continue
		}
		if len(f) < 3 {
			return 0
		}
		most, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil || most <= 0 {
			return 0
		}
		return max(0, size-most<<20)
	}
	if other { // it moves to another drive altogether
		return size
	}
	return 0
}
