package engine

import (
	"fmt"
	"strings"
	"testing"
)

// logLine writes a line as Windows gives it. Data is "Name=text", or just "text" as in older versions.
func logLine(provider string, id int, at string, data ...string) string {
	b := fmt.Sprintf("<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='%s' Guid='{cfc18ec0-96b1-4eba-961b-622caee05b0a}'/><EventID Qualifiers='0'>%d</EventID><Version>2</Version><Level>1</Level><TimeCreated SystemTime='%s'/><EventRecordID>1</EventRecordID><Channel>x</Channel><Computer>PC</Computer><Security/></System><EventData>", provider, id, at)
	for _, d := range data {
		if n, t, ok := strings.Cut(d, "="); ok {
			b += fmt.Sprintf("<Data Name='%s'>%s</Data>", n, t)
		} else {
			b += "<Data>" + d + "</Data>"
		}
	}
	return b + "</EventData></Event>"
}

func TestBoots(t *testing.T) {
	const p = "Microsoft-Windows-Diagnostics-Performance"
	l := []string{
		logLine(p, 100, "2026-12-17T05:12:40.1234567Z", "BootTsVersion=2", "BootTime=98512", "MainPathBootTime=31512", "BootPostBootTime=67000"),
		logLine(p, 101, "2026-12-17T05:12:41Z", "Name=OneDrive.exe", "FriendlyName=Microsoft OneDrive", "Version=1", "TotalTime=9000", "DegradationTime=4000", `Path=C:\Users\Me\AppData\Local\Microsoft\OneDrive\OneDrive.exe`, "CompanyName=Microsoft Corporation"),
		logLine(p, 103, "2026-12-17T05:12:41Z", "Name=Spooler", "FriendlyName=Print Spooler", "TotalTime=3000", "DegradationTime=0"),
		logLine(p, 100, "2026-12-15T05:12:40Z", "BootTime=60000", "MainPathBootTime=20000"),
		logLine(p, 101, "2026-12-15T05:12:41Z", "Name=onedrive.exe", "FriendlyName=Microsoft OneDrive", "TotalTime=9000", "DegradationTime=6000"),
		logLine(p, 100, "2026-12-14T05:12:40Z", "BootTime=99999999", "MainPathBootTime=20000"),
		logLine(p, 106, "2026-12-15T05:12:41Z", "Name=x", "TotalTime=9000", "DegradationTime=6000"),
		"<Event><broken",
	}
	b := bootsFrom(readEntries(l))
	if b.State != "ok" || len(b.List) != 2 || b.List[0] != (Boot{1797311560, 20000, 40000}) || b.List[1].Desktop != 31512 || b.List[1].Quiet != 67000 {
		t.Errorf("starts %+v", b)
	}
	if len(b.Slow) != 2 || b.Slow[0].Name != "Microsoft OneDrive" || b.Slow[0].Count != 2 || b.Slow[0].Extra != 5000 || b.Slow[1].Kind != "service" || b.Slow[1].Extra != 3000 {
		t.Errorf("brakes %+v", b.Slow)
	}
	if len(b.Cut) != 0 {
		t.Errorf("cut %+v", b.Cut)
	}
	if b := bootsFrom(nil); b.State != "none" || b.List == nil || b.Cut == nil {
		t.Errorf("without a log %+v", b)
	}
	// Windows stops its clock after ten minutes
	long := []string{
		logLine(p, 100, "2026-12-20T05:12:40Z", "BootTime=706468", "MainPathBootTime=607610"),
		logLine(p, 100, "2026-12-19T05:12:40Z", "BootTime=631000", "MainPathBootTime=30000"),
		logLine(p, 101, "2026-12-19T05:12:41Z", "Name=onedrive.exe", "FriendlyName=Microsoft OneDrive", "DegradationTime=8000"),
	}
	if b := bootsFrom(readEntries(append(long, l...))); len(b.List) != 2 || len(b.Cut) != 2 || b.Cut[1]-b.Cut[0] != 86400 || b.Slow[0].Count != 3 {
		t.Errorf("starts without an end %+v", b)
	}
	if b := bootsFrom(readEntries(long)); b.State != "ok" || len(b.List) != 0 || len(b.Cut) != 2 || len(b.Slow) != 1 {
		t.Errorf("only starts without an end %+v", b)
	}
}

