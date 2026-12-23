package engine

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"
)

// Holder is a program that keeps a file or a folder open, which is why Windows lets nobody delete or move it.
type Holder struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Count   int    `json:"count"`
	Service bool   `json:"service,omitempty"` // works in the background without a window
	System  bool   `json:"system,omitempty"`  // Windows itself, better left alone
}

// Held is the answer to the question who holds something.
type Held struct {
	Path    string   `json:"path"`
	Holders []Holder `json:"holders"`
}

// holders asks Windows who uses the file, or anything in the folder.
func (e *Engine) holders(path string) (Held, error) {
	if !exists(path) {
		return Held{}, errors.New("there is no such file")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	files, dirs := []string{path}, []string{}
	if isDir(path) {
		const most = 4000
		files, dirs = nil, []string{path}
		c, enough := context.WithCancel(ctx)
		found := make(chan entry, 256)
		go func() {
			walk(c, []string{path}, 4, func(x entry) bool {
				select {
				case found <- x:
				case <-c.Done():
				}
				return !x.link
			}, nil)
			close(found)
		}()
		for x := range found {
			if x.dir {
				dirs = append(dirs, x.path)
			} else {
				files = append(files, x.path)
			}
			if len(files)+len(dirs) > most {
				break
			}
		}
		enough()
	}
	l, parts, err := heldBySomebody(files, dirs)
	if err != nil {
		return Held{}, err
	}
	slices.SortFunc(l, func(a, b Holder) int {
		return cmp.Or(compareBool(a.System, b.System), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	e.mu.Lock()
	if e.procs == nil {
		e.procs = map[string][]uint32{}
	}
	for id, p := range parts {
		e.procs[id] = p
	}
	e.mu.Unlock()
	if l == nil {
		l = []Holder{}
	}
	return Held{path, l}, nil
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}
