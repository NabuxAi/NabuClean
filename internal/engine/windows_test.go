//go:build windows

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The network card of the PC is not a toy.
const canPlayNetwork = false

func playNetwork(adapter) {}

func TestMain(m *testing.M) {
	if os.Getenv("NC_SLEEP") != "" { // plays an app that runs in the background
		time.Sleep(60 * time.Second)
		return
	}
	if p := os.Getenv("NC_HOLD"); p != "" { // plays an app that has a file open
		f, err := os.Open(p)
		if err != nil {
			os.Exit(3)
		}
		fmt.Println("open")
		time.Sleep(60 * time.Second)
		f.Close()
		return
	}
	os.Exit(m.Run())
}

// onWine: the tests also run in a copy of Windows that does not know everything the real one does.
func onWine() bool {
	return windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() == nil
}

// holdOpen lets another program open the file until the answer is called.
func holdOpen(t *testing.T, path string) func() {
	t.Helper()
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "NC_HOLD="+path)
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Read(make([]byte, 4)); err != nil {
		t.Fatal("the other program could not open the file: ", err)
	}
	end := func() { _ = c.Process.Kill(); _ = c.Wait() }
	t.Cleanup(end)
	return end
}

func TestSystem(t *testing.T) {
	d := drives()
	if len(d) == 0 || d[0].Total == 0 || d[0].Free > d[0].Total {
		t.Fatalf("drives %+v", d)
	}
	e := New(t.TempDir(), func(Event) {})
	in, err := e.Call("Info", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(in)
	t.Log(string(b))
	if m := memoryNow(); m.Total < 1<<30 || m.Used <= 0 || m.Used >= m.Total {
		t.Errorf("memory %+v", m)
	}
	if len(userFolders()) < 4 || downloadsFolder() == "" {
		t.Errorf("folders %v", userFolders())
	}
	for _, x := range recycleBins()(context.Background(), 5*time.Second) {
		t.Logf("bin %+v", x)
	}
	if err := reveal(`C:\no\"such`); err == nil {
		t.Error("a strange path was accepted")
	}
	if err := openSettings("cmd.exe"); err == nil {
		t.Error("a program was opened as a settings page")
	}
}

func TestPrograms(t *testing.T) {
	const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\NabuTest`
	dir := filepath.Join(t.TempDir(), "Some App")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "data.bin"), make([]byte, 54321), 0o644)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, key)
	for n, v := range map[string]string{"DisplayName": "Some App", "Publisher": "Nabu", "DisplayVersion": "1.2", "InstallDate": "20260131", "InstallLocation": dir, "UninstallString": `"` + filepath.Join(dir, "unins000.exe") + `" /x`, "DisplayIcon": filepath.Join(env("SystemRoot"), "explorer.exe") + ",0"} {
		if err := k.SetStringValue(n, v); err != nil {
			t.Fatal(err)
		}
	}
	k.Close()
	e := New(t.TempDir(), func(Event) {})
	r := newReporter("x", func(Event) {})
	res, err := e.scanApps(context.Background(), r, jobArgs{})
	r.close()
	if err != nil {
		t.Fatal(err)
	}
	var found *App
	for i, a := range res.(Apps).Apps {
		if a.Name == "Some App" {
			found = &res.(Apps).Apps[i]
		}
	}
	if found == nil {
		t.Fatalf("not found in %+v", res)
	}
	if found.Bytes != 54321 || found.Version != "1.2" || time.Unix(found.Installed, 0).Format("20060102") != "20260131" || !strings.EqualFold(found.Path, dir) {
		t.Errorf("%+v", *found)
	}
	t.Logf("icon of %d letters", len(found.Icon))
	if found.Icon != "" && !strings.HasPrefix(found.Icon, "data:image/png;base64,iVBOR") {
		t.Error("the icon is no picture")
	}
	if err := e.uninstall("nothing"); err == nil {
		t.Error("an unknown app was uninstalled")
	}
}

func TestCommandFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Some Tools")
	_ = os.MkdirAll(dir, 0o755)
	exe := filepath.Join(dir, "do it.exe")
	_ = os.WriteFile(exe, []byte("MZ"), 0o644)
	for _, c := range [][3]string{
		{`"` + exe + `" -a "b c"`, exe, `-a "b c"`}, {exe + " /quiet", exe, "/quiet"}, {exe, exe, ""}, {strings.TrimSuffix(exe, ".exe") + " -x", exe, "-x"},
		{`MsiExec.exe /I{AB-CD}`, "MsiExec.exe", "/I{AB-CD}"}, {`%SystemRoot%\explorer.exe /n`, filepath.Join(env("SystemRoot"), "explorer.exe"), "/n"},
	} {
		f, a := commandFile(c[0])
		if !strings.EqualFold(f, c[1]) || a != c[2] {
			t.Errorf("%q = %q %q", c[0], f, a)
		}
	}
	if s := msiInstall.ReplaceAllString("/I{AB-CD} /qb", "/X{"); s != "/X{AB-CD} /qb" {
		t.Error(s)
	}
}

func TestStartup(t *testing.T) {
	const key = `Software\Microsoft\Windows\CurrentVersion\Run`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	exe := filepath.Join(env("SystemRoot"), "explorer.exe")
	_ = k.SetStringValue("NabuTestA", `"`+exe+`" --hidden`)
	_ = k.SetStringValue("NabuTestB", `C:\gone\away.exe`)
	defer k.DeleteValue("NabuTestA")
	defer k.DeleteValue("NabuTestB")
	e := New(t.TempDir(), func(Event) {})
	look := func() map[string]Startup {
		r := newReporter("x", func(Event) {})
		defer r.close()
		p, err := e.scanPerformance(context.Background(), r, jobArgs{})
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]Startup{}
		for _, s := range p.(Performance).Startup {
			m[s.ID] = s
		}
		if len(p.(Performance).Processes) == 0 {
			t.Log("no app above 30 MB is running")
		}
		for _, x := range p.(Performance).Processes {
			if x.Bytes <= 0 || x.CPU < 0 || x.CPU > 101 {
				t.Errorf("process %+v", x)
			}
		}
		if len(p.(Performance).Tasks) < 3 {
			t.Errorf("tasks %+v", p.(Performance).Tasks)
		}
		return m
	}
	m := look()
	a, b := m["user|NabuTestA"], m["user|NabuTestB"]
	if !a.Enabled || a.Missing || !strings.EqualFold(a.Path, exe) || !b.Missing {
		t.Fatalf("%+v\n%+v", a, b)
	}
	for _, on := range []bool{false, true, false} {
		if _, err := e.Call("Startup", []byte(fmt.Sprintf(`{"id":"user|NabuTestA","enabled":%v}`, on))); err != nil {
			t.Fatal(err)
		}
		if got := look()["user|NabuTestA"].Enabled; got != on {
			t.Errorf("enabled = %v, want %v", got, on)
		}
	}
	if v, _, err := k.GetStringValue("NabuTestA"); err != nil || !strings.Contains(v, "--hidden") {
		t.Error("the entry itself was changed", v, err)
	}
	if s, err := registry.OpenKey(registry.CURRENT_USER, approvedKey+"Run", registry.ALL_ACCESS); err == nil {
		raw, _, _ := s.GetBinaryValue("NabuTestA")
		if len(raw) != 12 || raw[0] != 3 {
			t.Errorf("switch %v", raw)
		}
		_ = s.DeleteValue("NabuTestA")
		s.Close()
	}
	if _, err := e.Call("Startup", []byte(`{"id":"nothing","enabled":true}`)); err == nil {
		t.Error("an unknown entry was switched")
	}
}

func TestQuit(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	copyTo := filepath.Join(t.TempDir(), "sleeper.exe")
	b, _ := os.ReadFile(self)
	if err := os.WriteFile(copyTo, b, 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(copyTo)
	c.Env = append(os.Environ(), "NC_SLEEP=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	id := strings.ToLower(imagePath(uint32(c.Process.Pid)))
	if !strings.HasSuffix(id, "sleeper.exe") {
		t.Fatalf("path %q", id)
	}
	_, parts := processes(context.Background(), &reporter{})
	if len(parts[id]) != 1 {
		t.Errorf("not in the list: %v", parts[id])
	}
	if err := quitAll(`c:\something\else.exe`, []uint32{uint32(c.Process.Pid)}); err != nil {
		t.Error(err)
	}
	if imagePath(uint32(c.Process.Pid)) == "" {
		t.Fatal("a process of another app was ended")
	}
	if err := quitAll(id, parts[id]); err != nil {
		t.Error(err)
	}
	end := make(chan error, 1)
	go func() { end <- c.Wait() }()
	select {
	case <-end:
	case <-time.After(5 * time.Second):
		t.Error("it still runs")
		_ = c.Process.Kill()
	}
}

// A program that runs from the temp folder keeps everything it brought along.
func TestRunning(t *testing.T) {
	p := newPC(t)
	const L = "Users/Me/AppData/Local/"
	self, _ := os.Executable()
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	data := p.put(L+"Temp/_MEI42/lib/data.bin", 5000)
	tool := p.put(L+"uv/cache/archive/x/other.bin", 5000)
	for _, f := range []string{p.path(L + "Temp/_MEI42/tool.exe"), p.path(L + "uv/cache/archive/x/tool.exe")} {
		if err := os.WriteFile(f, b, 0o755); err != nil {
			t.Fatal(err)
		}
		if running(f) {
			t.Error("not started yet")
		}
		c := exec.Command(f)
		c.Env = append(os.Environ(), "NC_SLEEP=1")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Process.Kill(); _ = c.Wait() }()
	}
	time.Sleep(400 * time.Millisecond)
	r, _ := p.job("scan", "cleanup", nil)
	it := items(r.(Cleanup))
	if _, ok := it["user_temp"]; ok {
		t.Errorf("a running program counts as rubbish: %+v", it["user_temp"])
	}
	if got := it["uv"]; !got.Locked || got.Note != "open" {
		t.Errorf("uv %+v", got)
	}
	p.job("run", "cleanup", map[string]any{"items": []string{"user_temp", "uv"}})
	gone(t, false, data, tool)
}

func TestGuards(t *testing.T) {
	e := New(t.TempDir(), func(Event) {})
	r := newReporter("x", func(Event) {})
	p, err := e.scanProtection(context.Background(), r, jobArgs{})
	r.close()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	t.Log(string(b))
	if len(p.(Protection).Checks) != 9 {
		t.Error("a check is missing")
	}
	rows, err := ask(10*time.Second, `root\cimv2`, "SELECT * FROM Win32_OperatingSystem", "Caption", "BuildNumber", "LastBootUpTime")
	t.Log(rows, err)
	if s := moment("20261223041500.000000+240"); time.Unix(s, 0).UTC().Format("2006-01-02 15:04") != "2026-12-23 00:15" {
		t.Error("the zone is read wrong")
	}
}

func TestReading(t *testing.T) {
	dir := t.TempDir()
	deep := dir
	for i := 0; i < 12; i++ {
		deep = filepath.Join(deep, strings.Repeat("long name ", 3)+fmt.Sprint(i))
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Skip("no long paths here:", err)
	}
	f := filepath.Join(deep, "پروندهٔ فارسی.txt")
	if err := os.WriteFile(f, []byte("abc"), 0o444); err != nil {
		t.Fatal(err)
	}
	if len(f) < 300 {
		t.Fatal("not long enough")
	}
	list, err := readDir(deep)
	if err != nil || len(list) != 1 || list[0].path != f || list[0].size != 3 {
		t.Fatalf("%+v %v", list, err)
	}
	if b, n := treeSize(context.Background(), dir); b != 3 || n != 1 {
		t.Errorf("%d bytes in %d files", b, n)
	}
	n := 0
	wipe(context.Background(), dir, false, true, nil, func(entry) { n++ }, func(s string) { t.Error("skipped", s) })
	if l, _ := readDir(dir); n != 1 || len(l) != 0 {
		t.Errorf("%d gone, %v left", n, l)
	}
	// more entries than fit into one answer
	for i := 0; i < 1500; i++ {
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("a file with a name of some length %d", i)), nil, 0o644)
	}
	if l, err := readDir(dir); err != nil || len(l) != 1500 {
		t.Errorf("%d entries, %v", len(l), err)
	}
	if err := windows.SetFileAttributes(u16(filepath.Join(dir, "a file with a name of some length 1")), windows.FILE_ATTRIBUTE_READONLY); err == nil {
		if err := remove(filepath.Join(dir, "a file with a name of some length 1")); err != nil {
			t.Error("a read-only file stays:", err)
		}
	}
	// a file that a program holds open is skipped, not half removed
	h, err := os.Create(filepath.Join(dir, "index"))
	if err != nil {
		t.Fatal(err)
	}
	if !inUse(dir) {
		t.Error("the open index was not noticed")
	}
	h.Close()
	if inUse(dir) {
		t.Error("the index is closed")
	}
}

func TestAdapter(t *testing.T) {
	a, ok := mainAdapter()
	t.Logf("%v %+v", ok, a)
	if ok && (a.guid == "" || a.name == "") {
		t.Error("a network card without a name")
	}
}

// prepareMenu writes programs into the user's part of the registry and takes them out again.
func prepareMenu(t *testing.T, p *pc) bool {
	t.Helper()
	exe, dll := p.put("Program Files/Editor/editor.exe", 5000), p.put("Program Files/Zipper/ext.dll", 5000)
	p.put("Program Files/Zipper/zipper.exe", 9000)
	const class = "{44444444-7844-4DC4-B2B1-901F640F5155}"
	set := func(key, name, v string) {
		if err := regWrite(true, key, name, v); err != nil {
			t.Fatal(err)
		}
	}
	c := classesKey
	set(c+`CLSID\`+class+`\InprocServer32`, "", dll)
	set(c+`*\shellex\ContextMenuHandlers\Zipper`, "", class)
	set(c+`Directory\shellex\ContextMenuHandlers\`+class, "", "")
	for _, k := range []string{`*`, `Directory`, `Directory\Background`} {
		set(c+k+`\shell\NcEditor`, "", "Open with &Editor")
		set(c+k+`\shell\NcEditor\command`, "", `"`+exe+`" "%1"`)
	}
	set(c+`Directory\shell\NcSeldom`, "", "Seldom")
	set(c+`Directory\shell\NcSeldom`, "Extended", "")
	set(c+`Directory\shell\NcSeldom\command`, "", exe)
	set(c+`Directory\shell\NcNotepad`, "", "Notepad of Windows")
	set(c+`Directory\shell\NcNotepad\command`, "", p.put("Windows/notepad.exe", 10))
	pkg := packagesKey + `\Nc.Terminal_1.0.0.0_x64__abc`
	if err := os.WriteFile(p.put("Apps/Terminal/AppxManifest.xml", 1), []byte(terminalManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	set(pkg, "PackageRootFolder", p.path("Apps/Terminal"))
	set(pkg, "DisplayName", "Terminal")
	t.Cleanup(func() {
		for _, k := range []string{c + `CLSID\` + class + `\InprocServer32`, c + `CLSID\` + class, c + `*\shellex\ContextMenuHandlers\Zipper`, c + `Directory\shellex\ContextMenuHandlers\` + class, pkg,
			c + `*\shell\NcEditor\command`, c + `*\shell\NcEditor`, c + `Directory\shell\NcEditor\command`, c + `Directory\shell\NcEditor`, c + `Directory\Background\shell\NcEditor\command`, c + `Directory\Background\shell\NcEditor`,
			c + `Directory\shell\NcSeldom\command`, c + `Directory\shell\NcSeldom`, c + `Directory\shell\NcNotepad\command`, c + `Directory\shell\NcNotepad`} {
			up, last := filepath.Split(k)
			if x, err := registry.OpenKey(registry.CURRENT_USER, strings.TrimSuffix(up, `\`), registry.ENUMERATE_SUB_KEYS); err == nil {
				_ = registry.DeleteKey(x, last)
				x.Close()
			}
		}
	})
	return true
}

func TestHiddenSpace(t *testing.T) {
	p := newPC(t)
	r := newReporter("x", func(Event) {})
	defer r.close()
	for _, h := range p.e.hiddenSpace(context.Background(), r) {
		t.Logf("%+v", h)
	}
	t.Log(len(driversInUse()), "drivers in use")
}
