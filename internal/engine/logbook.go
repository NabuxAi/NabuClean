package engine

import (
	"cmp"
	"context"
	"encoding/xml"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ---- what Windows writes down about itself ------------------------------------------------------------

// logEntry is one line of a Windows log.
type logEntry struct {
	id   int
	time time.Time
	data map[string]string
	list []string // the same by position, because older versions of Windows give no names
}

func (l logEntry) at(i int) string {
	if i < len(l.list) {
		return l.list[i]
	}
	return ""
}

func (l logEntry) number(name string) int64 {
	n, _ := strconv.ParseInt(l.data[name], 0, 64)
	return n
}

func readEntry(x string) (logEntry, bool) {
	var v struct {
		System struct {
			EventID     int
			TimeCreated struct {
				SystemTime string `xml:",attr"`
			}
		}
		EventData struct {
			Data []struct {
				Name string `xml:",attr"`
				Text string `xml:",chardata"`
			}
		}
	}
	if xml.Unmarshal([]byte(x), &v) != nil {
		return logEntry{}, false
	}
	l := logEntry{id: v.System.EventID, data: map[string]string{}}
	l.time, _ = time.Parse(time.RFC3339Nano, v.System.TimeCreated.SystemTime)
	for _, d := range v.EventData.Data {
		t := strings.TrimSpace(d.Text)
		l.data[d.Name] = t
		l.list = append(l.list, t)
	}
	return l, !l.time.IsZero()
}

func readEntries(l []string) []logEntry {
	var out []logEntry
	for _, x := range l {
		if e, ok := readEntry(x); ok {
			out = append(out, e)
		}
	}
	return out
}

// ---- how long Windows takes to start -------------------------------------------------------------------

// Boot is one start of Windows, in thousandths of a second.
type Boot struct {
	Time    int64 `json:"time"`
	Desktop int64 `json:"desktop"` // until the desktop was there
	Quiet   int64 `json:"quiet"`   // from then until everything had started
}

// Brake is something that held the start up longer than usual.
type Brake struct {
	Name  string `json:"name"`
	Maker string `json:"maker,omitempty"`
	Kind  string `json:"kind"`           // app, driver, service or device
	Part  bool   `json:"part,omitempty"` // of Windows itself
	Path  string `json:"path,omitempty"`
	Icon  string `json:"icon,omitempty"`
	Count int    `json:"count"`
	Extra int64  `json:"extra"` // how much longer than usual, on average
}

// Boots tells how long Windows took to start lately, and why.
type Boots struct {
	State string  `json:"state"` // ok, locked without administrator rights, or none when nothing is written down
	List  []Boot  `json:"list"`  // the oldest first
	Cut   []int64 `json:"cut"`   // when a start was whose end Windows did not see
	Slow  []Brake `json:"slow"`
}

const (
	startLog   = "Microsoft-Windows-Diagnostics-Performance/Operational"
	startQuery = "*[System[(EventID>=100 and EventID<=109)]]"
)

func bootsFrom(entries []logEntry) Boots {
	const (
		shown = 12
		clock = 600e3 // Windows stops its clock after ten minutes, so longer times say nothing
	)
	b := Boots{State: "none", List: []Boot{}, Cut: []int64{}, Slow: []Brake{}}
	for _, l := range entries {
		if l.id != 100 {
			continue
		}
		all, main := l.number("BootTime"), l.number("MainPathBootTime")
		if all <= 0 || main <= 0 || main > all || all > 3600e3 { // a PC that slept in between gives nonsense
			continue
		}
		if main >= clock || all-main >= clock {
			b.Cut = append(b.Cut, l.time.Unix())
			continue
		}
		b.List = append(b.List, Boot{l.time.Unix(), main, all - main})
	}
	slices.SortFunc(b.List, func(x, y Boot) int { return cmp.Compare(x.Time, y.Time) })
	if len(b.List) > shown {
		b.List = b.List[len(b.List)-shown:]
	}
	slices.Sort(b.Cut)
	if len(b.Cut) > shown {
		b.Cut = b.Cut[len(b.Cut)-shown:]
	}
	since := int64(0)
	switch {
	case len(b.List) > 0:
		since = b.List[0].Time
	case len(b.Cut) > 0:
		since = b.Cut[0]
	default:
		return b
	}
	b.State = "ok"
	by := map[string]*Brake{}
	for _, l := range entries {
		kind := map[int]string{101: "app", 102: "driver", 103: "service", 109: "device"}[l.id]
		if kind == "" || l.time.Unix() < since-3600 {
			continue
		}
		name, path := cmp.Or(l.data["FriendlyName"], l.data["Name"]), l.data["Path"]
		if name == "" {
			continue
		}
		extra := l.number("DegradationTime")
		if extra <= 0 {
			extra = l.number("TotalTime")
		}
		k := kind + strings.ToLower(cmp.Or(l.data["Name"], name))
		x := by[k]
		if x == nil {
			x = &Brake{Name: name, Maker: l.data["CompanyName"], Kind: kind, Path: path, Part: kind == "app" && ofWindows(path)}
			by[k] = x
		}
		x.Count++
		x.Extra += extra
	}
	for _, x := range by {
		x.Extra /= int64(x.Count)
		b.Slow = append(b.Slow, *x)
	}
	slices.SortFunc(b.Slow, func(x, y Brake) int {
		return cmp.Or(cmp.Compare(y.Extra*int64(y.Count), x.Extra*int64(x.Count)), cmp.Compare(x.Name, y.Name))
	})
	if len(b.Slow) > 15 {
		b.Slow = b.Slow[:15]
	}
	return b
}

func boots(ctx context.Context, r *reporter) Boots {
	l, err := events(startLog, startQuery, 600)
	if err != nil {
		state := "none"
		if !elevated() {
			state = "locked"
		}
		return Boots{State: state, List: []Boot{}, Cut: []int64{}, Slow: []Brake{}}
	}
	b := bootsFrom(readEntries(l))
	var files []string
	for _, x := range b.Slow {
		if x.Kind == "app" && filepath.IsAbs(x.Path) {
			files = append(files, x.Path)
		}
	}
	all := faces(ctx, files, 5*time.Second, r.on)
	for i := range b.Slow {
		x := &b.Slow[i]
		if f := all[strings.ToLower(x.Path)]; x.Kind == "app" {
			x.Name, x.Maker, x.Icon = cmp.Or(f.name, x.Name), cmp.Or(f.maker, x.Maker), f.icon
		}
	}
	return b
}

// ---- crashes --------------------------------------------------------------------------------------------

// Crash is a program that broke down, or Windows itself.
type Crash struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // app, hang, blue (a blue screen) or power (the PC went off by itself)
	Name  string `json:"name"`
	Path  string `json:"path,omitempty"`
	Icon  string `json:"icon,omitempty"`
	Code  string `json:"code,omitempty"`
	Why   string `json:"why"` // what is most likely behind it, see the texts of the window
	File  string `json:"file,omitempty"`
	Count int    `json:"count"`
	Last  int64  `json:"last"`
}

