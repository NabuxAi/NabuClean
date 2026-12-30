package engine

import (
	"context"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// tempEntry is one file or folder directly in a temp folder, judged as a whole.
type tempEntry struct {
	entry
	bytes  int64
	count  int64
	newest time.Time
	git    bool // holds a project under version control: never touched
	busy   bool // a program runs from here: never touched
	own    bool // may be somebody's own work: shown by itself, never chosen beforehand
	runs   []string
}

var (
	// ownWork: files of this kind in a temp folder may be somebody's only copy.
	ownWork = regexp.MustCompile(`(?i)\.(mp4|mov|mkv|avi|webm|trec|camrec|wav|psd|psb|ai|indd|blend|c4d|aep|prproj|drp|docx?|xlsx?|pptx?|accdb|skp|dwg|sql|bak)$`)
	// packed: an archive that lies openly in the temp folder was perhaps made there by hand.
	packed = regexp.MustCompile(`(?i)\.(zip|7z|rar|tar|t?gz|xz)$`)
	// project: a folder with one of these at its top is source code.
	project  = regexp.MustCompile(`(?i)^(package\.json|composer\.json|go\.mod|cargo\.toml|pyproject\.toml|pubspec\.yaml|(docker-)?compose\.ya?ml|wp-config\.php|.*\.(sln|uproject|xcodeproj))$`)
	runnable = regexp.MustCompile(`(?i)\.(exe|dll|pyd|node|ocx)$`)
)

func (t tempEntry) free(age time.Duration) bool {
	return !t.git && !t.busy && clock().Sub(t.newest) > age
}
func (t tempEntry) apart() bool { return t.bytes >= bigTemp || t.own }

// kind is the ending of a small file that may be somebody's own. Some programs leave dozens of them, and they share a line.
func (t tempEntry) kind() string {
	if !t.own || t.dir || t.bytes >= bigTemp {
		return ""
	}
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(t.name), "."))
}

