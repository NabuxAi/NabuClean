package engine

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Reading the table of contents (the $MFT) of an NTFS drive in one go: a map of millions of files takes seconds
// instead of minutes, above all on drives with moving parts. Only reading, never writing.

type mftDir struct {
	parent       uint32
	name         string
	bytes, count int64
	ok, denied   bool
}

type mftRun struct{ vcn, lcn, len int64 }

type mftVolume struct {
	r       io.ReaderAt
	cluster int64
	record  int64
	runs    []mftRun
	size    int64 // bytes in the table
}

var errNTFS = errors.New("not an NTFS drive that can be read directly")

func openMFT(r io.ReaderAt) (*mftVolume, error) {
	b := make([]byte, 4096)
	if _, err := r.ReadAt(b, 0); err != nil && err != io.EOF {
		return nil, err
	}
	if string(b[3:11]) != "NTFS    " {
		return nil, errNTFS
	}
	sector := int64(binary.LittleEndian.Uint16(b[0x0b:]))
	per := int64(b[0x0d])
	if per > 0x80 {
		per = 1 << (256 - per)
	}
	v := &mftVolume{r: r, cluster: sector * per}
	if c := int8(b[0x40]); c < 0 {
		v.record = 1 << uint(-c)
	} else {
		v.record = int64(c) * v.cluster
	}
	if sector < 256 || sector > 4096 || v.cluster <= 0 || v.cluster > 2<<20 || v.record < 512 || v.record > 65536 {
		return nil, errNTFS
	}
	start := int64(binary.LittleEndian.Uint64(b[0x30:])) * v.cluster
	first := make([]byte, max(v.record, 4096))
	if _, err := r.ReadAt(first, start); err != nil && err != io.EOF {
		return nil, err
	}
	rec := first[:v.record]
	if !fixup(rec) {
		return nil, errNTFS
	}
	var list []byte
	eachAttr(rec, func(t uint32, a []byte) {
		if t == 0x80 && a[9] == 0 && a[8] != 0 {
			v.size = int64(binary.LittleEndian.Uint64(a[0x30:]))
			v.runs = append(v.runs, attrRuns(a)...)
		}
		if t == 0x20 {
			if a[8] == 0 {
				list = append([]byte(nil), resident(a)...)
			} else if n := int64(binary.LittleEndian.Uint64(a[0x30:])); n < 1<<20 {
				list = v.load(attrRuns(a), n)
			}
		}
	})
	if len(v.runs) == 0 || v.size < v.record {
		return nil, errNTFS
	}
	// a table in many pieces keeps the rest of its map in further records
	seen := map[int64]bool{0: true}
	for len(list) >= 0x1a {
		n := int(binary.LittleEndian.Uint16(list[4:]))
		if n < 0x1a || n > len(list) {
			break
		}
		ref := int64(binary.LittleEndian.Uint64(list[0x10:]) & 0xffffffffffff)
		if binary.LittleEndian.Uint32(list) == 0x80 && !seen[ref] {
			seen[ref] = true
			more := make([]byte, v.record)
			if err := v.at(more, ref*v.record); err != nil {
				return nil, err
			}
			if fixup(more) {
				eachAttr(more, func(t uint32, a []byte) {
					if t == 0x80 && a[9] == 0 && a[8] != 0 {
						v.runs = append(v.runs, attrRuns(a)...)
					}
				})
			}
		}
		list = list[n:]
	}
	return v, nil
}

// at reads a small piece of the table; the drive only gives whole sectors.
func (v *mftVolume) at(p []byte, off int64) error {
	vcn := off / v.cluster
	for _, r := range v.runs {
		if vcn >= r.vcn && vcn < r.vcn+r.len {
			from := r.lcn*v.cluster + off - r.vcn*v.cluster
			low := from &^ 4095
			buf := make([]byte, (from-low+int64(len(p))+4095)&^4095)
			if n, err := v.r.ReadAt(buf, low); err != nil && int64(n) < from-low+int64(len(p)) {
				return err
			}
			copy(p, buf[from-low:])
			return nil
		}
	}
	return errNTFS
}

func (v *mftVolume) load(runs []mftRun, n int64) []byte {
	var out []byte
	for _, r := range runs {
		b := make([]byte, r.len*v.cluster)
		if _, err := v.r.ReadAt(b, r.lcn*v.cluster); err != nil && err != io.EOF {
			return nil
		}
		out = append(out, b...)
	}
	return out[:min(int64(len(out)), n)]
}

