package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Sorting: the loose files of one folder get folders. Who suggests them is up to the user: a language model, which is
// told the names of the files and nothing else, or a plain table of endings that needs no internet.

// SortFolder is one suggested folder.
type SortFolder struct {
	Name   string    `json:"name,omitempty"` // empty: the window has the word for its kind
	Kind   string    `json:"kind,omitempty"`
	Exists bool      `json:"exists,omitempty"` // it is there already
	Files  []FileRef `json:"files"`
}

// Sorting is the suggestion, before anything moves.
type Sorting struct {
	Path    string       `json:"path"`
	Count   int          `json:"count"`
	Way     string       `json:"way"` // ai or kind
	Note    string       `json:"note,omitempty"`
	Folders []SortFolder `json:"folders"`
	Rest    []FileRef    `json:"rest"` // they stay where they are
}

type group struct {
	Name  string   `json:"name"`
	Files []string `json:"files"`
}

// sorting remembers which files the last suggestion was about; no others are moved.
type sorting struct {
	path  string
	files map[string]FileRef
}

var (
	// half-finished downloads, shortcuts and what programs keep open
	notLoose = regexp.MustCompile(`(?i)\.(lnk|url|website|crdownload|part|partial|download|opdownload|aria2|tmp|temp|!ut|!qb|bc!|lock|swp|laccdb)$|^~\$|^\.|^desktop\.ini$|^thumbs\.db$|^ntuser\.`)
	numbers  = regexp.MustCompile(`[0-9\x{06F0}-\x{06F9}\x{0660}-\x{0669}]+`)
)

const (
	sortMost  = 6000 // files of one folder
	sortBatch = 150  // names in one question
)

// Place is one of the user's folders in which loose files gather.
type Place struct {
	ID    string `json:"id"`
	Path  string `json:"path"`
	Files int    `json:"files"`
}

func (e *Engine) places() []Place {
	l := []Place{}
	for _, id := range []string{"downloads", "desktop", "documents"} {
		p := userFolder(id)
		if p == "" || e.movable(p) != nil {
			continue
		}
		if files, _, err := e.loose(p); err == nil {
			l = append(l, Place{id, p, len(files)})
		}
	}
	return l
}

// loose lists the files of a folder that may be sorted, and the names of the folders that are there.
func (e *Engine) loose(dir string) (files []entry, have []string, err error) {
	list, err := readDir(dir)
	if err != nil {
		return nil, nil, placeError("missing")
	}
	if !protected(dir) && standsTogether(dir, list, 3) {
		return nil, nil, placeError("project")
	}
	half := map[string]bool{}
	for _, x := range list { // "film.mkv" belongs to "film.mkv.aria2" and is not finished
		n := strings.ToLower(x.name)
		for _, s := range []string{".aria2", ".part", ".crdownload", ".!ut", ".!qb"} {
			if strings.HasSuffix(n, s) {
				half[strings.TrimSuffix(n, s)] = true
			}
		}
	}
	for _, x := range list {
		switch {
		case x.dir && !x.link && !x.sys && !strings.HasPrefix(x.name, ".") && !strings.HasPrefix(x.name, "$"):
			have = append(have, x.name)
		case x.dir || x.link || x.sys || notLoose.MatchString(x.name) || half[strings.ToLower(x.name)] || e.excluded(x.path):
		default:
			files = append(files, x)
		}
	}
	return files, have, nil
}

func (e *Engine) scanSort(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	dir := filepath.Clean(a.Path)
	if err := e.movable(dir); err != nil {
		return nil, err
	}
	files, have, err := e.loose(dir)
	if err != nil {
		return nil, err
	}
	res := Sorting{Path: dir, Way: "kind", Folders: []SortFolder{}, Rest: []FileRef{}}
	sort.Slice(files, func(i, k int) bool { return files[i].mtime.After(files[k].mtime) })
	if len(files) > sortMost {
		files = files[:sortMost]
	}
	sort.Slice(files, func(i, k int) bool { return strings.ToLower(files[i].name) < strings.ToLower(files[k].name) })
	sort.Strings(have)
	res.Count = len(files)
	r.at(0.05)

	var put map[string][]entry
	if a.Way == "ai" && len(files) > 0 {
		if put, err = e.suggest(ctx, r, files, have, a.Lang); err != nil {
			if ctx.Err() != nil {
				return nil, nil
			}
			res.Note = "offline"
			if errors.Is(err, errBusy) {
				res.Note = "busy"
			}
			put = nil
		} else {
			res.Way = "ai"
		}
	}
	idx := &sorting{path: dir, files: map[string]FileRef{}}
	ref := func(x entry) FileRef {
		f := FileRef{Path: x.path, Bytes: x.size, MTime: x.mtime.Unix()}
		idx.files[x.path] = f
		return f
	}
	add := func(name, kind string, l []entry) {
		f := SortFolder{Name: name, Kind: kind}
		for _, h := range have {
			f.Exists = f.Exists || (name != "" && strings.EqualFold(h, name))
		}
		for _, x := range l {
			f.Files = append(f.Files, ref(x))
		}
		res.Folders = append(res.Folders, f)
	}
	placed := map[string]bool{}
	if put != nil {
		for name, l := range put {
			for _, x := range l {
				placed[x.path] = true
			}
			add(name, "", l)
		}
	} else {
		by := map[string][]entry{}
		for _, x := range files {
			if k := kindByName(x.name); k != "" {
				by[k] = append(by[k], x)
				placed[x.path] = true
			}
		}
		for k, l := range by {
			add("", k, l)
		}
	}
	for _, x := range files {
		if !placed[x.path] {
			res.Rest = append(res.Rest, ref(x))
		}
	}
	sort.Slice(res.Folders, func(i, k int) bool {
		a, b := res.Folders[i], res.Folders[k]
		if len(a.Files) != len(b.Files) {
			return len(a.Files) > len(b.Files)
		}
		return a.Name+a.Kind < b.Name+b.Kind
	})
	e.mu.Lock()
	e.sorting = idx
	e.mu.Unlock()
	return res, nil
}

