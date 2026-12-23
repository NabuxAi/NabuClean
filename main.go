//go:build windows

// NabuClean: a cleaner for Windows. This file opens the window; everything it does to the computer is in internal/engine.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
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
		if err := restartAsAdmin(); err != nil {
			return nil, err
		}
		a.engine.StopAll()
		runtime.Quit(a.ctx)
		return none, nil
	case "PickFolder":
		var q struct{ Title string }
		_ = json.Unmarshal(args, &q)
		p, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: q.Title})
		return map[string]string{"path": p}, err
	}
	return a.engine.Call(method, args)
}

func main() {
	solid := flag.Bool("opaque", false, "a plain window without see-through edges")
	wait := flag.Int("wait", 0, "start after this process has ended")
	check := flag.String("selftest", "", "look at everything, change nothing, write the numbers to this file and end")
	flag.Parse()

	home, err := os.UserCacheDir()
	if err != nil {
		home = os.TempDir()
	}
	a := &App{dir: filepath.Join(home, "NabuClean"), ready: make(chan struct{})}
	if *wait > 0 {
		waitFor(uint32(*wait), 15*time.Second)
	}
	if *check != "" {
		if err := selfTest(*check, a.dir); err != nil {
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
		},
		OnShutdown: func(context.Context) { a.engine.StopAll() },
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

// selfTest runs every scan once without a window and writes down what came out and how long it took.
func selfTest(out, dir string) error {
	type step struct {
		Module  string  `json:"module"`
		Seconds float64 `json:"seconds"`
		Error   string  `json:"error,omitempty"`
		Stopped bool    `json:"stopped,omitempty"`
		Result  any     `json:"result,omitempty"`
	}
	ends := make(chan engine.Event, 4)
	e := engine.New(filepath.Join(dir, "selftest"), func(ev engine.Event) {
		if ev.Type != "progress" {
			ends <- ev
		}
	})
	info, err := e.Call("Info", nil)
	if err != nil {
		return err
	}
	var steps []step
	for _, m := range []string{"cleanup", "protection", "performance", "apps", "cloud", "lens", "clutter"} {
		args, _ := json.Marshal(map[string]any{"job": m, "kind": "scan", "module": m, "args": map[string]any{"path": os.Getenv("SystemDrive") + `\`}})
		t := time.Now()
		if _, err := e.Call("Start", args); err != nil {
			return err
		}
		var ev engine.Event
		select {
		case ev = <-ends:
		case <-time.After(3 * time.Minute):
			_, _ = e.Call("Stop", []byte(`{"job":"`+m+`"}`))
			ev = <-ends
		}
		steps = append(steps, step{m, time.Since(t).Seconds(), ev.Error, ev.Stopped, engine.Digest(ev.Result)})
	}
	b, err := json.MarshalIndent(map[string]any{"info": info, "steps": steps}, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(out, b, 0o600)
}
