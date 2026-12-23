package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Merging: several folders become one. Of files with the same content one stays, two different files with the same
// name both stay, and nothing in the folder that takes the others in is changed.

// MergeFolder is one of the chosen folders with what lies in it.
type MergeFolder struct {
	Path  string `json:"path"`
	Files int64  `json:"files"`
	Bytes int64  `json:"bytes"`
}

// MergeLine is one line of the plan.
type MergeLine struct {
	Path  string `json:"path"`            // where it lies now
	To    string `json:"to"`              // its new place, or the file with the same content that stays
	Bytes int64  `json:"bytes"`           //
	Files int64  `json:"files,omitempty"` // of a folder that moves as a whole
	MTime int64  `json:"mtime,omitempty"`
}

// Merge is the plan, before anything is done.
type Merge struct {
	Into      string        `json:"into"`
	Folders   []MergeFolder `json:"folders"`
	Same      []MergeLine   `json:"same"`
	SameCount int64         `json:"sameCount"`
	SameBytes int64         `json:"sameBytes"`
	Both      []MergeLine   `json:"both"`
	BothCount int64         `json:"bothCount"`
	Moves     []MergeLine   `json:"moves"`
	MoveCount int64         `json:"moveCount"`
	MoveBytes int64         `json:"moveBytes"`
	Left      int64         `json:"left"` // links, files that are only online, folders nobody may read: they stay where they are
	Need      int64         `json:"need"` // room that is needed because files come from another drive
	Room      int64         `json:"room"` // room there is
}

const mergeLines = 3000 // so many lines of a kind go to the window, the biggest first

// piece is one file, or one folder that stays together.
type piece struct {
	entry
	rel   string // place below the chosen folder
	from  int    // which folder
	whole bool
	files int64
	links bool   // a folder with links inside cannot go to another drive
	twin  *piece // the one with the same content that stays
	to    string
	named bool // gets another name, its own is taken
}

func (p *piece) still() bool {
	in, err := os.Lstat(p.path)
	return err == nil && (p.whole || (in.Size() == p.full && in.ModTime().Equal(p.mtime)))
}

// plan is what a scan found out and a run carries out.
type plan struct {
	into   string
	from   []string
	pieces []*piece // of the other folders, in order
	dirs   [][]string
	far    []bool // lies on another drive
}

