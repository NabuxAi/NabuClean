//go:build !windows && !(darwin && mac)

package engine

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
)

func readDir(dir string) ([]entry, error) {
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

func holdDir(dir string, follow bool) (release func(), err error) {
	in, err := os.Lstat(dir)
	if err == nil && follow {
		in, err = os.Stat(dir)
	}
	if err == nil && !in.IsDir() {
		err = errLink
	}
	return func() {}, err
}

func realPath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return ""
	}
	return r
}

func toEntry(path string, in fs.FileInfo) entry {
	e := entry{path: path, name: in.Name(), size: in.Size(), full: in.Size(), mtime: in.ModTime(), dir: in.IsDir(), link: in.Mode()&fs.ModeSymlink != 0}
	if st, ok := in.Sys().(*syscall.Stat_t); ok {
		e.id = st.Ino
	}
	if e.dir || !in.Mode().IsRegular() {
		e.size, e.full = 0, 0
	}
	return e
}
