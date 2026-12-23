package engine

import (
	"cmp"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Device is a part of the PC that does not work as it should.
type Device struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Class  string `json:"class,omitempty"`
	Code   uint32 `json:"code"`             // the number Windows gives the problem
	Why    string `json:"why"`              // driver, fault, off or restart
	Search string `json:"search,omitempty"` // Microsoft's catalogue of drivers, asked for exactly this part
}

const driverCatalogue = "https://www.catalog.update.microsoft.com/Search.aspx?q="

// whyDevice puts the many numbers of Windows into what somebody can do about it.
func whyDevice(code uint32) string {
	switch code {
	case 1, 3, 9, 18, 19, 28, 31, 32, 37, 39, 40, 48, 49, 50, 52:
		return "driver"
	case 22, 29:
		return "off"
	case 14, 21, 38, 46, 47, 51, 55, 56: // 56: Windows is still setting it up
		return "restart"
	case 0, 24, 45: // not plugged in
		return ""
	}
	return "fault"
}

var makerAndPart = regexp.MustCompile(`(?i)^[a-z0-9]+\\(?:FUNC_[0-9a-f]+&)?(?:VEN|VID)_[0-9a-z]{4}&(?:DEV|PID)_[0-9a-f]{4}`)

// partNumber takes maker and model out of the long names Windows has for a part.
func partNumber(ids []string) string {
	for _, id := range ids {
		if m := makerAndPart.FindString(id); m != "" {
			return strings.ToUpper(m)
		}
	}
	return ""
}

func deviceFrom(id, name, class string, code uint32, hardware []string) (Device, bool) {
	d := Device{ID: id, Name: strings.TrimSpace(name), Class: class, Code: code, Why: whyDevice(code)}
	if d.Why == "" || id == "" || strings.HasPrefix(strings.ToUpper(id), `SWD\MSRRAS\`) { // Windows' own ends for VPNs are no parts of the PC
		return d, false
	}
	if n := partNumber(hardware); n != "" {
		d.Search = driverCatalogue + url.QueryEscape(n)
	}
	return d, true
}

func sortDevices(l []Device) {
	rank := map[string]int{"driver": 0, "fault": 1, "restart": 2, "off": 3}
	slices.SortFunc(l, func(a, b Device) int {
		return cmp.Or(cmp.Compare(rank[a.Why], rank[b.Why]), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
}
