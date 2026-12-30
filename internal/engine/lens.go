package engine

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// dirTotal is what a folder holds with everything below it.
type dirTotal struct {
	bytes, count int64
	denied       bool
}

// tree keeps the totals of every folder of one map. Files are read again when a folder is opened.
type tree struct {
	mu   sync.RWMutex
	root string
	dirs map[string]*dirTotal
}

func key(p string) string {
	if anyCase {
		return strings.ToLower(p)
	}
	return p
}

// LensItem is one bubble.
type LensItem struct {
	Name      string `json:"name"`
	Path      string `json:"path"`
	Bytes     int64  `json:"bytes"`
	Dir       bool   `json:"dir"`
	Count     int64  `json:"count"`
	MTime     int64  `json:"mtime"`
	Protected bool   `json:"protected,omitempty"`
	Denied    bool   `json:"denied,omitempty"`
}

// LensNode is one opened folder.
type LensNode struct {
	Path  string     `json:"path"`
	Bytes int64      `json:"bytes"`
	Count int64      `json:"count"`
	Items []LensItem `json:"items"`
}

func (e *Engine) scanLens(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	root := filepath.Clean(a.Path)
	if !filepath.IsAbs(root) || !isDir(root) {
		return nil, errors.New("choose a drive")
	}
	used := usedSpace(root)
	t, err := fastTree(ctx, r, root) // reads the table of contents of the drive at once, when Windows lets us
	if err != nil {
		if !errors.Is(err, errSlowWay) {
			e.Note("fast map of " + root + ": " + err.Error())
		}
		t = walkTree(ctx, r, root, used)
	}
	if ctx.Err() != nil {
		return nil, nil
	}
	e.keep(ctx, func() { e.tree = t })
	d := t.dirs[key(root)]
	if d == nil {
		d = &dirTotal{}
	}
	return map[string]any{"path": root, "bytes": d.bytes, "count": d.count}, nil
}

var errSlowWay = errors.New("walk instead")

func walkTree(ctx context.Context, r *reporter, root string, used int64) *tree {
	t := &tree{root: root, dirs: map[string]*dirTotal{}}
	win := env("SystemRoot")
	links := map[uint64]bool{} // Windows shows many of its files in two places, they count once
	var mu sync.Mutex
	workers := 8
	walkDirs(ctx, []string{root}, workers, func(dir string, list []entry, err error) []string {
		d := &dirTotal{denied: err != nil}
		var more []string
		shared := win != "" && within(dir, win)
		if shared {
			mu.Lock()
		}
		for _, x := range list {
			if x.dir {
				if !x.link && !x.cloud {
					more = append(more, x.path)
				}
				continue
			}
			d.count++
			if shared && x.id != 0 {
				if links[x.id] {
					continue
				}
				links[x.id] = true
			}
			d.bytes += x.size
		}
		if !shared {
			mu.Lock()
		}
		t.dirs[key(dir)] = d
		mu.Unlock()
		n := r.bytes.Add(d.bytes)
		r.count.Add(d.count)
		r.path.Store(dir)
		if used > 0 {
			r.at(min(0.99, float64(n)/float64(used)))
		}
		return more
	})
	t.total()
	return t
}

// total adds every folder to the one above it. A longer path is always deeper than the folder it lies in.
func (t *tree) total() {
	keys := make([]string, 0, len(t.dirs))
	for k := range t.dirs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, k int) bool { return len(keys[i]) > len(keys[k]) })
	root := key(t.root)
	for _, k := range keys {
		if k == root {
			continue
		}
		if up := t.dirs[filepath.Dir(k)]; up != nil {
			d := t.dirs[k]
			up.bytes += d.bytes
			up.count += d.count
		}
	}
}

// gone takes a removed file or folder out of all the folders it was in.
func (t *tree) gone(p string, bytes, count int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if d := t.dirs[key(p)]; d != nil {
		bytes, count = d.bytes, d.count
		for k := range t.dirs {
			if within(k, key(p)) {
				delete(t.dirs, k)
			}
		}
	}
	for q := filepath.Dir(p); ; q = filepath.Dir(q) {
		if d := t.dirs[key(q)]; d != nil {
			d.bytes = max(0, d.bytes-bytes)
			d.count = max(0, d.count-count)
		}
		if samePath(q, t.root) || q == filepath.Dir(q) {
			return
		}
	}
}