// fixup checks a record and puts back the two bytes at the end of every sector.
func fixup(rec []byte) bool {
	if len(rec) < 0x30 || string(rec[:4]) != "FILE" {
		return false
	}
	at, n := int(binary.LittleEndian.Uint16(rec[4:])), int(binary.LittleEndian.Uint16(rec[6:]))
	if n < 2 || at+2*n > len(rec) || (n-1)*512 > len(rec) {
		return false
	}
	for i := 1; i < n; i++ {
		end := i*512 - 2
		if rec[end] != rec[at] || rec[end+1] != rec[at+1] {
			return false
		}
		rec[end], rec[end+1] = rec[at+2*i], rec[at+2*i+1]
	}
	return true
}

func eachAttr(rec []byte, f func(t uint32, a []byte)) {
	at := int(binary.LittleEndian.Uint16(rec[0x14:]))
	for at+16 <= len(rec) {
		t := binary.LittleEndian.Uint32(rec[at:])
		if t == 0xffffffff {
			return
		}
		n := int(binary.LittleEndian.Uint32(rec[at+4:]))
		if n < 24 || at+n > len(rec) {
			return
		}
		if a := rec[at : at+n]; a[8] == 0 || n >= 0x40 {
			f(t, a)
		}
		at += n
	}
}

func resident(a []byte) []byte {
	n, o := int(binary.LittleEndian.Uint32(a[0x10:])), int(binary.LittleEndian.Uint16(a[0x14:]))
	if o > len(a) || n < 0 || o+n > len(a) {
		return nil
	}
	return a[o : o+n]
}

func attrRuns(a []byte) []mftRun {
	vcn := int64(binary.LittleEndian.Uint64(a[0x10:]))
	at := int(binary.LittleEndian.Uint16(a[0x20:]))
	var lcn int64
	var out []mftRun
	for at < len(a) && a[at] != 0 {
		nl, no := int(a[at]&15), int(a[at]>>4)
		if nl == 0 || nl > 8 || no > 8 || at+1+nl+no > len(a) {
			return out
		}
		length := signed(a[at+1 : at+1+nl])
		if no > 0 {
			lcn += signed(a[at+1+nl : at+1+nl+no])
			out = append(out, mftRun{vcn, lcn, length})
		}
		vcn += length
		at += 1 + nl + no
	}
	return out
}

func signed(b []byte) int64 {
	var v int64
	for i := len(b) - 1; i >= 0; i-- {
		v = v<<8 | int64(b[i])
	}
	if s := uint(64 - 8*len(b)); len(b) > 0 && len(b) < 8 && b[len(b)-1]&0x80 != 0 {
		v = v << s >> s
	}
	return v
}

type mftPart struct {
	parent  uint32
	bytes   int64
	named   bool
	sized   bool
	visible bool
}

