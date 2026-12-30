package engine

import (
	"context"
	"sync"
	"time"
)

// Check is one guard of the PC.
type Check struct {
	ID    string `json:"id"`
	State string `json:"state"` // ok, warn, bad, unknown
	Value int64  `json:"value,omitempty"`
	Text  string `json:"text,omitempty"`
	URI   string `json:"uri,omitempty"`
}

// Disk is one physical drive.
type Disk struct {
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Size    int64    `json:"size"`
	Letters []string `json:"letters"`
	State   string   `json:"state"`
	Errors  int64    `json:"errors"`
	number  int
}

// Threat is something Windows Security has found.
type Threat struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Active bool   `json:"active"`
	Time   int64  `json:"time"`
}

// Recent counts the links to files opened lately.
type Recent struct {
	Count int64 `json:"count"`
	Bytes int64 `json:"bytes"`
}

// Protection is the result of the security check.
type Protection struct {
	Warnings  int      `json:"warnings"`
	LastQuick int64    `json:"lastQuick"`
	Threats   []Threat `json:"threats"`
	Checks    []Check  `json:"checks"`
	Disks     []Disk   `json:"disks"`
	Recent    Recent   `json:"recent"`
}

func (e *Engine) scanProtection(ctx context.Context, r *reporter, _ jobArgs) (any, error) {
	res := Protection{Threats: []Threat{}, Checks: []Check{}, Disks: []Disk{}}
	parts := guards()
	var mu sync.Mutex
	var wg sync.WaitGroup
	done := 0
	for _, p := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p.look(&res, &mu)
			mu.Lock()
			done++
			r.at(float64(done) / float64(len(parts)))
			mu.Unlock()
			r.path.Store(p.name)
		}()
	}
	all := make(chan struct{})
	go func() { wg.Wait(); close(all) }()
	select {
	case <-all:
	case <-ctx.Done():
		return nil, nil
	case <-time.After(25 * time.Second):
	}
	mu.Lock()
	defer mu.Unlock()
	by := map[string]Check{}
	for _, c := range res.Checks {
		by[c.ID] = c
	}
	out := res
	out.Checks = []Check{}
	for _, id := range checkOrder {
		c, ok := by[id]
		if !ok {
			c = Check{ID: id, State: "unknown"}
		}
		if c.State == "warn" || c.State == "bad" {
			out.Warnings++
		}
		out.Checks = append(out.Checks, c)
	}
	for _, d := range out.Disks {
		if d.State != "ok" {
			out.Warnings++
		}
	}
	out.Disks = append([]Disk{}, out.Disks...)
	out.Threats = append([]Threat{}, out.Threats...)
	return out, nil
}

// The checks in the order they are shown.
var windowsChecks = []string{"antivirus", "signatures", "threats", "firewall", "uac", "smartscreen", "updates", "reboot", "space"}

// guard is one part of the check. Parts run side by side, a slow one holds nobody up.
type guard struct {
	name string
	look func(*Protection, *sync.Mutex)
}

func (e *Engine) runProtection(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	threats := 0
	done := []string{}
	for i, id := range a.Items {
		if ctx.Err() != nil {
			break
		}
		r.begin(id)
		var err error
		switch id {
		case "sigs":
			err = e.task(ctx, r, "sigs")
		case "quick":
			threats, err = quickScan(ctx, r)
		case "threats":
			err = removeThreats(ctx)
		case "recent":
			err = e.clearRecent(ctx, r)
		default:
			err = errUnknown
		}
		if err == nil {
			done = append(done, id)
			if id != "recent" {
				r.count.Add(1)
			}
		}
		r.end(id, err)
		r.at(float64(i+1) / float64(len(a.Items)))
	}
	o := r.outcome(done)
	o.Threats = threats
	return o, nil
}

func (e *Engine) clearRecent(ctx context.Context, r *reporter) error {
	for _, x := range recentLinks() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if remove(x.path) == nil {
			r.count.Add(1)
			r.bytes.Add(x.size)
		}
	}
	return nil
}