func (e *Engine) scanMerge(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	roots, err := e.mergeFolders(a.Path, a.Roots)
	if err != nil {
		return nil, err
	}
	m := Merge{Into: roots[0], Same: []MergeLine{}, Both: []MergeLine{}, Moves: []MergeLine{}}
	pl := &plan{into: roots[0], from: roots[1:]}

	// what is there
	var all []*piece
	taken := map[string]bool{} // key of every place in the target; true: a folder others may go into
	dirs := make([][]string, len(roots))
	var mu sync.Mutex
	var seen int64
	for i, root := range roots {
		f := MergeFolder{Path: root}
		below := func(p string) string { s, _ := filepath.Rel(root, p); return s }
		walkDirs(ctx, []string{root}, 6, func(dir string, list []entry, err error) []string {
			if err != nil {
				mu.Lock()
				m.Left++
				mu.Unlock()
				return nil
			}
			if dir != root && (noDups[strings.ToLower(filepath.Base(dir))] || standsTogether(dir, list, 1)) {
				p := &piece{entry: entry{path: dir, name: filepath.Base(dir), dir: true}, rel: below(dir), from: i, whole: true}
				bytes, files, links := inventory(ctx, dir)
				p.full, p.files, p.links = bytes, files, links
				mu.Lock()
				all = append(all, p)
				f.Files += files
				f.Bytes += bytes
				mu.Unlock()
				return nil
			}
			var more []string
			mu.Lock()
			defer mu.Unlock()
			if dir != root {
				dirs[i] = append(dirs[i], below(dir))
			}
			for _, x := range list {
				if x.link || (!x.dir && x.cloud) || (x.dir && x.cloud) || e.excluded(x.path) {
					if i > 0 {
						m.Left++
					} else {
						taken[key(below(x.path))] = false
					}
					continue
				}
				if x.dir {
					more = append(more, x.path)
					continue
				}
				if leftovers[strings.ToLower(x.name)] {
					continue
				}
				all = append(all, &piece{entry: x, rel: below(x.path), from: i})
				f.Files++
				f.Bytes += x.full
				if seen++; seen%50 == 1 {
					r.on(x.path)
					r.at(0.3 * float64(seen) / float64(seen+15000))
				}
			}
			return more
		})
		if ctx.Err() != nil {
			return nil, nil
		}
		m.Folders = append(m.Folders, f)
	}
	r.at(0.3)
	sort.Slice(all, func(i, k int) bool {
		if all[i].from != all[k].from {
			return all[i].from < all[k].from
		}
		return all[i].rel < all[k].rel
	})
	twins(ctx, r, all)
	if ctx.Err() != nil {
		return nil, nil
	}

	// who goes where
	for _, d := range dirs[0] {
		taken[key(d)] = true
	}
	for _, p := range all {
		if p.from == 0 {
			taken[key(p.rel)] = false
		}
	}
	busy := func(rel string) bool { _, ok := taken[key(rel)]; return ok }
	home := volumeOf(roots[0])
	pl.far = make([]bool, len(roots))
	var placed map[string]string // folder of the source that is dealt with now -> folder of the target
	settle := func(i int) {
		pl.far[i] = volumeOf(roots[i]) != home
		placed = map[string]string{".": "."}
		sort.Strings(dirs[i])
		for _, d := range dirs[i] {
			to := filepath.Join(placed[filepath.Dir(d)], filepath.Base(d))
			if open, ok := taken[key(to)]; ok && !open { // a file has this name there, or a folder nobody may mix with
				to = freeName(to, true, busy)
			}
			placed[d] = to // the name is only taken once a file goes there, an empty folder does not move
		}
	}
	line := func(p *piece, to string) MergeLine {
		l := MergeLine{Path: p.path, To: to, Bytes: p.full, Files: p.files}
		if !p.whole {
			l.MTime = p.mtime.Unix()
		}
		return l
	}
	now := 0
	for _, p := range all {
		if p.from == 0 {
			continue
		}
		for now < p.from {
			now++
			settle(now)
		}
		if p.whole && p.links && pl.far[p.from] {
			m.Left++
			continue
		}
		if p.twin != nil {
			pl.pieces = append(pl.pieces, p)
			m.Same = append(m.Same, line(p, p.twin.path))
			m.SameCount += max(p.files, 1)
			m.SameBytes += p.full
			continue
		}
		to := filepath.Join(placed[filepath.Dir(p.rel)], filepath.Base(p.rel))
		if busy(to) {
			p.named = true
			if !p.whole { // the date tells later which of the two is newer
				x := extOf(to)
				to = strings.TrimSuffix(to, x) + p.mtime.Format(" (2006-01-02)") + x
			}
			to = freeName(to, p.whole, busy)
		}
		taken[key(to)] = false
		for d := filepath.Dir(to); d != "."; d = filepath.Dir(d) {
			taken[key(d)] = true
		}
		p.to = filepath.Join(roots[0], to)
		pl.pieces = append(pl.pieces, p)
		if pl.far[p.from] {
			m.Need += p.full
		}
		l := line(p, p.to)
		if p.named {
			m.Both = append(m.Both, l)
			m.BothCount++
		} else {
			m.Moves = append(m.Moves, l)
		}
		m.MoveCount += max(p.files, 1)
		m.MoveBytes += p.full
	}
	for _, l := range []*[]MergeLine{&m.Same, &m.Both, &m.Moves} {
		sort.SliceStable(*l, func(i, k int) bool { return (*l)[i].Bytes > (*l)[k].Bytes })
		if len(*l) > mergeLines {
			*l = (*l)[:mergeLines]
		}
	}
	for now < len(roots)-1 { // the last ones may have had nothing to give, but their empty folders count
		now++
		settle(now)
	}
	m.Room = freeOn(roots[0])
	pl.dirs = dirs
	e.mu.Lock()
	e.merge = pl
	e.mu.Unlock()
	return m, nil
}

// mergeFolders checks the choice and puts the folder that takes the others in first.
func (e *Engine) mergeFolders(into string, from []string) ([]string, error) {
	if into == "" && len(from) > 0 {
		into = from[0]
	}
	l := []string{filepath.Clean(into)}
	for _, p := range from {
		if p = filepath.Clean(p); !samePath(p, l[0]) {
			l = append(l, p)
		}
	}
	if len(l) < 2 {
		return nil, placeError("two")
	}
	var real []string
	for _, p := range l {
		if err := e.movable(p); err != nil {
			return nil, err
		}
		if filepath.Dir(p) == p {
			return nil, placeError("drive")
		}
		q := realPath(p)
		for _, o := range real {
			if within(q, o) || within(o, q) {
				return nil, placeError("inside")
			}
		}
		real = append(real, q)
		list, err := readDir(p)
		if err != nil {
			return nil, placeError("missing")
		}
		if !protected(p) && standsTogether(p, list, 3) {
			return nil, placeError("project")
		}
	}
	return l, nil
}

// inventory counts a folder that stays together.
func inventory(ctx context.Context, dir string) (bytes, files int64, links bool) {
	var mu sync.Mutex
	walk(ctx, []string{dir}, 3, func(x entry) bool {
		mu.Lock()
		defer mu.Unlock()
		if x.link || x.cloud {
			links = true
			return false
		}
		if !x.dir {
			bytes += x.full
			files++
		}
		return true
	}, func(string) { mu.Lock(); links = true; mu.Unlock() })
	return
}

