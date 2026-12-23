package engine

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Everything that moves the user's own files goes through here. Three promises: nothing is ever overwritten, what goes
// to another drive is compared before the original goes, and every step is written down first so it can be put back.

var (
	errOtherDrive = errors.New("on another drive")
	errTaken      = errors.New("something with this name is there already")
	errDiffers    = errors.New("the copy differs from the original")
)

const partName = ".nabuclean-part"

// carry brings a file or a whole folder to a new place. On the same drive that is only a new name; on another one the
// copy is read again and compared, and only then the original is removed.
func carry(ctx context.Context, from, to string, step func(int64)) error {
	err := moveNew(from, to)
	if !errors.Is(err, errOtherDrive) {
		return err
	}
	if exists(to) {
		return errTaken
	}
	in, err := os.Lstat(from)
	if err != nil {
		return err
	}
	part := to + partName
	for i := 2; exists(part); i++ {
		part = to + partName + strconv.Itoa(i)
	}
	if !in.IsDir() {
		if err := copySure(ctx, from, part, step); err != nil {
			return err
		}
		if err := moveNew(part, to); err != nil {
			_ = remove(part)
			return err
		}
		return remove(from)
	}
	var made []string // what was copied, to take away exactly that and nothing else
	err = copyTree(ctx, from, part, step, &made)
	if err == nil {
		err = moveNew(part, to)
	}
	if err != nil {
		_ = os.RemoveAll(part)
		return err
	}
	for _, p := range made {
		_ = remove(p)
	}
	return nil
}

func copyTree(ctx context.Context, from, to string, step func(int64), made *[]string) error {
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	list, err := readDir(from)
	if err != nil {
		return err
	}
	for _, x := range list {
		at := filepath.Join(to, x.name)
		switch {
		case x.link:
			return errLink
		case x.dir:
			err = copyTree(ctx, x.path, at, step, made)
		default:
			if err = copySure(ctx, x.path, at, step); err == nil {
				*made = append(*made, x.path)
			}
		}
		if err != nil {
			return err
		}
	}
	*made = append(*made, from)
	return nil
}

// copySure copies a file and reads both again. Copying and each reading count as a third of its length.
func copySure(ctx context.Context, from, to string, step func(int64)) error {
	if step == nil {
		step = func(int64) {}
	}
	third := func(n int64) { step(n / 3) }
	var seen int64
	err := copyNew(ctx, from, to, func(done int64) { third(done - seen); seen = done })
	if err == nil {
		var a, b [32]byte
		if a, err = content(ctx, from, third); err == nil {
			b, err = content(ctx, to, third)
		}
		if err == nil && a != b {
			err = errDiffers
		}
	}
	if err != nil && !errors.Is(err, errTaken) {
		_ = remove(to)
	}
	return err
}

// ---- the journal ----

// step is one line of a journal: what is about to be done.
type step struct {
	Do    string `json:"do"`              // made: a new folder; move; same: a copy that went, To stayed; empty: a folder that went
	From  string `json:"from"`            // where it was
	To    string `json:"to,omitempty"`    // where it is now
	Size  int64  `json:"size,omitempty"`  // of a copy that went
	MTime int64  `json:"mtime,omitempty"` // of a copy that went, nanoseconds
}

type journal struct {
	id string
	f  *os.File
	n  int
}

var journalID = regexp.MustCompile(`^[0-9]{10,20}$`)

const journals = 30 // so many of them are kept

func (e *Engine) journalFile(id string) string { return filepath.Join(e.dir, "undo", id+".jsonl") }

