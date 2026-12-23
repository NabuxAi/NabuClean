package engine

import (
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	attrHidden     = 0x2
	attrSystem     = 0x4
	attrDir        = 0x10
	attrSparse     = 0x200
	attrReparse    = 0x400
	attrCompressed = 0x800
	attrOffline    = 0x1000
	attrRecallOpen = 0x40000
	attrPinned     = 0x80000
	attrUnpinned   = 0x100000
	attrRecallData = 0x400000

	tagSurrogate = 0x20000000 // symbolic links and mount points
)

// rawPath gives the form of a path that has no length limit.
func rawPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\\.\`) {
		return p
	}
	p = filepath.Clean(p)
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	if len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	return `\\?\` + p
}

var dirBuffers = sync.Pool{New: func() any { b := make([]uint64, 8192); return &b }}

// readDir lists a folder in as few calls as possible: names, sizes on the drive, times and file numbers come together.
func readDir(dir string) ([]entry, error) {
	name, err := windows.UTF16PtrFromString(rawPath(dir))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: dir, Err: err}
	}
	defer windows.CloseHandle(h)
	words := dirBuffers.Get().(*[]uint64)
	defer dirBuffers.Put(words)
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&(*words)[0])), len(*words)*8)
	base := dir
	if !strings.HasSuffix(base, `\`) {
		base += `\`
	}
	out := []entry{}
	for first := true; ; first = false {
		err := windows.GetFileInformationByHandleEx(h, windows.FileIdBothDirectoryInfo, &buf[0], uint32(len(buf)))
		if err != nil {
			if err == windows.ERROR_NO_MORE_FILES || (first && err == windows.ERROR_FILE_NOT_FOUND) {
				return out, nil
			}
			if first { // a file system that does not know this question
				return readDirPlain(dir)
			}
			return out, nil
		}
		for at := 0; ; {
			b := buf[at:]
			next := binary.LittleEndian.Uint32(b)
			n := int(binary.LittleEndian.Uint32(b[60:]))
			if 104+n > len(b) {
				return out, nil
			}
			u := make([]uint16, n/2)
			for i := range u {
				u[i] = binary.LittleEndian.Uint16(b[104+2*i:])
			}
			s := string(utf16.Decode(u))
			if s != "." && s != ".." {
				length := int64(binary.LittleEndian.Uint64(b[40:]))
				x := entry{path: base + s, name: s, size: length, full: length, id: binary.LittleEndian.Uint64(b[96:]),
					mtime: fileTime(binary.LittleEndian.Uint64(b[24:])), born: fileTime(binary.LittleEndian.Uint64(b[8:]))}
				x.attributes(binary.LittleEndian.Uint32(b[56:]), binary.LittleEndian.Uint32(b[64:]), int64(binary.LittleEndian.Uint64(b[48:])))
				out = append(out, x)
			}
			if next == 0 {
				break
			}
			at += int(next)
		}
	}
}

func fileTime(v uint64) time.Time {
	if v == 0 || v > 1<<62 {
		return time.Time{}
	}
	f := windows.Filetime{LowDateTime: uint32(v), HighDateTime: uint32(v >> 32)}
	return time.Unix(0, f.Nanoseconds())
}

func (x *entry) attributes(attr, tag uint32, onDisk int64) {
	x.dir = attr&attrDir != 0
	if attr&attrReparse != 0 && tag == 0 { // some drives do not name the kind in the list, then the entry itself has to
		tag = tagOf(x.path)
	}
	x.link = attr&attrReparse != 0 && leadsAway(tag)
	x.sys = attr&(attrHidden|attrSystem) == attrHidden|attrSystem
	x.pin = attr&attrPinned != 0
	if x.dir {
		x.size = 0
		x.cloud = attr&attrRecallOpen != 0
		return
	}
	x.cloud = attr&(attrRecallOpen|attrRecallData|attrOffline) != 0
	if x.link {
		x.size = 0
	} else if onDisk >= 0 && (x.cloud || attr&(attrSparse|attrCompressed) != 0) {
		x.size = min(x.size, onDisk)
	}
}

// leadsAway tells links and mount points from the harmless kinds, such as compressed or cloud files. What nobody can
// name counts as a link, because behind a link lie files that belong elsewhere.
func leadsAway(tag uint32) bool { return tag == 0 || tag&tagSurrogate != 0 }

func kindOf(h windows.Handle) (attr, tag uint32, err error) {
	var in [2]uint32
	err = windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&in[0])), 8)
	if err == windows.ERROR_INVALID_PARAMETER { // FAT drives have no links at all and do not know the question
		var i windows.ByHandleFileInformation
		if err = windows.GetFileInformationByHandle(h, &i); err == nil {
			return i.FileAttributes &^ attrReparse, 0, nil
		}
	}
	return in[0], in[1], err
}

func openPath(p string, access, share, flags uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(rawPath(p))
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|flags, 0)
}

func tagOf(p string) uint32 {
	h, err := openPath(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_FLAG_OPEN_REPARSE_POINT)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(h)
	_, tag, _ := kindOf(h)
	return tag
}

// holdDir keeps a folder in its place while it is emptied: until release nobody can rename it or put a link there. It
// refuses what is a link already, unless follow says that this one may lead elsewhere.
func holdDir(dir string, follow bool) (release func(), err error) {
	var flags uint32
	if !follow {
		flags = windows.FILE_FLAG_OPEN_REPARSE_POINT
	}
	h, err := openPath(dir, windows.FILE_LIST_DIRECTORY, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, flags)
	if err != nil {
		return nil, err
	}
	attr, tag, err := kindOf(h)
	if err == nil && (attr&attrDir == 0 || (attr&attrReparse != 0 && leadsAway(tag))) {
		err = errLink
	}
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}

// realPath is where a folder really lies once all links are followed; empty when it cannot be found out.
func realPath(p string) string {
	h, err := openPath(p, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 512)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil || n == 0 {
			return ""
		}
		if int(n) < len(buf) {
			break
		}
		buf = make([]uint16, n+1)
	}
	s := windows.UTF16ToString(buf)
	if t, ok := strings.CutPrefix(s, `\\?\UNC\`); ok {
		return `\\` + t
	}
	return strings.TrimPrefix(s, `\\?\`)
}

func readDirPlain(dir string) ([]entry, error) {
	list, err := os.ReadDir(dir)
	out := make([]entry, 0, len(list))
	for _, d := range list {
		if in, e2 := d.Info(); e2 == nil {
			out = append(out, toEntry(filepath.Join(dir, d.Name()), in))
		}
	}
	if len(out) > 0 {
		err = nil
	}
	return out, err
}

var procCompressedSize = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetCompressedFileSizeW")

func toEntry(path string, in fs.FileInfo) entry {
	x := entry{path: path, name: in.Name(), size: in.Size(), full: in.Size(), mtime: in.ModTime()}
	d, ok := in.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		x.dir = in.IsDir()
		return x
	}
	x.born = time.Unix(0, d.CreationTime.Nanoseconds())
	var tag uint32
	if d.FileAttributes&attrReparse != 0 && (in.Mode()&fs.ModeSymlink != 0 || (d.FileAttributes&attrDir != 0 && !in.IsDir())) {
		tag = tagSurrogate // anything else is asked for its kind below
	}
	onDisk := int64(-1)
	if d.FileAttributes&(attrSparse|attrCompressed|attrRecallData|attrRecallOpen|attrOffline) != 0 && d.FileAttributes&attrDir == 0 {
		if n, err := windows.UTF16PtrFromString(rawPath(path)); err == nil {
			var high uint32
			low, _, e2 := procCompressedSize.Call(uintptr(unsafe.Pointer(n)), uintptr(unsafe.Pointer(&high)))
			if uint32(low) != 0xffffffff || e2 == windows.ERROR_SUCCESS {
				onDisk = int64(high)<<32 | int64(uint32(low))
			}
		}
	}
	x.attributes(d.FileAttributes, tag, onDisk)
	return x
}
