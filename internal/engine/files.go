package engine

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// within reports whether path is dir itself or lies below it.
func within(path, dir string) bool {
	path, dir = filepath.Clean(path), filepath.Clean(dir)
	if samePath(path, dir) {
		return true
	}
	if !strings.HasSuffix(dir, string(filepath.Separator)) {
		dir += string(filepath.Separator)
	}
	return len(path) > len(dir) && samePath(path[:len(dir)], dir)
}

// entry is one file or folder found on disk.
type entry struct {
	path  string
	name  string
	size  int64 // space on the drive for sparse, compressed and online-only files
	full  int64 // its length, however little room it takes
	mtime time.Time
	dir   bool
	link  bool // a link or mount point: never followed
	cloud bool // online only
	sys   bool // hidden system file
	pin   bool // the user wants this cloud file on this PC
	id    uint64
	born  time.Time // when it came to this drive; zero when unknown
}

// fresh is the younger of "written" and "came here": an unpacked file often carries an old date.
func (e entry) fresh() time.Time {
	if e.born.After(e.mtime) {
		return e.born
	}
	return e.mtime
}

// clock is changed by the tests only.
var clock = time.Now

// walk visits everything below the roots with several workers. visit is called for every entry (from many
// goroutines); for a folder it says whether to go inside. Links are reported but never entered, and neither are
// folders whose content is only online.
func walk(ctx context.Context, roots []string, workers int, visit func(entry) bool, denied func(string)) {
	walkDirs(ctx, roots, workers, func(dir string, list []entry, err error) []string {
		if err != nil {
			if denied != nil {
				denied(dir)
			}
			return nil
		}
		var more []string
		for _, x := range list {
			if visit(x) && x.dir && !x.link && !x.cloud {
				more = append(more, x.path)
			}
		}
		return more
	})
}

// walkDirs calls each once for every folder and goes on with the folders it returns.
func walkDirs(ctx context.Context, roots []string, workers int, each func(dir string, list []entry, err error) []string) {
	if workers < 1 {
		workers = 1
	}
	var (
		mu    sync.Mutex
		cond  = sync.NewCond(&mu)
		stack = append([]string(nil), roots...)
		busy  int
		wg    sync.WaitGroup
	)
	stop := context.AfterFunc(ctx, func() { mu.Lock(); cond.Broadcast(); mu.Unlock() })
	defer stop()
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			defer mu.Unlock()
			for {
				for len(stack) == 0 && busy > 0 && ctx.Err() == nil {
					cond.Wait()
				}
				if ctx.Err() != nil || len(stack) == 0 {
					cond.Broadcast()
					return
				}
				dir := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				busy++
				mu.Unlock()
				list, err := readDir(dir)
				more := each(dir, list, err)
				mu.Lock()
				busy--
				stack = append(stack, more...)
				if len(more) > 0 || busy == 0 {
					cond.Broadcast()
				}
			}
		}()
	}
	wg.Wait()
}

var errLink = errors.New("a link, not a folder")

// rootOK says whether a folder on the cleaning list may be emptied. One that leads elsewhere by a link is fine, people
// move caches to another drive that way, but not when it leads into Windows, into programs or to someone's own files.
func rootOK(dir string) bool {
	real := realPath(dir)
	if real == "" || samePath(real, filepath.Clean(dir)) {
		return real != ""
	}
	areas := userFolders()
	for _, k := range []string{"SystemRoot", "ProgramFiles", "ProgramFiles(x86)", "ProgramW6432", "ProgramData"} {
		if v := env(k); v != "" {
			areas = append(areas, v)
		}
	}
	for _, a := range areas {
		if within(real, a) && !within(dir, a) {
			return false
		}
	}
	return within(dir, env("SystemRoot")) || !protected(real)
}

// wipe deletes files for good and then the folders that became empty. It never leaves root and never follows links;
// follow is for a root from the cleaning list, which may be a link itself. Every folder is held while it is emptied,
// so that no other program can exchange it for a link in the meantime.
func wipe(ctx context.Context, root string, self, follow bool, keep func(entry) bool, gone func(entry), skipped func(string)) {
	if follow && !rootOK(root) {
		skipped(root)
		return
	}
	var clear func(dir string, follow bool) bool
	clear = func(dir string, follow bool) bool {
		release, err := holdDir(dir, follow)
		if err != nil {
			skipped(dir)
			return false
		}
		defer release()
		list, err := readDir(dir)
		if err != nil {
			skipped(dir)
			return false
		}
		empty := true
		for _, x := range list {
			if ctx.Err() != nil {
				return false
			}
			if keep != nil && keep(x) {
				empty = false
				continue
			}
			if x.dir && !x.link {
				if clear(x.path, false) {
					if err := remove(x.path); err != nil {
						empty = false
					}
				} else {
					empty = false
				}
				continue
			}
			if err := remove(x.path); err != nil {
				if !errors.Is(err, fs.ErrNotExist) {
					empty = false
					skipped(x.path)
				}
				continue
			}
			gone(x)
		}
		return empty
	}
	if clear(root, follow) && self && ctx.Err() == nil {
		_ = remove(root)
	}
}

func remove(p string) error { return os.Remove(p) }

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }
func isDir(p string) bool  { in, err := os.Stat(p); return err == nil && in.IsDir() }
