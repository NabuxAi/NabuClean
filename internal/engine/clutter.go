package engine

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// FileRef points at one of the user's own files.
type FileRef struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes,omitempty"`
	MTime int64  `json:"mtime"`
}

// DupSet is a set of files with exactly the same content.
type DupSet struct {
	ID    string    `json:"id"`
	Size  int64     `json:"size"`
	Files []FileRef `json:"files"`
}

// Clutter is the result of a look through the user's own folders.
type Clutter struct {
	Bytes     int64     `json:"bytes"`
	DupCount  int       `json:"dupCount"`
	Dups      []DupSet  `json:"dups"`
	Large     []FileRef `json:"large"`
	Downloads []FileRef `json:"downloads"`
	Roots     []string  `json:"roots"`
}

type clutterIndex struct {
	allowed map[string]bool
	sets    []DupSet
	hashes  map[string][32]byte
}

const (
	dupMin   = 64 << 10
	largeMin = 100 << 20
	hugeMin  = 1 << 30
)

// Folders where equal files are normal and belong to programs.
var noDups = map[string]bool{"node_modules": true, ".git": true, ".svn": true, ".hg": true, "venv": true, ".venv": true, "site-packages": true, "__pycache__": true, ".gradle": true, ".next": true, "target": true, "vendor": true, "appdata": true, "$recycle.bin": true, "system volume information": true}

var installers = regexp.MustCompile(`(?i)\.(exe|msi|msix|msixbundle|appx|appxbundle|zip|rar|7z|iso|img|dmg|pkg|apk|cab|tar|gz|tgz|xz|torrent)$`)

func (e *Engine) clutterRoots(extra []string) []string {
	var l []string
	add := func(p string) {
		if p == "" || !isDir(p) || e.excluded(p) {
			return
		}
		for _, q := range l {
			if within(p, q) {
				return
			}
		}
		keep := l[:0]
		for _, q := range l {
			if !within(q, p) {
				keep = append(keep, q)
			}
		}
		l = append(keep, p)
	}
	for _, p := range userFolders() {
		add(p)
	}
	for _, p := range extra {
		add(filepath.Clean(p))
	}
	return l
}

