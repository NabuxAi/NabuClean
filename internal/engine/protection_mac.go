//go:build darwin && mac

package engine

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var checkOrder = []string{"gatekeeper", "sip", "signatures", "filevault", "firewall", "updates", "space"}

func guards() []guard {
	put := func(p *Protection, mu *sync.Mutex, c Check) {
		mu.Lock()
		p.Checks = append(p.Checks, c)
		mu.Unlock()
	}
	// says asks a tool a question that has two answers; anything else stays unknown
	says := func(c Check, good, bad, worse string, name string, args ...string) guard {
		return guard{name, func(p *Protection, mu *sync.Mutex) {
			out, _ := toolFor(15*time.Second, name, args...)
			c.State = "unknown"
			switch out = strings.ToLower(out); {
			case strings.Contains(out, bad):
				c.State = worse
			case strings.Contains(out, good):
				c.State = "ok"
			}
			put(p, mu, c)
		}}
	}
	return []guard{
		says(Check{ID: "gatekeeper", URI: settingsPage + "com.apple.preference.security?Security"}, "assessments enabled", "assessments disabled", "bad", "/usr/sbin/spctl", "--status"),
		says(Check{ID: "sip"}, "status: enabled", "status: disabled", "bad", "/usr/bin/csrutil", "status"),
		says(Check{ID: "filevault", URI: settingsPage + "com.apple.preference.security?FileVault"}, "filevault is on", "filevault is off", "warn", "/usr/bin/fdesetup", "status"),
		says(Check{ID: "firewall", URI: settingsPage + "com.apple.preference.security?Firewall"}, "is enabled", "is disabled", "warn", "/usr/libexec/ApplicationFirewall/socketfilterfw", "--getglobalstate"),
		{"XProtect", func(p *Protection, mu *sync.Mutex) { put(p, mu, malwareList()) }},
		{"Software Update", func(p *Protection, mu *sync.Mutex) {
			put(p, mu, updateState(plistFile("/Library/Preferences/com.apple.SoftwareUpdate.plist"), clock()))
		}},
		{"diskutil", func(p *Protection, mu *sync.Mutex) {
			for _, d := range drives() {
				if d.ID != "/" {
					continue
				}
				c := Check{ID: "space", State: "ok", Text: d.Label, URI: settingsPage + "com.apple.settings.Storage"}
				if d.Free < 5<<30 {
					c.State = "bad"
				} else if d.Free < 20<<30 && d.Free*10 < d.Total {
					c.State = "warn"
				}
				put(p, mu, c)
			}
			l := disks()
			mu.Lock()
			p.Disks = append(p.Disks, l...)
			mu.Unlock()
		}},
	}
}

// malwareList tells when Apple's list of known malware came to this Mac.
func malwareList() Check {
	c := Check{ID: "signatures", State: "unknown", URI: settingsPage + "com.apple.Software-Update-Settings.extension"}
	for _, dir := range []string{"/private/var/protected/xprotect/XProtect.bundle", "/Library/Apple/System/Library/CoreServices/XProtect.bundle"} {
		list, err := readDir(filepath.Join(dir, "Contents"))
		if err != nil {
			continue
		}
		for _, x := range list {
			if x.name == "Info.plist" && x.fresh().Unix() > c.Value {
				c.State, c.Value = "ok", x.fresh().Unix()
			}
		}
	}
	if c.State == "ok" && clock().Unix()-c.Value > 90*24*3600 {
		c.State = "warn"
	}
	return c
}

func updateState(m map[string]any, now time.Time) Check {
	c := Check{ID: "updates", State: "unknown", URI: settingsPage + "com.apple.Software-Update-Settings.extension"}
	if m == nil {
		return c
	}
	last, _ := m["LastSuccessfulDate"].(float64)
	waiting, _ := m["RecommendedUpdates"].([]any)
	asks := true
	if v, ok := m["AutomaticCheckEnabled"].(bool); ok {
		asks = v
	} else if v, ok := m["AutomaticCheckEnabled"].(float64); ok {
		asks = v != 0
	}
	c.Value, c.State = int64(last), "ok"
	if len(waiting) > 0 || !asks || now.Unix()-c.Value > 21*24*3600 {
		c.State = "warn"
	}
	return c
}

func disks() []Disk {
	out, _ := toolFor(15*time.Second, "/usr/sbin/diskutil", "list", "-plist", "physical")
	names, _ := plist([]byte(out))["WholeDisks"].([]any)
	var l []Disk
	for i, n := range names {
		id, _ := n.(string)
		if !strings.HasPrefix(id, "disk") {
			continue
		}
		out, _ := toolFor(15*time.Second, "/usr/sbin/diskutil", "info", "-plist", id)
		m := plist([]byte(out))
		if m == nil {
			continue
		}
		str := func(k string) string { s, _ := m[k].(string); return s }
		size, _ := m["TotalSize"].(float64)
		solid, _ := m["SolidState"].(bool)
		d := Disk{Name: str("MediaName"), Kind: "HDD", Size: int64(size), Letters: []string{id}, State: "ok", number: i}
		if solid {
			d.Kind = "SSD"
		}
		if str("BusProtocol") == "USB" {
			d.Kind = "USB"
		}
		if d.Name == "" {
			d.Name = "Disk " + strconv.Itoa(i+1)
		}
		if str("SMARTStatus") == "Failing" {
			d.State = "bad"
		}
		l = append(l, d)
	}
	return l
}

// The list of files opened lately belongs to the Finder, and macOS has no malware scan a program could start.
func recentLinks() []entry                              { return nil }
func quickScan(context.Context, *reporter) (int, error) { return 0, errUnknown }
func removeThreats(context.Context) error               { return errUnknown }
