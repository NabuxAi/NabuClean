package engine

import (
	"context"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// App is an installed program.
type App struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Version   string `json:"version"`
	Bytes     int64  `json:"bytes"`
	Installed int64  `json:"installed"`
	Icon      string `json:"icon,omitempty"`
	Path      string `json:"path,omitempty"`
}

// Update is a newer version of an installed program.
type Update struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Current   string `json:"current"`
	Available string `json:"available"`
	Selected  bool   `json:"selected"`
	Icon      string `json:"icon,omitempty"`
}

// Apps is the result of looking at the programs.
type Apps struct {
	Apps    []App    `json:"apps"`
	Updates []Update `json:"updates"`
	Unknown bool     `json:"unknown,omitempty"` // Windows did not tell in time what is new
}

type program struct {
	App
	command  string // the program's own uninstaller
	picture  string
	location string
	sign     string // the name a Mac knows it by, such as com.apple.Safari
}

func (e *Engine) scanApps(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	end := lap("apps list")
	list := programs()
	end()
	res := Apps{Apps: []App{}, Updates: []Update{}}
	limit, patience := 25*time.Second, 2*time.Minute
	if a.Quick {
		limit, patience = 6*time.Second, time.Minute
	}
	var wg sync.WaitGroup
	wg.Add(1)
	updated := make(chan []Update, 1)
	go func() {
		defer wg.Done()
		defer lap("apps updates")()
		c, cancel := context.WithTimeout(ctx, patience)
		defer cancel()
		l, err := findUpdates(c)
		if err != nil && ctx.Err() == nil {
			e.Note("updates: " + err.Error())
			res.Unknown = true
		}
		updated <- l
	}()
	measure, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	gate := make(chan struct{}, 4)
	var mu sync.Mutex
	done := 0
	end = lap("apps sizes and icons")
	var all sync.WaitGroup
	for i := range list {
		if gate <- struct{}{}; ctx.Err() != nil {
			break
		}
		all.Add(1)
		go func() {
			defer func() { <-gate; all.Done() }()
			p := &list[i]
			p.Icon = iconOf(p.picture)
			if p.Bytes == 0 && ownFolder(p.location) && measure.Err() == nil {
				b, _ := treeSize(measure, p.location)
				p.Bytes = b
			}
			mu.Lock()
			done++
			r.at(0.7 * float64(done) / float64(len(list)))
			mu.Unlock()
			r.path.Store(p.Name)
		}()
	}
	all.Wait()
	end()
	wg.Wait()
	if ctx.Err() != nil {
		return nil, nil
	}
	res.Updates = append(res.Updates, <-updated...)
	by := map[string]program{}
	for _, p := range list {
		by[p.ID] = p
		res.Apps = append(res.Apps, p.App)
	}
	for i := range res.Updates {
		u := &res.Updates[i]
		for _, p := range list {
			if p.Icon != "" && (p.Name == u.Name || strings.HasPrefix(p.Name, strings.TrimSuffix(u.Name, "…"))) {
				u.Icon = p.Icon
				break
			}
		}
	}
	sort.SliceStable(res.Apps, func(i, k int) bool { return res.Apps[i].Bytes > res.Apps[k].Bytes })
	e.keep(ctx, func() { e.programs = by })
	return res, nil
}

// ownFolder: the folder belongs to one program alone, so its size says something about the program.
func ownFolder(p string) bool {
	if p == "" || !filepath.IsAbs(p) || strings.HasPrefix(p, `\\`) || !isDir(p) {
		return false
	}
	p = filepath.Clean(p)
	if filepath.Dir(p) == p || protected(p) {
		return false
	}
	return filepath.Dir(filepath.Dir(p)) != filepath.Dir(p) || !within(p, env("ProgramFiles"))
}

func (e *Engine) runApps(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	done := []string{}
	for i, id := range a.Items {
		if ctx.Err() != nil {
			break
		}
		r.begin(id)
		r.path.Store(id)
		stop := creep(ctx, r, 35*time.Second)
		err := installUpdate(ctx, id)
		stop()
		if err == nil {
			done = append(done, id)
			r.count.Add(1)
		} else {
			e.Note("update " + id + ": " + err.Error())
		}
		r.end(id, err)
		r.at(float64(i+1) / float64(len(a.Items)))
	}
	return r.outcome(done), nil
}

func (e *Engine) uninstall(id string) error {
	e.mu.Lock()
	p, ok := e.programs[id]
	e.mu.Unlock()
	if !ok || p.command == "" {
		return errors.New("this app brings no uninstaller")
	}
	return startUninstaller(p.command)
}

// parseWinget reads the table that winget prints for a person.
func parseWinget(out string) []Update {
	var res []Update
	var cols []int
	prev := ""
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r ")
		if i := strings.LastIndexByte(line, '\r'); i >= 0 { // a little wheel turned here before
			line = line[i+1:]
		}
		if len(line) > 20 && strings.Trim(line, "-") == "" {
			cols = columns(prev)
			prev = ""
			continue
		}
		if len(cols) >= 4 {
			c := cells(line)
			if strings.TrimSpace(line) == "" || len(c) < cols[3] {
				if strings.TrimSpace(line) != "" {
					prev = line
				}
				cols = nil
				continue
			}
			part := func(i int) string {
				end := len(c)
				if i+1 < len(cols) {
					end = min(end, cols[i+1])
				}
				if cols[i] >= end {
					return ""
				}
				return strings.TrimSpace(strings.ReplaceAll(string(c[cols[i]:end]), "\x00", ""))
			}
			u := Update{Name: part(0), ID: part(1), Current: part(2), Available: part(3), Selected: true}
			if u.ID == "" || u.Available == "" || strings.ContainsAny(u.ID, " \t") || seen[u.ID] || !strings.ContainsAny(u.Available, "0123456789") {
				continue
			}
			seen[u.ID] = true
			res = append(res, u)
			continue
		}
		if strings.TrimSpace(line) != "" {
			prev = line
		}
	}
	return res
}

func columns(head string) []int {
	var out []int
	c := cells(head)
	for i, r := range c {
		if r != ' ' && r != 0 && (i == 0 || c[i-1] == ' ') {
			out = append(out, i)
		}
	}
	return out
}

// cells spreads a line over the places it takes on a screen: some letters are two places wide.
func cells(s string) []rune {
	var out []rune
	for _, r := range s {
		out = append(out, r)
		if r >= 0x1100 && (r <= 0x115f || r >= 0x2e80 && r <= 0xa4cf || r >= 0xac00 && r <= 0xd7a3 || r >= 0xf900 && r <= 0xfaff || r >= 0xfe30 && r <= 0xfe6f || r >= 0xff00 && r <= 0xff60 || r >= 0x1f300 && r <= 0x1faff) {
			out = append(out, 0)
		}
	}
	return out
}

func versionLess(a, b string) bool {
	split := func(s string) []string {
		return strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '-' || r == '_' || r == '+' })
	}
	x, y := split(a), split(b)
	for i := 0; i < len(x) && i < len(y); i++ {
		p, q := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
		if len(p) != len(q) {
			return len(p) < len(q)
		}
		if p != q {
			return p < q
		}
	}
	return len(x) < len(y)
}
