//go:build darwin && mac

package engine

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Who has which file open. Windows guards open files by itself; on a Mac this list does it.

// everyFew remembers an answer for three seconds, for questions that come thousands of times in a row.
func everyFew[T any](ask func() T) func() T {
	var mu sync.Mutex
	var last T
	var when time.Time
	return func() T {
		mu.Lock()
		defer mu.Unlock()
		if when.IsZero() || time.Since(when) > 3*time.Second {
			last, when = ask(), time.Now()
		}
		return last
	}
}

type openList struct {
	paths []string            // sorted, small letters
	by    map[string][]uint32 // who
}

var openFiles = everyFew(func() openList {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-w", "-b", "-F", "pn")
	c.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8") // otherwise names in Persian come as codes
	out, err := c.StdoutPipe()
	l := openList{by: map[string][]uint32{}}
	if err != nil || c.Start() != nil {
		return l
	}
	me, pid := uint32(os.Getpid()), uint32(0)
	s := bufio.NewScanner(out)
	s.Buffer(make([]byte, 64<<10), 1<<20)
	for s.Scan() {
		t := s.Text()
		switch {
		case strings.HasPrefix(t, "p"):
			n, _ := strconv.ParseUint(t[1:], 10, 32)
			pid = uint32(n)
		case strings.HasPrefix(t, "n/") && pid != me:
			p := key(strings.TrimPrefix(t[1:], "/System/Volumes/Data"))
			if w := l.by[p]; len(w) == 0 || w[len(w)-1] != pid {
				l.by[p] = append(w, pid)
			}
		}
	}
	_ = c.Wait() // it also ends with an error when only some processes did not answer
	for p := range l.by {
		l.paths = append(l.paths, p)
	}
	sort.Strings(l.paths)
	return l
})

func heldOpen(p string) bool {
	l := openFiles()
	return len(l.paths) == 0 || len(l.by[key(p)]) > 0 // when nobody can tell, everything counts as open
}

// usedInside: a program has this file or something in this folder open, or stands in it.
func usedInside(dir string) bool {
	l := openFiles()
	if len(l.paths) == 0 || len(l.by[key(dir)]) > 0 {
		return true
	}
	below := key(filepath.Clean(dir)) + "/"
	i := sort.SearchStrings(l.paths, below)
	return i < len(l.paths) && strings.HasPrefix(l.paths[i], below)
}

func running(p string) bool { return heldOpen(p) }

// programsAlive lists the programs that run now. Files that node or python work with are told by usedInside.
var programsAlive = func() ([]string, bool) {
	var l []string
	for _, p := range processList() {
		l = append(l, p.path)
	}
	return l, len(l) > 0
}

func heldBy(err error) bool { return err == errOpen }

func heldBySomebody(files, dirs []string) ([]Holder, map[string][]uint32, error) {
	l := openFiles()
	if len(l.paths) == 0 {
		return nil, nil, os.ErrPermission
	}
	of := map[uint32]string{}
	for _, p := range processList() {
		of[p.pid] = p.path
	}
	var out []Holder
	parts := map[string][]uint32{}
	seen := map[uint32]bool{}
	for _, f := range append(files, dirs...) {
		for _, pid := range l.by[key(f)] {
			if seen[pid] || of[pid] == "" {
				continue
			}
			seen[pid] = true
			g := groupOf(of[pid])
			if len(parts[g.ID]) == 0 {
				out = append(out, Holder{ID: g.ID, Name: g.Name, Path: g.Path, Icon: g.Icon, System: g.System})
			}
			parts[g.ID] = append(parts[g.ID], pid)
		}
	}
	for i := range out {
		out[i].Count = len(parts[out[i].ID])
	}
	return out, parts, nil
}
