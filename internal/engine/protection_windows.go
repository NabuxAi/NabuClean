package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const defenderSpace = `root\Microsoft\Windows\Defender`

func regNumber(root registry.Key, path, name string) (uint64, bool) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	return v, err == nil
}

func regText(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, _ := k.GetStringValue(name)
	return expand(v)
}

func regExists(root registry.Key, path string) bool {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

var (
	wscapi        = windows.NewLazySystemDLL("wscapi.dll")
	procWscHealth = wscapi.NewProc("WscGetSecurityProviderHealth")
)

// health asks Windows Security how a part of the protection does: "ok", "bad" or, without an answer, "unknown".
// 1 is the firewall and 4 the antivirus. This answers at once, while Windows Management can take minutes on a busy PC.
func health(part uint32) string {
	if procWscHealth.Find() != nil {
		return "unknown"
	}
	state := uint32(9)
	if hr, _, _ := procWscHealth.Call(uintptr(part), uintptr(unsafe.Pointer(&state))); uint32(hr) != 0 { // 1: the service sleeps
		return "unknown"
	}
	switch state {
	case 0:
		return "ok"
	case 2, 3:
		return "bad"
	}
	return "unknown"
}

// signatureDate reads from the registry when Windows Defender last got news about viruses.
func signatureDate() int64 {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows Defender\Signature Updates`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return 0
	}
	defer k.Close()
	for _, n := range []string{"AVSignatureApplied", "SignaturesLastUpdated"} {
		if b, _, err := k.GetBinaryValue(n); err == nil && len(b) == 8 {
			if t := fileTime(binary.LittleEndian.Uint64(b)); !t.IsZero() && t.Year() > 2015 {
				return t.Unix()
			}
		}
	}
	return 0
}

func guards() []guard {
	put := func(p *Protection, mu *sync.Mutex, c Check) {
		mu.Lock()
		p.Checks = append(p.Checks, c)
		mu.Unlock()
	}
	return []guard{
		{"Windows Defender", func(p *Protection, mu *sync.Mutex) {
			defer lap("antivirus")()
			av := Check{ID: "antivirus", State: health(4), URI: "windowsdefender://threatsettings"}
			sig := Check{ID: "signatures", State: "unknown", URI: "windowsdefender://threat"}
			fresh := func(t int64) {
				if t <= 0 {
					return
				}
				if sig.Value, sig.State = t, "ok"; clock().Unix()-t > 5*24*3600 {
					sig.State = "warn"
				}
			}
			var quick int64
			if rows, err := ask(16*time.Second, defenderSpace, "SELECT * FROM MSFT_MpComputerStatus", "RealTimeProtectionEnabled", "AntivirusEnabled", "AntivirusSignatureLastUpdated", "QuickScanEndTime", "FullScanEndTime"); err == nil && len(rows) > 0 {
				s := rows[0]
				if yes(s["AntivirusEnabled"]) {
					av.State = "bad"
					if yes(s["RealTimeProtectionEnabled"]) {
						av.State = "ok"
					}
					fresh(moment(s["AntivirusSignatureLastUpdated"]))
				}
				quick = max(moment(s["QuickScanEndTime"]), moment(s["FullScanEndTime"]))
			} else if av.State == "ok" {
				fresh(signatureDate())
			}
			if av.State != "ok" { // another antivirus may do the work
				if rows, err := ask(6*time.Second, `root\SecurityCenter2`, "SELECT * FROM AntiVirusProduct", "displayName", "productState"); err == nil {
					for _, a := range rows {
						st := number(a["productState"])
						if st&0x1000 != 0 {
							av.State, av.Text = "ok", text(a["displayName"])
							sig.State = "ok"
							if st&0x10 != 0 {
								sig.State = "warn"
							}
							break
						} else if av.State == "unknown" {
							av.State = "bad"
						}
					}
				}
			}
			mu.Lock()
			p.LastQuick = quick
			mu.Unlock()
			put(p, mu, av)
			put(p, mu, sig)
		}},
		{"MpThreatDetection", func(p *Protection, mu *sync.Mutex) {
			defer lap("threats")()
			c := Check{ID: "threats", State: "unknown", URI: "windowsdefender://threat"}
			rows, err := ask(18*time.Second, defenderSpace, "SELECT * FROM MSFT_MpThreat", "ThreatID", "ThreatName", "IsActive", "Resources")
			if err == nil {
				c.State = "ok"
				when := map[int64]int64{}
				if l, err := ask(5*time.Second, defenderSpace, "SELECT * FROM MSFT_MpThreatDetection", "ThreatID", "InitialDetectionTime"); err == nil {
					for _, d := range l {
						id := number(d["ThreatID"])
						when[id] = max(when[id], moment(d["InitialDetectionTime"]))
					}
				}
				var list []Threat
				for _, t := range rows {
					x := Threat{Name: text(t["ThreatName"]), Active: yes(t["IsActive"]), Time: when[number(t["ThreatID"])]}
					if l, ok := t["Resources"].([]any); ok && len(l) > 0 {
						s := text(l[0])
						if i := strings.Index(s, ":_"); i > 0 && i < 20 {
							s = s[i+2:]
						}
						x.Path = s
					}
					if x.Active {
						c.State = "bad"
					}
					// what was dealt with long ago is history, not news
					if x.Active || clock().Unix()-x.Time < 60*24*3600 {
						list = append(list, x)
					}
				}
				sort.Slice(list, func(i, k int) bool {
					if list[i].Active != list[k].Active {
						return list[i].Active
					}
					return list[i].Time > list[k].Time
				})
				mu.Lock()
				p.Threats = append([]Threat{}, list...)
				mu.Unlock()
			}
			put(p, mu, c)
		}},
		{"Firewall", func(p *Protection, mu *sync.Mutex) {
			c := Check{ID: "firewall", State: "ok", URI: "windowsdefender://network"}
			known := false
			for _, n := range []string{"StandardProfile", "PublicProfile", "DomainProfile"} {
				if v, ok := regNumber(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\`+n, "EnableFirewall"); ok {
					known = true
					if v == 0 {
						c.State = "bad"
					}
				}
			}
			if !known {
				c.State = health(1)
			}
			if c.State == "bad" && health(1) == "ok" { // another firewall stands in
				c.State = "ok"
				if rows, err := ask(8*time.Second, `root\SecurityCenter2`, "SELECT * FROM FirewallProduct", "displayName", "productState"); err == nil {
					for _, a := range rows {
						if number(a["productState"])&0x1000 != 0 {
							c.State, c.Text = "ok", text(a["displayName"])
						}
					}
				}
			}
			put(p, mu, c)
		}},
		{"UserAccountControl", func(p *Protection, mu *sync.Mutex) {
			const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
			c := Check{ID: "uac", State: "unknown"}
			if v, ok := regNumber(registry.LOCAL_MACHINE, key, "EnableLUA"); ok {
				c.State = "ok"
				if v == 0 {
					c.State = "bad"
				} else if a, ok := regNumber(registry.LOCAL_MACHINE, key, "ConsentPromptBehaviorAdmin"); ok && a == 0 {
					c.State = "warn"
				}
			}
			put(p, mu, c)
			s := Check{ID: "smartscreen", State: "ok", URI: "windowsdefender://appbrowser"}
			if v, ok := regNumber(registry.LOCAL_MACHINE, `SOFTWARE\Policies\Microsoft\Windows\System`, "EnableSmartScreen"); ok && v == 0 {
				s.State = "warn"
			} else if strings.EqualFold(regText(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer`, "SmartScreenEnabled"), "Off") {
				s.State = "warn"
			}
			put(p, mu, s)
			b := Check{ID: "reboot", State: "ok", URI: "ms-settings:windowsupdate"}
			if regExists(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending`) ||
				regExists(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired`) {
				b.State = "warn"
			}
			put(p, mu, b)
		}},
		{"WindowsUpdate", func(p *Protection, mu *sync.Mutex) {
			defer lap("updates")()
			c := Check{ID: "updates", State: "unknown", URI: "ms-settings:windowsupdate"}
			if t := lastUpdate(); t > 0 {
				c.Value, c.State = t, "ok"
				if clock().Unix()-t > 60*24*3600 {
					c.State = "warn"
				}
			}
			put(p, mu, c)
		}},
		{"PhysicalDisk", func(p *Protection, mu *sync.Mutex) {
			defer lap("disks")()
			d := disks()
			mu.Lock()
			p.Disks = append([]Disk{}, d...)
			mu.Unlock()
			sys := strings.ToUpper(env("SystemDrive"))
			for _, x := range drives() {
				if x.Letter != sys {
					continue
				}
				c := Check{ID: "space", State: "ok", Text: x.Letter, URI: "ms-settings:storagesense"}
				if x.Free < 5<<30 {
					c.State = "bad"
				} else if x.Free < 20<<30 && x.Free*10 < x.Total {
					c.State = "warn"
				}
				put(p, mu, c)
			}
		}},
		{"Recent", func(p *Protection, mu *sync.Mutex) {
			var r Recent
			for _, x := range recentLinks() {
				r.Count++
				r.Bytes += x.size
			}
			mu.Lock()
			p.Recent = r
			mu.Unlock()
		}},
	}
}