func (e *Engine) newJournal() (*journal, error) {
	dir := filepath.Join(e.dir, "undo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	if old, err := filepath.Glob(filepath.Join(dir, "*.jsonl")); err == nil && len(old) >= journals {
		sort.Strings(old)
		for _, p := range old[:len(old)-journals+1] {
			_ = remove(p)
		}
	}
	id := strconv.FormatInt(time.Now().UnixNano()/1e3, 10)
	f, err := os.OpenFile(e.journalFile(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &journal{id: id, f: f}, nil
}

// add writes a step down before it is done. Without the line nothing may be done.
func (j *journal) add(s step) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if _, err := j.f.Write(append(b, '\n')); err != nil {
		return fmt.Errorf("the way back could not be written down: %w", err)
	}
	j.n++
	return nil
}

// end closes the journal and returns its number, or nothing when nothing was done.
func (j *journal) end() string {
	name := j.f.Name()
	_ = j.f.Close()
	if j.n == 0 {
		_ = remove(name)
		return ""
	}
	return j.id
}

func readJournal(p string) ([]step, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var l []step
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	for s.Scan() {
		var x step
		if json.Unmarshal(s.Bytes(), &x) == nil && filepath.IsAbs(x.From) && (x.To == "" || filepath.IsAbs(x.To)) {
			l = append(l, x)
		}
	}
	return l, s.Err()
}

// folder makes a folder and every missing one above it, and writes each of them down.
func (j *journal) folder(dir string) error {
	if isDir(dir) {
		return nil
	}
	if up := filepath.Dir(dir); up != dir {
		if err := j.folder(up); err != nil {
			return err
		}
	}
	if err := j.add(step{Do: "made", From: dir}); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil && !isDir(dir) {
		return err
	}
	return nil
}

// runBack puts everything back that one journal tells of, the last step first.
func (e *Engine) runBack(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	if !journalID.MatchString(a.Path) {
		return nil, errors.New("no such journal")
	}
	file := e.journalFile(a.Path)
	l, err := readJournal(file)
	if err != nil {
		return nil, err
	}
	fail := func(p string) {
		r.mu.Lock()
		r.failed = append(r.failed, p)
		r.mu.Unlock()
	}
	var gone, all int64
	for i := len(l) - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			break
		}
		all++
		if all%20 == 1 {
			r.on(l[i].From)
		}
		r.at(float64(len(l)-i) / float64(len(l)))
		s := l[i]
		switch s.Do {
		case "empty":
			_ = os.MkdirAll(s.From, 0o755)
		case "made":
			_ = remove(s.From) // only an empty one goes
		case "move":
			if !exists(s.To) {
				if !exists(s.From) {
					gone++ // somebody has moved or deleted it since
				}
				continue
			}
			if exists(s.From) {
				fail(s.To)
				continue
			}
			_ = os.MkdirAll(filepath.Dir(s.From), 0o755)
			if carry(ctx, s.To, s.From, nil) != nil {
				fail(s.To)
				continue
			}
			r.count.Add(1)
		case "same":
			if exists(s.From) {
				continue
			}
			if err := again(ctx, s); err != nil { // the one that stayed has changed since; the copy is still in the Recycle Bin
				fail(s.From)
				continue
			}
			r.count.Add(1)
		}
	}
	r.skipped.Add(gone)
	out := r.outcome([]string{})
	if ctx.Err() == nil && len(out.Failed) == 0 {
		_ = remove(file)
		e.undone(a.Path)
	}
	return out, nil
}

// again makes a copy anew from the file or folder that stayed.
func again(ctx context.Context, s step) error {
	in, err := os.Lstat(s.To)
	if err != nil {
		return err
	}
	size := in.Size()
	if in.IsDir() {
		size, _, _ = inventory(ctx, s.To)
	}
	if size != s.Size {
		return errDiffers
	}
	if err := os.MkdirAll(filepath.Dir(s.From), 0o755); err != nil {
		return err
	}
	if in.IsDir() {
		part := freeName(s.From+partName, true, exists)
		var made []string
		if err = copyTree(ctx, s.To, part, nil, &made); err == nil {
			err = moveNew(part, s.From)
		}
		if err != nil {
			_ = os.RemoveAll(part)
		}
		return err
	}
	if err := copySure(ctx, s.To, s.From, nil); err != nil {
		return err
	}
	at := time.Unix(0, s.MTime)
	return os.Chtimes(s.From, at, at)
}

// ---- names ----

var (
	badSigns  = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f\x7f]+`)
	devices   = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³]|conin\$|conout\$) *(\..*)?$`) // whatever follows the first dot does not count
	wideSpace = regexp.MustCompile(`\s+`)
)

// cleanName makes a name that Windows accepts for a folder, whatever it was made of. Empty when nothing is left.
func cleanName(s string) string {
	s = strings.Map(func(c rune) rune {
		if c == unicode.ReplacementChar || (unicode.Is(unicode.Cf, c) && c != '\u200c') { // signs nobody sees, except the one Persian needs
			return -1
		}
		return c
	}, s)
	s = badSigns.ReplaceAllString(s, " ")
	s = strings.TrimSpace(wideSpace.ReplaceAllString(s, " "))
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60])
	}
	s = strings.Trim(s, " .\u200c")
	if devices.MatchString(s) {
		s = "_" + s
	}
	return s
}

// freeName finds a name nobody uses: "a.txt", "a (2).txt" and so on.
func freeName(p string, dir bool, taken func(string) bool) string {
	if !taken(p) {
		return p
	}
	base, ext := p, ""
	if !dir {
		ext = extOf(p)
		base = strings.TrimSuffix(p, ext)
	}
	for i := 2; ; i++ {
		if q := fmt.Sprintf("%s (%d)%s", base, i, ext); !taken(q) {
			return q
		}
	}
}

