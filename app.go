//go:build windows || (darwin && mac)

package main

import (
	"context"
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"nabuclean/internal/engine"
)

//go:embed all:ui/dist
var files embed.FS

// App is the one door between the window and the engine.
type App struct {
	ctx    context.Context
	engine *engine.Engine
	dir    string
	exe    string // where this program lies
	ready  chan struct{}
}

// Call answers one question from the window. args and the answer are JSON.
func (a *App) Call(method, args string) (string, error) {
	res, err := a.call(method, json.RawMessage(args))
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(res)
	return string(b), err
}

func (a *App) call(method string, args json.RawMessage) (any, error) {
	switch method {
	case "Ready":
		return struct{}{}, nil
	case "WindowMax":
		runtime.WindowToggleMaximise(a.ctx)
		return struct{}{}, nil
	case "PickFolder":
		var q struct{ Title string }
		_ = json.Unmarshal(args, &q)
		p, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: q.Title})
		return map[string]string{"path": p}, err
	case "PickFile":
		var q struct{ Title string }
		_ = json.Unmarshal(args, &q)
		p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: q.Title, ResolvesAliases: false})
		return map[string]string{"path": p}, err
	}
	if res, err, done := a.own(method); done { // what only this system has
		return res, err
	}
	return a.engine.Call(method, args)
}

func (a *App) quit() {
	a.engine.StopAll()
	runtime.Quit(a.ctx)
}

// selfTest runs every scan once without a window and writes down what came out and how long it took. The report is written
// again after every step, so that it tells something even when one of them never ends.
func selfTest(out, dir, only string) error {
	type step struct {
		Module  string  `json:"module"`
		Seconds float64 `json:"seconds"`
		Error   string  `json:"error,omitempty"`
		Stopped bool    `json:"stopped,omitempty"`
		Stuck   string  `json:"stuck,omitempty"` // where the program was when a scan could not even be stopped
		Result  any     `json:"result,omitempty"`
	}
	report := map[string]any{}
	write := func() error {
		b, err := json.MarshalIndent(report, "", " ")
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o600)
	}
	ends := make(chan engine.Event, 16)
	e := engine.New(filepath.Join(dir, "selftest"), func(ev engine.Event) {
		if ev.Type != "progress" {
			ends <- ev
		}
	})
	info, err := e.Call("Info", nil)
	if err != nil {
		return err
	}
	report["info"] = info
	// the end of one job; an older one that ends late is not mistaken for it
	end := func(job string, limit time.Duration) (engine.Event, bool) {
		late := time.After(limit)
		for {
			select {
			case ev := <-ends:
				if ev.Job == job {
					return ev, true
				}
			case <-late:
				return engine.Event{}, false
			}
		}
	}
	var steps []step
	for _, m := range []string{"cleanup", "protection", "performance", "apps", "cloud", "lens", "clutter", "windows"} {
		if only != "" && !strings.Contains(only, m) {
			continue
		}
		report["now"] = m
		if err := write(); err != nil {
			return err
		}
		args, _ := json.Marshal(map[string]any{"job": m, "kind": "scan", "module": m, "args": map[string]any{"path": wholeDrive}})
		t := time.Now()
		if _, err := e.Call("Start", args); err != nil {
			return err
		}
		stuck := ""
		ev, ok := end(m, 3*time.Minute)
		if !ok {
			_, _ = e.Call("Stop", []byte(`{"job":"`+m+`"}`))
			if ev, ok = end(m, 30*time.Second); !ok {
				b := make([]byte, 1<<20)
				stuck = string(b[:goruntime.Stack(b, true)])
			}
		}
		steps = append(steps, step{m, time.Since(t).Seconds(), ev.Error, ev.Stopped, stuck, engine.Digest(ev.Result)})
		report["steps"], report["laps"] = steps, engine.Laps()
	}
	// the trials come last: they call parts of Windows that could take the program with them
	for _, t := range engine.Trials(filepath.Join(dir, "selftest")) {
		if only != "" && !strings.Contains(only, "trials") {
			break
		}
		report["now"] = "try " + t.Name
		if err := write(); err != nil {
			return err
		}
		tried, _ := report["trials"].(map[string]string)
		if tried == nil {
			tried = map[string]string{}
			report["trials"] = tried
		}
		tried[t.Name] = t.Do()
	}
	delete(report, "now")
	return write()
}

// dataDir is where settings, the history and fetched versions are kept. A portable copy brings a folder of its own along,
// right beside the program, and leaves nothing in the usual place.
func dataDir(usual, program string) string {
	own := filepath.Join(filepath.Dir(program), "NabuClean-data")
	if i, err := os.Stat(own); err == nil && i.IsDir() {
		return own
	}
	return usual
}
