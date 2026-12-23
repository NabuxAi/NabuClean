//go:build windows

// NabuClean: a cleaner for Windows. This file opens the window; everything it does to the computer is in internal/engine.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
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
	none := struct{}{}
	switch method {
	case "Ready":
		return none, nil
	case "WindowMax":
		runtime.WindowToggleMaximise(a.ctx)
		return none, nil
	case "Elevate":
		if err := a.again(true); err != nil {
			return nil, err
		}
		a.quit()
		return none, nil
	case "Install": // the new version that waits, now and not only when the window is closed
		_, err := engine.PutInPlace(a.dir, a.exe)
		switch {
		case err == nil:
			err = a.again(false)
		case !engine.Elevated() && errors.Is(err, fs.ErrPermission):
			err = a.again(true, "-update", a.dir)
		}
		if err != nil {
			return nil, err
		}
		a.quit()
		return none, nil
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
	return a.engine.Call(method, args)
}

// again starts the program once more. The new one waits until this one has ended.
func (a *App) again(admin bool, more ...string) error {
	return start(a.exe, admin, append([]string{"-wait", strconv.Itoa(os.Getpid())}, more...)...)
}

func (a *App) quit() {
	a.engine.StopAll()
	runtime.Quit(a.ctx)
}

func main() {
	solid := flag.Bool("opaque", false, "a plain window without see-through edges")
	wait := flag.Int("wait", 0, "start after this process has ended")
	update := flag.String("update", "", "put the new version from this data folder in place and start it")
	check := flag.String("selftest", "", "look at everything, change nothing, write the numbers to this file and end")
	only := flag.String("only", "", "with -selftest: only these parts, such as lens,windows,trials")
	flag.Parse()

	home, err := os.UserCacheDir()
	if err != nil {
		home = os.TempDir()
	}
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	a := &App{dir: filepath.Join(home, "NabuClean"), exe: exe, ready: make(chan struct{})}
	if *wait > 0 {
		waitFor(uint32(*wait), 15*time.Second)
	}
	if *update != "" { // with administrator rights, because the program lies in a protected folder
		if _, err := engine.PutInPlace(*update, exe); err != nil {
			fail(err)
		}
		if err := start(exe, false); err != nil {
			fail(err)
		}
		return
	}
	if *check != "" {
		if err := selfTest(*check, a.dir, *only); err != nil {
			fail(err)
		}
		return
	}
	a.engine = engine.New(a.dir, func(ev engine.Event) {
		<-a.ready
		runtime.EventsEmit(a.ctx, "nc", ev)
	})
	*solid = *solid || a.engine.WantsSolid()
	a.engine.Solid = *solid

	assets, err := fs.Sub(files, "ui/dist")
	if err != nil {
		fail(err)
	}
	width, height := fit(1252, 804)
	back := &options.RGBA{R: 24, G: 16, B: 52, A: 255}
	if !*solid {
		back = &options.RGBA{}
	}
	err = wails.Run(&options.App{
		Title:              "NabuClean",
		Width:              width,
		Height:             height,
		MinWidth:           min(width, 900),
		MinHeight:          min(height, 580),
		Frameless:          true,
		BackgroundColour:   back,
		AssetServer:        &assetserver.Options{Assets: assets},
		LogLevelProduction: logger.ERROR,
		OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			close(a.ready)
			if !*solid {
				clearEdges()
			}
			a.engine.Online(ctx)
			go engine.SweepOld(a.dir, exe)
		},
		OnShutdown: func(context.Context) {
			a.engine.StopAll()
			// a new version that has arrived takes the place of this one now, so the next start is not held up
			if _, err := engine.PutInPlace(a.dir, exe); err != nil && !errors.Is(err, engine.ErrNothing) {
				a.engine.Note("update: " + err.Error())
			}
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "nabuclean-6d1f5a3e",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				runtime.WindowUnminimise(a.ctx)
				runtime.WindowShow(a.ctx)
			},
		},
		Bind: []any{a},
		Windows: &windows.Options{
			WebviewIsTransparent:              !*solid,
			WindowIsTranslucent:               !*solid,
			BackdropType:                      windows.None,
			DisableFramelessWindowDecorations: !*solid,
			DisablePinchZoom:                  true,
			Theme:                             windows.Dark,
			WebviewUserDataPath:               filepath.Join(a.dir, "web"),
			WindowClassName:                   windowClass,
		},
	})
	if err != nil {
		fail(err)
	}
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
		args, _ := json.Marshal(map[string]any{"job": m, "kind": "scan", "module": m, "args": map[string]any{"path": os.Getenv("SystemDrive") + `\`}})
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
