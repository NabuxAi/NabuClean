package engine

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

const nvidiaInf = "; NVIDIA Windows driver\r\n[Version]\r\nSignature   = \"$WINDOWS NT$\"\r\nProvider    = %NVIDIA%\r\nClassGUID   = {4D36E968-E325-11CE-BFC1-08002BE10318}\r\nClass       = Display ; the screen\r\nDriverVer   = 06/11/2026, 32.0.15.6081\r\nCatalogFile = NV_DISP.CAT\r\n[Manufacturer]\r\n%NVIDIA_A% = X,NTamd64\r\n[Strings]\r\nNVIDIA = \"NVIDIA; the maker\"\r\nNVIDIA_A = \"other\"\r\n[Strings.0407]\r\nNVIDIA = \"falsch\"\r\n"

func TestOldDrivers(t *testing.T) {
	wide := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(nvidiaInf)) {
		wide = binary.LittleEndian.AppendUint16(wide, u)
	}
	for _, b := range [][]byte{[]byte(nvidiaInf), wide} {
		p := readInf(b)
		if p.maker != "NVIDIA; the maker" || p.class != "Display" || p.date.Format("2006-01-02") != "2026-06-11" || fmt.Sprint(p.version) != "[32 0 15 6081]" {
			t.Errorf("%+v", p)
		}
	}
	pack := func(inf, original, day string, version ...int) driverPack {
		d, _ := time.Parse("2006-01-02", day)
		return driverPack{inf: inf, original: original, maker: "NVIDIA", class: "Display", date: d, version: version}
	}
	l := []driverPack{pack("oem1.inf", "nv_dispi.inf", "2026-01-01", 1), pack("oem2.inf", "NV_dispi.inf", "2026-06-01", 9), pack("oem3.inf", "nv_dispi.inf", "2026-06-01", 10), pack("oem4.inf", "nv_dispi.inf", "2025-01-01", 1), pack("oem5.inf", "nvhda.inf", "2020-01-01", 1), {inf: "oem6.inf"}}
	old, newest := oldDrivers(l, map[string]bool{"oem4.inf": true, "oem3.inf": true})
	var got []string
	for _, p := range old {
		got = append(got, p.inf+"<"+newest[p.inf].inf)
	}
	if s := strings.Join(got, " "); s != "oem1.inf<oem3.inf oem2.inf<oem3.inf" {
		t.Error("old packs:", s)
	}
}

// vhdx makes the disk of a Linux with this many blocks of 4096 bytes.
func vhdx(blocks, free uint64) []byte {
	b := make([]byte, 4<<20)
	le := binary.LittleEndian
	copy(b, "vhdxfile")
	reg := b[192<<10:]
	copy(reg, "regi")
	le.PutUint32(reg[8:], 2)
	for i, x := range []struct {
		id string
		at uint64
	}{{"6677c22d23f600429d64115e9bfd4a08", 1 << 20}, {"06a27c8b90479a4bb8fe575f050f886e", 2 << 20}} {
		id, _ := hex.DecodeString(x.id)
		copy(reg[16+32*i:], id)
		le.PutUint64(reg[32+32*i:], x.at)
	}
	le.PutUint64(b[1<<20:], 3<<20|6) // the first piece lies at 3 MB
	s := b[3<<20+1024:]
	le.PutUint32(s[4:], uint32(blocks))
	le.PutUint32(s[0xc:], uint32(free))
	le.PutUint32(s[0x18:], 2)
	le.PutUint16(s[0x38:], 0xef53)
	le.PutUint32(s[0x60:], 0x80)
	le.PutUint32(s[0x150:], uint32(blocks>>32))
	le.PutUint32(s[0x158:], uint32(free>>32))
	return b
}

func TestLinuxDisk(t *testing.T) {
	disk := vhdx(5<<32+1000, 5<<32)
	used, room, err := linuxDisk(bytes.NewReader(disk))
	if err != nil || used != 1000*4096 || room != (5<<32+1000)*4096 {
		t.Errorf("used %d of %d, %v", used, room, err)
	}
	// a table of files that is almost empty takes no room in the .vhdx
	full := vhdx(5<<20, 1<<20)
	h := full[3<<20+1024:]
	binary.LittleEndian.PutUint32(h[0:], 64<<20)
	binary.LittleEndian.PutUint32(h[0x10:], 60<<20)
	binary.LittleEndian.PutUint16(h[0x58:], 256)
	if used, _, err := linuxDisk(bytes.NewReader(full)); err != nil || used != 4<<20*4096-60<<20*256 {
		t.Errorf("used %d with an empty table, %v", used, err)
	}
	for _, bad := range [][]byte{nil, make([]byte, 4<<20), disk[:200<<10], disk[:3<<20+100]} {
		if _, _, err := linuxDisk(bytes.NewReader(bad)); err == nil {
			t.Error("not a disk, but no error")
		}
	}
}

func TestHidden(t *testing.T) {
	p := newPC(t)
	r := newReporter("x", func(Event) {})
	defer r.close()
	p.e.hidden = map[string]Hidden{"sleep": {ID: "sleep", Kind: "sleep", Size: 100}, "page": {ID: "page", Kind: "page", Fixed: true}, "x": {ID: "x", Kind: "driver", Locked: true}}
	if canPlayNetwork { // never switch anything on a real PC
		if n, err := p.e.freeHidden(context.Background(), r, "sleep"); err != nil || n != 100 {
			t.Error(n, err)
		}
		note := map[string]bool{}
		if p.e.load("hidden.json", &note); !note["sleep"] {
			t.Error("the way back is not written down")
		}
		// and once more without a new look: this time it comes back
		if n, err := p.e.freeHidden(context.Background(), r, "sleep"); err != nil || n != 0 {
			t.Error(n, err)
		}
		note = map[string]bool{}
		if p.e.load("hidden.json", &note); note["sleep"] || p.e.hidden["sleep"].Again {
			t.Error("not switched on again", note)
		}
	}
	for _, id := range []string{"page", "x", "nothing"} {
		if _, err := p.e.freeHidden(context.Background(), r, id); err == nil {
			t.Error("worked on", id)
		}
	}
	l := []Hidden{{ID: "a", Kind: "search"}, {ID: "b", Kind: "docker", Bytes: 5}, {ID: "c", Kind: "linux", Bytes: 9}, {ID: "d", Kind: "driver"}}
	sortHidden(l)
	if l[0].ID+l[1].ID+l[2].ID+l[3].ID != "dcba" {
		t.Errorf("order %+v", l)
	}
}
