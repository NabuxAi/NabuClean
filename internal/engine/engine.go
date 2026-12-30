// Package engine is everything NabuClean does to the computer. The window only shows what comes from here.
//
// Rules it lives by: numbers are measured, never invented; personal files only go to the Recycle Bin; caches are
// deleted for good, but only from places listed in rules.go; links are never followed; files in use are skipped.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

// Version is shown in the settings and decides what counts as newer.
var Version = "1.2.0"

// Event is what a running job tells the window.
type Event struct {
	Job      string   `json:"job"`
	Type     string   `json:"type"` // progress, done, error
	Pct      float64  `json:"pct"`
	Path     string   `json:"path,omitempty"`
	Bytes    int64    `json:"bytes,omitempty"`
	Count    int64    `json:"count,omitempty"`
	Item     string   `json:"item,omitempty"`
	ItemPct  float64  `json:"itemPct,omitempty"`
	Finished []string `json:"finished,omitempty"`
	Failed   []string `json:"failed,omitempty"`
	Stopped  bool     `json:"stopped,omitempty"`
	Error    string   `json:"error,omitempty"`
	Result   any      `json:"result,omitempty"`
}

// Outcome is the end of every cleaning job.
type Outcome struct {
	Bytes   int64    `json:"bytes"`
	Count   int64    `json:"count"`
	Items   []string `json:"items"`
	Failed  []string `json:"failed"`
	Skipped int64    `json:"skipped"`
	// Why has the reason of those that failed, for the ones the window can explain.
	Why     map[string]string `json:"why,omitempty"`
	Threats int               `json:"threats,omitempty"`
	Undo    string            `json:"undo,omitempty"` // the journal that can put everything back
}

// Engine keeps the running jobs and what the last scans found.
type Engine struct {
	Solid bool // the window has no see-through edges
	dir   string
	emit  func(Event)

	mu       sync.Mutex
	jobs     map[string]context.CancelFunc
	settings Settings
	log      []Entry
	junk     map[string]*rule
	clutter  *clutterIndex
	merge    *plan
	sorting  *sorting
	tree     *tree
	cloud    map[string]cloudFile
	startup  map[string]startupEntry
	programs map[string]program
	procs    map[string][]uint32
	names    []NameServer // as measured last
	hidden   map[string]Hidden

	squeezable map[string]Squeezable
	tasksRun   map[string]int64
	memo       memo
	latest     News

	looking sync.Mutex  // one look for a new version at a time
	live    atomic.Bool // the program may use the internet: it is a real window, not a test
}

// New opens the engine with its small data folder.
func New(dir string, emit func(Event)) *Engine {
	e := &Engine{dir: dir, emit: emit, jobs: map[string]context.CancelFunc{}, junk: map[string]*rule{}, tasksRun: map[string]int64{}}
	_ = os.MkdirAll(dir, 0o755)
	e.load("settings.json", &e.settings)
	e.load("activity.json", &e.log)
	e.load("tasks.json", &e.tasksRun)
	e.load("online.json", &e.memo)
	if e.tasksRun == nil {
		e.tasksRun = map[string]int64{}
	}
	return e
}

func (e *Engine) load(name string, v any) {
	if b, err := os.ReadFile(filepath.Join(e.dir, name)); err == nil {
		_ = json.Unmarshal(b, v)
	}
}

func (e *Engine) save(name string, v any) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(e.dir, name+".new")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(e.dir, name))
}

