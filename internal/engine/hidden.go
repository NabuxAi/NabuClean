package engine

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// Hidden is space that no folder shows, and that only Windows itself can give back.
type Hidden struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"` // driver, linux, docker or sleep; restore, search and page are only shown
	Name    string `json:"name"`
	Detail  string `json:"detail,omitempty"`
	Path    string `json:"path,omitempty"`
	Bytes   int64  `json:"bytes"`             // what comes back
	Size    int64  `json:"size"`              // what it takes now
	Want    bool   `json:"want"`              // may be chosen without a second thought
	Fixed   bool   `json:"fixed"`             // nothing for us to do
	Again   bool   `json:"again"`             // it was switched off by us and can be switched on again
	Locked  bool   `json:"locked"`            // needs administrator rights
	Busy    bool   `json:"busy"`              // a program that runs now has it open
	Restart bool   `json:"restart,omitempty"` // it comes back by itself when Windows starts again
	Time    int64  `json:"time,omitzero"`     // the day of a driver
}

// ---- old drivers ----------------------------------------------------------------------------------------

// driverPack is a driver in the store of Windows. Each update adds one, and the old ones stay for good.
type driverPack struct {
	inf      string // its name in Windows, oem12.inf
	file     string // where it lies in the store
	original string // the name its maker gave it
	maker    string
	class    string
	extends  string // an addition to a driver has a number of its own
	date     time.Time
	version  []int
	added    time.Time
}

var infLine = regexp.MustCompile(`^\s*([^=;"]+?)\s*=\s*(.*?)\s*$`)

// readInf takes the head out of the description of a driver.
func readInf(b []byte) driverPack {
	s := string(b)
	if len(b) >= 2 && b[0] == 0xff && b[1] == 0xfe {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, binary.LittleEndian.Uint16(b[i:]))
		}
		s = string(utf16.Decode(u))
	}
	section, head, words := "", map[string]string{}, map[string]string{}
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.ToLower(strings.TrimSpace(strings.Trim(strings.Split(line, "]")[0], "[]")))
			continue
		}
		if section != "version" && section != "strings" {
			continue
		}
		m := infLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		k, v := strings.ToLower(m[1]), m[2]
		if strings.HasPrefix(v, `"`) {
			v, _, _ = strings.Cut(v[1:], `"`)
		} else {
			v, _, _ = strings.Cut(v, ";")
			v = strings.TrimSpace(v)
		}
		if section == "version" {
			head[k] = v
		} else if _, there := words[k]; !there {
			words[k] = v
		}
	}
	say := func(k string) string {
		v := head[k]
		if len(v) > 2 && v[0] == '%' && v[len(v)-1] == '%' {
			v = cmp.Or(words[strings.ToLower(v[1:len(v)-1])], strings.Trim(v, "%"))
		}
		return strings.TrimSpace(v)
	}
	p := driverPack{maker: say("provider"), class: say("class"), extends: strings.ToLower(say("extensionid"))}
	day, version, _ := strings.Cut(say("driverver"), ",")
	p.date, _ = time.Parse("1/2/2006", strings.TrimSpace(day))
	for _, x := range strings.Split(strings.TrimSpace(version), ".") {
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		p.version = append(p.version, n)
	}
	return p
}

// oldDrivers gives the packs that a newer one of the same maker has taken the place of. A pack that some part of the PC
// uses is never among them.
func oldDrivers(l []driverPack, used map[string]bool) (old []driverPack, newest map[string]driverPack) {
	groups := map[string][]driverPack{}
	for _, p := range l {
		if p.original == "" || p.maker == "" || p.date.IsZero() {
			continue
		}
		k := strings.ToLower(p.original + "|" + p.maker + "|" + p.class + "|" + p.extends)
		groups[k] = append(groups[k], p)
	}
	newest = map[string]driverPack{}
	for _, g := range groups {
		slices.SortFunc(g, func(a, b driverPack) int {
			return cmp.Or(b.date.Compare(a.date), slices.Compare(b.version, a.version), cmp.Compare(b.inf, a.inf))
		})
		for _, p := range g[1:] {
			if !used[strings.ToLower(p.inf)] {
				old = append(old, p)
				newest[p.inf] = g[0]
			}
		}
	}
	slices.SortFunc(old, func(a, b driverPack) int { return cmp.Compare(a.inf, b.inf) })
	return old, newest
}

// ---- the disks of Linux in Windows ------------------------------------------------------------------------

var errDisk = errors.New("not a disk of Linux")

