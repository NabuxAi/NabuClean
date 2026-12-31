package engine

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"unicode/utf16"
)

func TestVersions(t *testing.T) {
	newer := [][2]string{{"0.7.0-beta.11", "0.7.0-beta.8"}, {"0.7.0", "0.7.0-beta.19"}, {"app-1.10.0", "app-1.9.3"}, {"v2.0", "1.9.9"}, {"1.0.0-rc.1", "1.0.0-beta.4"}}
	for _, x := range newer {
		a, b := readVersion(x[0]), readVersion(x[1])
		if a == nil || b == nil {
			t.Fatalf("%v is no version", x)
		}
		for i := range a {
			if a[i] != b[i] {
				if a[i] < b[i] {
					t.Errorf("%s should be newer than %s", x[0], x[1])
				}
				break
			}
		}
	}
	for _, n := range []string{"data", "2026", "Python313", "1.2.3-final-photos", "User Data", "x64", "1.2 GB"} {
		if readVersion(n) != nil {
			t.Errorf("%q is no version", n)
		}
	}
}

func TestPageAfterRestart(t *testing.T) {
	const gb = int64(1) << 30
	for _, x := range []struct {
		lines []string
		want  int64
	}{
		{[]string{`c:\pagefile.sys 12288 12288`, `d:\pagefile.sys 16384 49152`}, 23 * gb},
		{[]string{`d:\pagefile.sys 16384 49152`}, 35 * gb},
		{[]string{`?:\pagefile.sys`}, 0},
		{[]string{`c:\pagefile.sys 0 0`}, 0},
		{[]string{`c:\pagefile.sys 1024 65536`}, 0},
		{nil, 0},
		{[]string{`c:\pagefile.sys`}, 0},
	} {
		if got := pageAfterRestart(x.lines, "C:", 35*gb); got != x.want {
			t.Errorf("%q: %d, want %d", x.lines, got>>30, x.want>>30)
		}
	}
}

