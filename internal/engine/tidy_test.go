package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

// inside lists everything below a folder with its content and time, to compare before and after.
func inside(t *testing.T, root string, times bool) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.Walk(root, func(p string, in os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if in.IsDir() {
			m[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		m[rel] = fmt.Sprintf("%d:%x", len(b), b[:min(len(b), 12)])
		if times {
			m[rel] += in.ModTime().UTC().Format(" 2006-01-02T15:04:05")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func compare(t *testing.T, was, is map[string]string) {
	t.Helper()
	for k, v := range was {
		if w, ok := is[k]; !ok {
			t.Errorf("%s is missing", k)
		} else if w != v {
			t.Errorf("%s was %s and is %s", k, v, w)
		}
	}
	for k := range is {
		if _, ok := was[k]; !ok {
			t.Errorf("%s was not there before", k)
		}
	}
}

func blob(seed int64, n int) []byte {
	b := make([]byte, n)
	rand.New(rand.NewSource(seed)).Read(b)
	return b
}

func (p *pc) write(s string, b []byte, age time.Duration) string {
	p.t.Helper()
	f := p.path(s)
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, b, 0o644); err != nil {
		p.t.Fatal(err)
	}
	at := time.Date(2026, 5, 10, 12, 0, 0, 0, time.Local).Add(-age)
	if err := os.Chtimes(f, at, at); err != nil {
		p.t.Fatal(err)
	}
	return f
}

// mergeWorld is two folders as they are after years of backups, with every awkward case in them.
func mergeWorld(p *pc) {
	big, photo, film := blob(1, 90<<10), blob(2, 400<<10), blob(3, 1500<<10)
	film2 := slices.Clone(film)
	film2[700<<10] ^= 1 // the same length, beginning and end
	p.write("A/holiday/beach.jpg", photo, 5*day)
	p.write("A/report.docx", blob(10, 3000), 0)
	p.write("A/film.mkv", film, 0)
	p.write("A/twice/1.bin", big, 0)
	p.write("A/twice/2.bin", big, 0) // the target keeps its own copies
	p.write("A/notes", []byte("a file here, a folder there"), 0)
	p.write("A/site/package.json", []byte("{}"), 0)
	p.write("A/site/index.html", []byte("one"), 0)
	p.write("A/shop/package.json", []byte("{}"), 0)
	p.write("A/shop/main.js", blob(20, 900), 0)

	p.write("B/DCIM/IMG_1.jpg", photo, 5*day)            // the same photo in another place
	p.write("B/DCIM/IMG_2.jpg", blob(4, 300<<10), 0)     // a new one
	p.write("B/DCIM/copy of 2.jpg", blob(4, 300<<10), 0) // twice in the same source
	p.write("B/report.docx", blob(11, 3100), 40*day)     // same name, other content
	p.write("B/film.mkv", film2, 0)                      // differs in one byte
	p.write("B/sub/small.txt", []byte("hello"), 0)
	p.write("B/other/small.txt", []byte("hello"), 0) // small and equal, but in another place: both stay
	p.write("B/notes/x.txt", []byte("x"), 0)         // a folder where the target has a file
	p.write("B/site/package.json", []byte("{}"), 0)
	p.write("B/site/index.html", []byte("two"), 0)
	p.write("B/shop/package.json", []byte("{}"), 0) // an identical project
	p.write("B/shop/main.js", blob(20, 900), 0)
	p.write("B/desktop.ini", []byte("[.ShellClassInfo]"), 0)
	_ = os.MkdirAll(p.path("B/empty/deep"), 0o755)

	p.write("C/DCIM/IMG_2.jpg", blob(5, 300<<10), 0) // a third content under a name that B has taken by then
	p.write("C/sub/small.txt", []byte("hello"), 0)   // small and equal in the same place
	p.write("C/sub/new.txt", []byte("new"), 0)
}

func TestMerge(t *testing.T) {
	for _, far := range []bool{false, true} {
		t.Run(map[bool]string{false: "same drive", true: "other drive"}[far], func(t *testing.T) {
			if far && runtime.GOOS == "windows" {
				t.Skip("there is only one drive in the test")
			}
			p := newPC(t)
			if far {
				testVolume = func(q string) string {
					if within(q, p.path("B")) {
						return "B"
					}
					return "A"
				}
				defer func() { testVolume = func(string) string { return "" } }()
			}
			mergeWorld(p)
			was := map[string]map[string]string{}
			for _, n := range []string{"A", "B", "C"} {
				was[n] = inside(t, p.path(n), true)
			}
			r, _ := p.job("scan", "merge", map[string]any{"path": p.path("A"), "roots": []string{p.path("A"), p.path("B"), p.path("C")}})
			m := r.(Merge)
			if m.Into != p.path("A") || len(m.Folders) != 3 || m.Left != 0 {
				t.Fatalf("folders: %+v left %d", m.Folders, m.Left)
			}
			same := map[string]string{}
			for _, l := range m.Same {
				a, _ := filepath.Rel(p.root, l.Path)
				b, _ := filepath.Rel(p.root, l.To)
				same[filepath.ToSlash(a)] = filepath.ToSlash(b)
			}
			want := map[string]string{"B/DCIM/IMG_1.jpg": "A/holiday/beach.jpg", "B/DCIM/copy of 2.jpg": "B/DCIM/IMG_2.jpg", "B/shop": "A/shop", "C/sub/small.txt": "B/sub/small.txt"}
			compare(t, want, same)
			if m.SameCount != 5 || m.BothCount != 4 {
				t.Errorf("same %d, both %d: %+v", m.SameCount, m.BothCount, m.Both)
			}
			if (m.Need > 0) != far {
				t.Errorf("need %d", m.Need)
			}
			for _, n := range []string{"A", "B", "C"} { // looking changes nothing
				compare(t, was[n], inside(t, p.path(n), true))
			}

			o, _ := p.job("run", "merge", map[string]any{"name": "کپی‌های یکسان"})
			out := o.(*Outcome)
			if len(out.Failed) > 0 || out.Skipped > 0 || out.Undo == "" {
				t.Fatalf("%+v", out)
			}
			if exists(p.path("B")) || exists(p.path("C")) {
				t.Error("the empty folders are still there")
			}
			is := inside(t, p.path("A"), true)
			for k, v := range was["A"] { // nothing in the target has changed
				if is[k] != v {
					t.Errorf("%s was changed: %q, now %q", k, v, is[k])
				}
			}
			sum := func(src, k string) string { return was[src][k] }
			for k, v := range map[string]string{
				"DCIM/IMG_2.jpg": sum("B", "DCIM/IMG_2.jpg"), "DCIM/IMG_2 (2026-05-10).jpg": sum("C", "DCIM/IMG_2.jpg"),
				"report (2026-03-31).docx": sum("B", "report.docx"), "film (2026-05-10).mkv": sum("B", "film.mkv"),
				"sub/small.txt": sum("B", "sub/small.txt"), "other/small.txt": sum("B", "other/small.txt"), "sub/new.txt": sum("C", "sub/new.txt"),
				"notes (2)/x.txt": sum("B", "notes/x.txt"), "site (2)/index.html": sum("B", "site/index.html"), "site (2)/package.json": sum("B", "site/package.json"),
			} {
				if is[k] != v {
					t.Errorf("%s should be %q and is %q", k, v, is[k])
				}
			}
			files := 0
			for k := range is {
				if !strings.HasSuffix(k, "/") {
					files++
				}
			}
			if files != 10+10 {
				t.Errorf("%d files: %v", files, is)
			}
			if out.Bytes != int64(400<<10+300<<10+2+900+5) || out.Count != 5+10 {
				t.Errorf("counted %d bytes, %d files", out.Bytes, out.Count)
			}
			// the Recycle Bin got one thing per folder and not one per file
			if l, _ := os.ReadDir(p.path("bin")); runtime.GOOS != "windows" && len(l) != 2 {
				t.Errorf("%d things in the bin", len(l))
			}
			if x := p.e.activity(); len(x.Entries) != 1 || x.Entries[0].Undo != out.Undo || x.Total != out.Bytes {
				t.Errorf("history: %+v", x)
			}

			// and everything back
			o, _ = p.job("back", "tidy", map[string]any{"path": out.Undo})
			if b := o.(*Outcome); len(b.Failed) > 0 || b.Skipped > 0 {
				t.Fatalf("%+v", b)
			}
			delete(was["B"], "desktop.ini") // Windows makes a new one when it needs it
			for _, n := range []string{"A", "B", "C"} {
				compare(t, was[n], inside(t, p.path(n), n != "B" || true))
			}
			if x := p.e.activity(); x.Entries[0].Undo != "" || !x.Entries[0].Undone || x.Total != 0 {
				t.Errorf("history: %+v", x)
			}
		})
	}
}

// Between the look and the work the world goes on.
func TestMergeChanged(t *testing.T) {
	p := newPC(t)
	big := blob(1, 200<<10)
	p.write("A/a.bin", big, 0)
	p.write("B/b.bin", big, 0)
	p.write("B/c.bin", blob(2, 100<<10), 0)
	p.write("B/d.bin", blob(3, 100<<10), 0)
	p.write("B/e.txt", []byte("e"), 0)
	scan := func() Merge {
		r, _ := p.job("scan", "merge", map[string]any{"path": p.path("A"), "roots": []string{p.path("B")}})
		return r.(Merge)
	}
	if m := scan(); m.SameCount != 1 || m.MoveCount != 3 {
		t.Fatalf("%+v", m)
	}
	p.write("A/a.bin", blob(9, 200<<10), -day)  // the one that should stay is another one now
	p.write("B/c.bin", blob(8, 100<<10), -day)  // this one has been worked on
	p.write("A/d.bin", []byte("came later"), 0) // and this name is taken now
	o, _ := p.job("run", "merge", nil)
	out := o.(*Outcome)
	if !exists(p.path("B/b.bin")) || !exists(p.path("B/c.bin")) || out.Skipped != 2 || out.Bytes != 0 {
		t.Errorf("%+v", out)
	}
	if b, _ := os.ReadFile(p.path("A/d.bin")); string(b) != "came later" {
		t.Error("something was overwritten")
	}
	if !exists(p.path("A/d (2).bin")) || !exists(p.path("A/e.txt")) {
		t.Errorf("not everything moved: %v", inside(t, p.path("A"), false))
	}
	// a second run without a new look does nothing
	id := "again"
	c := make(chan Event, 1)
	p.wait[id] = c
	_, _ = p.e.Call("Start", []byte(`{"job":"again","kind":"run","module":"merge"}`))
	if ev := <-c; ev.Type != "error" {
		t.Errorf("%+v", ev)
	}
	// the copy that stayed was changed after the merge: its twin cannot be made from it again
	p.write("C/x.bin", big, 0)
	p.write("D/y.bin", big, 0)
	r, _ := p.job("scan", "merge", map[string]any{"path": p.path("C"), "roots": []string{p.path("D")}})
	if m := r.(Merge); m.SameCount != 1 {
		t.Fatalf("%+v", m)
	}
	o, _ = p.job("run", "merge", nil)
	p.write("C/x.bin", blob(7, 100), 0)
	o, _ = p.job("back", "tidy", map[string]any{"path": o.(*Outcome).Undo})
	if b := o.(*Outcome); len(b.Failed) != 1 || exists(p.path("D/y.bin")) {
		t.Errorf("%+v", b)
	}
}

func TestMergePlaces(t *testing.T) {
	p := newPC(t)
	p.write("A/a", []byte("a"), 0)
	p.write("A/in/b", []byte("b"), 0)
	p.write("B/b", []byte("b"), 0)
	p.write("Code/.git/HEAD", []byte("ref"), 0)
	p.write("Windows/x/y", []byte("y"), 0)
	p.write("Code/pictures/logo.png", []byte("part of the project"), 0)
	p.write("App/node_modules/x/y.js", []byte("y"), 0)
	p.write("Tool/tool.exe", []byte("MZ"), 0)
	for _, n := range []string{"a", "b", "c"} {
		p.write("Tool/"+n+".dll", []byte("MZ"+n), 0)
	}
	p.write("Users/Me/Downloads/package.json", []byte("{}"), 0) // somebody's download makes no project of the folder
	p.write("Users/Me/Downloads/Photos/x.jpg", []byte("x"), 0)
	p.write("Users/Me/Documents/letter.txt", []byte("x"), 0)
	_, _ = p.e.Call("SaveSettings", []byte(`{"exclude":[`+quoted(p.path("Never"))+`]}`))
	p.write("Never/n", []byte("n"), 0)
	for _, c := range []struct {
		why  string
		from []string
	}{{"two", []string{"A"}}, {"two", []string{"A", "A"}}, {"inside", []string{"A", "A/in"}}, {"inside", []string{"A/in", "A"}}, {"missing", []string{"A", "nowhere"}}, {"missing", []string{"A", "A/a"}},
		{"project", []string{"A", "Code"}}, {"system", []string{"A", "Windows/x"}}, {"system", []string{"A", "data"}}, {"system", []string{"A", "Users/Me/AppData/Local"}}, {"excluded", []string{"A", "Never"}},
		{"system", []string{"A", "Users"}}, {"system", []string{"A", "Users/Me"}}, {"system", []string{"A", "Users/Me/AppData"}}, {"project", []string{"A", "Code/pictures"}}, {"system", []string{"A", "App/node_modules/x"}}, {"project", []string{"A", "Tool"}}} {
		var l []string
		for _, f := range c.from {
			l = append(l, p.path(f))
		}
		_, err := p.e.mergeFolders("", l)
		var why placeError
		if !errors.As(err, &why) || string(why) != c.why {
			t.Errorf("%v: %v, expected %s", c.from, err, c.why)
		}
	}
	if _, err := p.e.mergeFolders(p.path("B"), []string{p.path("A"), p.path("B")}); err != nil {
		t.Error(err)
	}
	if _, err := p.e.mergeFolders(p.path("Users/Me/Downloads"), []string{p.path("Users/Me/Documents"), p.path("B")}); err != nil {
		t.Error(err)
	}
	if err := p.e.movable(p.path("Users/Me/Downloads/Photos")); err != nil {
		t.Error(err)
	}
	if link(t, p.path("A"), p.path("way")) {
		defer os.Remove(p.path("way"))
		if _, err := p.e.mergeFolders("", []string{p.path("A"), p.path("way")}); err == nil {
			t.Error("a folder was merged with itself")
		}
	}
}

func TestSortByKind(t *testing.T) {
	p := newPC(t)
	for _, n := range []string{"a.jpg", "b.JPG", "film.mkv", "letter.pdf", "strange.qqq", "Game.lnk", "half.zip.crdownload", "half2.zip", "half2.zip.aria2", "~$letter.docx", ".hidden", "desktop.ini", "Pictures/old.jpg"} {
		p.write("Loose/"+n, []byte(n), 0)
	}
	was := inside(t, p.path("Loose"), true)
	r, _ := p.job("scan", "sort", map[string]any{"path": p.path("Loose"), "way": "kind"})
	s := r.(Sorting)
	got := map[string]int{}
	for _, f := range s.Folders {
		got[f.Kind] = len(f.Files)
	}
	if s.Count != 5 || s.Way != "kind" || got["pictures"] != 2 || got["videos"] != 1 || got["documents"] != 1 || len(got) != 3 || len(s.Rest) != 1 {
		t.Fatalf("%+v", s)
	}
	groups := []map[string]any{}
	for _, f := range s.Folders {
		l := []string{}
		for _, x := range f.Files {
			l = append(l, x.Path)
		}
		groups = append(groups, map[string]any{"name": map[string]string{"pictures": "Pictures", "videos": "strange.qqq", "documents": ` CON/../..\x `}[f.Kind], "files": append(l, p.path("Loose/Game.lnk"), p.path("Loose/../outside"))})
	}
	p.write("outside", []byte("o"), 0)
	o, _ := p.job("run", "sort", map[string]any{"groups": groups})
	out := o.(*Outcome)
	if out.Count != 4 || len(out.Failed) != 0 || out.Undo == "" {
		t.Fatalf("%+v", out)
	}
	is := inside(t, p.path("Loose"), true)
	for _, n := range []string{"Pictures/a.jpg", "Pictures/b.JPG", "Pictures/old.jpg", "strange.qqq (2)/film.mkv", "_CON .. .. x/letter.pdf", "strange.qqq", "Game.lnk", "half2.zip"} {
		if _, ok := is[n]; !ok {
			t.Errorf("%s is missing: %v", n, is)
		}
	}
	if !exists(p.path("outside")) {
		t.Error("a file from elsewhere was moved")
	}
	o, _ = p.job("back", "tidy", map[string]any{"path": out.Undo})
	if b := o.(*Outcome); len(b.Failed) != 0 {
		t.Fatalf("%+v", b)
	}
	compare(t, was, inside(t, p.path("Loose"), true))
}

func TestSortWithModel(t *testing.T) {
	p := newPC(t)
	for i := 0; i < 40; i++ {
		p.write(fmt.Sprintf("Loose/IMG_%04d.jpg", i), []byte{byte(i)}, time.Duration(i)*day)
	}
	p.write("Loose/invoice march.pdf", []byte("i"), 0)
	p.write("Loose/invoice april.pdf", []byte("i2"), 0)
	p.write("Loose/secret plan.txt", []byte("the content stays at home"), 0)
	p.write("Loose/Bills/old.pdf", []byte("b"), 0)
	var bodies []string
	busy := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q question
		b := new(strings.Builder)
		dec := json.NewDecoder(r.Body)
		if r.URL.Path != "/api/sort" || dec.Decode(&q) != nil {
			w.WriteHeader(404)
			return
		}
		if busy {
			w.WriteHeader(429)
			return
		}
		_ = json.NewEncoder(b).Encode(q)
		bodies = append(bodies, b.String())
		var pics, bills []int
		for i, f := range q.Files {
			if strings.HasPrefix(f.Name, "IMG") {
				pics = append(pics, i)
			}
			if strings.HasPrefix(f.Name, "invoice") {
				bills = append(bills, i)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"folders": []any{
			map[string]any{"name": "Camera: 2026", "files": append(pics, 999, -1)},
			map[string]any{"name": "bills", "files": append(bills, bills...)},
			map[string]any{"name": "..", "files": []int{0, 1, 2}},
			map[string]any{"name": "Nothing", "files": pics},
		}})
	}))
	defer srv.Close()
	old := homes
	homes = []string{srv.URL}
	defer func() { homes = old }()
	r, _ := p.job("scan", "sort", map[string]any{"path": p.path("Loose"), "way": "ai", "lang": "en"})
	s := r.(Sorting)
	if s.Way != "ai" || s.Note != "" || s.Count != 43 || len(s.Folders) != 2 || len(s.Rest) != 1 {
		t.Fatalf("%+v", s)
	}
	if f := s.Folders[0]; f.Name != "Camera 2026" || len(f.Files) != 40 || f.Exists {
		t.Errorf("%s: %d", f.Name, len(f.Files))
	}
	if f := s.Folders[1]; f.Name != "Bills" || len(f.Files) != 2 || !f.Exists {
		t.Errorf("%+v", f)
	}
	if len(bodies) != 1 || strings.Contains(bodies[0], "stays at home") || strings.Contains(bodies[0], filepath.Base(p.root)) || strings.Count(bodies[0], "IMG_") != 1 {
		t.Errorf("told: %v", bodies)
	}
	busy = true
	r, _ = p.job("scan", "sort", map[string]any{"path": p.path("Loose"), "way": "ai", "lang": "en"})
	if s = r.(Sorting); s.Way != "kind" || s.Note != "busy" || len(s.Folders) != 2 {
		t.Errorf("%+v", s)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"  Bills  ": "Bills", "a/b\\c": "a b c", "..": "", "con": "_con", "CON.txt": "_CON.txt", "lpt1": "_lpt1", "aux .x": "_aux .x", "console": "console", "com10": "com10", "end. ": "end", "x\u202egnp.exe": "xgnp.exe",
		"عکس‌های سفر": "عکس‌های سفر", "a\tb\nc": "a b c", "?*": "", strings.Repeat("ab", 60): strings.Repeat("ab", 30), "\u200c": "",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("%q became %q, expected %q", in, got, want)
		}
	}
	for in, want := range map[string]string{"a.tar.gz": ".tar.gz", "a.txt": ".txt", ".env": "", "a": "", "Mr. Smith goes to": "", "x.jpeg": ".jpeg"} {
		if got := extOf(in); got != want {
			t.Errorf("%q ends with %q, expected %q", in, got, want)
		}
	}
}