// tempEntries looks into every entry of a temp folder. A folder goes only as a whole: when a single file in it is
// recent, some program still works with it.
func tempEntries(ctx context.Context, s spot) []tempEntry {
	list, err := readDir(s.dir)
	if err != nil {
		return nil
	}
	var out []tempEntry
	var mu sync.Mutex
	var wg sync.WaitGroup
	gate := make(chan struct{}, 6)
	for _, x := range list {
		if s.not != nil && s.not.MatchString(x.name) {
			continue
		}
		if (s.only != "" && x.name != s.only) || (s.kind != "" && (x.dir || !strings.HasSuffix(strings.ToLower(x.name), "."+s.kind))) {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		wg.Add(1)
		gate <- struct{}{}
		go func() {
			defer func() { <-gate; wg.Done() }()
			t := tempEntry{entry: x, newest: x.fresh(), bytes: x.size, count: 1, own: !x.dir && (ownWork.MatchString(x.name) || (packed.MatchString(x.name) && x.size > 64<<10))}
			if x.dir && !x.link {
				t.count = 0
				t.look(ctx, x.path, 0)
			} else if runnable.MatchString(x.name) {
				t.runs = append(t.runs, x.path)
			}
			t.busy = t.busy || x.live
			if t.free(s.age) {
				t.busy = usedInside(x.path)
				for _, p := range t.runs {
					if running(p) {
						t.busy = true
						break
					}
				}
			}
			t.runs = nil
			mu.Lock()
			out = append(out, t)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

func (t *tempEntry) look(ctx context.Context, dir string, depth int) {
	list, err := readDir(dir)
	if err != nil {
		t.newest = clock() // cannot be judged, so it stays
		return
	}
	for _, x := range list {
		if ctx.Err() != nil {
			return
		}
		if strings.EqualFold(x.name, ".git") {
			t.git = true
		}
		if f := x.fresh(); f.After(t.newest) {
			t.newest = f
		}
		if !t.own {
			mine := !x.dir && x.size > 64<<10 && (ownWork.MatchString(x.name) || (depth == 0 && packed.MatchString(x.name) && !strings.HasSuffix(strings.ToLower(t.name), ".tmp")))
			t.own = mine || (depth < 2 && project.MatchString(x.name))
		}
		if !x.dir && runnable.MatchString(x.name) {
			t.runs = append(t.runs, x.path)
		}
		if x.dir && !x.link && depth < 200 {
			t.look(ctx, x.path, depth+1)
			continue
		}
		t.busy = t.busy || x.live
		t.bytes += x.size
		t.count++
	}
}

func (s spot) keeps(x entry) bool {
	if s.age > 0 && !x.dir && clock().Sub(x.fresh()) < s.age {
		return true
	}
	if s.mask != nil && (x.dir || !s.mask.MatchString(x.name)) {
		return true
	}
	for _, k := range s.keep {
		if strings.EqualFold(x.name, k) && samePath(filepath.Dir(x.path), s.dir) {
			return true
		}
	}
	return false
}

func (s spot) measure(ctx context.Context, seen func(string)) (bytes, count int64) {
	if s.file {
		if list, err := readDir(filepath.Dir(s.dir)); err == nil {
			for _, x := range list {
				if samePath(x.path, s.dir) {
					return x.size, 1
				}
			}
		}
		return 0, 0
	}
	var mu sync.Mutex
	walk(ctx, []string{s.dir}, 4, func(x entry) bool {
		if s.keeps(x) {
			return false
		}
		if !x.dir {
			mu.Lock()
			bytes += x.size
			count++
			if count%200 == 1 {
				seen(x.path)
			}
			mu.Unlock()
		}
		return true
	}, nil)
	return bytes, count
}

func (e *Engine) scanCleanup(ctx context.Context, r *reporter, _ jobArgs) (any, error) {
	rules := e.rules()
	bins := recycleBins()
	total := float64(len(rules) + 1)
	var done float64
	var mu sync.Mutex
	var extra []*rule
	var wg sync.WaitGroup
	gate := make(chan struct{}, 4)
	for _, u := range rules {
		if gate <- struct{}{}; ctx.Err() != nil {
			break
		}
		wg.Add(1)
		go func() {
			end := lap("cleanup " + u.ID)
			defer func() {
				<-gate
				end()
				mu.Lock()
				done++
				r.at(done / total)
				mu.Unlock()
				wg.Done()
			}()
			for _, s := range u.spots {
				if ctx.Err() != nil {
					return
				}
				r.on(s.dir)
				if s.temp {
					list := tempEntries(ctx, s)
					alike := map[string]int{}
					for _, t := range list {
						if k := t.kind(); k != "" && t.free(s.age) && !e.excluded(t.path) {
							alike[k]++
						}
					}
					lines := map[string]*rule{}
					for _, t := range list {
						if !t.free(s.age) || e.excluded(t.path) {
							continue
						}
						if t.apart() {
							note := "big"
							if t.own {
								note = "own"
							}
							s2 := s
							if k := t.kind(); alike[k] > 1 {
								if q := lines[k]; q != nil {
									q.Bytes += t.bytes
									q.bytes += t.bytes
									q.Count += t.count
									continue
								}
								s2.kind = k
								lines[k] = &rule{group: "system", bytes: t.bytes, spots: []spot{s2}, Item: Item{ID: "tmp:" + filepath.Join(s.dir, "*."+k), Kind: k, Bytes: t.bytes, Count: t.count, Note: note, Path: s.dir, Admin: u.Admin, Locked: u.Locked}}
								continue
							}
							s2.only = t.name
							q := &rule{group: "system", bytes: t.bytes, spots: []spot{s2}, Item: Item{ID: "tmp:" + t.path, Name: t.name, Bytes: t.bytes, Count: t.count, Note: note, Path: t.path, Admin: u.Admin, Locked: u.Locked}}
							mu.Lock()
							extra = append(extra, q)
							mu.Unlock()
							continue
						}
						u.Bytes += t.bytes
						u.Count += t.count
						r.on(t.path)
					}
					mu.Lock()
					for _, q := range lines {
						extra = append(extra, q)
					}
					mu.Unlock()
					continue
				}
				b, n := s.measure(ctx, r.on)
				u.Bytes += b
				u.Count += n
			}
			u.bytes = u.Bytes
			r.bytes.Add(u.Bytes)
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, nil
	}
	rules = append(rules, extra...)
	for _, b := range bins(ctx, 10*time.Second) {
		if b.bytes > 0 || b.count > 0 {
			q := &rule{group: "bins", bytes: b.bytes, Item: Item{ID: "bin:" + b.letter, Drive: b.name(), Bytes: b.bytes, Count: b.count, Note: "bin"}}
			q.run = func(context.Context) error { return emptyBin(b.letter) }
			rules = append(rules, q)
		}
	}
	res := Cleanup{Groups: []Group{}}
	kept := map[string]*rule{}
	for _, id := range []string{"system", "browser", "apps", "dev", "bins"} {
		g := Group{ID: id, Items: []Item{}}
		for _, u := range rules {
			if u.group != id || (u.Bytes == 0 && u.Count == 0) {
				continue
			}
			kept[u.ID] = u
			g.Items = append(g.Items, u.Item)
			res.Bytes += u.Bytes
			res.Count += u.Count
			if u.Selected && !u.Locked {
				res.Recommended += u.Bytes
			}
		}
		sort.SliceStable(g.Items, func(a, b int) bool { return g.Items[a].Bytes > g.Items[b].Bytes })
		res.Groups = append(res.Groups, g)
	}
	e.keep(ctx, func() { e.junk = kept })
	return res, nil
}

func (e *Engine) runCleanup(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	known := e.junk
	e.mu.Unlock()
	var todo []*rule
	var total int64
	for _, id := range a.Items {
		if u := known[id]; u != nil && !u.Locked {
			todo = append(todo, u)
			total += u.bytes
		} else {
			r.end(id, context.Canceled)
		}
	}
	if total == 0 {
		total = 1
	}
	var before int64
	for _, u := range todo {
		if ctx.Err() != nil {
			break
		}
		r.begin(u.ID)
		start := r.bytes.Load()
		size := max(u.bytes, 1)
		gone := func(x entry) {
			r.bytes.Add(x.size)
			r.count.Add(1)
			n := r.bytes.Load() - start
			r.part(float64(n) / float64(size))
			r.at((float64(before) + float64(min(n, size))) / float64(total))
			r.on(x.path)
		}
		skipped := func(p string) { r.skipped.Add(1) }
		var err error
		if u.run != nil {
			if err = u.run(ctx); err == nil {
				r.bytes.Add(u.bytes)
				r.count.Add(max(u.Count, 1))
			}
		} else {
			for _, s := range u.spots {
				if e.excluded(s.dir) {
					continue
				}
				e.wipeSpot(ctx, s, gone, skipped)
			}
		}
		before += u.bytes
		r.at(float64(before) / float64(total))
		r.end(u.ID, err)
	}
	ids := []string{}
	for _, u := range todo {
		ids = append(ids, u.ID)
	}
	return r.outcome(ids), nil
}

func (e *Engine) wipeSpot(ctx context.Context, s spot, gone func(entry), skipped func(string)) {
	top := s.dir
	if s.file {
		top = filepath.Dir(s.dir)
	}
	if s.file || s.temp { // the folder above stays, so it is held here
		release, err := holdDir(top, true)
		if err != nil {
			return
		}
		defer release()
		if !rootOK(top) {
			skipped(top)
			return
		}
	}
	switch {
	case s.file:
		list, err := readDir(top)
		if err != nil {
			return
		}
		for _, x := range list {
			if samePath(x.path, s.dir) && !x.dir {
				if remove(x.path) == nil {
					gone(x)
				} else {
					skipped(x.path)
				}
			}
		}
	case s.temp:
		for _, t := range tempEntries(ctx, s) { // judged again: things may have changed since the scan
			if ctx.Err() != nil {
				return
			}
			if !t.free(s.age) || e.excluded(t.path) || (s.only == "" && t.apart() && (s.kind == "" || t.kind() != s.kind)) {
				continue
			}
			if t.dir && !t.link {
				wipe(ctx, t.path, true, false, func(x entry) bool { return e.excluded(x.path) }, gone, skipped)
			} else if remove(t.path) == nil {
				gone(t.entry)
			} else {
				skipped(t.path)
			}
		}
	default:
		wipe(ctx, s.dir, s.self, true, func(x entry) bool { return s.keeps(x) || e.excluded(x.path) }, gone, skipped)
	}
}