func (e *Engine) scanClutter(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	extra := append([]string(nil), e.settings.Roots...)
	e.mu.Unlock()
	roots := e.clutterRoots(extra)
	res := Clutter{Dups: []DupSet{}, Large: []FileRef{}, Downloads: []FileRef{}, Roots: roots}
	downloads := downloadsFolder()

	type file struct {
		entry
		dups bool
	}
	var mu sync.Mutex
	bySize := map[int64][]file{}
	var large, down []file
	now := clock()
	var seen int64
	walk(ctx, roots, 6, func(x entry) bool {
		if x.dir {
			return !x.link && !x.sys && !noDups[strings.ToLower(x.name)] && !e.excluded(x.path)
		}
		if x.link || x.cloud || x.sys {
			return false
		}
		mu.Lock()
		defer mu.Unlock()
		seen++
		if seen%60 == 1 {
			r.on(x.path)
			r.at(0.35 * float64(seen) / float64(seen+20000))
		}
		f := file{entry: x}
		if x.size >= dupMin {
			bySize[x.size] = append(bySize[x.size], f)
		}
		age := now.Sub(x.mtime)
		if x.size >= hugeMin || (x.size >= largeMin && age > 90*day) {
			large = append(large, f)
		}
		if downloads != "" && within(x.path, downloads) && age > 14*day && installers.MatchString(x.name) {
			down = append(down, f)
		}
		return false
	}, nil)
	if ctx.Err() != nil {
		return nil, nil
	}
	r.at(0.35)

	// same size -> same beginning and end -> same content
	type group struct {
		size  int64
		files []file
	}
	var groups []group
	var work, did int64
	for s, l := range bySize {
		if len(l) > 1 {
			groups = append(groups, group{s, l})
			work += int64(len(l)) * min(s, 256<<10)
		}
	}
	sort.Slice(groups, func(i, k int) bool { return groups[i].size > groups[k].size })
	idx := &clutterIndex{allowed: map[string]bool{}, hashes: map[string][32]byte{}}
	var second []group
	for _, g := range groups {
		if ctx.Err() != nil {
			return nil, nil
		}
		by := map[[32]byte][]file{}
		ids := map[string]bool{}
		for _, f := range g.files {
			r.on(f.path)
			h, id, err := sample(f.path, f.size)
			did += min(g.size, 256<<10)
			r.at(0.35 + 0.25*float64(did)/float64(work+1))
			if err != nil || (id != "" && ids[id]) { // a hard link to the same data frees nothing
				continue
			}
			ids[id] = true
			by[h] = append(by[h], f)
		}
		for _, l := range by {
			if len(l) > 1 {
				second = append(second, group{g.size, l})
			}
		}
	}
	work, did = 0, 0
	for _, g := range second {
		work += int64(len(g.files)) * g.size
	}
	sort.Slice(second, func(i, k int) bool { return second[i].size > second[k].size })
	for _, g := range second {
		by := map[[32]byte][]file{}
		for _, f := range g.files {
			if ctx.Err() != nil {
				return nil, nil
			}
			r.on(f.path)
			h, err := content(ctx, f.path, func(n int64) { did += n; r.at(0.6 + 0.4*float64(did)/float64(work+1)) })
			if err != nil {
				continue
			}
			idx.hashes[f.path] = h
			by[h] = append(by[h], f)
		}
		for h, l := range by {
			if len(l) < 2 {
				continue
			}
			// the oldest copy outside the downloads folder stands first: that is the one to keep
			sort.Slice(l, func(i, k int) bool {
				di, dk := downloads != "" && within(l[i].path, downloads), downloads != "" && within(l[k].path, downloads)
				if di != dk {
					return dk
				}
				if !l[i].mtime.Equal(l[k].mtime) {
					return l[i].mtime.Before(l[k].mtime)
				}
				return len(l[i].path) < len(l[k].path)
			})
			d := DupSet{ID: hexID(h), Size: g.size}
			for _, f := range l {
				d.Files = append(d.Files, FileRef{Path: f.path, MTime: f.mtime.Unix()})
				idx.allowed[f.path] = true
			}
			res.Dups = append(res.Dups, d)
			res.DupCount += len(l) - 1
		}
	}
	sort.Slice(res.Dups, func(i, k int) bool {
		a, b := res.Dups[i], res.Dups[k]
		return a.Size*int64(len(a.Files)-1) > b.Size*int64(len(b.Files)-1)
	})
	if len(res.Dups) > 4000 {
		res.Dups = res.Dups[:4000]
	}
	idx.sets = res.Dups
	union := map[string]int64{}
	for _, d := range res.Dups {
		for _, f := range d.Files[1:] {
			union[f.Path] = d.Size
		}
	}
	list := func(l []file, n int) []FileRef {
		sort.Slice(l, func(i, k int) bool { return l[i].size > l[k].size })
		if len(l) > n {
			l = l[:n]
		}
		out := []FileRef{}
		for _, f := range l {
			out = append(out, FileRef{Path: f.path, Bytes: f.size, MTime: f.mtime.Unix()})
			idx.allowed[f.path] = true
			union[f.path] = f.size
		}
		return out
	}
	res.Large, res.Downloads = list(large, 1000), list(down, 2000)
	for _, b := range union {
		res.Bytes += b
	}
	e.mu.Lock()
	e.clutter = idx
	e.mu.Unlock()
	return res, nil
}

func hexID(h [32]byte) string {
	const d = "0123456789abcdef"
	b := make([]byte, 0, 16)
	for _, x := range h[:8] {
		b = append(b, d[x>>4], d[x&15])
	}
	return string(b)
}

// sample hashes the first and last 128 KB and returns an id of the data on disk, to recognise hard links.
func sample(path string, size int64) (h [32]byte, id string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return h, "", err
	}
	defer f.Close()
	id = fileID(f)
	s := sha256.New()
	const part = 128 << 10
	if _, err = io.CopyN(s, f, min(size, part)); err != nil && !errors.Is(err, io.EOF) {
		return h, id, err
	}
	if size > part {
		if _, err = f.Seek(-min(part, size-part), io.SeekEnd); err != nil {
			return h, id, err
		}
		if _, err = io.CopyN(s, f, part); err != nil && !errors.Is(err, io.EOF) {
			return h, id, err
		}
	}
	s.Sum(h[:0])
	return h, id, nil
}

func content(ctx context.Context, path string, step func(int64)) (h [32]byte, err error) {
	f, err := os.Open(path)
	if err != nil {
		return h, err
	}
	defer f.Close()
	s := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if ctx.Err() != nil {
			return h, ctx.Err()
		}
		n, err := f.Read(buf)
		s.Write(buf[:n])
		step(int64(n))
		if err == io.EOF {
			break
		}
		if err != nil {
			return h, err
		}
	}
	s.Sum(h[:0])
	return h, nil
}