func TestJournals(t *testing.T) {
	p := newPC(t)
	var ids []string
	for i := 0; i < journals+5; i++ {
		j, err := p.e.newJournal()
		if err != nil {
			t.Fatal(err)
		}
		if i%7 != 3 {
			_ = j.add(step{Do: "made", From: p.path("x")})
		}
		if id := j.end(); id != "" {
			ids = append(ids, id)
		}
		time.Sleep(time.Millisecond)
	}
	l, _ := os.ReadDir(p.path("data/undo"))
	if len(l) > journals || !sort.StringsAreSorted(ids) || !exists(p.e.journalFile(ids[len(ids)-1])) {
		t.Errorf("%d journals", len(l))
	}
	for _, bad := range []string{"", "../settings", "1", "12345678901/../x"} {
		if _, err := p.e.runBack(t.Context(), newReporter("x", func(Event) {}), jobArgs{Path: bad}); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestPlaces(t *testing.T) {
	p := newPC(t)
	for _, n := range []string{"bill.pdf", "photo.jpg", "half.zip.part", "half.zip", "Chrome.lnk", "desktop.ini", "Old/inside.txt"} {
		p.put("Users/Me/Downloads/"+n, 100)
	}
	p.put("Users/Me/Documents/letter.docx", 100)
	if err := os.MkdirAll(p.path("Users/Me/Desktop"), 0o755); err != nil {
		t.Fatal(err)
	}
	places := func() string {
		v, err := p.e.Call("Places", nil)
		if err != nil {
			t.Fatal(err)
		}
		s := ""
		for _, x := range v.([]Place) {
			s += fmt.Sprintf("%s %s %d, ", x.ID, filepath.Base(x.Path), x.Files)
		}
		return s
	}
	if s := places(); s != "downloads Downloads 2, desktop Desktop 0, documents Documents 1, " {
		t.Errorf("places: %s", s)
	}
	// a folder that is never to be touched is not offered, and the chosen way of sorting is kept
	if _, err := p.e.Call("SaveSettings", []byte(`{"exclude":[`+quoted(p.path("Users/Me/Documents"))+`],"sortWay":"ai"}`)); err != nil {
		t.Fatal(err)
	}
	if s := places(); s != "downloads Downloads 2, desktop Desktop 0, " {
		t.Errorf("places without documents: %s", s)
	}
	if v, _ := p.e.Call("Settings", nil); v.(Settings).SortWay != "ai" {
		t.Errorf("settings: %+v", v)
	}
	if _, err := p.e.Call("SaveSettings", []byte(`{"sortWay":"guess"}`)); err != nil {
		t.Fatal(err)
	}
	if v, _ := p.e.Call("Settings", nil); v.(Settings).SortWay != "" {
		t.Errorf("an unknown way was kept: %+v", v)
	}
}
