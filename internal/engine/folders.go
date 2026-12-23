package engine

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Folders that exist twice. Equal files often come as whole folders: the pictures of a phone on two drives, a backup
// of a backup. One by one they would be a long list of questions; as a folder they are a single one.

// DupDir is a set of folders with exactly the same content.
type DupDir struct {
	ID      string    `json:"id"`
	Files   int       `json:"files"`   // in one of them
	Bytes   int64     `json:"bytes"`   // of one of them
	Folders []FileRef `json:"folders"` // the first one is the one to keep
}

// Alike are two folders with a lot in common, but not everything: a case for merging.
type Alike struct {
	A     string `json:"a"`
	B     string `json:"b"`
	Same  int    `json:"same"`  // files that are in both
	Bytes int64  `json:"bytes"` // of these files, once
	Files [2]int `json:"files"` // all files of a and of b
}

// seen is a file whose content the scan has read.
type seen struct {
	hash  [32]byte
	size  int64
	mtime time.Time
}

type folderTree struct {
	files map[string]entry // by their place below the top
	bytes int64
	big   int  // files that count as duplicates on their own
	whole bool // everything could be looked at, and nothing is a link or only online
}

const (
	treeMost = 20000 // files; larger folders are left out, comparing them would take too long
	pairFile = 8     // copies of one file that are looked at: what lies everywhere says nothing about folders
	pairMost = 1500  // pairs of folders that are compared
	aliveMin = 4     // files two folders share before they count as alike
)

func folderOf(ctx context.Context, root string) *folderTree {
	t := &folderTree{files: map[string]entry{}, whole: true}
	var mu sync.Mutex
	enough, cancel := context.WithCancel(ctx)
	defer cancel()
	walk(enough, []string{root}, 3, func(x entry) bool {
		mu.Lock()
		defer mu.Unlock()
		if x.link || x.cloud {
			t.whole = false
			return false
		}
		if x.dir {
			return true
		}
		if !leftovers[strings.ToLower(x.name)] {
			rel, _ := filepath.Rel(root, x.path)
			t.files[key(rel)] = x
			t.bytes += x.full
			if x.full >= dupMin {
				t.big++
			}
			if len(t.files) > treeMost {
				t.whole = false
				cancel()
			}
		}
		return false
	}, func(string) { mu.Lock(); t.whole = false; mu.Unlock() })
	if ctx.Err() != nil {
		t.whole = false
	}
	return t
}

// equal compares two folders with everything in them. known are the files that have been read already.
func (t *folderTree) equal(ctx context.Context, o *folderTree, known map[string]seen) bool {
	if !t.whole || !o.whole || len(t.files) == 0 || len(t.files) != len(o.files) || t.bytes != o.bytes {
		return false
	}
	for k, x := range t.files {
		if y, ok := o.files[k]; !ok || x.full != y.full {
			return false
		}
	}
	hash := func(x entry) ([32]byte, bool) {
		s, ok := known[x.path]
		return s.hash, ok && s.size == x.full && s.mtime.Equal(x.mtime)
	}
	var read []string
	for k, x := range t.files {
		h, ok := hash(x)
		g, also := hash(o.files[k])
		if !ok || !also {
			read = append(read, k)
		} else if h != g {
			return false
		}
	}
	for _, k := range read {
		if ctx.Err() != nil || !sameContent(t.files[k].path, o.files[k].path) {
			return false
		}
	}
	return true
}

func sameContent(a, b string) bool {
	f, err := os.Open(a)
	if err != nil {
		return false
	}
	defer f.Close()
	g, err := os.Open(b)
	if err != nil {
		return false
	}
	defer g.Close()
	x, y := make([]byte, 256<<10), make([]byte, 256<<10)
	for {
		n, err1 := io.ReadFull(f, x)
		m, err2 := io.ReadFull(g, y)
		if n != m || !bytes.Equal(x[:n], y[:m]) {
			return false
		}
		if err1 != nil || err2 != nil {
			ended := func(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }
			return ended(err1) && ended(err2)
		}
	}
}

// a name that a copy gets
var copyName = regexp.MustCompile(`(?i)(\bcopy\b|کپی|\bbackup\b|\bbak\b|\(\d+\)$)`)