// twins finds, for every piece of the other folders, one with the same content that comes before it. Small files only
// count as the same in the same place: a folder may need its own copy of them.
func twins(ctx context.Context, r *reporter, all []*piece) {
	groups := map[string][]*piece{}
	for _, p := range all {
		k := fmt.Sprintf("%d", p.full)
		if p.whole {
			k = fmt.Sprintf("w%d/%d/%s", p.full, p.files, key(filepath.Base(p.rel)))
		} else if p.full < dupMin {
			k += "/" + key(p.rel)
		}
		groups[k] = append(groups[k], p)
	}
	var work, did int64
	var l [][]*piece
	for _, g := range groups {
		if len(g) < 2 || g[len(g)-1].from == 0 { // they are in order, so the last one tells
			continue
		}
		l = append(l, g)
		work += int64(len(g)) * min(g[0].full, 256<<10)
	}
	sort.Slice(l, func(i, k int) bool { return l[i][0].full > l[k][0].full })
	settle := func(g []*piece) { // the first one stays; the target keeps all of its own
		for _, p := range g[1:] {
			if p.from > 0 {
				p.twin = g[0]
			}
		}
	}
	var second [][]*piece
	for _, g := range l {
		if ctx.Err() != nil {
			return
		}
		r.on(g[0].path)
		if g[0].whole {
			for i, p := range g {
				for _, q := range g[:i] {
					if p.from > 0 && q.twin == nil && sameTree(ctx, q.path, p.path) {
						p.twin = q
						break
					}
				}
			}
			did += int64(len(g)) * min(g[0].full, 256<<10)
			continue
		}
		by := map[[32]byte][]*piece{}
		var order [][32]byte
		for _, p := range g {
			h, _, err := sample(p.path, p.full)
			did += min(p.full, 256<<10)
			r.at(0.3 + 0.3*float64(did)/float64(work+1))
			if err != nil {
				continue
			}
			if by[h] == nil {
				order = append(order, h)
			}
			by[h] = append(by[h], p)
		}
		for _, h := range order {
			if s := by[h]; len(s) > 1 && s[len(s)-1].from > 0 {
				if s[0].full <= 256<<10 { // the sample was all of it
					settle(s)
				} else {
					second = append(second, s)
				}
			}
		}
	}
	work, did = 0, 0
	for _, g := range second {
		work += int64(len(g)) * g[0].full
	}
	for _, g := range second {
		by := map[[32]byte][]*piece{}
		for _, p := range g {
			r.on(p.path)
			h, err := content(ctx, p.path, func(n int64) { did += n; r.at(0.6 + 0.4*float64(did)/float64(work+1)) })
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				by[h] = append(by[h], p)
			}
		}
		for _, s := range by {
			if len(s) > 1 {
				settle(s)
			}
		}
	}
}

// sameTree compares two folders with everything in them.
func sameTree(ctx context.Context, a, b string) bool {
	read := func(root string) (map[string]entry, bool) {
		m := map[string]entry{}
		ok := true
		var mu sync.Mutex
		walk(ctx, []string{root}, 3, func(x entry) bool {
			mu.Lock()
			defer mu.Unlock()
			rel, _ := filepath.Rel(root, x.path)
			ok = ok && !x.link && !x.cloud
			if !x.dir && !leftovers[strings.ToLower(x.name)] {
				m[key(rel)] = x
			}
			return true
		}, func(string) { mu.Lock(); ok = false; mu.Unlock() })
		return m, ok && ctx.Err() == nil
	}
	x, ok := read(a)
	if !ok {
		return false
	}
	y, ok := read(b)
	if !ok || len(x) != len(y) || len(x) == 0 {
		return false
	}
	for k, p := range x {
		if q, ok := y[k]; !ok || q.full != p.full {
			return false
		}
	}
	for k, p := range x {
		g, err := content(ctx, p.path, func(int64) {})
		if err != nil {
			return false
		}
		if h, err := content(ctx, y[k].path, func(int64) {}); err != nil || g != h {
			return false
		}
	}
	return true
}

var errRoom = errors.New("place:room")