func TestLeftovers(t *testing.T) {
	p := newPC(t)
	alive := func(l ...string) {
		old := programsAlive
		programsAlive = func() ([]string, bool) { return l, true }
		t.Cleanup(func() { programsAlive = old })
	}
	const local = "Users/Me/AppData/Local/"
	mb := 1 << 20

	// a cache a program runs from: its own part and the one it leans on stay
	used := p.put(local+"uv/cache/archive-v0/aaaaaaaa1/Scripts/python.exe", mb)
	p.put(local+"uv/cache/archive-v0/aaaaaaaa1/Lib/late.py", 100)
	base := p.put(local+"uv/cache/archive-v0/bbbbbbbb2/Lib/site-packages/dep.py", 100)
	if err := os.MkdirAll(p.path(local+"uv/cache/archive-v0/aaaaaaaa1/Lib/site-packages"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.path(local+"uv/cache/archive-v0/aaaaaaaa1/Lib/site-packages/_overlay.pth"), []byte(`import site; site.addsitedir("C:\\x\\archive-v0\\bbbbbbbb2\\Lib\\site-packages")`), 0o644); err != nil {
		t.Fatal(err)
	}
	loose := p.put(local+"uv/cache/archive-v0/cccccccc3/big.bin", 2*mb)

	// an installer that was run long ago, and one that waits
	ran := p.put(local+"some-app-updater/installer.exe", mb)
	p.put(local+"some-app-updater/pending/new.exe", mb, true)
	other := p.put(local+"my-updater-notes/installer.exe", mb)

	// versions beside each other
	v8 := p.put(local+"Pilot/0.7.0-beta.8/pilot.exe", mb)
	v17 := p.put(local+"Pilot/0.7.0-beta.17/pilot.exe", mb)
	v19 := p.put(local+"Pilot/0.7.0-beta.19/pilot.exe", mb)
	v14 := p.put(local+"Pilot/0.7.0-beta.14/pilot.exe", mb) // Windows starts this one
	link := []byte("L\x00\x00")
	for _, c := range utf16.Encode([]rune(v14)) {
		link = append(link, byte(c), byte(c>>8))
	}
	p.put("Users/Me/AppData/Roaming/Microsoft/Windows/Start Menu/Programs/Startup/Pilot.lnk", 1)
	if err := os.WriteFile(p.path("Users/Me/AppData/Roaming/Microsoft/Windows/Start Menu/Programs/Startup/Pilot.lnk"), link, 0o644); err != nil {
		t.Fatal(err)
	}
	node := p.put(local+"nvm/v18.1.0/node.exe", mb)
	p.put(local+"nvm/v20.1.0/node.exe", mb)

	// a project that sleeps, one that is in work and a folder that only looks like one
	p.put("Users/Me/Projects/old/package.json", 10)
	p.put("Users/Me/Projects/old/package-lock.json", 10)
	src := p.put("Users/Me/Projects/old/src/index.js", 10)
	slept := p.put("Users/Me/Projects/old/node_modules/a/index.js", mb)
	p.put("Users/Me/Projects/new/package-lock.json", 10)
	p.put("Users/Me/Projects/new/src/index.js", 10, true)
	works := p.put("Users/Me/Projects/new/node_modules/a/index.js", mb)
	p.put("Users/Me/Projects/mono/.git/index", 10, true)
	p.put("Users/Me/Projects/mono/apps/web/package-lock.json", 10)
	part := p.put("Users/Me/Projects/mono/apps/web/node_modules/a/index.js", mb)
	p.put("Users/Me/Projects/bare/package.json", 10)
	bare := p.put("Users/Me/Projects/bare/node_modules/mine.js", mb)
	clock = func() time.Time { return time.Now().Add(40 * day) }

	alive(used, v17)
	res, _ := p.job("scan", "cleanup", nil)
	got := items(res.(Cleanup))
	pilot := func(v string) string { return "old:" + p.path(local+"Pilot/"+v) }
	for id, want := range map[string]int64{"uv": int64(2 * mb), "updaters": int64(2 * mb), pilot("0.7.0-beta.8"): int64(mb), "idle:" + p.path("Users/Me/Projects/old"): int64(mb)} {
		i, ok := got[id]
		if !ok || i.Bytes != want {
			t.Errorf("%s: %+v, want %d bytes", id, i, want)
		}
		if i.Selected != (id == "updaters") {
			t.Errorf("%s: selected is %v", id, i.Selected)
		}
	}
	if got["uv"].Note != "partly" {
		t.Errorf("note of uv: %q", got["uv"].Note)
	}
	for _, id := range []string{pilot("0.7.0-beta.14"), pilot("0.7.0-beta.17"), pilot("0.7.0-beta.19"), "idle:" + p.path("Users/Me/Projects/new"), "idle:" + p.path("Users/Me/Projects/bare"), "idle:" + p.path("Users/Me/Projects/mono/apps/web"), "old:" + p.path(local+"nvm/v18.1.0")} {
		if i, ok := got[id]; ok {
			t.Errorf("must not be offered: %+v", i)
		}
	}

	all := []string{}
	for id := range got {
		all = append(all, id)
	}
	p.job("run", "cleanup", map[string]any{"items": all})
	for _, f := range []string{loose, ran, v8, slept} {
		if exists(f) {
			t.Errorf("still there: %s", f)
		}
	}
	for _, f := range []string{used, base, other, v14, v17, v19, node, src, works, bare, part} {
		if !exists(f) {
			t.Errorf("must stay: %s", f)
		}
	}
}

// A program that starts after the scan keeps what it runs from.
func TestAwakeAfterScan(t *testing.T) {
	p := newPC(t)
	p.put("Users/Me/AppData/Local/Pilot/1.0.0/pilot.exe", 1<<20)
	p.put("Users/Me/AppData/Local/Pilot/1.1.0/pilot.exe", 1<<20)
	res, _ := p.job("scan", "cleanup", nil)
	id := "old:" + p.path("Users/Me/AppData/Local/Pilot/1.0.0")
	if _, ok := items(res.(Cleanup))[id]; !ok {
		t.Fatal("the old version was not found")
	}
	f := p.path("Users/Me/AppData/Local/Pilot/1.0.0/pilot.exe")
	old := programsAlive
	programsAlive = func() ([]string, bool) { return []string{f}, true }
	defer func() { programsAlive = old }()
	out, _ := p.job("run", "cleanup", map[string]any{"items": []string{id}})
	if !exists(f) {
		t.Error("a running program was removed")
	}
	if o := out.(*Outcome); !slices.Contains(o.Failed, id) {
		t.Errorf("it stayed, but nobody is told: %+v", o)
	}
}

// When Windows does not say what runs, nothing that may be in use is offered or touched.
func TestNobodyKnowsWhatRuns(t *testing.T) {
	p := newPC(t)
	f := p.put("Users/Me/AppData/Local/npm-cache/_npx/0123abcd/node_modules/a.js", 1<<20)
	p.put("Users/Me/AppData/Local/Pilot/1.0.0/pilot.exe", 1<<20)
	p.put("Users/Me/AppData/Local/Pilot/1.1.0/pilot.exe", 1<<20)
	old := programsAlive
	defer func() { programsAlive = old }()
	res, _ := p.job("scan", "cleanup", nil)
	programsAlive = func() ([]string, bool) { return nil, false }
	p.job("run", "cleanup", map[string]any{"items": []string{"npx"}})
	if !exists(f) {
		t.Error("removed without knowing what runs")
	}
	if i := items(res.(Cleanup))["npx"]; i.Bytes == 0 || i.Locked {
		t.Errorf("npx while everything is known: %+v", i)
	}
	res, _ = p.job("scan", "cleanup", nil)
	got := items(res.(Cleanup))
	if i, ok := got["npx"]; ok && !i.Locked {
		t.Errorf("npx is offered: %+v", i)
	}
	if i, ok := got["old:"+p.path("Users/Me/AppData/Local/Pilot/1.0.0")]; ok {
		t.Errorf("an old version is offered: %+v", i)
	}
}

func TestPathsIn(t *testing.T) {
	got := pathsIn(`"C:\Program Files\nodejs\node.exe"  "C:\Users\Me\npm-cache\_npx\98\node_modules\.bin\\..\pw\cli.js" --port 3 --dir=D:/work/x -c "import a"`)
	want := []string{`C:\Program Files\nodejs\node.exe`, `C:\Users\Me\npm-cache\_npx\98\node_modules\.bin\\..\pw\cli.js`, `D:/work/x`}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if l := pathsIn("svchost.exe -k netsvcs"); len(l) != 0 {
		t.Errorf("%q", l)
	}
}

// A cache of which every part is in use is shown with its size, but cannot be cleaned.
func TestCacheFullyInUse(t *testing.T) {
	p := newPC(t)
	f := p.put("Users/Me/AppData/Local/uv/cache/archive-v0/aaaaaaaa1/tool.exe", 1<<20)
	old := programsAlive
	programsAlive = func() ([]string, bool) { return []string{f}, true }
	defer func() { programsAlive = old }()
	res, _ := p.job("scan", "cleanup", nil)
	if i := items(res.(Cleanup))["uv"]; !i.Locked || i.Note != "open" || i.Bytes != 1<<20 {
		t.Errorf("uv: %+v", i)
	}
	p.job("run", "cleanup", map[string]any{"items": []string{"uv"}})
	if !exists(f) {
		t.Error("a running program was removed")
	}
}

func TestSharedFiles(t *testing.T) {
	p := newPC(t)
	a := p.put("Users/Me/AppData/Local/uv/cache/archive-v0/aaaaaaaa1/big.bin", 1<<20)
	p.put("Users/Me/AppData/Local/uv/cache/archive-v0/aaaaaaaa1/own.bin", 1<<20)
	b := p.path("Users/Me/Projects/x/.venv/big.bin")
	_ = os.MkdirAll(filepath.Dir(b), 0o755)
	if err := os.Link(a, b); err != nil {
		t.Skip("no hard links here: ", err)
	}
	res, _ := p.job("scan", "cleanup", nil)
	if i := items(res.(Cleanup))["uv"]; i.Bytes != 1<<20 {
		t.Errorf("uv gives back %d, want only the file nobody else has", i.Bytes)
	}
}

func TestCrowdedTemp(t *testing.T) {
	p := newPC(t)
	const temp = "Users/Me/AppData/Local/Temp/"
	big := func(s string, size int64, fresh ...bool) string {
		f := p.put(s, 1, fresh...)
		if err := os.Truncate(f, size); err != nil {
			t.Fatal(err)
		}
		return f
	}
	old := big(temp+"claude/one/log.bin", 200<<20)
	work := big(temp+"claude/two/repo/pack.bin", 400<<20)
	p.put(temp+"claude/two/repo/.git/HEAD", 10)
	fresh := p.put(temp+"claude/three/now.bin", 10, true)
	mine := big(temp+"claude/four/film.mp4", 350<<20)
	film := big(temp+"claude/s/0443/out/film.mp4", 350<<20) // a gathering inside the gathering
	p.put(temp+"claude/s/0444/repo/.git/HEAD", 10)
	repo := big(temp+"clone/pack.bin", 400<<20)
	p.put(temp+"clone/.git/HEAD", 10)

	res, _ := p.job("scan", "cleanup", nil)
	got := items(res.(Cleanup))
	in := "tmpin:" + p.path(temp+"claude")
	if i := got[in]; i.Bytes != 200<<20 || i.Selected || i.Locked || i.Note != "inside" {
		t.Errorf("the old part of a crowded folder: %+v", i)
	}
	for _, d := range []string{"clone", "claude/two/repo"} {
		if i := got["tmp:"+p.path(temp+d)]; !i.Locked || i.Note != "git" {
			t.Errorf("a project is shown but locked: %s %+v", d, i)
		}
	}
	if i := got["tmp:"+p.path(temp+"claude/four")]; i.Note != "own" || i.Selected {
		t.Errorf("own work has a line of its own: %+v", i)
	}
	if i := got["tmp:"+p.path(temp+"claude/s/0443")]; i.Note != "own" || i.Locked || i.Selected {
		t.Errorf("a big old workplace two levels down: %+v", i)
	}
	p.job("run", "cleanup", map[string]any{"items": []string{in, "tmp:" + p.path(temp+"clone"), "tmp:" + p.path(temp+"claude/s/0443")}})
	if exists(film) {
		t.Error("the chosen workplace is still there")
	}
	if exists(old) {
		t.Error("the old part is still there")
	}
	for _, f := range []string{work, fresh, mine, repo} {
		if !exists(f) {
			t.Errorf("must stay: %s", f)
		}
	}
}