// folders reads the whole table and gives every folder with the size of the files directly in it.
func (v *mftVolume) folders(ctx context.Context, step func(done, total int64)) (map[uint32]*mftDir, error) {
	dirs := map[uint32]*mftDir{}
	dir := func(n uint32) *mftDir {
		d := dirs[n]
		if d == nil {
			d = &mftDir{}
			dirs[n] = d
		}
		return d
	}
	parts := map[uint32]*mftPart{} // files whose description is spread over several records
	type block struct {
		buf   []byte
		first int64 // number of the first record
		err   error
	}
	ch := make(chan block, 3)
	free := make(chan []byte, 5)
	c, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer close(ch)
		chunk := int64(4 << 20)
		if v.cluster > chunk {
			chunk = v.cluster
		}
		chunk -= chunk % v.cluster
		for _, r := range v.runs {
			for o := int64(0); o < r.len*v.cluster; o += chunk {
				at := r.vcn*v.cluster + o
				if at >= v.size || c.Err() != nil {
					break
				}
				var buf []byte
				select {
				case buf = <-free:
				default:
					buf = make([]byte, chunk)
				}
				buf = buf[:min(chunk, r.len*v.cluster-o)]
				n, err := v.r.ReadAt(buf, r.lcn*v.cluster+o)
				if err != nil && n < len(buf) && !(err == io.EOF && int64(n) >= v.size-at) {
					select {
					case ch <- block{err: err}:
					case <-c.Done():
					}
					return
				}
				select {
				case ch <- block{buf: buf, first: at / v.record}:
				case <-c.Done():
					return
				}
			}
		}
	}()
	var did int64
	for b := range ch {
		if b.err != nil {
			return nil, b.err
		}
		for o := int64(0); o+v.record <= int64(len(b.buf)); o += v.record {
			v.one(uint32(b.first+o/v.record), b.buf[o:o+v.record], dir, parts)
		}
		did += int64(len(b.buf))
		step(did, v.size)
		select {
		case free <- b.buf[:cap(b.buf)]:
		default:
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	for _, p := range parts {
		if p.named && p.visible {
			d := dir(p.parent)
			d.bytes += p.bytes
			d.count++
		}
	}
	return dirs, nil
}

func (v *mftVolume) one(n uint32, rec []byte, dir func(uint32) *mftDir, parts map[uint32]*mftPart) {
	if len(rec) < 0x30 || string(rec[:4]) != "FILE" {
		return
	}
	flags := binary.LittleEndian.Uint16(rec[0x16:])
	if flags&1 == 0 || !fixup(rec) { // deleted or broken
		return
	}
	base := uint32(binary.LittleEndian.Uint64(rec[0x20:]) & 0xffffffff)
	self := n
	if base != 0 {
		self = base
	}
	isDir := flags&2 != 0
	var name []byte
	var parent uint32
	var bytes int64
	named, sized, spread := false, false, false
	eachAttr(rec, func(t uint32, a []byte) {
		switch t {
		case 0x20:
			spread = true
		case 0x30:
			c := resident(a)
			if len(c) < 0x44 || c[0x41] == 2 || named { // the short DOS name; further names are hard links
				return
			}
			if l := int(c[0x40]) * 2; 0x42+l <= len(c) {
				parent, name, named = uint32(binary.LittleEndian.Uint64(c)&0xffffffff), c[0x42:0x42+l], true
			}
		case 0x80:
			if a[8] == 0 {
				if a[9] == 0 {
					bytes += int64(binary.LittleEndian.Uint32(a[0x10:]))
					sized = true
				}
				return
			}
			if binary.LittleEndian.Uint64(a[0x10:]) != 0 { // a later piece of the same stream
				return
			}
			real, alloc := int64(binary.LittleEndian.Uint64(a[0x30:])), int64(binary.LittleEndian.Uint64(a[0x28:]))
			packed := binary.LittleEndian.Uint16(a[0x0c:])&0x80ff != 0 && len(a) >= 0x48
			if packed {
				alloc = int64(binary.LittleEndian.Uint64(a[0x40:]))
			}
			if a[9] == 0 {
				if packed {
					real = min(real, alloc)
				}
				bytes += real
				sized = true
			} else { // a second stream, for instance the packed form of a Windows file
				bytes += min(real, alloc)
			}
		}
	})
	if n < 24 && n != 5 && base == 0 { // the drive's own bookkeeping
		return
	}
	if isDir && base == 0 {
		d := dir(n)
		if named {
			d.parent, d.name, d.ok = parent, text16(name), true
		}
		return
	}
	if base == 0 && !spread {
		if named {
			d := dir(parent)
			d.bytes += bytes
			d.count++
		}
		return
	}
	if isDir {
		return
	}
	p := parts[self]
	if p == nil {
		p = &mftPart{}
		parts[self] = p
	}
	if base == 0 {
		p.visible = true
	}
	if named && !p.named {
		p.parent, p.named = parent, true
	}
	if sized || bytes > 0 {
		p.bytes += bytes
		p.sized = true
	}
}

func text16(b []byte) string {
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// treeOf puts the paths together.
func treeOf(root string, dirs map[uint32]*mftDir) *tree {
	t := &tree{root: root, dirs: make(map[string]*dirTotal, len(dirs))}
	sep := string(filepath.Separator)
	paths := map[uint32]string{5: root}
	var path func(n uint32, depth int) string
	path = func(n uint32, depth int) string {
		if p, ok := paths[n]; ok {
			return p
		}
		d := dirs[n]
		if d == nil || !d.ok || depth > 512 {
			paths[n] = ""
			return ""
		}
		up := path(d.parent, depth+1)
		p := ""
		if up != "" {
			p = up + d.name
			if !strings.HasSuffix(up, sep) {
				p = up + sep + d.name
			}
		}
		paths[n] = p
		return p
	}
	for n, d := range dirs {
		if p := path(n, 0); p != "" {
			t.dirs[key(p)] = &dirTotal{bytes: d.bytes, count: d.count}
		}
	}
	t.total()
	return t
}