// runMerge carries out the plan of the last scan.
func (e *Engine) runMerge(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	pl := e.merge
	e.merge = nil
	e.mu.Unlock()
	if pl == nil {
		return nil, errors.New("scan first")
	}
	var need, work, did int64
	const each = 256 << 10 // a new name costs about as much as reading this
	for _, p := range pl.pieces {
		work += each
		if p.twin == nil && pl.far[p.from] {
			need += p.full
			work += p.full
		}
	}
	if room := freeOn(pl.into); need > 0 && room >= 0 && room < need+512<<20 {
		return nil, errRoom
	}
	j, err := e.newJournal()
	if err != nil {
		return nil, err
	}
	bad := func(p string) {
		r.mu.Lock()
		if len(r.failed) < 500 {
			r.failed = append(r.failed, p)
		}
		r.mu.Unlock()
	}
	result := func(p string, err error) bool {
		switch {
		case err == nil:
			return true
		case heldBy(err) || os.IsNotExist(err):
			r.skipped.Add(1)
		case ctx.Err() == nil:
			bad(p)
		}
		return false
	}
	tick := func(n int64) { did += n; r.at(0.98 * float64(did) / float64(work+1)) }

	// 1. the copies: collected in one folder each, so that the Recycle Bin shows one thing and not thousands
	r.begin("same")
	name := cleanName(a.Name)
	if name == "" {
		name = "Identical copies"
	}
	var lost error
	for i := range pl.from {
		if lost != nil || ctx.Err() != nil {
			break
		}
		root := pl.from[i]
		tray := freeName(filepath.Join(root, name), true, exists)
		type put struct {
			p  *piece
			at string
		}
		var in []put
		for _, p := range pl.pieces {
			if p.from != i+1 || p.twin == nil {
				continue
			}
			if ctx.Err() != nil {
				break
			}
			tick(each)
			if len(in)%25 == 0 {
				r.on(p.path)
			}
			if !p.still() || !p.twin.still() || (p.whole && !sameTree(ctx, p.twin.path, p.path)) {
				r.skipped.Add(1)
				continue
			}
			at := filepath.Join(tray, p.rel)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				bad(p.path)
				continue
			}
			if lost = j.add(step{Do: "same", From: p.path, To: p.twin.path, Size: p.full, MTime: p.mtime.UnixNano()}); lost != nil {
				break
			}
			if result(p.path, moveNew(p.path, at)) {
				in = append(in, put{p, at})
			}
		}
		if len(in) > 0 {
			if err := recycle(tray); err != nil { // no Recycle Bin on this drive, or the user said no: everything returns to its place
				for _, x := range in {
					_ = moveNew(x.at, x.p.path)
				}
				bad(tray)
			} else {
				for _, x := range in {
					r.bytes.Add(x.p.full)
					r.count.Add(max(x.p.files, 1))
				}
			}
		}
		clearEmpty(tray)
	}
	r.end("same", nil)

	// 2. everything else moves
	r.begin("moves")
	for i, p := range pl.pieces {
		if p.twin != nil {
			continue
		}
		if lost != nil || ctx.Err() != nil {
			break
		}
		if i%25 == 0 || pl.far[p.from] {
			r.on(p.path)
		}
		tick(each)
		if !p.still() {
			r.skipped.Add(1)
			continue
		}
		if err := j.folder(filepath.Dir(p.to)); err != nil {
			bad(p.path)
			continue
		}
		to := freeName(p.to, p.whole, exists) // something may have come there since the scan
		if lost = j.add(step{Do: "move", From: p.path, To: to}); lost != nil {
			break
		}
		before := did
		err := carry(ctx, p.path, to, tick)
		if pl.far[p.from] {
			tick(p.full - (did - before))
		}
		if result(p.path, err) {
			r.count.Add(max(p.files, 1))
		}
	}
	r.end("moves", nil)

	// 3. the folders that are empty now
	r.begin("empty")
	if lost == nil && ctx.Err() == nil {
		for i, root := range pl.from {
			l := pl.dirs[i+1]
			for k := len(l) - 1; k >= 0; k-- { // they are sorted, so what lies inside comes first
				e.dropEmpty(j, filepath.Join(root, l[k]))
			}
			if !protected(root) {
				e.dropEmpty(j, root)
			}
		}
	}
	r.end("empty", nil)
	out := r.outcome([]string{})
	out.Undo = j.end()
	return out, lost
}

// dropEmpty takes a folder away when nothing is left in it but what Windows itself puts there.
func (e *Engine) dropEmpty(j *journal, dir string) {
	list, err := readDir(dir)
	if err != nil {
		return
	}
	for _, x := range list {
		if x.dir || x.link || !leftovers[strings.ToLower(x.name)] {
			return
		}
	}
	if j.add(step{Do: "empty", From: dir}) != nil {
		return
	}
	for _, x := range list {
		_ = remove(x.path)
	}
	_ = remove(dir)
}

// clearEmpty removes our own folder for the copies and the empty ones in it, if it is still there.
func clearEmpty(dir string) {
	list, err := readDir(dir)
	if err != nil {
		return
	}
	for _, x := range list {
		if x.dir && !x.link {
			clearEmpty(x.path)
		}
	}
	_ = remove(dir)
}
