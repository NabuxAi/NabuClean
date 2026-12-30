package engine

import (
	"path/filepath"
	"strings"
	"time"
)

// Settings are the few things the user can change.
type Settings struct {
	Lang    string   `json:"lang,omitempty"`
	Opaque  bool     `json:"opaque,omitempty"`
	Mute    bool     `json:"mute,omitempty"`
	Roots   []string `json:"roots,omitempty"`   // extra folders for Extra Files
	Exclude []string `json:"exclude,omitempty"` // folders that are never touched

	Stats    *bool `json:"stats,omitempty"`    // may tell what kind of PC this is; nil: not asked yet
	NoUpdate bool  `json:"noUpdate,omitempty"` // new versions only when asked for

	SortWay string `json:"sortWay,omitempty"` // ai: names of files may go to our server; kind: by type, without internet
	Ask     bool   `json:"ask,omitempty"`     // questions to the assistant may go to our server
}

func (s *Settings) tidy() {
	clean := func(l []string) []string {
		var out []string
		for _, p := range l {
			if p = strings.TrimSpace(p); p == "" || !filepath.IsAbs(p) {
				continue
			}
			p = filepath.Clean(p)
			dup := false
			for _, q := range out {
				dup = dup || samePath(p, q)
			}
			if !dup {
				out = append(out, p)
			}
		}
		return out
	}
	s.Roots, s.Exclude = clean(s.Roots), clean(s.Exclude)
	if s.Lang != "en" && s.Lang != "fa" {
		s.Lang = ""
	}
	if s.SortWay != "ai" && s.SortWay != "kind" {
		s.SortWay = ""
	}
}

// Entry is one line of the history.
type Entry struct {
	ID     int64  `json:"id"`
	Module string `json:"module"`
	Bytes  int64  `json:"bytes"`
	Count  int64  `json:"count"`
	Time   int64  `json:"time"`
	Undo   string `json:"undo,omitempty"`   // can be put back
	Undone bool   `json:"undone,omitempty"` // has been put back
}

// Activity is the page of the same name.
type Activity struct {
	Total   int64   `json:"total"`
	Month   int64   `json:"month"`
	Entries []Entry `json:"entries"`
}

func (e *Engine) activity() Activity {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := Activity{Entries: []Entry{}}
	now := time.Now()
	for i := len(e.log) - 1; i >= 0; i-- {
		x := e.log[i]
		if !x.Undone {
			a.Total += x.Bytes
			if t := time.Unix(x.Time, 0); t.Year() == now.Year() && t.Month() == now.Month() {
				a.Month += x.Bytes
			}
		}
		if x.Undo != "" && !exists(e.journalFile(x.Undo)) {
			x.Undo = ""
		}
		if len(a.Entries) < 300 {
			a.Entries = append(a.Entries, x)
		}
	}
	return a
}

func (e *Engine) record(module string, o *Outcome) {
	if o.Count == 0 && o.Bytes == 0 {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now()
	e.log = append(e.log, Entry{ID: now.UnixNano() / 1e6, Module: module, Bytes: o.Bytes, Count: o.Count, Time: now.Unix(), Undo: o.Undo})
	if len(e.log) > 5000 {
		e.log = e.log[len(e.log)-5000:]
	}
	_ = e.save("activity.json", e.log)
}

// undone marks a line of the history: what it tells of has been put back.
func (e *Engine) undone(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range e.log {
		if e.log[i].Undo == id {
			e.log[i].Undo, e.log[i].Undone = "", true
		}
	}
	_ = e.save("activity.json", e.log)
}

func (e *Engine) excluded(path string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.settings.Exclude {
		if within(path, x) {
			return true
		}
	}
	return false
}

// touchesExcluded: the path lies in a folder that is never touched, or such a folder lies inside the path.
func (e *Engine) touchesExcluded(path string) bool {
	if e.excluded(path) {
		return true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, x := range e.settings.Exclude {
		if within(x, path) {
			return true
		}
	}
	return false
}