// runClutter moves the chosen files to the Recycle Bin. Only files from the last scan are accepted, and from every
// set of equal files at least one stays, compared again right before.
func (e *Engine) runClutter(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	idx := e.clutter
	e.mu.Unlock()
	if idx == nil {
		return nil, errors.New("scan first")
	}
	want := map[string]bool{}
	for _, p := range a.Trash {
		if idx.allowed[p] && !e.touchesExcluded(p) && !protected(p) {
			want[p] = true
		}
	}
	setOf := map[string]*DupSet{}
	for i := range idx.sets {
		for _, f := range idx.sets[i].Files {
			setOf[f.Path] = &idx.sets[i]
		}
	}
	safe := func(p string) bool {
		d := setOf[p]
		if d == nil {
			return true
		}
		for _, f := range d.Files {
			if f.Path == p || want[f.Path] {
				continue
			}
			in, err := os.Lstat(f.Path)
			if err != nil || in.Size() != d.Size || in.Mode()&os.ModeSymlink != 0 {
				continue
			}
			if in.ModTime().Unix() == f.MTime {
				return true
			}
			if h, err := content(ctx, f.Path, func(int64) {}); err == nil && h == idx.hashes[f.Path] {
				return true
			}
		}
		return false
	}
	return e.trash(ctx, r, a.Trash, func(p string) bool { return want[p] && safe(p) }, nil), nil
}

// trash moves files and folders to the Recycle Bin, one after the other so that every result is known.
func (e *Engine) trash(ctx context.Context, r *reporter, paths []string, ok func(string) bool, gone func(p string, bytes, count int64)) *Outcome {
	done := []string{}
	for i, p := range paths {
		if ctx.Err() != nil {
			break
		}
		r.begin(p)
		r.on(p)
		var err error
		if !ok(p) {
			err = errors.New("not allowed")
		} else {
			b, n := treeSize(ctx, p)
			r.part(0.3)
			if err = recycle(p); err == nil {
				r.bytes.Add(b)
				r.count.Add(n)
				done = append(done, p)
				if gone != nil {
					gone(p, b, n)
				}
			}
		}
		r.end(p, err)
		r.at(float64(i+1) / float64(len(paths)))
	}
	return r.outcome(done)
}

func treeSize(ctx context.Context, p string) (bytes, count int64) {
	in, err := os.Lstat(p)
	if err != nil {
		return 0, 0
	}
	x := toEntry(p, in)
	if !x.dir || x.link {
		return x.size, 1
	}
	var mu sync.Mutex
	walk(ctx, []string{p}, 4, func(x entry) bool {
		if !x.dir {
			mu.Lock()
			bytes += x.size
			count++
			mu.Unlock()
		}
		return true
	}, nil)
	return bytes, max(count, 1)
}

// protected names what must never be deleted as a whole, whatever the window asks for.
func protected(p string) bool {
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) || filepath.Dir(p) == p {
		return true
	}
	win := env("SystemRoot")
	if win != "" && within(p, win) {
		return true
	}
	if runtime.GOOS == "windows" {
		if strings.HasPrefix(p, `\\`) { // network shares have no Recycle Bin
			return true
		}
		if len(filepath.Dir(p)) <= 3 {
			switch strings.ToLower(filepath.Base(p)) {
			case "$recycle.bin", "system volume information", "recovery", "boot", "efi", "bootmgr", "bootnxt", "pagefile.sys", "hiberfil.sys", "swapfile.sys", "dumpstack.log", "dumpstack.log.tmp", "documents and settings", "$sysreset", "$winreagent", "windows", "perflogs", "config.msi":
				return true
			}
		}
	}
	for _, k := range []string{"ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData", "PUBLIC", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		v := env(k)
		if v == "" {
			continue
		}
		if within(v, p) { // the folder itself or one above it
			return true
		}
	}
	if v := env("ProgramFiles"); v != "" {
		for _, n := range []string{"WindowsApps", "Windows Defender", "Common Files", "ModifiableWindowsApps"} {
			if within(p, filepath.Join(v, n)) {
				return true
			}
		}
	}
	if v := env("ProgramData"); v != "" {
		for _, n := range []string{"Microsoft", "Package Cache", "Packages"} {
			if within(p, filepath.Join(v, n)) {
				return true
			}
		}
	}
	for _, f := range userFolders() {
		if samePath(p, f) {
			return true
		}
	}
	return false
}