// Call answers one question from the window.
func (e *Engine) Call(method string, args json.RawMessage) (res any, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: %v", method, r)
			e.Note(fmt.Sprintf("panic in %s: %v\n%s", method, r, debug.Stack()))
		}
	}()
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	var a struct {
		Job, Kind, Module, Path, ID, URI string
		Enabled                          bool
		IDs                              []string
		Args                             json.RawMessage
	}
	if method != "SaveSettings" {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, err
		}
	}
	switch method {
	case "Info":
		return e.info(), nil
	case "Settings":
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.settings, nil
	case "SaveSettings":
		var s Settings
		if err := json.Unmarshal(args, &s); err != nil {
			return nil, err
		}
		s.tidy()
		e.mu.Lock()
		e.changed(e.settings.Stats, s.Stats)
		e.settings = s
		e.mu.Unlock()
		return s, e.save("settings.json", s)
	case "Facts":
		return e.facts(), nil
	case "News":
		return e.news(), nil
	case "LookForUpdate":
		go e.look(context.Background(), true)
		return struct{}{}, nil
	case "Start":
		return struct{}{}, e.start(a.Job, a.Kind, a.Module, a.Args)
	case "Stop":
		e.mu.Lock()
		if c := e.jobs[a.Job]; c != nil {
			c()
		}
		e.mu.Unlock()
		return struct{}{}, nil
	case "Activity":
		return e.activity(), nil
	case "Places":
		return e.places(), nil
	case "LensOpen":
		return e.lensOpen(a.Path)
	case "Reveal":
		return struct{}{}, reveal(a.Path)
	case "OpenSettings":
		return struct{}{}, openSettings(a.URI)
	case "Startup":
		return e.setStartup(a.ID, a.Enabled)
	case "Holders":
		return e.holders(a.Path)
	case "Menu":
		return e.setMenu(a.IDs, a.Enabled)
	case "Names":
		return e.setNames(context.Background(), a.ID)
	case "Switch":
		return e.setSwitches(a.IDs, a.Enabled)
	case "Quit":
		return struct{}{}, e.quit(a.ID)
	case "Explain":
		return e.explain(args)
	case "Ask":
		return e.ask(args)
	case "Uninstall":
		return struct{}{}, e.uninstall(a.ID)
	}
	return nil, errors.New("unknown method " + method)
}

func (e *Engine) start(id, kind, module string, args json.RawMessage) error {
	if id == "" {
		return errors.New("a job needs an id")
	}
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	var a jobArgs
	if err := json.Unmarshal(args, &a); err != nil {
		return err
	}
	f := e.job(kind, module)
	if f == nil {
		return fmt.Errorf("unknown job %s %s", kind, module)
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.jobs[id] = cancel
	e.mu.Unlock()
	go func() {
		r := newReporter(id, e.emit)
		var res any
		var err error
		func() {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("%s: %v", module, p)
					e.Note(fmt.Sprintf("panic in %s %s: %v\n%s", kind, module, p, debug.Stack()))
				}
			}()
			res, err = f(ctx, r, a)
		}()
		r.close()
		stopped := ctx.Err() != nil
		cancel()
		e.mu.Lock()
		delete(e.jobs, id)
		e.mu.Unlock()
		if out, ok := res.(*Outcome); ok && out != nil && kind == "run" {
			e.record(module, out)
		}
		switch {
		case stopped:
			e.emit(Event{Job: id, Type: "done", Stopped: true, Result: res})
		case err != nil:
			e.emit(Event{Job: id, Type: "error", Error: err.Error()})
		default:
			e.emit(Event{Job: id, Type: "done", Pct: 1, Result: res})
		}
	}()
	return nil
}

type jobArgs struct {
	Items  []string `json:"items"`
	Trash  []string `json:"trash"`
	Online []string `json:"online"`
	Roots  []string `json:"roots"`
	Path   string   `json:"path"`
	Bytes  int64    `json:"bytes"`
	Quick  bool     `json:"quick"`
	Name   string   `json:"name"`
	Way    string   `json:"way"`
	Wish   string   `json:"wish"`
	Lang   string   `json:"lang"`
	Groups []group  `json:"groups"`
}

type jobFunc func(context.Context, *reporter, jobArgs) (any, error)

func (e *Engine) job(kind, module string) jobFunc {
	return map[string]jobFunc{
		"scan cleanup": e.scanCleanup, "run cleanup": e.runCleanup,
		"scan protection": e.scanProtection, "run protection": e.runProtection,
		"scan performance": e.scanPerformance, "run performance": e.runPerformance,
		"scan apps": e.scanApps, "run apps": e.runApps,
		"scan clutter": e.scanClutter, "run clutter": e.runClutter,
		"scan lens": e.scanLens, "run lens": e.runLens,
		"scan cloud": e.scanCloud, "run cloud": e.runCloud,
		"scan merge": e.scanMerge, "run merge": e.runMerge,
		"scan sort": e.scanSort, "run sort": e.runSort,
		"scan windows": e.scanWindows, "run windows": e.runWindows,
		"back tidy": e.runBack,
	}[kind+" "+module]
}