// better sorts folders with the same content: the one to keep comes first.
func better(a, b, downloads string) bool {
	da, db := downloads != "" && within(a, downloads), downloads != "" && within(b, downloads)
	if da != db {
		return db
	}
	if ca, cb := copyName.MatchString(a), copyName.MatchString(b); ca != cb {
		return cb
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// dupFolders looks for whole folders behind sets of equal files. parts says whether a folder is a part of a project or
// a program; such a part is never offered on its own.
func (e *Engine) dupFolders(ctx context.Context, r *reporter, sets []DupSet, known map[string]seen, parts func(string) bool) ([]DupDir, []Alike) {
	type pair struct{ a, b string }
	type tally struct {
		pair
		n     int
		bytes int64
	}
	by := map[pair]*tally{}
	for _, s := range sets {
		l := s.Files[:min(len(s.Files), pairFile)]
		for i := range l {
			for _, y := range l[i+1:] {
				a, b := l[i].Path, y.Path
				for strings.EqualFold(filepath.Base(a), filepath.Base(b)) {
					if a, b = filepath.Dir(a), filepath.Dir(b); within(a, b) || within(b, a) || protected(a) || protected(b) {
						break
					}
					p := pair{min(a, b), max(a, b)}
					t := by[p]
					if t == nil {
						t = &tally{pair: p}
						by[p] = t
					}
					t.n++
					t.bytes += s.Size
				}
			}
		}
	}
	pairs := make([]*tally, 0, len(by))
	for _, t := range by {
		if !parts(filepath.Dir(t.a)) && !parts(filepath.Dir(t.b)) {
			pairs = append(pairs, t)
		}
	}
	// the outer folders come before the ones inside
	sort.Slice(pairs, func(i, k int) bool {
		x, y := pairs[i], pairs[k]
		if x.bytes != y.bytes {
			return x.bytes > y.bytes
		}
		if n, m := len(x.a)+len(x.b), len(y.a)+len(y.b); n != m {
			return n < m
		}
		return x.a+x.b < y.a+y.b
	})
	if len(pairs) > pairMost {
		pairs = pairs[:pairMost]
	}

	trees := map[string]*folderTree{}
	get := func(p string) *folderTree {
		if trees[p] == nil {
			trees[p] = folderOf(ctx, p)
		}
		return trees[p]
	}
	downloads := downloadsFolder()
	var out []*DupDir
	of := map[string]*DupDir{}
	covered := func(p string) bool { // inside a folder that is a copy as a whole
		for _, d := range out {
			for _, f := range d.Folders[1:] {
				if within(p, f.Path) {
					return true
				}
			}
		}
		return false
	}
	alike := []Alike{}
	for i, t := range pairs {
		if ctx.Err() != nil {
			return nil, nil
		}
		r.on(t.a)
		r.at(0.93 + 0.07*float64(i)/float64(len(pairs)))
		if da, db := of[t.a], of[t.b]; da != nil && da == db || (da == nil && covered(t.a)) || (db == nil && covered(t.b)) {
			continue
		}
		a, b := get(t.a), get(t.b)
		if a.equal(ctx, b, known) {
			d := of[t.a]
			if d == nil {
				d = of[t.b]
			}
			if d == nil {
				d = &DupDir{Files: len(a.files), Bytes: a.bytes}
				out = append(out, d)
			}
			for _, p := range []string{t.a, t.b} {
				if of[p] == nil {
					of[p] = d
					d.Folders = append(d.Folders, FileRef{Path: p})
				}
			}
			sort.Slice(d.Folders, func(i, k int) bool { return better(d.Folders[i].Path, d.Folders[k].Path, downloads) })
			d.ID = "f:" + d.Folders[0].Path
			continue
		}
		if t.n < aliveMin || 2*t.n < min(a.big, b.big) || len(alike) >= 40 {
			continue
		}
		inner := false
		for _, x := range alike {
			inner = inner || within(t.a, x.A) && within(t.b, x.B) || within(t.a, x.B) && within(t.b, x.A)
		}
		if _, err := e.mergeFolders(t.a, []string{t.b}); inner || err != nil {
			continue
		}
		x := Alike{A: t.a, B: t.b, Same: t.n, Bytes: t.bytes, Files: [2]int{len(a.files), len(b.files)}}
		if better(t.b, t.a, downloads) {
			x.A, x.B, x.Files = x.B, x.A, [2]int{x.Files[1], x.Files[0]}
		}
		alike = append(alike, x)
	}
	near := alike
	alike = []Alike{}
	for _, x := range near { // of folders that are the same only the first one is compared with others
		if !covered(x.A) && !covered(x.B) {
			alike = append(alike, x)
		}
	}
	dirs := make([]DupDir, 0, len(out))
	for _, d := range out {
		dirs = append(dirs, *d)
	}
	sort.SliceStable(dirs, func(i, k int) bool {
		return dirs[i].Bytes*int64(len(dirs[i].Folders)-1) > dirs[k].Bytes*int64(len(dirs[k].Folders)-1)
	})
	return dirs, alike
}