// ---- the language model ----

var errBusy = errors.New("our server has had enough questions for today")

// question is all that leaves the PC: names, how many look alike, size and month.
type question struct {
	Lang    string     `json:"lang"`
	Files   []nameLine `json:"files"`
	Folders []string   `json:"folders"` // the ones that are there
	Names   []string   `json:"names"`   // the ones suggested for the names before
}

type nameLine struct {
	Name  string `json:"n"`
	Count int    `json:"k,omitempty"` // so many with the same name but for the numbers
	MB    int    `json:"s,omitempty"`
	Month string `json:"d,omitempty"`
}

type suggestion struct {
	Folders []struct {
		Name  string `json:"name"`
		Files []int  `json:"files"`
	} `json:"folders"`
}

// alike puts files together whose names differ only in their numbers, such as the pictures of one camera.
func alike(files []entry) [][]entry {
	at := map[string]int{}
	var l [][]entry
	for _, x := range files {
		k := strings.ToLower(numbers.ReplaceAllString(x.name, "#"))
		if i, ok := at[k]; ok {
			l[i] = append(l[i], x)
			continue
		}
		at[k] = len(l)
		l = append(l, []entry{x})
	}
	var out [][]entry
	for _, g := range l {
		if len(g) >= 4 {
			out = append(out, g)
			continue
		}
		for _, x := range g {
			out = append(out, []entry{x})
		}
	}
	return out
}

func (e *Engine) suggest(ctx context.Context, r *reporter, files []entry, have []string, lang string) (map[string][]entry, error) {
	groups := alike(files)
	put := map[string][]entry{}
	spelled := map[string]string{} // key of a name -> the way it was written first
	for _, h := range have {
		spelled[strings.ToLower(h)] = h
	}
	if len(have) > 60 {
		have = have[:60]
	}
	var names []string
	for at := 0; at < len(groups); at += sortBatch {
		part := groups[at:min(at+sortBatch, len(groups))]
		q := question{Lang: lang, Folders: have, Names: names}
		for _, g := range part {
			x := g[len(g)/2]
			l := nameLine{Name: x.name, MB: int(x.full >> 20), Month: x.mtime.Format("2006-01")}
			if len(g) > 1 {
				l.Count = len(g)
			}
			if n := []rune(l.Name); len(n) > 120 {
				l.Name = string(n[:80]) + "…" + string(n[len(n)-30:])
			}
			q.Files = append(q.Files, l)
		}
		r.on(part[0][0].name)
		s, err := e.askSorter(ctx, q)
		if err != nil {
			return nil, err
		}
		used := map[int]bool{}
		for _, f := range s.Folders {
			n := cleanName(f.Name)
			if n == "" {
				continue
			}
			if w, ok := spelled[strings.ToLower(n)]; ok {
				n = w
			} else {
				spelled[strings.ToLower(n)] = n
				names = append(names, n)
			}
			for _, i := range f.Files {
				if i >= 0 && i < len(part) && !used[i] {
					used[i] = true
					put[n] = append(put[n], part[i]...)
				}
			}
			if len(put[n]) == 0 {
				delete(put, n)
			}
		}
		r.at(0.05 + 0.95*float64(at+len(part))/float64(len(groups)))
	}
	if len(put) == 0 {
		return nil, errors.New("no suggestion")
	}
	return put, nil
}