func TestWhyApp(t *testing.T) {
	old := env
	env = func(k string) string { return map[string]string{"SystemRoot": `C:\Windows`}[k] }
	defer func() { env = old }()
	const system, tools = `C:\Windows\System32\`, `C:\Program Files\`
	for _, x := range []struct {
		code                 uint64
		path, file, filePath string
		want                 string
	}{
		{0xc0000005, tools + `Editor\editor.exe`, "editor.dll", tools + `Editor\editor.dll`, "self"},
		{0xc0000005, tools + `Editor\editor.exe`, "ntdll.dll", system + `ntdll.dll`, "self"},
		{0xc0000005, `c:\windows\explorer.exe`, "combase.dll", system + `combase.dll`, "system"},
		{0xc0000005, `C:\Windows\explorer.exe`, "oldzip.dll", tools + `Old Zip\oldzip.dll`, "guest"},
		{0xc0000005, `C:\Windows\explorer.exe`, "unknown", "unknown", "system"},
		{0xc0000005, `C:\Windows\explorer.exe`, "ui.dll", tools + `WindowsApps\Microsoft.WindowsAppRuntime_8wekyb\ui.dll`, "system"},
		{0x80000003, `C:\ProgramData\Microsoft\Windows Defender\Platform\4.18\MsMpEng.exe`, "x.dll", "", "system"},
		{0xc0000005, system + "dwm.exe", "nvwgf2umx.dll", system + `DriverStore\nvwgf2umx.dll`, "graphics"},
		{0xc00001ad, system + "dwm.exe", "dwmcore.dll", system + "dwmcore.dll", "full"},
		{0xe0000008, tools + `Browser\browser.exe`, "KERNELBASE.dll", system + "KERNELBASE.dll", "full"},
		{0xc06d007e, tools + `Browser\browser.exe`, "KERNELBASE.dll", system + "KERNELBASE.dll", "missing"},
	} {
		if got := whyApp(x.code, x.path, x.file, x.filePath); got != x.want {
			t.Errorf("%x in %s of %s: %s and not %s", x.code, x.file, x.path, got, x.want)
		}
	}
	for path, want := range map[string]bool{`\SystemRoot\System32\smss.exe`: true, `\??\C:\WINDOWS\system32\csrss.exe`: true, `C:\Windows\explorer.exe`: true, `C:\WindowsTools\x.exe`: false, `C:\Users\Me\AppData\Local\Microsoft\OneDrive\OneDrive.exe`: false, "": false} {
		if ofWindows(path) != want {
			t.Error(path, !want)
		}
	}
}

func TestJoinCrashes(t *testing.T) {
	l := joinCrashes([]Crash{
		{ID: "a", Kind: "app", Name: "Editor", Code: "0x1", File: "x.dll", Count: 3, Last: 5},
		{ID: "b", Kind: "app", Name: "Tool", Code: "0xc0000409", File: "tool.exe", Path: `C:\1\tool.exe`, Icon: "i", Count: 2, Last: 7},
		{ID: "c", Kind: "app", Name: "Tool", Code: "0x2", File: "tool.exe", Count: 1, Last: 9},
		{ID: "d", Kind: "app", Name: "Tool", Code: "0xc0000409", File: "tool.exe", Path: `C:\2\tool.exe`, Count: 2, Last: 8},
		{ID: "e", Kind: "hang", Name: "Tool", Count: 1, Last: 1},
	})
	if len(l) != 4 || l[0].ID != "d" || l[0].Count != 4 || l[0].Last != 8 || l[0].Path != `C:\2\tool.exe` || l[1].ID != "a" || l[2].ID != "c" || l[3].ID != "e" {
		t.Errorf("%+v", l)
	}
}

func TestCrashes(t *testing.T) {
	game := []string{"game.exe", "1.0.0.0", "65a0", "nvwgf2umx.dll", "32.0", "65b0", "c0000005", "00001", "1f4c", "01dc", `C:\Games\game.exe`, `C:\Windows\nvwgf2umx.dll`, "id", "", ""}
	app := []string{
		logLine("Application Error", 1000, "2026-12-20T10:00:00Z", game...),
		logLine("Application Error", 1000, "2026-12-21T10:00:00Z", "AppName=game.exe", "AppVersion=1", "AppTimeStamp=1", "ModuleName=game.exe", "ModuleVersion=1", "ModuleTimeStamp=1", "ExceptionCode=0xC0000006", "FaultingOffset=1", "ProcessId=1", "ProcessCreationTime=1", `AppPath=c:\games\GAME.exe`),
		logLine("Application Hang", 1002, "2026-12-19T10:00:00Z", "explorer.exe", "10.0", "1a2b", "01dc", "0", `C:\Windows\explorer.exe`, "id"),
	}
	system := []string{
		logLine("Microsoft-Windows-WER-SystemErrorReporting", 1001, "2026-12-18T09:01:30Z", "param1=0x0000009f (0x0000000000000003, 0xffffab0e5d6c1060)", `param2=C:\Windows\MEMORY.DMP`, "param3=id"),
		logLine("Microsoft-Windows-Kernel-Power", 41, "2026-12-18T09:01:00Z", "BugcheckCode=159", "BugcheckParameter1=0x3", "PowerButtonTimestamp=0"),
		logLine("Microsoft-Windows-Kernel-Power", 41, "2026-12-16T09:00:00Z", "BugcheckCode=278", "PowerButtonTimestamp=0"),
		logLine("Microsoft-Windows-Kernel-Power", 41, "2026-12-15T09:00:00Z", "BugcheckCode=0", "PowerButtonTimestamp=0"),
		logLine("Microsoft-Windows-Kernel-Power", 41, "2026-12-14T09:00:00Z", "BugcheckCode=0", "PowerButtonTimestamp=133", "LongPowerButtonPressDetected=true"),
		logLine("Microsoft-Windows-Kernel-Power", 41, "2026-12-13T09:00:00Z", "BugcheckCode=4660", "PowerButtonTimestamp=0"),
	}
	l := crashesFrom(readEntries(app), readEntries(system))
	var got []string
	for _, c := range l {
		got = append(got, fmt.Sprintf("%s %s %s %d", c.Kind, c.Name, c.Why, c.Count))
	}
	want := "blue DRIVER_POWER_STATE_FAILURE driver 1|blue VIDEO_TDR_FAILURE graphics 1|blue 0x1234 driver 1|power power power 1|power button button 1|app game.exe disk 2|hang explorer.exe hang 1"
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("crashes\n%s\n%s", s, want)
	}
	if l := crashesFrom(readEntries(app[:1]), nil); l[0].Why != "graphics" || l[0].File != "nvwgf2umx.dll" || l[0].Code != "0xc0000005" {
		t.Errorf("graphics driver %+v", l)
	}
	for code, s := range stops {
		if s.name == "" || !strings.Contains(" driver memory disk hardware graphics system ", " "+s.why+" ") {
			t.Errorf("stop code %x is not complete", code)
		}
	}
}
