package engine

import (
	"context"
	"errors"
	"strings"
	"time"
)

var errUnknown = errors.New("unknown item")

// Task is one piece of upkeep.
type Task struct {
	ID          string `json:"id"`
	Recommended bool   `json:"recommended,omitempty"`
	Admin       bool   `json:"admin,omitempty"`
	Locked      bool   `json:"locked,omitempty"`
	Last        int64  `json:"last,omitempty"`
}

// Startup is a program that opens by itself with Windows.
type Startup struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	Enabled   bool   `json:"enabled"`
	Command   string `json:"command"`
	Icon      string `json:"icon,omitempty"`
	Path      string `json:"path,omitempty"`
	Locked    bool   `json:"locked,omitempty"`
	Missing   bool   `json:"missing,omitempty"`
}

// Process is an app that runs now, with all its parts together.
type Process struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Bytes  int64   `json:"bytes"`
	CPU    float64 `json:"cpu"`
	Count  int     `json:"count"`
	Icon   string  `json:"icon,omitempty"`
	Path   string  `json:"path,omitempty"`
	System bool    `json:"system,omitempty"`
}

// Performance is the result of looking at how the PC runs.
type Performance struct {
	Recommended []string  `json:"recommended"`
	Tasks       []Task    `json:"tasks"`
	Startup     []Startup `json:"startup"`
	Processes   []Process `json:"processes"`
	Uptime      int64     `json:"uptime"`
	Memory      memory    `json:"memory"`
}

// chore is one upkeep task. weekly ones are recommended again after seven days.
type chore struct {
	id            string
	admin, weekly bool
}

var windowsUpkeep = []chore{{"sigs", false, true}, {"trim", true, true}, {"dns", false, true}, {"icons", false, false}, {"store", false, false}, {"component", true, false}, {"explorer", false, false}, {"sfc", true, false}}

func (e *Engine) scanPerformance(ctx context.Context, r *reporter, _ jobArgs) (any, error) {
	p := Performance{Recommended: []string{}, Tasks: []Task{}, Startup: []Startup{}, Processes: []Process{}}
	r.path.Store("Run")
	end := lap("startup")
	list := startupEntries(ctx, r)
	end()
	e.mu.Lock()
	e.startup = map[string]startupEntry{}
	for _, s := range list {
		e.startup[s.ID] = s
		p.Startup = append(p.Startup, s.Startup)
	}
	ran := map[string]int64{}
	for k, v := range e.tasksRun {
		ran[k] = v
	}
	e.mu.Unlock()
	r.at(0.4)
	if ctx.Err() != nil {
		return nil, nil
	}
	var parts map[string][]uint32
	end = lap("processes")
	p.Processes, parts = processes(ctx, r)
	end()
	e.mu.Lock()
	e.procs = parts
	e.mu.Unlock()
	r.at(0.9)
	ssd := false
	for _, d := range drives() {
		ssd = ssd || (d.Kind == "SSD" && d.fs == "NTFS")
	}
	for _, u := range upkeep {
		if (u.id == "trim" && !ssd) || !taskFits(u.id) {
			continue
		}
		t := Task{ID: u.id, Admin: u.admin, Locked: u.admin && !elevated(), Last: ran[u.id]}
		t.Recommended = u.weekly && clock().Unix()-t.Last > 7*24*3600
		if t.Recommended && !t.Locked {
			p.Recommended = append(p.Recommended, u.id)
		}
		p.Tasks = append(p.Tasks, t)
	}
	p.Uptime, p.Memory = uptime(), memoryNow()
	return p, nil
}

func (e *Engine) runPerformance(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	done := []string{}
	for i, id := range a.Items {
		if ctx.Err() != nil {
			break
		}
		r.begin(id)
		err := e.task(ctx, r, id)
		if err == nil {
			done = append(done, id)
			r.count.Add(1)
		} else {
			e.Note("task " + id + ": " + err.Error())
		}
		r.end(id, err)
		r.at(float64(i+1) / float64(len(a.Items)))
	}
	return r.outcome(done), nil
}

func (e *Engine) task(ctx context.Context, r *reporter, id string) error {
	ok := false
	for _, u := range upkeep {
		if u.id == id {
			ok = true
			if u.admin && !elevated() {
				return errors.New("needs administrator rights")
			}
		}
	}
	if !ok {
		return errUnknown
	}
	if err := runTask(ctx, r, id); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tasksRun[id] = clock().Unix()
	_ = e.save("tasks.json", e.tasksRun)
	return nil
}

func (e *Engine) setStartup(id string, on bool) (any, error) {
	e.mu.Lock()
	s, ok := e.startup[id]
	e.mu.Unlock()
	if !ok {
		return nil, errUnknown
	}
	if s.Locked {
		return nil, errors.New("this entry needs administrator rights")
	}
	if err := s.turn(on); err != nil {
		return nil, err
	}
	s.Enabled = on
	e.mu.Lock()
	e.startup[id] = s
	e.mu.Unlock()
	return map[string]bool{"enabled": on}, nil
}

func (e *Engine) quit(id string) error {
	e.mu.Lock()
	pids := append([]uint32(nil), e.procs[id]...)
	e.mu.Unlock()
	if len(pids) == 0 {
		return errUnknown
	}
	return quitAll(id, pids)
}

// creep moves the progress of an item whose length nobody knows: fast at first, never quite at the end.
func creep(ctx context.Context, r *reporter, typical time.Duration) (stop func()) {
	c, cancel := context.WithCancel(ctx)
	start := time.Now()
	go func() {
		t := time.NewTicker(120 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-c.Done():
				return
			case <-t.C:
				x := float64(time.Since(start)) / float64(typical)
				r.part(0.95 * x / (0.6 + x))
			}
		}
	}()
	return cancel
}

// percentIn finds the last "12.3%" in what a Windows tool has printed.
func percentIn(s string) (float64, bool) {
	i := strings.LastIndexByte(s, '%')
	if i < 1 {
		return 0, false
	}
	j := i
	for j > 0 && (s[j-1] >= '0' && s[j-1] <= '9' || s[j-1] == '.' || s[j-1] == ',' || s[j-1] == ' ' && j == i) {
		j--
	}
	var v, f float64
	point := false
	seen := false
	for _, c := range strings.TrimSpace(s[j:i]) {
		switch {
		case c >= '0' && c <= '9':
			seen = true
			if point {
				f /= 10
				v += f * float64(c-'0')
			} else {
				v = v*10 + float64(c-'0')
			}
		default:
			point, f = true, 1
		}
	}
	if !seen || v > 100 {
		return 0, false
	}
	return v / 100, true
}
