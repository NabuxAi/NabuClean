package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// pc builds a small Windows profile in a temporary folder and points the engine at it.
type pc struct {
	t    *testing.T
	root string
	e    *Engine
	mu   sync.Mutex
	ev   []Event
	wait map[string]chan Event
}

func newPC(t *testing.T) *pc {
	root := t.TempDir()
	if l := longPath(root); l != "" {
		root = l
	}
	p := &pc{t: t, root: root, wait: map[string]chan Event{}}
	home := filepath.Join(root, "Users", "Me")
	set := map[string]string{
		"SystemRoot": filepath.Join(root, "Windows"), "SystemDrive": strings.TrimSuffix(root, string(filepath.Separator)), "LOCALAPPDATA": filepath.Join(home, "AppData", "Local"), "APPDATA": filepath.Join(home, "AppData", "Roaming"),
		"ProgramData": filepath.Join(root, "ProgramData"), "USERPROFILE": home, "TEMP": filepath.Join(home, "AppData", "Local", "Temp"), "ProgramFiles": filepath.Join(root, "Program Files"), "ProgramFiles(x86)": filepath.Join(root, "Program Files (x86)"),
		"ProgramW6432": filepath.Join(root, "Program Files"), "PUBLIC": filepath.Join(root, "Users", "Public"),
	}
	old := env
	env = func(k string) string {
		if v, ok := set[k]; ok {
			return v
		}
		return os.Getenv(k)
	}
	for _, v := range set {
		_ = os.MkdirAll(v, 0o755)
	}
	oldFolders, oldFolder := userFolders, userFolder
	userFolder = func(id string) string {
		return map[string]string{"downloads": filepath.Join(home, "Downloads"), "desktop": filepath.Join(home, "Desktop"), "documents": filepath.Join(home, "Documents")}[id]
	}
	userFolders = func() []string { // the test never looks at the real folders of whoever runs it
		var l []string
		for _, n := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Videos", "Music"} {
			l = append(l, filepath.Join(home, n))
		}
		return l
	}
	oldClock := clock
	clock = func() time.Time { return time.Now().Add(30 * day) } // everything the test makes now is a month old
	t.Cleanup(func() { env, clock, userFolders, userFolder = old, oldClock, oldFolders, oldFolder })
	t.Setenv("NC_BIN", filepath.Join(root, "bin"))
	t.Setenv("USERPROFILE", home)
	p.e = New(filepath.Join(root, "data"), func(ev Event) {
		p.mu.Lock()
		p.ev = append(p.ev, ev)
		c := p.wait[ev.Job]
		p.mu.Unlock()
		if ev.Type != "progress" && c != nil {
			c <- ev
		}
	})
	return p
}

func (p *pc) path(s string) string { return filepath.Join(p.root, filepath.FromSlash(s)) }

// put writes a file; fresh makes it as new as the clock of the test.
func (p *pc) put(s string, size int, fresh ...bool) string {
	p.t.Helper()
	f := p.path(s)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		p.t.Fatal(err)
	}
	b := make([]byte, size)
	r := rand.New(rand.NewSource(int64(len(s)*7919 + size + int(s[len(s)-1]))))
	r.Read(b)
	if err := os.WriteFile(f, b, 0o644); err != nil {
		p.t.Fatal(err)
	}
	if len(fresh) > 0 && fresh[0] {
		n := clock()
		_ = os.Chtimes(f, n, n)
	}
	return f
}

func (p *pc) job(kind, module string, args any) (any, Event) {
	p.t.Helper()
	id := fmt.Sprintf("%s-%s-%d", kind, module, len(p.ev))
	c := make(chan Event, 1)
	p.mu.Lock()
	p.wait[id] = c
	p.mu.Unlock()
	b, _ := json.Marshal(args)
	if args == nil {
		b = nil
	}
	full, _ := json.Marshal(map[string]any{"job": id, "kind": kind, "module": module, "args": json.RawMessage(orObject(b))})
	if _, err := p.e.Call("Start", full); err != nil {
		p.t.Fatal(err)
	}
	select {
	case ev := <-c:
		if ev.Type == "error" {
			p.t.Fatalf("%s %s: %s", kind, module, ev.Error)
		}
		return ev.Result, ev
	case <-time.After(60 * time.Second):
		p.t.Fatalf("%s %s never ended", kind, module)
	}
	return nil, Event{}
}