// stops are the blue screens people really meet, with what is usually behind them.
var stops = map[uint32]struct{ name, why string }{
	0x0a: {"IRQL_NOT_LESS_OR_EQUAL", "driver"}, 0x1a: {"MEMORY_MANAGEMENT", "memory"}, 0x1e: {"KMODE_EXCEPTION_NOT_HANDLED", "driver"},
	0x24: {"NTFS_FILE_SYSTEM", "disk"}, 0x3b: {"SYSTEM_SERVICE_EXCEPTION", "driver"}, 0x50: {"PAGE_FAULT_IN_NONPAGED_AREA", "memory"},
	0x7a: {"KERNEL_DATA_INPAGE_ERROR", "disk"}, 0x7b: {"INACCESSIBLE_BOOT_DEVICE", "disk"}, 0x7e: {"SYSTEM_THREAD_EXCEPTION_NOT_HANDLED", "driver"},
	0x7f: {"UNEXPECTED_KERNEL_MODE_TRAP", "hardware"}, 0x9c: {"MACHINE_CHECK_EXCEPTION", "hardware"}, 0x9f: {"DRIVER_POWER_STATE_FAILURE", "driver"},
	0xa0: {"INTERNAL_POWER_ERROR", "driver"}, 0xbe: {"ATTEMPTED_WRITE_TO_READONLY_MEMORY", "driver"}, 0xc2: {"BAD_POOL_CALLER", "driver"},
	0xc4: {"DRIVER_VERIFIER_DETECTED_VIOLATION", "driver"}, 0xc5: {"DRIVER_CORRUPTED_EXPOOL", "driver"}, 0xd1: {"DRIVER_IRQL_NOT_LESS_OR_EQUAL", "driver"},
	0xea: {"THREAD_STUCK_IN_DEVICE_DRIVER", "graphics"}, 0xed: {"UNMOUNTABLE_BOOT_VOLUME", "disk"}, 0xef: {"CRITICAL_PROCESS_DIED", "system"},
	0xf4: {"CRITICAL_OBJECT_TERMINATION", "disk"}, 0xf7: {"DRIVER_OVERRAN_STACK_BUFFER", "driver"}, 0xfc: {"ATTEMPTED_EXECUTE_OF_NOEXECUTE_MEMORY", "driver"},
	0x101: {"CLOCK_WATCHDOG_TIMEOUT", "hardware"}, 0x109: {"CRITICAL_STRUCTURE_CORRUPTION", "memory"}, 0x10d: {"WDF_VIOLATION", "driver"},
	0x10e: {"VIDEO_MEMORY_MANAGEMENT_INTERNAL", "graphics"}, 0x113: {"VIDEO_DXGKRNL_FATAL_ERROR", "graphics"}, 0x116: {"VIDEO_TDR_FAILURE", "graphics"},
	0x117: {"VIDEO_TDR_TIMEOUT_DETECTED", "graphics"}, 0x119: {"VIDEO_SCHEDULER_INTERNAL_ERROR", "graphics"}, 0x124: {"WHEA_UNCORRECTABLE_ERROR", "hardware"},
	0x133: {"DPC_WATCHDOG_VIOLATION", "driver"}, 0x139: {"KERNEL_SECURITY_CHECK_FAILURE", "driver"}, 0x13a: {"KERNEL_MODE_HEAP_CORRUPTION", "driver"},
	0x144: {"BUGCODE_USB3_DRIVER", "driver"}, 0x154: {"UNEXPECTED_STORE_EXCEPTION", "disk"}, 0x1ca: {"SYNTHETIC_WATCHDOG_TIMEOUT", "hardware"},
	0xc000021a: {"STATUS_SYSTEM_PROCESS_TERMINATED", "system"},
}