// linuxDisk looks into the disk of a Linux (a .vhdx file that only ever grows) and tells how much is used in it.
func linuxDisk(f io.ReaderAt) (used, room int64, err error) {
	read := func(at int64, n int) []byte {
		b := make([]byte, n)
		if err != nil {
			return b
		}
		if _, err = f.ReadAt(b, at); err != nil {
			err = errDisk
		}
		return b
	}
	le := binary.LittleEndian
	if string(read(0, 8)) != "vhdxfile" || err != nil {
		return 0, 0, errDisk
	}
	regions := read(192<<10, 4096)
	if string(regions[:4]) != "regi" {
		return 0, 0, errDisk
	}
	const tableID, dataID = "2dc27766-f623-4200-9d64-115e9bfd4a08", "8b7ca206-4790-4b9a-b8fe-575f050f886e"
	var table, data int64
	for i := range min(int(le.Uint32(regions[8:])), 100) {
		x := regions[16+32*i:]
		switch at := int64(le.Uint64(x[16:])); guidText(x) {
		case tableID:
			table = at
		case dataID:
			data = at
		}
	}
	if table == 0 || data == 0 {
		return 0, 0, errDisk
	}
	// where the first piece of the disk lies in the file
	first := le.Uint64(read(table, 8))
	if first&7 != 6 { // not there
		return 0, 0, errDisk
	}
	at := int64(first &^ (1<<20 - 1))
	s := read(at+1024, 1024) // the head of the file system
	if err != nil || le.Uint16(s[0x38:]) != 0xef53 {
		return 0, 0, errDisk
	}
	blocks, free, size := int64(le.Uint32(s[4:])), int64(le.Uint32(s[0xc:])), int64(1024)<<min(le.Uint32(s[0x18:]), 6)
	if le.Uint32(s[0x60:])&0x80 != 0 {
		blocks |= int64(le.Uint32(s[0x150:])) << 32
		free |= int64(le.Uint32(s[0x158:])) << 32
	}
	if blocks <= 0 || free < 0 || free > blocks {
		return 0, 0, errDisk
	}
	used = (blocks - free) * size
	// The table of all files that could ever be is set aside at once, sixteen gigabytes for a disk of a terabyte, and
	// counts as used. In the .vhdx it takes room only for the files that are really there.
	most, left, each := int64(le.Uint32(s[0:])), int64(le.Uint32(s[0x10:])), int64(le.Uint16(s[0x58:]))
	if empty := left * each; left <= most && empty < used {
		used -= empty
	}
	return used, blocks * size, nil
}

func guidText(b []byte) string {
	le := binary.LittleEndian
	h := func(n uint64, w int) string {
		s := strconv.FormatUint(n, 16)
		return strings.Repeat("0", max(0, w-len(s))) + s
	}
	return h(uint64(le.Uint32(b)), 8) + "-" + h(uint64(le.Uint16(b[4:])), 4) + "-" + h(uint64(le.Uint16(b[6:])), 4) + "-" + h(uint64(binary.BigEndian.Uint16(b[8:])), 4) + "-" + h(uint64(binary.BigEndian.Uint32(b[10:]))<<16|uint64(binary.BigEndian.Uint16(b[14:])), 12)
}

// ---- putting it together ----------------------------------------------------------------------------------

func sortHidden(l []Hidden) {
	rank := map[string]int{"driver": 0, "linux": 1, "docker": 1, "sleep": 2, "page": 3, "restore": 4, "search": 5}
	slices.SortFunc(l, func(a, b Hidden) int {
		return cmp.Or(cmp.Compare(rank[a.Kind], rank[b.Kind]), cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(b.Size, a.Size), cmp.Compare(a.ID, b.ID))
	})
}

// freeHidden gives one of them back and tells how much it really was.
func (e *Engine) freeHidden(ctx context.Context, r *reporter, id string) (int64, error) {
	e.mu.Lock()
	h, ok := e.hidden[id]
	e.mu.Unlock()
	if !ok || h.Fixed {
		return 0, errUnknown
	}
	if h.Locked {
		return 0, errors.New("needs administrator rights")
	}
	r.on(cmp.Or(h.Path, h.Name))
	switch h.Kind {
	case "driver":
		if err := dropDriver(ctx, r, strings.TrimPrefix(id, "drv:")); err != nil {
			return 0, err
		}
		if exists(h.Path) {
			left, _ := treeSize(ctx, h.Path)
			return max(0, h.Size-left), nil
		}
		return h.Size, nil
	case "linux", "docker":
		return shrinkDisk(ctx, r, h.Path)
	case "sleep":
		note := map[string]bool{"sleep": h.Again}
		if err := e.save("hidden.json", map[string]bool{"sleep": !h.Again}); err != nil {
			return 0, err
		}
		if err := hibernation(ctx, r, h.Again); err != nil {
			note["sleep"] = !note["sleep"]
			_ = e.save("hidden.json", note)
			return 0, err
		}
		won := h.Size
		if h.Again {
			won = 0
		}
		h.Again, h.Size, h.Bytes = !h.Again, 0, 0 // the window offers the way back without looking for it again
		e.mu.Lock()
		e.hidden[id] = h
		e.mu.Unlock()
		return won, nil
	}
	return 0, errUnknown
}
