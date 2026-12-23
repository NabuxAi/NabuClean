package engine

import (
	"context"
	"io"

	"golang.org/x/sys/windows"
)

type volume struct{ h windows.Handle }

func (v volume) ReadAt(p []byte, off int64) (int, error) {
	done := 0
	for done < len(p) {
		var n uint32
		at := off + int64(done)
		o := windows.Overlapped{Offset: uint32(at), OffsetHigh: uint32(at >> 32)}
		err := windows.ReadFile(v.h, p[done:min(len(p), done+(1<<20))], &n, &o)
		done += int(n)
		if err == windows.ERROR_HANDLE_EOF || (err == nil && n == 0) {
			return done, io.EOF
		}
		if err != nil {
			return done, err
		}
	}
	return done, nil
}

func usedSpace(root string) int64 {
	for _, d := range drives() {
		if samePath(d.ID, root) {
			return d.Total - d.Free
		}
	}
	return 0
}

// fastTree reads the table of contents of an NTFS drive. Windows allows that only with administrator rights.
func fastTree(ctx context.Context, r *reporter, root string) (*tree, error) {
	if len(root) != 3 || !elevated() {
		return nil, errSlowWay
	}
	ntfs := false
	for _, d := range drives() {
		ntfs = ntfs || (samePath(d.ID, root) && d.fs == "NTFS")
	}
	if !ntfs {
		return nil, errSlowWay
	}
	h, err := windows.CreateFile(u16(`\\.\`+root[:2]), windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	v, err := openMFT(volume{h})
	if err != nil {
		return nil, err
	}
	r.path.Store(root)
	dirs, err := v.folders(ctx, func(done, total int64) { r.at(0.95 * float64(done) / float64(total)) })
	if err != nil {
		return nil, err
	}
	t := treeOf(root, dirs)
	if d := t.dirs[key(root)]; d != nil {
		r.bytes.Add(d.bytes)
		r.count.Add(d.count)
	}
	return t, nil
}