// graphicsFiles are the parts of graphics drivers that run inside other programs.
var graphicsFiles = []string{"nvwgf2um", "nvoglv", "nvd3dum", "nvcuda", "nvlddmkm", "atidxx", "atig6", "atio6", "amdxx", "amdxc", "amdvlk", "atikmpag", "amdkmdag", "igd10", "igd11", "igd12", "igc64", "igxelp", "ig9icd", "ig11icd", "ig12icd", "igdkmd"}

func ofGraphics(file string) bool {
	file = strings.ToLower(file)
	return slices.ContainsFunc(graphicsFiles, func(p string) bool { return strings.HasPrefix(file, p) })
}

// ofWindows tells of a program that Windows brings along. Nobody can install it again or keep it from starting.
func ofWindows(path string) bool {
	path, root := strings.TrimPrefix(strings.ToLower(path), `\??\`), strings.ToLower(env("SystemRoot"))
	return root != "" && strings.HasPrefix(path, root+`\`) || strings.HasPrefix(path, `\systemroot\`) || strings.Contains(path, `\windows defender\`) || strings.Contains(path, `\windowsapps\microsoft`)
}

// whyApp finds the reason of a crash: file is the part it happened in, a program can have those of others inside.
func whyApp(code uint64, path, file, filePath string) string {
	switch code {
	case 0xc0000006, 0xc000009c, 0xc0000185: // a file could not be read from the drive
		return "disk"
	case 0xc0000017, 0xc000012d, 0xc00001ad, 0xe0000008: // no memory was left; the last one is what browsers say
		return "full"
	case 0xc0000135, 0xc0000142, 0xc000007b, 0xc0000139, 0xc06d007e, 0xc06d007f: // a part of Windows or a runtime is missing or does not fit
		return "missing"
	}
	switch {
	case ofGraphics(file):
		return "graphics"
	case !ofWindows(path):
		return "self"
	case strings.Contains(filePath, `\`) && !ofWindows(filePath): // a menu entry or a preview that another program put into Windows
		return "guest"
	}
	return "system"
}

// crashesFrom reads the entries of the application log and of the system log.
func crashesFrom(app, system []logEntry) []Crash {
	by := map[string]*Crash{}
	add := func(c Crash, at time.Time) {
		c.ID = c.Kind + ":" + strings.ToLower(cmp.Or(c.Path, c.Name))
		x := by[c.ID]
		if x == nil {
			x = &c
			by[c.ID] = x
		}
		x.Count++
		if t := at.Unix(); t >= x.Last { // the newest one says why
			x.Last, x.Code, x.Why, x.File = t, c.Code, c.Why, c.File
		}
	}
	for _, l := range app {
		switch l.id {
		case 1000:
			code, _ := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(l.at(6)), "0x"), 16, 64)
			if l.at(0) != "" {
				add(Crash{Kind: "app", Name: l.at(0), Path: l.at(10), Code: "0x" + strconv.FormatUint(code, 16), Why: whyApp(code, l.at(10), l.at(3), l.at(11)), File: l.at(3)}, l.time)
			}
		case 1002:
			if l.at(0) != "" {
				add(Crash{Kind: "hang", Name: l.at(0), Path: l.at(5), Why: "hang"}, l.time)
			}
		}
	}
	blue := func(code uint32, at time.Time) {
		s, ok := stops[code]
		if !ok {
			s.why = "driver"
		}
		hex := "0x" + strings.ToUpper(strconv.FormatUint(uint64(code), 16))
		add(Crash{Kind: "blue", Name: cmp.Or(s.name, hex), Code: hex, Why: s.why}, at)
	}
	var told []time.Time // blue screens that have an entry of their own
	for _, l := range system {
		if l.id == 1001 {
			first, _, _ := strings.Cut(l.at(0), " ")
			if n, err := strconv.ParseUint(first, 0, 32); err == nil {
				blue(uint32(n), l.time)
				told = append(told, l.time)
			}
		}
	}
	for _, l := range system {
		if l.id != 41 {
			continue
		}
		if n := l.number("BugcheckCode"); n != 0 {
			if !slices.ContainsFunc(told, func(t time.Time) bool { return t.Sub(l.time).Abs() < 15*time.Minute }) {
				blue(uint32(n), l.time)
			}
			continue
		}
		why := "power"
		if l.number("PowerButtonTimestamp") != 0 || l.data["LongPowerButtonPressDetected"] == "true" {
			why = "button"
		}
		add(Crash{Kind: "power", Name: why, Why: why}, l.time)
	}
	out := []Crash{}
	for _, c := range by {
		out = append(out, *c)
	}
	slices.SortFunc(out, byCrash)
	return out
}

// crashes looks at the last thirty days.
func crashes(ctx context.Context, r *reporter) []Crash {
	const month = " and TimeCreated[timediff(@SystemTime) <= 2592000000]]]"
	app, _ := events("Application", "*[System[((Provider[@Name='Application Error'] and EventID=1000) or (Provider[@Name='Application Hang'] and EventID=1002))"+month, 2000)
	system, _ := events("System", "*[System[((Provider[@Name='Microsoft-Windows-WER-SystemErrorReporting'] and EventID=1001) or (Provider[@Name='Microsoft-Windows-Kernel-Power'] and EventID=41))"+month, 500)
	l := crashesFrom(readEntries(app), readEntries(system))
	var files []string
	for _, c := range l {
		if filepath.IsAbs(c.Path) && len(files) < 60 {
			files = append(files, c.Path)
		}
	}
	all := faces(ctx, files, 5*time.Second, r.on)
	for i := range l {
		if f := all[strings.ToLower(l[i].Path)]; l[i].Path != "" {
			l[i].Name, l[i].Icon = cmp.Or(f.name, l[i].Name), f.icon
		}
	}
	return joinCrashes(l)
}

// joinCrashes makes one line of the same crash of a program that lies in two folders.
func joinCrashes(l []Crash) []Crash {
	out := []Crash{}
	for _, c := range l {
		i := slices.IndexFunc(out, func(x Crash) bool {
			return x.Kind == c.Kind && x.Name == c.Name && x.Code == c.Code && x.File == c.File
		})
		if i < 0 {
			out = append(out, c)
			continue
		}
		c.Count += out[i].Count
		if out[i].Last >= c.Last {
			c.ID, c.Path, c.Icon, c.Last = out[i].ID, out[i].Path, cmp.Or(out[i].Icon, c.Icon), out[i].Last
		}
		out[i] = c
	}
	slices.SortStableFunc(out, byCrash)
	return out
}

// byCrash puts Windows itself first, then what happens most.
func byCrash(a, b Crash) int {
	rank := map[string]int{"blue": 0, "power": 1, "app": 2, "hang": 3}
	return cmp.Or(cmp.Compare(rank[a.Kind], rank[b.Kind]), cmp.Compare(b.Count, a.Count), cmp.Compare(b.Last, a.Last), cmp.Compare(a.ID, b.ID))
}
