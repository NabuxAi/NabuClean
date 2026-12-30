//go:build darwin && mac

package engine

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests work on files they made themselves. The one thing that reaches further is the Trash: a file goes in
// there under a name of its own, and only that file is taken out again.

var realTrash = toTrash

func init() {
	toTrash = func(p string) error {
		bin := os.Getenv("NC_BIN")
		if bin == "" {
			return errUnknown
		}
		_ = os.MkdirAll(bin, 0o755)
		return os.Rename(p, filepath.Join(bin, time.Now().Format("150405.000000000")+"-"+filepath.Base(p)))
	}
}

func made(t *testing.T, p, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func forgetOpenFiles() { time.Sleep(3100 * time.Millisecond) } // the list of open files is remembered for three seconds

func TestMacPlacesThatStay(t *testing.T) {
	for _, p := range []string{
		"/", "/System/Library", "/usr/bin/true", "/private/var/db", "/Library/Fonts", "/opt/homebrew", "/Users", "/Users/Shared", "/Applications", "/Volumes/Disk",
		home(), home("Documents"), home("Desktop"), home("Downloads"), home("Pictures"), home(".ssh", "id_ed25519"), home(".Trash", "x"),
		library(), library("Caches"), library("Preferences", "a.plist"), library("Keychains", "login.keychain-db"), library("Mobile Documents", "com~apple~CloudDocs"), library("Mail", "V10", "x"),
		home("Pictures", "Photos Library.photoslibrary", "originals", "a.heic"), "/Applications/Safari.app/Contents/Info.plist",
	} {
		if !protected(p) {
			t.Errorf("%s may be deleted", p)
		}
	}
	for _, p := range []string{home("Documents", "a.pdf"), home("Downloads", "old.dmg"), home("Movies", "x", "y.mov")} {
		if protected(p) {
			t.Errorf("%s may not be deleted", p)
		}
	}
}

func TestMacOpenFilesStay(t *testing.T) {
	dir := realPath(t.TempDir())
	free, held := made(t, filepath.Join(dir, "free"), "1"), made(t, filepath.Join(dir, "in", "held"), "2")
	// another program has it open; what this one has open itself does not count
	c := toolHolding(t, held)
	forgetOpenFiles()
	if err := remove(held); err != errOpen || !exists(held) {
		t.Fatalf("an open file: %v", err)
	}
	if !usedInside(filepath.Join(dir, "in")) || usedInside(free) {
		t.Fatal("which folder is in use")
	}
	if err := remove(free); err != nil || exists(free) {
		t.Fatalf("a free file: %v", err)
	}
	c()
	forgetOpenFiles()
	if err := remove(held); err != nil {
		t.Fatalf("closed again: %v", err)
	}
	short, err := os.MkdirTemp("/tmp", "nc") // the name of a socket may only be short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(short)
	l, err := net.Listen("unix", filepath.Join(short, "s"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := remove(filepath.Join(short, "s")); err != errOpen {
		t.Fatalf("a socket: %v", err)
	}
}

func toolHolding(t *testing.T, p string) (end func()) {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	c, err := os.StartProcess("/bin/sleep", []string{"sleep", "60"}, &os.ProcAttr{Files: []*os.File{f}})
	_ = f.Close()
	if err != nil {
		t.Fatal(err)
	}
	stop := func() { _ = c.Kill(); _, _ = c.Wait() }
	t.Cleanup(stop)
	return stop
}

func TestMacMoveNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	a, b := made(t, filepath.Join(dir, "a"), "a"), made(t, filepath.Join(dir, "b"), "b")
	if err := moveNew(a, b); err != errTaken {
		t.Fatalf("onto another file: %v", err)
	}
	if text, _ := os.ReadFile(b); string(text) != "b" || !exists(a) {
		t.Fatal("something was lost")
	}
	if err := moveNew(a, filepath.Join(dir, "c")); err != nil || exists(a) {
		t.Fatal(err)
	}
}

func TestMacCopy(t *testing.T) {
	dir := t.TempDir()
	a := made(t, filepath.Join(dir, "a"), strings.Repeat("content", 1<<18))
	b := filepath.Join(dir, "b")
	if err := copyNew(context.Background(), a, b, func(int64) {}); err != nil {
		t.Fatal(err)
	}
	x, _ := os.ReadFile(a)
	if y, _ := os.ReadFile(b); string(x) != string(y) {
		t.Fatal("the copy differs")
	}
	if err := copyNew(context.Background(), made(t, filepath.Join(dir, "c"), "c"), b, func(int64) {}); err == nil {
		t.Fatal("it replaced a file")
	}
	if y, _ := os.ReadFile(b); string(x) != string(y) {
		t.Fatal("the file that was there has changed")
	}
}

func TestMacTrash(t *testing.T) {
	defer func(f func(string) error) { toTrash = f }(toTrash)
	toTrash = realTrash
	name := "nabuclean-test-" + time.Now().Format("150405.000000") + ".txt"
	p := made(t, filepath.Join(home("Library", "Caches"), name), "nothing")
	in := home(".Trash", name)
	defer os.Remove(in)
	defer os.Remove(p)
	if err := recycle(p); err != nil {
		t.Fatal(err)
	}
	if exists(p) {
		t.Fatal("it is still there")
	}
	if _, err := os.Lstat(in); err != nil && !errors.Is(err, os.ErrPermission) {
		t.Fatalf("it is not in the Trash: %v", err)
	}
	if emptyBin(t.TempDir()) == nil {
		t.Fatal("a folder that is no Trash was emptied")
	}
}

func TestMacUninstallOnlyApps(t *testing.T) {
	app := filepath.Join(t.TempDir(), "Fake.app")
	made(t, filepath.Join(app, "Contents", "Info.plist"), "x")
	for _, p := range []string{app, "/Applications", home("Documents"), "/Applications/../etc/x.app", ""} {
		if startUninstaller(p) == nil {
			t.Errorf("%q was accepted", p)
		}
	}
	if !exists(app) {
		t.Fatal("it is gone")
	}
}

func TestMacPages(t *testing.T) {
	for _, u := range []string{"https://example.com", "file:///etc/passwd", "/Applications/Calculator.app", "-a Calculator"} {
		if openSettings(u) == nil {
			t.Errorf("%s was opened", u)
		}
	}
}

func TestMacBrewAnswer(t *testing.T) {
	l, err := parseBrew("Warning: old\n" + `{"formulae":[{"name":"go"}],"casks":[{"name":"visual-studio-code","installed_versions":["1.1","1.2"],"current_version":"1.3"},{"name":"iina","installed_versions":"1","current_version":"2"},{"name":"--force","current_version":"1"}]}`)
	if err != nil || len(l) != 2 || l[0].ID != "visual-studio-code" || l[0].Current != "1.2" || l[0].Available != "1.3" || l[1].Current != "1" {
		t.Fatalf("%+v %v", l, err)
	}
	if installUpdate(context.Background(), "--force") == nil {
		t.Fatal("an option was taken for a name")
	}
}

func TestMacSwitchedOffServices(t *testing.T) {
	m := parseDisabled("disabled services = {\n\t\"com.a\" => disabled\n\t\"com.b\" => enabled\n\t\"com.c\" => true\n}")
	if !m["com.a"] || m["com.b"] || !m["com.c"] || len(m) != 3 {
		t.Fatal(m)
	}
}

func TestMacUpdateState(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	fresh := float64(now.Add(-24 * time.Hour).Unix())
	for want, m := range map[string]map[string]any{
		"unknown": nil,
		"ok":      {"LastSuccessfulDate": fresh, "RecommendedUpdates": []any{}},
		"warn":    {"LastSuccessfulDate": fresh, "RecommendedUpdates": []any{map[string]any{"Identifier": "x"}}},
	} {
		if got := updateState(m, now).State; got != want {
			t.Errorf("%v: %s, not %s", m, got, want)
		}
	}
	if updateState(map[string]any{"LastSuccessfulDate": fresh - 40*24*3600}, now).State != "warn" {
		t.Error("an old check counts as fine")
	}
}

// Whatever the rules of cleaning find on this Mac: never a folder of the user, never one twice.
func TestMacRulesStayInCaches(t *testing.T) {
	e := New(t.TempDir(), func(Event) {})
	for _, r := range e.rules() {
		for _, s := range r.spots {
			d := filepath.Clean(s.dir)
			if !filepath.IsAbs(d) || within(home("Documents"), d) || within(home("Desktop"), d) || within(home("Pictures"), d) || within(library("Preferences"), d) || samePath(d, library("Caches")) || samePath(d, library("Application Support")) {
				t.Errorf("%s would clean %s", r.ID, d)
			}
		}
	}
}

func TestMacCleanup(t *testing.T) {
	p := newPC(t)
	const L = "Users/Me/AppData/Local/"
	npm := p.put("Users/Me/.npm/_cacache/content/x", 8000)
	key := p.put("Users/Me/.npm/_logs/keep.txt", 100)
	old, fresh := p.put(L+"Logs/old.log", 700), p.put(L+"Logs/new.log", 700, true)
	plan := p.put("Users/Me/Documents/Work/plan.docx", 9000)
	for _, n := range []string{L + "Logs/link", "Users/Me/.gradle/caches"} {
		if !link(t, p.path("Users/Me/Documents/Work"), p.path(n)) {
			t.Skip()
		}
	}
	past := time.Now().Add(-20 * day) // with the clock of the test this is older than the 30 days a log is kept
	_ = os.Chtimes(old, past, past)
	r, _ := p.job("scan", "cleanup", nil)
	it := items(r.(Cleanup))
	if it["npm"].Bytes != 8000 || it["npm"].Selected || it["logs"].Bytes != 700 {
		t.Fatalf("%+v", it)
	}
	p.job("run", "cleanup", map[string]any{"items": []string{"npm", "logs", "gradle"}})
	gone(t, true, npm, old)
	gone(t, false, key, fresh, plan)
}