// extOf is the ending of a file name, with both parts of ".tar.gz"; a name like ".env" has none.
func extOf(p string) string {
	b := filepath.Base(p)
	x := filepath.Ext(b)
	if x == b || len(x) > 12 || strings.Contains(x, " ") {
		return ""
	}
	if y := filepath.Ext(strings.TrimSuffix(b, x)); strings.EqualFold(y, ".tar") {
		x = y + x
	}
	return x
}

// ---- where files may be moved ----

// placeError tells the window why a folder cannot be used; the window knows the words for it.
type placeError string

func (p placeError) Error() string { return "place:" + string(p) }

// movable says whether the user's files in this folder may be moved about.
func (e *Engine) movable(p string) error {
	switch {
	case !filepath.IsAbs(p) || !isDir(p):
		return placeError("missing")
	case strings.HasPrefix(p, `\\`):
		return placeError("network")
	case e.excluded(p):
		return placeError("excluded")
	}
	real := realPath(p)
	if real == "" {
		return placeError("missing")
	}
	for _, q := range []string{p, real} {
		for _, k := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData", "APPDATA", "LOCALAPPDATA"} {
			if v := env(k); v != "" && (within(q, v) || within(v, q)) { // inside it, or so far up that it lies in there
				return placeError("system")
			}
		}
		for _, k := range []string{"USERPROFILE", "PUBLIC"} {
			if v := env(k); v != "" && within(v, q) {
				return placeError("system")
			}
		}
		if within(q, e.dir) {
			return placeError("system")
		}
		for _, n := range strings.FieldsFunc(strings.ToLower(q), func(c rune) bool { return c == '/' || c == '\\' }) {
			if insides[n] {
				return placeError("system")
			}
		}
	}
	if inProject(real) {
		return placeError("project")
	}
	return nil
}

// insides are folders whose content belongs to a program, wherever they are.
var insides = map[string]bool{"$recycle.bin": true, "system volume information": true, "windowsapps": true, "node_modules": true, "site-packages": true, ".git": true, ".svn": true, ".hg": true}

// inProject: the folder is a project or a part of one. The user's own folders and the top of a drive never count as
// one, whatever has been put down there.
func inProject(p string) bool {
	for d := filepath.Clean(p); !protected(d); d = filepath.Dir(d) {
		for n := range projectFiles {
			if exists(filepath.Join(d, n)) {
				return true
			}
		}
	}
	return false
}

// Signs of a project or a program: its files only work together, so such a folder is moved as a whole or not at all.
var (
	projectFiles = map[string]bool{".git": true, ".svn": true, ".hg": true, "package.json": true, "go.mod": true, "cargo.toml": true, "pyproject.toml": true, "composer.json": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "pubspec.yaml": true, "cmakelists.txt": true, "pyvenv.cfg": true, "gemfile": true, "artisan": true, "wp-config.php": true}
	projectKinds = regexp.MustCompile(`(?i)\.(sln|csproj|vcxproj|xcodeproj|uproject|lrcat|aep|prproj|drp|flp|als|cpr|ptx|rpp|blend1)$`)
	packages     = regexp.MustCompile(`(?i)\.(app|bundle|framework|photoslibrary|aplibrary|lrlibrary|lrdata|imovielibrary|tvlibrary|fcpbundle|logicx|band|rtfd|xcodeproj|pages|numbers|key)$|^(video_ts|bdmv|avchd)$`)
	leftovers    = map[string]bool{"desktop.ini": true, "thumbs.db": true, "ehthumbs.db": true, "ehthumbs_vista.db": true, ".ds_store": true}
)

// standsTogether: the folder with this content is a project, a program or a package. dlls says how many libraries
// beside a program make it one.
func standsTogether(dir string, list []entry, dlls int) bool {
	if packages.MatchString(filepath.Base(dir)) {
		return true
	}
	exe, dll := 0, 0
	for _, x := range list {
		n := strings.ToLower(x.name)
		if projectFiles[n] || projectKinds.MatchString(n) {
			return true
		}
		if !x.dir && strings.HasSuffix(n, ".exe") {
			exe++
		} else if !x.dir && strings.HasSuffix(n, ".dll") {
			dll++
		}
	}
	return exe > 0 && dll >= dlls
}

func volumeOf(p string) string {
	if r := realPath(p); r != "" {
		p = r
	}
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.VolumeName(p))
	}
	return testVolume(p)
}

// testVolume is changed by the tests only, to play two drives.
var testVolume = func(string) string { return "" }

func freeOn(p string) int64 {
	v := strings.ToLower(filepath.VolumeName(p))
	for _, d := range drives() {
		if strings.EqualFold(d.Letter, v) || runtime.GOOS != "windows" {
			return d.Free
		}
	}
	return -1
}