func (e *Engine) askSorter(ctx context.Context, q question) (*suggestion, error) {
	b, err := json.Marshal(q)
	if err != nil {
		return nil, err
	}
	last := errors.New("no server answered")
	for try := 0; try < 2; try++ {
		for _, home := range near() {
			c, cancel := context.WithTimeout(ctx, 75*time.Second)
			s, err := func() (*suggestion, error) {
				defer cancel()
				res, err := ask1(c, http.MethodPost, home+"/api/sort", b)
				if err != nil {
					return nil, err
				}
				defer res.Body.Close()
				if res.StatusCode == http.StatusTooManyRequests {
					return nil, errBusy
				}
				if res.StatusCode != http.StatusOK {
					return nil, fmt.Errorf("the server answered %d", res.StatusCode)
				}
				var s suggestion
				return &s, json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&s)
			}()
			if err == nil {
				return s, nil
			}
			if ctx.Err() != nil || errors.Is(err, errBusy) {
				return nil, err
			}
			last = err
		}
	}
	return nil, last
}

// ---- without internet ----

var kinds = func() map[string]string {
	m := map[string]string{}
	for k, l := range map[string]string{
		"pictures":  "jpg jpeg jpe png gif bmp webp heic heif avif tif tiff raw cr2 cr3 nef arw dng orf rw2 raf svg ico jfif",
		"videos":    "mp4 mkv avi mov wmv flv webm m4v mpg mpeg 3gp ts mts m2ts vob ogv srt ass vtt",
		"music":     "mp3 wav flac aac ogg oga m4a wma opus aiff aif amr mid midi m3u",
		"documents": "pdf doc docx docm dot dotx odt rtf txt md tex pages xps oxps log",
		"tables":    "xls xlsx xlsm xlsb csv tsv ods numbers",
		"slides":    "ppt pptx pptm pps ppsx odp key",
		"books":     "epub mobi azw azw3 fb2 djvu cbr cbz",
		"archives":  "zip rar 7z tar gz tgz bz2 xz zst cab iso img vhd vhdx dmg",
		"programs":  "exe dll msi msix msixbundle appx appxbundle apk xapk apks ipa bat cmd ps1 jar deb rpm pkg reg vsix", // a program finds its libraries beside itself
		"design":    "psd psb ai eps indd idml cdr sketch fig xd blend fbx obj stl 3ds max c4d dwg dxf skp step stp lut cube",
		"fonts":     "ttf otf woff woff2 ttc fon",
		"code":      "html htm css js mjs ts tsx jsx json xml yaml yml py go rs java kt c h cpp hpp cs php rb sql sh ipynb toml",
		"mail":      "eml msg pst ost ics vcf mbox",
		"torrents":  "torrent",
	} {
		for _, x := range strings.Fields(l) {
			if m[x] == "" {
				m[x] = k
			}
		}
	}
	m["ts"] = "videos"
	return m
}()

func kindByName(name string) string {
	return kinds[strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))]
}

// ---- moving ----

func (e *Engine) runSort(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	e.mu.Lock()
	idx := e.sorting
	e.sorting = nil
	e.mu.Unlock()
	if idx == nil {
		return nil, errors.New("scan first")
	}
	if err := e.movable(idx.path); err != nil {
		return nil, err
	}
	j, err := e.newJournal()
	if err != nil {
		return nil, err
	}
	total, did := 0, 0
	for _, g := range a.Groups {
		total += len(g.Files)
	}
	done := []string{}
	var lost error
	for _, g := range a.Groups {
		if ctx.Err() != nil || lost != nil {
			break
		}
		name := cleanName(g.Name)
		if name == "" || len(g.Files) == 0 {
			did += len(g.Files)
			continue
		}
		r.begin(g.Name)
		dir := filepath.Join(idx.path, name)
		if exists(dir) && (!isDir(dir) || isLink(dir)) { // a file has this name
			dir = freeName(dir, true, exists)
		}
		moved, there := 0, exists(dir)
		for k, p := range g.Files {
			if ctx.Err() != nil {
				break
			}
			did++
			r.on(p)
			r.part(float64(k) / float64(len(g.Files)))
			r.at(float64(did) / float64(total+1))
			f, ok := idx.files[p]
			if !ok || e.excluded(p) {
				continue
			}
			delete(idx.files, p) // once is enough
			in, err := os.Lstat(p)
			if err != nil || in.IsDir() || in.ModTime().Unix() != f.MTime {
				r.skipped.Add(1)
				continue
			}
			if err := j.folder(dir); err != nil {
				lost = err
				break
			}
			to := freeName(filepath.Join(dir, filepath.Base(p)), false, exists)
			if lost = j.add(step{Do: "move", From: p, To: to}); lost != nil {
				break
			}
			switch err := moveNew(p, to); {
			case err == nil:
				moved++
				r.count.Add(1)
			case heldBy(err) || os.IsNotExist(err):
				r.skipped.Add(1)
			default:
				r.mu.Lock()
				r.failed = append(r.failed, p)
				r.mu.Unlock()
			}
		}
		if moved > 0 {
			done = append(done, g.Name)
		} else if !there {
			_ = remove(dir) // made for nothing
		}
		r.end(g.Name, nil)
	}
	out := r.outcome(done)
	out.Undo = j.end()
	return out, lost
}