func recentLinks() []entry {
	list, err := readDir(dirOf("APPDATA", "Microsoft", "Windows", "Recent"))
	if err != nil {
		return nil
	}
	var out []entry
	for _, x := range list {
		if !x.dir && !x.link && strings.HasSuffix(strings.ToLower(x.name), ".lnk") {
			out = append(out, x)
		}
	}
	return out
}

// lastUpdate finds the day the newest Windows update was installed.
func lastUpdate() int64 {
	var newest int64
	const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\Packages`
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			if !strings.HasPrefix(n, "Package_for_") {
				continue
			}
			s, err := registry.OpenKey(registry.LOCAL_MACHINE, key+`\`+n, registry.QUERY_VALUE|registry.WOW64_64KEY)
			if err != nil {
				continue
			}
			hi, _, e1 := s.GetIntegerValue("InstallTimeHigh")
			lo, _, e2 := s.GetIntegerValue("InstallTimeLow")
			s.Close()
			if e1 == nil && e2 == nil {
				if t := fileTime(hi<<32 | lo&0xffffffff); !t.IsZero() {
					newest = max(newest, t.Unix())
				}
			}
		}
	}
	if newest > 0 {
		return newest
	}
	rows, err := ask(10*time.Second, `root\cimv2`, "SELECT InstalledOn FROM Win32_QuickFixEngineering", "InstalledOn")
	if err != nil {
		return 0
	}
	for _, r := range rows {
		if t, err := time.Parse("1/2/2006", text(r["InstalledOn"])); err == nil {
			newest = max(newest, t.Unix())
		}
	}
	return newest
}

var diskNumber = regexp.MustCompile(`(?i)\\Device\\Harddisk(\d+)\\DR`)

// rawDisk is what a drive tells about itself.
type rawDisk struct {
	name, kind string
	size       int64
	bus        uint32
	failing    bool // the drive itself expects to fail soon
}

// askDisk asks the drive with this number directly. No administrator rights are needed for these questions.
func askDisk(n int) (rawDisk, bool) {
	h, err := windows.CreateFile(u16(`\\.\PhysicalDrive`+strconv.Itoa(n)), 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return rawDisk{}, false
	}
	defer windows.CloseHandle(h)
	var d rawDisk
	var got uint32
	out := make([]byte, 1024)
	question := func(property uint32) bool { // IOCTL_STORAGE_QUERY_PROPERTY
		in := make([]byte, 12)
		binary.LittleEndian.PutUint32(in, property)
		return windows.DeviceIoControl(h, 0x2D1400, &in[0], uint32(len(in)), &out[0], uint32(len(out)), &got, nil) == nil
	}
	if question(0) && got >= 36 { // StorageDeviceProperty
		word := func(at uint32) string {
			o := binary.LittleEndian.Uint32(out[at:])
			if o == 0 || o >= got {
				return ""
			}
			e := o
			for e < got && out[e] != 0 {
				e++
			}
			return strings.Join(strings.Fields(string(out[o:e])), " ")
		}
		d.name = strings.TrimSpace(word(12) + " " + word(16))
		d.bus = binary.LittleEndian.Uint32(out[28:])
	}
	if question(7) && got >= 9 { // StorageDeviceSeekPenaltyProperty
		if d.kind = "SSD"; out[8] != 0 {
			d.kind = "HDD"
		}
	}
	if windows.DeviceIoControl(h, 0x700A0, nil, 0, &out[0], uint32(len(out)), &got, nil) == nil && got >= 32 { // IOCTL_DISK_GET_DRIVE_GEOMETRY_EX
		d.size = int64(binary.LittleEndian.Uint64(out[24:]))
	}
	if windows.DeviceIoControl(h, 0x2D1100, nil, 0, &out[0], uint32(len(out)), &got, nil) == nil && got >= 4 { // IOCTL_STORAGE_PREDICT_FAILURE
		d.failing = binary.LittleEndian.Uint32(out) != 0
	}
	return d, true
}

// askDisks asks all drives side by side. A broken one may keep its answer back, so nobody waits longer than the limit.
func askDisks(limit time.Duration) map[int]rawDisk {
	type answer struct {
		n  int
		d  rawDisk
		ok bool
	}
	const most = 32
	found := make(chan answer, most)
	for n := range most {
		go func() { d, ok := askDisk(n); found <- answer{n, d, ok} }()
	}
	out := map[int]rawDisk{}
	end := time.After(limit)
	for range most {
		select {
		case a := <-found:
			if a.ok {
				out[a.n] = a.d
			}
		case <-end:
			return out
		}
	}
	return out
}

// disks lists the physical drives with their health and the read errors Windows has written down lately.
func disks() []Disk {
	raw := make(chan map[int]rawDisk, 1)
	go func() { raw <- askDisks(5 * time.Second) }()
	rows, err := ask(15*time.Second, `root\Microsoft\Windows\Storage`, "SELECT * FROM MSFT_PhysicalDisk", "DeviceId", "FriendlyName", "MediaType", "Size", "HealthStatus", "BusType")
	own := <-raw
	if err != nil { // then what the drives say themselves has to do
		for n, d := range own {
			if d.size == 0 || d.bus == 14 || d.bus == 15 { // an empty card reader, or a drive that is only a file
				continue
			}
			kind := int64(0)
			switch d.kind {
			case "HDD":
				kind = 3
			case "SSD":
				kind = 4
			}
			rows = append(rows, map[string]any{"DeviceId": int64(n), "FriendlyName": d.name, "MediaType": kind, "Size": d.size, "HealthStatus": int64(0), "BusType": int64(d.bus)})
		}
	}
	errorsOn := map[int]int64{}
	if l, err := events("System", `*[System[Provider[@Name='disk'] and (EventID=7 or EventID=154) and TimeCreated[timediff(@SystemTime) <= 2592000000]]]`, 5000); err == nil {
		for _, x := range l {
			if m := diskNumber.FindStringSubmatch(x); m != nil {
				n, _ := strconv.Atoi(m[1])
				errorsOn[n]++
			}
		}
	}
	letters := map[int][]string{}
	for _, d := range drives() {
		letters[d.disk] = append(letters[d.disk], d.Letter)
	}
	var out []Disk
	for _, r := range rows {
		n := int(number(r["DeviceId"]))
		d := Disk{Name: text(r["FriendlyName"]), Size: number(r["Size"]), Letters: append([]string{}, letters[n]...), Errors: errorsOn[n], State: "ok", number: n}
		switch number(r["MediaType"]) {
		case 3:
			d.Kind = "HDD"
		case 4:
			d.Kind = "SSD"
		}
		switch h := number(r["HealthStatus"]); {
		case h == 2 || d.Errors >= 5 || own[n].failing:
			d.State = "bad"
		case h == 1 || d.Errors > 0:
			d.State = "warn"
		}
		if number(r["BusType"]) == 7 && len(d.Letters) == 0 {
			continue // an empty card reader
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, k int) bool { return out[i].number < out[k].number })
	return out
}

// ---- Windows Defender at work ------------------------------------------------------------------------

func defender() string {
	base := filepath.Join(env("ProgramData"), "Microsoft", "Windows Defender", "Platform")
	if list, err := readDir(base); err == nil {
		var names []string
		for _, x := range list {
			if x.dir && exists(filepath.Join(x.path, "MpCmdRun.exe")) {
				names = append(names, x.name)
			}
		}
		if len(names) > 0 {
			sort.Slice(names, func(i, k int) bool { return versionLess(names[i], names[k]) })
			return filepath.Join(base, names[len(names)-1], "MpCmdRun.exe")
		}
	}
	if p := filepath.Join(env("ProgramFiles"), "Windows Defender", "MpCmdRun.exe"); exists(p) {
		return p
	}
	return ""
}

func quickScan(ctx context.Context, r *reporter) (int, error) {
	exe := defender()
	if exe == "" {
		return 0, errors.New("Windows Defender was not found")
	}
	defer creep(ctx, r, 3*time.Minute)()
	c := quiet(exec.CommandContext(ctx, exe, "-Scan", "-ScanType", "1"))
	out, err := c.CombinedOutput()
	found := 0
	if rows, e2 := ask(10*time.Second, defenderSpace, "SELECT * FROM MSFT_MpThreat", "IsActive"); e2 == nil {
		for _, t := range rows {
			if yes(t["IsActive"]) {
				found++
			}
		}
	}
	if err != nil && found == 0 {
		return 0, errors.New(lastLine(string(out), err))
	}
	return found, nil
}

func removeThreats(ctx context.Context) error {
	c := quiet(exec.CommandContext(ctx, filepath.Join(env("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "Remove-MpThreat"))
	out, err := c.CombinedOutput()
	if err != nil {
		return errors.New(lastLine(string(out), err))
	}
	return nil
}

// lastLine gives the last words of a tool, which usually say what went wrong.
func lastLine(s string, err error) string {
	l := strings.Split(strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), "\r", "\n"), "\n")
	for i := len(l) - 1; i >= 0; i-- {
		if x := strings.TrimSpace(l[i]); len(x) > 3 {
			if len(x) > 220 {
				x = x[:220]
			}
			return x
		}
	}
	if err != nil {
		return err.Error()
	}
	return "it did not work"
}