func orObject(b []byte) []byte {
	if len(b) == 0 {
		return []byte("{}")
	}
	return b
}

func items(c Cleanup) map[string]Item {
	m := map[string]Item{}
	for _, g := range c.Groups {
		for _, i := range g.Items {
			m[i.ID] = i
		}
	}
	return m
}

func gone(t *testing.T, want bool, files ...string) {
	t.Helper()
	for _, f := range files {
		if exists(f) == want {
			t.Errorf("%s: still there = %v", f, exists(f))
		}
	}
}

func link(t *testing.T, target, name string) bool {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(name), 0o755)
	if err := os.Symlink(target, name); err != nil {
		t.Log("no links here:", err)
		return false
	}
	return true
}

// The cleaning list of a Mac is another one; mac_test.go looks at it.
func windowsList(t *testing.T) {
	if closedPackages {
		t.Skip("only for the places of Windows")
	}
}

func TestCleanup(t *testing.T) {
	windowsList(t)
	p := newPC(t)
	const L, R = "Users/Me/AppData/Local/", "Users/Me/AppData/Roaming/"
	old1 := p.put(L+"Temp/old.tmp", 5000)
	old2 := p.put(L+"Temp/setup/a/b/file.dat", 70000)
	fresh := p.put(L+"Temp/new.tmp", 3000, true)
	half := p.put(L+"Temp/busy/old.dat", 4000)
	half2 := p.put(L+"Temp/busy/deep/new.dat", 4000, true)
	git := p.put(L+"Temp/work/.git/config", 100)
	git2 := p.put(L+"Temp/work/main.go", 9000)
	worktree := p.put(L+"Temp/tree/sub/.git", 40)
	film := p.put(L+"Temp/rec/capture.mp4", 200000)
	keepMe := p.put(L+"Temp/mine/notes.txt", 800)
	site := p.put(L+"Temp/my-plugin.zip", 90000)
	source := p.put(L+"Temp/shop/app/package.json", 300)
	unpacked := p.put(L+"Temp/nsx12.tmp/app-64.7z", 90000)
	snip := p.put(L+"Packages/Snip/TempState/Recordings/take 1.mp4", 90000)
	voice1, voice2 := p.put(L+"Temp/1a.tmp.wav", 700), p.put(L+"Temp/2B.TMP.WAV", 900)
	voice3 := p.put(L+"Temp/3c.wav", 500, true)
	tile := p.put(L+"Packages/Snip/TempState/tile.png", 1000)
	outside := p.put("Precious/photo.jpg", 12345)
	linked := link(t, p.path("Precious"), p.path(L+"Temp/setup/link"))
	chrome := p.put(L+"Google/Chrome/User Data/Default/Cache/Cache_Data/f_1", 90000)
	code := p.put(L+"Google/Chrome/User Data/Profile 1/Code Cache/js/x", 6000)
	cookies := p.put(L+"Google/Chrome/User Data/Default/Network/Cookies", 4000)
	logins := p.put(L+"Google/Chrome/User Data/Default/Login Data", 4000)
	sw := p.put(L+"Google/Chrome/User Data/Default/Service Worker/CacheStorage/a", 4000)
	chat := p.put(R+"slack/Cache/Cache_Data/f_1", 5000)
	chatData := p.put(R+"slack/Local Storage/leveldb/1.ldb", 5000)
	notCache := p.put(R+"MyApp/Cache/important.db", 5000)
	shader := p.put(L+"D3DSCache/abc/x.bin", 7000)
	thumb := p.put(L+"Microsoft/Windows/Explorer/thumbcache_96.db", 7000)
	explorer := p.put(L+"Microsoft/Windows/Explorer/ExplorerStartupLog.etl", 7000)
	mail := p.put(L+"Microsoft/Windows/INetCache/Content.Outlook/AB/invoice.pdf", 7000)
	inet := p.put(L+"Microsoft/Windows/INetCache/IE/x.js", 7000)
	npm := p.put(L+"npm-cache/_cacache/content/x", 8000)
	winTemp := p.put("Windows/Temp/x.log", 6000)
	system := p.put("Windows/System32/kernel32.dll", 6000)

	if _, err := p.e.Call("SaveSettings", []byte(`{"exclude":[`+quoted(p.path(L+"Temp/mine"))+`]}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := p.job("scan", "cleanup", nil)
	c := r.(Cleanup)
	it := items(c)
	if got := it["user_temp"]; got.Bytes < 165000 || got.Bytes > 170000 || got.Count < 3 || !got.Selected {
		t.Errorf("user_temp %+v", got)
	}
	for _, s := range []string{"Temp/my-plugin.zip", "Temp/shop", "Packages/Snip/TempState/Recordings"} {
		if got := it["tmp:"+p.path(L+s)]; got.Bytes == 0 || got.Selected || got.Note != "own" {
			t.Errorf("own work %s %+v", s, got)
		}
	}
	if got := it["tmp:"+p.path(L+"Temp/rec")]; got.Bytes != 200000 || got.Selected || got.Note != "own" {
		t.Errorf("recording %+v", got)
	}
	voices := "tmp:" + filepath.Join(p.path(L+"Temp"), "*.wav")
	if got := it[voices]; got.Bytes != 1600 || got.Count != 2 || got.Kind != "wav" || got.Selected || got.Note != "own" {
		t.Errorf("small recordings %+v", got)
	}
	if got := it["app:Google Chrome"]; got.Bytes != 96000 || !got.Selected {
		t.Errorf("chrome %+v", got)
	}
	if got := it["app:Slack"]; got.Bytes != 5000 {
		t.Errorf("slack %+v", got)
	}
	if _, ok := it["app:MyApp"]; ok {
		t.Error("a folder that is only called Cache was taken for one")
	}
	if got := it["npm"]; got.Bytes != 8000 || got.Selected {
		t.Errorf("npm %+v", got)
	}
	if got := it["win_temp"]; got.Selected == !elevated() || got.Locked != !elevated() {
		t.Errorf("win_temp %+v", got)
	}
	var sum, rec int64
	for _, i := range it {
		sum += i.Bytes
		if i.Selected && !i.Locked {
			rec += i.Bytes
		}
	}
	if sum != c.Bytes || rec != c.Recommended {
		t.Errorf("sums %d %d, items %d %d", c.Bytes, c.Recommended, sum, rec)
	}

	var ids []string
	for id, i := range it {
		if i.Selected {
			ids = append(ids, id)
		}
	}
	ids = append(ids, "win_temp", "nonsense")
	o, _ := p.job("run", "cleanup", map[string]any{"items": ids})
	out := o.(*Outcome)
	gone(t, true, old1, old2, chrome, code, chat, shader, thumb, inet, unpacked, tile, p.path(L+"Temp/setup"))
	gone(t, false, voice1, voice2, voice3, site, source, snip, fresh, half, half2, git, git2, worktree, film, keepMe, outside, cookies, logins, sw, chatData, notCache, explorer, mail, npm, system)
	gone(t, elevated(), winTemp)
	gone(t, false, p.path(L+"Temp"), p.path(L+"Google/Chrome/User Data/Default/Cache"))
	want := int64(5000 + 70000 + 90000 + 90000 + 6000 + 5000 + 1000 + 7000*3)
	if elevated() {
		want += 6000
	}
	if d := out.Bytes - want; d < 0 || d > 5000 || (d != 0 && !linked) {
		t.Errorf("freed %d, want %d", out.Bytes, want)
	}
	if len(out.Failed) < 1 {
		t.Errorf("the unknown item was not reported: %+v", out)
	}
	a, _ := p.e.Call("Activity", nil)
	if act := a.(Activity); len(act.Entries) != 1 || act.Total != out.Bytes || act.Entries[0].Module != "cleanup" {
		t.Errorf("activity %+v", act)
	}
	// a second look finds nothing of it any more
	r, _ = p.job("scan", "cleanup", nil)
	it = items(r.(Cleanup))
	p.job("run", "cleanup", map[string]any{"items": []string{voices}})
	gone(t, true, voice1, voice2)
	gone(t, false, voice3, site, film)
	for _, id := range []string{"user_temp", "app:Google Chrome", "shader"} {
		if _, ok := it[id]; ok {
			t.Errorf("%s is still listed", id)
		}
	}
}

func quoted(s string) string { b, _ := json.Marshal(s); return string(b) }

// A wrong TEMP must never turn someone's own folder into rubbish.
func TestTempDir(t *testing.T) {
	p := newPC(t)
	for s, ok := range map[string]bool{"Users/Me/AppData/Local/Temp": true, "Elsewhere/tmp": true, "Users/Me/Documents/tmp": true, "Users/Me/Documents": false, "Users/Me": false, "Users/Me/AppData/Local": false, "Users": false, "": false, "Windows": false} {
		dir := p.path(s)
		_ = os.MkdirAll(dir, 0o755)
		old := env
		env = func(k string) string {
			if k == "TEMP" {
				return dir
			}
			return old(k)
		}
		if got := tempDir(); (got != "") != ok {
			t.Errorf("TEMP=%s gives %q", s, got)
		}
		env = old
	}
}

// What lies behind a link belongs to somebody else, unless the link is a cache that was moved to another place.
func TestLinks(t *testing.T) {
	windowsList(t)
	p := newPC(t)
	const L = "Users/Me/AppData/Local/"
	program := p.put("Program Files/Editor/editor.exe", 9000)
	plan := p.put("Users/Me/Documents/Work/plan.docx", 9000)
	moved := p.put("Elsewhere/npm/content/x", 8000)
	normal := p.put(L+"NVIDIA/DXCache/a.bin", 8000)
	if !link(t, p.path("Program Files/Editor"), p.path(L+"D3DSCache")) {
		t.Skip()
	}
	link(t, p.path("Elsewhere/npm"), p.path(L+"npm-cache/_cacache"))
	link(t, p.path("Users/Me/Documents/Work"), p.path(L+"Temp/setup/link"))
	link(t, p.path("Users/Me/Documents/Work"), p.path(L+"NVIDIA/GLCache"))
	old := p.put(L+"Temp/setup/x.tmp", 700)
	p.job("scan", "cleanup", nil)
	o, _ := p.job("run", "cleanup", map[string]any{"items": []string{"shader", "npm", "user_temp"}})
	gone(t, true, moved, normal, old, p.path(L+"Temp/setup"))
	gone(t, false, program, plan, p.path("Elsewhere/npm"), p.path(L+"npm-cache/_cacache"))
	if out := o.(*Outcome); out.Skipped < 2 {
		t.Errorf("the refused folders were not counted: %+v", out)
	}
	if _, err := holdDir(p.path(L+"npm-cache/_cacache"), false); !errors.Is(err, errLink) {
		t.Error("a link was taken for a folder:", err)
	}
	// while a folder is held it cannot be exchanged
	release, err := holdDir(p.path("Elsewhere/npm"), false)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && os.Rename(p.path("Elsewhere/npm"), p.path("Elsewhere/other")) == nil {
		t.Error("a held folder was moved away")
		_ = os.Rename(p.path("Elsewhere/other"), p.path("Elsewhere/npm"))
	}
	release()
	if err := os.Rename(p.path("Elsewhere/npm"), p.path("Elsewhere/other")); err != nil {
		t.Error("the folder is still held:", err)
	}
}

func TestWalk(t *testing.T) {
	p := newPC(t)
	n := 0
	for i := 0; i < 300; i++ {
		p.put(fmt.Sprintf("w/%d/%d/f%d", i%7, i%31, i), i)
		n++
	}
	link(t, p.path("w"), p.path("w/loop"))
	for _, workers := range []int{1, 2, 8, 32} {
		var mu sync.Mutex
		files, links := 0, 0
		walk(context.Background(), []string{p.path("w")}, workers, func(x entry) bool {
			mu.Lock()
			defer mu.Unlock()
			if x.link {
				links++
			} else if !x.dir {
				files++
			}
			return true
		}, nil)
		if files != n || links > 1 {
			t.Errorf("%d workers: %d files, %d links", workers, files, links)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	seen := 0
	var mu sync.Mutex
	walk(ctx, []string{p.path("w")}, 3, func(entry) bool {
		mu.Lock()
		defer mu.Unlock()
		if seen++; seen == 20 {
			cancel()
		}
		return true
	}, nil)
	cancel()
	if seen > 200 {
		t.Error("the walk did not stop", seen)
	}
	denied := 0
	walk(context.Background(), []string{p.path("nowhere")}, 2, func(entry) bool { return true }, func(string) { denied++ })
	if denied != 1 {
		t.Error("a missing folder was not reported")
	}
}

func TestProtected(t *testing.T) {
	windowsList(t)
	p := newPC(t)
	for s, want := range map[string]bool{
		"": true, "Windows": true, "Windows/System32/drivers/x.sys": true, "Windows/Temp": true, "Program Files": true, "Program Files (x86)": true, "Program Files/Some App": false, "Program Files/WindowsApps/x": true, "Program Files/Common Files": true,
		"ProgramData": true, "ProgramData/Microsoft/x": true, "ProgramData/Some App": false, "Users": true, "Users/Me": true, "Users/Me/AppData": true, "Users/Me/AppData/Local": true, "Users/Me/AppData/Local/Some": false, "Users/Me/Documents": true,
		"Users/Me/Documents/a.txt": false, "Users/Me/Downloads": true, "Users/Public": true, "Games/Big": false, "Windowsold": false,
	} {
		if got := protected(p.path(s)); got != want {
			t.Errorf("protected(%q) = %v", s, got)
		}
	}
	if !protected("relative/path") || !protected(string(filepath.Separator)) {
		t.Error("a relative path or a root is not safe")
	}
}

func TestWithin(t *testing.T) {
	a := t.TempDir()
	for _, c := range []struct {
		p, d string
		want bool
	}{{"x/y", "x", true}, {"x", "x", true}, {"xy", "x", false}, {"x", "x/y", false}, {"x/../z", "x", false}, {"x/y/../q", "x", true}} {
		if got := within(filepath.Join(a, "k")+string(filepath.Separator)+filepath.FromSlash(c.p), filepath.Join(a, "k", filepath.FromSlash(c.d))); got != c.want {
			t.Errorf("within(%s, %s) = %v", c.p, c.d, got)
		}
	}
}

func TestClutter(t *testing.T) {
	p := newPC(t)
	put := func(s string, b []byte) string {
		f := p.path(s)
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	blob := func(seed int64, n int) []byte { b := make([]byte, n); rand.New(rand.NewSource(seed)).Read(b); return b }
	A := blob(1, 700<<10)
	a1, a2, a3 := put("Lib/one/a.jpg", A), put("Lib/two/a copy.jpg", A), put("Lib/three/a (2).jpg", A)
	B := append([]byte(nil), A...)
	B[350<<10] ^= 1 // same size, same start, same end
	b1 := put("Lib/one/b.jpg", B)
	C := blob(3, 90<<10)
	c1, c2 := put("Lib/one/c.bin", C), put("Lib/two/c.bin", C)
	put("Lib/one/small1", blob(4, 1000))
	put("Lib/one/small2", blob(4, 1000))
	put("Lib/app/node_modules/x/c.bin", C)
	put("Lib/secret/c.bin", C)
	n := time.Now()
	_ = os.Chtimes(a1, n, n.Add(-9*day))
	_ = os.Chtimes(a2, n, n.Add(-5*day))
	if _, err := p.e.Call("SaveSettings", []byte(`{"roots":[`+quoted(p.path("Lib"))+`],"exclude":[`+quoted(p.path("Lib/secret"))+`]}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := p.job("scan", "clutter", nil)
	c := r.(Clutter)
	if len(c.Dups) != 2 || c.DupCount != 3 {
		t.Fatalf("duplicates: %+v", c.Dups)
	}
	if c.Dups[0].Files[0].Path != a1 || len(c.Dups[0].Files) != 3 {
		t.Errorf("the oldest copy must come first: %+v", c.Dups[0])
	}
	// everything chosen by mistake: one copy of each must survive, and nothing foreign may go
	all := []string{a1, a2, a3, c1, c2, b1, p.path("Lib/secret/c.bin"), p.path("Windows")}
	o, _ := p.job("run", "clutter", map[string]any{"trash": all})
	out := o.(*Outcome)
	left := 0
	for _, f := range []string{a1, a2, a3} {
		if exists(f) {
			left++
		}
	}
	if left == 0 || (!exists(c1) && !exists(c2)) || !exists(b1) || !exists(p.path("Lib/secret/c.bin")) {
		t.Errorf("too much was removed: %d copies left, %+v", left, out)
	}
	if len(out.Items) != 0 {
		t.Logf("removed %v", out.Items)
	}

	r, _ = p.job("scan", "clutter", nil)
	c = r.(Clutter)
	var trash []string
	for _, d := range c.Dups {
		for _, f := range d.Files[1:] {
			trash = append(trash, f.Path)
		}
	}
	// the copy that should stay is changed in the meantime: then its twins must stay too
	changed := c.Dups[0].Files[0].Path
	if err := os.WriteFile(changed, blob(9, int(c.Dups[0].Size)), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(changed, n, n.Add(-2*day))
	o, _ = p.job("run", "clutter", map[string]any{"trash": trash})
	out = o.(*Outcome)
	for _, f := range c.Dups[0].Files[1:2] {
		if !exists(f.Path) && len(c.Dups[0].Files) == 2 {
			t.Errorf("the last good copy %s was removed", f.Path)
		}
	}
	good := 0
	for _, f := range c.Dups[0].Files[1:] {
		if exists(f.Path) {
			good++
		}
	}
	if good == 0 {
		t.Error("no copy of the first set is left")
	}
	if len(c.Dups) > 1 {
		if exists(c.Dups[1].Files[1].Path) || !exists(c.Dups[1].Files[0].Path) {
			t.Error("the second set was not cleaned properly")
		}
		if out.Bytes == 0 {
			t.Error("nothing was counted")
		}
	}
}

func TestLens(t *testing.T) {
	p := newPC(t)
	sizes := map[string]int64{}
	for i := 0; i < 200; i++ {
		s := fmt.Sprintf("disk/a%d/b%d/f%d.bin", i%3, i%5, i)
		p.put(s, 100+i)
		sizes[fmt.Sprintf("a%d", i%3)] += int64(100 + i)
	}
	p.put("disk/top.bin", 9999)
	p.put("other/x.bin", 50)
	root := p.path("disk")
	r, _ := p.job("scan", "lens", map[string]any{"path": root})
	if m := r.(map[string]any); m["count"].(int64) != 201 {
		t.Errorf("count %v", m)
	}
	open := func(s string) LensNode {
		x, err := p.e.Call("LensOpen", []byte(`{"path":`+quoted(s)+`}`))
		if err != nil {
			t.Fatal(err)
		}
		return x.(LensNode)
	}
	n := open(root)
	if len(n.Items) != 4 || !sort.SliceIsSorted(n.Items, func(i, k int) bool { return n.Items[i].Bytes > n.Items[k].Bytes }) {
		t.Fatalf("items %+v", n.Items)
	}
	var sum int64
	for _, x := range n.Items {
		if x.Dir && x.Bytes != sizes[x.Name] {
			t.Errorf("%s has %d, want %d", x.Name, x.Bytes, sizes[x.Name])
		}
		sum += x.Bytes
	}
	if sum != n.Bytes {
		t.Error("the sum is wrong")
	}
	if _, err := p.e.Call("LensOpen", []byte(`{"path":`+quoted(p.path("other"))+`}`)); err == nil {
		t.Error("a folder outside the map was opened")
	}
	b := open(p.path("disk/a1/b2"))
	o, _ := p.job("run", "lens", map[string]any{"trash": []string{p.path("disk/a1/b2"), p.path("other"), root, p.path("disk/top.bin")}})
	out := o.(*Outcome)
	if len(out.Items) != 2 || len(out.Failed) != 2 || out.Bytes != b.Bytes+9999 || !exists(p.path("other/x.bin")) {
		t.Errorf("outcome %+v", out)
	}
	n = open(root)
	for _, x := range n.Items {
		if x.Name == "a1" && x.Bytes != sizes["a1"]-b.Bytes {
			t.Errorf("the map was not corrected: %d", x.Bytes)
		}
		if x.Name == "top.bin" {
			t.Error("top.bin is still shown")
		}
	}
}

func TestStop(t *testing.T) {
	p := newPC(t)
	for i := 0; i < 400; i++ {
		p.put(fmt.Sprintf("many/%d/%d", i%50, i), 10)
	}
	c := make(chan Event, 1)
	p.wait["stop"] = c
	if _, err := p.e.Call("Start", []byte(`{"job":"stop","kind":"scan","module":"lens","args":{"path":`+quoted(p.path("many"))+`}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.e.Call("Stop", []byte(`{"job":"stop"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-c:
		if ev.Type != "done" {
			t.Errorf("%+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the job did not stop")
	}
	if _, err := p.e.Call("Start", []byte(`{"job":"x","kind":"scan","module":"nothing"}`)); err == nil {
		t.Error("an unknown module was accepted")
	}
	if _, err := p.e.Call("Nope", nil); err == nil {
		t.Error("an unknown method was accepted")
	}
}

func TestWinget(t *testing.T) {
	out := "\r   - \r   \\ \r                                                                                                                        \r" +
		"Name                              Id                          Version        Available      Source\r\n" +
		"---------------------------------------------------------------------------------------------------\r\n" +
		"Git                               Git.Git                     2.44.0         2.47.1         winget\r\n" +
		"Microsoft Visual C++ 2015-2022 R… Microsoft.VCRedist.2015+.x… 14.38.33130.0  14.42.34433.0  winget\r\n" +
		"微信                              Tencent.WeChat              3.9.8          3.9.12         winget\r\n" +
		"Zoom Workplace                    Zoom.Zoom                   < 6.0.1        6.2.7          winget\r\n" +
		"4 upgrades available.\r\n\r\n" +
		"The following packages have an upgrade available, but require explicit targeting for upgrade:\r\n" +
		"Name    Id              Version Available Source\r\n" +
		"------------------------------------------------\r\n" +
		"Discord Discord.Discord 1.0.9   1.0.91    winget\r\n"
	l := parseWinget(out)
	if len(l) != 5 {
		t.Fatalf("%d: %+v", len(l), l)
	}
	if l[0] != (Update{ID: "Git.Git", Name: "Git", Current: "2.44.0", Available: "2.47.1", Selected: true}) {
		t.Errorf("%+v", l[0])
	}
	if l[1].ID != "Microsoft.VCRedist.2015+.x…" || l[1].Available != "14.42.34433.0" {
		t.Errorf("%+v", l[1])
	}
	if l[2].Name != "微信" || l[2].ID != "Tencent.WeChat" || l[2].Current != "3.9.8" {
		t.Errorf("%+v", l[2])
	}
	if l[3].Current != "< 6.0.1" || l[4].ID != "Discord.Discord" {
		t.Errorf("%+v %+v", l[3], l[4])
	}
	if x := parseWinget("No installed package found matching input criteria.\r\n"); len(x) != 0 {
		t.Errorf("%+v", x)
	}
}

func TestPercent(t *testing.T) {
	for s, want := range map[string]float64{"[==== 20.0%  ]": .2, "Verification 7% complete.": .07, "[=====100.0%=====]": 1, "x 62.3% y 70.5%": .705, "15,5 %": .155} {
		if v, ok := percentIn(s); !ok || v < want-.001 || v > want+.001 {
			t.Errorf("%q = %v %v", s, v, ok)
		}
	}
	if _, ok := percentIn("no number %"); ok {
		t.Error("found a number where there is none")
	}
	if !versionLess("4.18.2.1", "4.18.10.0") || versionLess("4.18.24090.11-0", "4.18.24080.9-0") {
		t.Error("versions are compared as text")
	}
}

// Folders with the same content are one decision, however many files lie in them.
func TestDuplicateFolders(t *testing.T) {
	p := newPC(t)
	trip := func(at string, less ...string) {
		for i := range 6 {
			if n := fmt.Sprintf("day%d/IMG_%d.jpg", i%2, i); !slices.Contains(less, n) {
				p.write(at+"/"+n, blob(int64(100+i), (70+i)<<10), 0)
			}
		}
		if !slices.Contains(less, "notes.txt") {
			p.write(at+"/notes.txt", []byte("a small file"), 0)
		}
		p.write(at+"/Thumbs.db", blob(int64(len(at)), 9<<10), 0) // Windows makes them, they say nothing
	}
	trip("Lib/Trip")
	trip("Lib/Backup/Trip")
	trip("Lib/Trip - Copy")
	trip("Lib/Old phone", "day1/IMG_1.jpg", "notes.txt")     // day0 is complete, day1 is not
	p.write("Lib/IMG_2.jpg", blob(102, 72<<10), 9*day)       // a single copy beside them
	p.write("Lib/letters/a.bin", blob(7, 80<<10), 0)         // a set of its own
	p.write("Lib/other/b.bin", blob(7, 80<<10), 0)           //
	for _, d := range []string{"Lib/tool", "Lib/tool two"} { // two programs with a library in common
		p.write(d+"/x.exe", blob(int64(len(d)), 90<<10), 0)
		for i := range 3 {
			p.write(fmt.Sprintf("%s/bin%d.dll", d, i), blob(int64(200+i), 90<<10), 0)
			p.write(fmt.Sprintf("%s/data/pic%d.png", d, i), blob(int64(300+i), 90<<10), 0)
		}
	}
	for _, d := range []string{"Lib/player", "Lib/Backup/player"} { // the same program twice
		p.write(d+"/x.exe", blob(400, 90<<10), 0)
		for i := range 4 {
			p.write(fmt.Sprintf("%s/lib%d.dll", d, i), blob(int64(410+i), 90<<10), 0)
		}
	}
	if _, err := p.e.Call("SaveSettings", []byte(`{"roots":[`+quoted(p.path("Lib"))+`]}`)); err != nil {
		t.Fatal(err)
	}
	r, _ := p.job("scan", "clutter", nil)
	c := r.(Clutter)
	show := func(l []FileRef) string {
		var s []string
		for _, f := range l {
			rel, _ := filepath.Rel(p.path("Lib"), f.Path)
			s = append(s, filepath.ToSlash(rel))
		}
		return strings.Join(s, " | ")
	}
	var got []string
	for _, d := range c.Folders {
		got = append(got, fmt.Sprintf("%d: %s", d.Files, show(d.Folders)))
	}
	if s := strings.Join(got, "\n"); s != "7: Trip | Backup/Trip | Trip - Copy\n5: player | Backup/player\n3: Trip/day0 | Old phone/day0" {
		t.Errorf("folders:\n%s", s)
	}
	got = nil
	for _, d := range c.Dups {
		got = append(got, show(d.Files))
	}
	sort.Strings(got)
	// the pictures of Trip only stand there with the copies outside the folders that exist twice
	want := []string{"IMG_2.jpg | Trip/day0/IMG_2.jpg", "Old phone/day1/IMG_3.jpg | Trip/day1/IMG_3.jpg", "Old phone/day1/IMG_5.jpg | Trip/day1/IMG_5.jpg", "letters/a.bin | other/b.bin"}
	for i := range got { // files of the same age stand by the length of their path
		s := strings.Split(got[i], " | ")
		sort.Strings(s)
		got[i] = strings.Join(s, " | ")
	}
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Errorf("files:\n%s", strings.Join(got, "\n"))
	}
	if len(c.Alike) != 1 || show([]FileRef{{Path: c.Alike[0].A}, {Path: c.Alike[0].B}}) != "Trip | Old phone" || c.Alike[0].Same != 5 || c.Alike[0].Files != [2]int{7, 5} {
		t.Errorf("alike: %+v", c.Alike)
	}

	// everything chosen by mistake: something of each stays, and no program is torn apart
	all := []string{p.path("Lib/tool/bin0.dll")}
	for _, d := range c.Folders {
		for _, f := range d.Folders {
			all = append(all, f.Path)
		}
	}
	for _, d := range c.Dups {
		for _, f := range d.Files {
			all = append(all, f.Path)
		}
	}
	was := inside(t, p.path("Lib"), false)
	_, _ = p.job("run", "clutter", map[string]any{"trash": all})
	contents := func(m map[string]string) map[string]bool {
		s := map[string]bool{}
		for k, v := range m {
			if !strings.HasSuffix(k, "/") && !strings.HasSuffix(k, "Thumbs.db") {
				s[v] = true
			}
		}
		return s
	}
	if a, b := contents(was), contents(inside(t, p.path("Lib"), false)); len(a) != len(b) {
		t.Errorf("%d different files before, %d after", len(a), len(b))
	}

	// the copies: they go, and with them nothing else
	r, _ = p.job("scan", "clutter", nil)
	c = r.(Clutter)
	var copies []string
	for _, d := range c.Folders {
		for _, f := range d.Folders[1:] {
			copies = append(copies, f.Path)
		}
	}
	p.write("Lib/Trip/day0/new.txt", []byte("came in between"), 0) // Trip is not what it was
	o, _ := p.job("run", "clutter", map[string]any{"trash": copies})
	out := o.(*Outcome)
	for _, f := range copies {
		if exists(f) == slices.Contains(out.Items, f) {
			t.Errorf("%s: there %v, reported %v", f, exists(f), out.Items)
		}
	}
	if a, b := contents(was), contents(inside(t, p.path("Lib"), false)); len(a)+1 != len(b) {
		t.Errorf("%d different files before, %d after", len(a), len(b))
	}
}