// keep stores what a scan has found, unless it was stopped in the meantime: a stop holds the same lock.
func (e *Engine) keep(ctx context.Context, store func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() == nil {
		store()
	}
}

// StopAll ends every job, for closing the window.
func (e *Engine) StopAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, c := range e.jobs {
		c()
	}
}

// Note writes a line into the small log file, for finding faults later.
func (e *Engine) Note(s string) {
	f, err := os.OpenFile(filepath.Join(e.dir, "log.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), s)
}

// reporter gathers progress from many workers and passes it on about sixteen times a second.
type reporter struct {
	job     string
	emit    func(Event)
	bytes   atomic.Int64
	count   atomic.Int64
	skipped atomic.Int64
	pct     atomic.Uint64 // millionths
	path    atomic.Value
	mu      sync.Mutex
	item    string
	itemPct float64
	done    []string
	failed  []string
	why     map[string]string
	stop    chan struct{}
	ended   sync.WaitGroup
}

func newReporter(job string, emit func(Event)) *reporter {
	r := &reporter{job: job, emit: emit, stop: make(chan struct{})}
	r.path.Store("")
	r.ended.Add(1)
	go func() {
		defer r.ended.Done()
		t := time.NewTicker(60 * time.Millisecond)
		defer t.Stop()
		var last Event
		for {
			select {
			case <-r.stop:
				return
			case <-t.C:
				ev := r.event()
				if ev.Pct != last.Pct || ev.Path != last.Path || ev.Item != last.Item || ev.ItemPct != last.ItemPct || len(ev.Finished) != len(last.Finished) || len(ev.Failed) != len(last.Failed) {
					r.emit(ev)
					last = ev
				}
			}
		}
	}()
	return r
}

func (r *reporter) event() Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Event{Job: r.job, Type: "progress", Pct: float64(r.pct.Load()) / 1e6, Path: r.path.Load().(string), Bytes: r.bytes.Load(), Count: r.count.Load(),
		Item: r.item, ItemPct: r.itemPct, Finished: append([]string(nil), r.done...), Failed: append([]string(nil), r.failed...)}
}
func (r *reporter) close() { close(r.stop); r.ended.Wait() }

func (r *reporter) at(p float64) {
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	for {
		old := r.pct.Load()
		n := uint64(p * 1e6)
		if n <= old || r.pct.CompareAndSwap(old, n) {
			return
		}
	}
}

// laps remembers how long the parts of the scans took. The self-test puts the times into its report.
var laps struct {
	sync.Mutex
	m map[string]float64
}

func lap(name string) (end func()) {
	start := time.Now()
	return func() {
		laps.Lock()
		defer laps.Unlock()
		if laps.m == nil {
			laps.m = map[string]float64{}
		}
		laps.m[name] = float64(time.Since(start).Milliseconds()) / 1000
	}
}

// Laps gives the seconds every part took the last time.
func Laps() map[string]float64 {
	laps.Lock()
	defer laps.Unlock()
	return maps.Clone(laps.m)
}

func (r *reporter) on(path string) { r.path.Store(filepath.Base(path)) }
func (r *reporter) begin(item string) {
	r.mu.Lock()
	r.item, r.itemPct = item, 0
	r.mu.Unlock()
}
func (r *reporter) part(p float64) {
	r.mu.Lock()
	if p > r.itemPct {
		r.itemPct = min(1, p)
	}
	r.mu.Unlock()
}
func (r *reporter) end(item string, err error) {
	r.mu.Lock()
	if err != nil {
		r.failed = append(r.failed, item)
		if r.why == nil {
			r.why = map[string]string{}
		}
		r.why[item] = err.Error()
	}
	r.done = append(r.done, item)
	r.item, r.itemPct = "", 0
	r.mu.Unlock()
}
func (r *reporter) outcome(items []string) *Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	return &Outcome{Bytes: r.bytes.Load(), Count: r.count.Load(), Items: items, Failed: append([]string{}, r.failed...), Skipped: r.skipped.Load(), Why: maps.Clone(r.why)}
}