func (e *Engine) lensOpen(path string) (any, error) {
	e.mu.Lock()
	t := e.tree
	e.mu.Unlock()
	path = filepath.Clean(path)
	if t == nil || !within(path, t.root) {
		return nil, errors.New("scan this drive first")
	}
	list, err := readDir(path)
	if err != nil {
		return nil, err
	}
	n := LensNode{Path: path, Items: []LensItem{}}
	until := time.Now().Add(2 * time.Second)
	for _, x := range list {
		if x.link && x.sys {
			continue
		}
		it := LensItem{Name: x.name, Path: x.path, Dir: x.dir && !x.link, MTime: x.mtime.Unix(), Bytes: x.size, Count: 1}
		it.Protected = x.link || protected(x.path) || e.touchesExcluded(x.path)
		if it.Dir {
			t.mu.RLock()
			d := t.dirs[key(x.path)]
			if d != nil {
				it.Bytes, it.Count, it.Denied = d.bytes, d.count, d.denied
			}
			t.mu.RUnlock()
			if d == nil && !x.cloud { // it came after the scan
				ctx, cancel := context.WithDeadline(context.Background(), until)
				it.Bytes, it.Count = treeSize(ctx, x.path)
				cancel()
			}
		}
		n.Bytes += it.Bytes
		n.Items = append(n.Items, it)
	}
	n.Count = int64(len(n.Items))
	sort.SliceStable(n.Items, func(i, k int) bool { return n.Items[i].Bytes > n.Items[k].Bytes })
	return n, nil
}

func (e *Engine) runLens(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	t := e.tree
	e.mu.Unlock()
	if t == nil {
		return nil, errors.New("scan this drive first")
	}
	ok := func(p string) bool {
		p = filepath.Clean(p)
		return within(p, t.root) && !samePath(p, t.root) && !protected(p) && !e.touchesExcluded(p) && !isLink(p)
	}
	return e.trash(ctx, r, a.Trash, ok, t.gone), nil
}

func isLink(p string) bool {
	list, err := readDir(filepath.Dir(p))
	if err != nil {
		return true
	}
	for _, x := range list {
		if samePath(x.path, p) {
			return x.link
		}
	}
	return true
}

// ---- cloud folders -----------------------------------------------------------------------------------

// CloudAccount is one cloud folder on this PC.
type CloudAccount struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Path  string    `json:"path"`
	Local int64     `json:"local"`
	Count int64     `json:"count"`
	Files []FileRef `json:"files"`
}

// Cloud is the result of looking through them.
type Cloud struct {
	Bytes    int64          `json:"bytes"`
	Accounts []CloudAccount `json:"accounts"`
}

type cloudFile struct{ bytes int64 }

func (e *Engine) scanCloud(ctx context.Context, r *reporter, _ jobArgs) (any, error) {
	res := Cloud{Accounts: []CloudAccount{}}
	files := map[string]cloudFile{}
	roots := syncRoots()
	for i, a := range roots {
		var mu sync.Mutex
		a.Files = []FileRef{}
		if e.excluded(a.Path) {
			continue
		}
		walk(ctx, []string{a.Path}, 4, func(x entry) bool {
			if x.dir { // the parts of a project or of a photo library only work together
				whole := closedPackages && (noDups[strings.ToLower(x.name)] || packages.MatchString(x.name))
				return !whole && !e.excluded(x.path)
			}
			// what is online only already, what the user pinned, and tiny files are left alone
			if x.link || x.cloud || x.pin || x.sys || x.size < 64<<10 {
				return false
			}
			mu.Lock()
			a.Local += x.size
			a.Count++
			a.Files = append(a.Files, FileRef{Path: x.path, Bytes: x.size, MTime: x.mtime.Unix()})
			mu.Unlock()
			r.on(x.path)
			r.bytes.Add(x.size)
			return false
		}, nil)
		if ctx.Err() != nil {
			return nil, nil
		}
		sort.Slice(a.Files, func(i, k int) bool { return a.Files[i].Bytes > a.Files[k].Bytes })
		if len(a.Files) > 3000 {
			a.Files = a.Files[:3000]
		}
		for _, f := range a.Files {
			files[f.Path] = cloudFile{f.Bytes}
		}
		res.Bytes += a.Local
		res.Accounts = append(res.Accounts, a)
		r.at(float64(i+1) / float64(len(roots)))
	}
	e.keep(ctx, func() { e.cloud = files })
	return res, nil
}

// runCloud asks the cloud program to keep the chosen files online only. The program does it by itself and only for
// files that are safely uploaded; what it has not finished in time is reported as skipped, not as freed.
func (e *Engine) runCloud(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	known := e.cloud
	e.mu.Unlock()
	done := []string{}
	open := map[string]int64{}
	for i, p := range a.Online {
		if ctx.Err() != nil {
			break
		}
		f, ok := known[p]
		r.on(p)
		if !ok || e.excluded(p) {
			r.end(p, errUnknown)
			continue
		}
		r.begin(p)
		if err := setOnlineOnly(p); err != nil {
			r.end(p, err)
			continue
		}
		open[p] = f.bytes
		r.at(0.5 * float64(i+1) / float64(len(a.Online)))
	}
	total := len(open)
	for wait := 0; len(open) > 0 && wait < 60 && ctx.Err() == nil; wait++ {
		for p, b := range open {
			if isOnlineOnly(p) {
				delete(open, p)
				done = append(done, p)
				r.bytes.Add(b)
				r.count.Add(1)
				r.end(p, nil)
				wait = 0
			}
		}
		r.at(0.5 + 0.5*float64(total-len(open))/float64(max(total, 1)))
		if len(open) > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(500 * time.Millisecond):
			}
		}
	}
	r.skipped.Add(int64(len(open)))
	return r.outcome(done), nil
}
