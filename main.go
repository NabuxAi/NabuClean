//go:build windows

// NabuClean: a cleaner for Windows. This file opens the window; everything it does to the computer is in internal/engine.
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"nabuclean/internal/engine"
)

var wholeDrive = os.Getenv("SystemDrive") + `\`

// own answers what only Windows has.
func (a *App) own(method string) (any, error, bool) {
	switch method {
	case "Elevate":
		if err := a.again(true); err != nil {
			return nil, err, true
		}
		a.quit()
		return struct{}{}, nil, true
	case "Install": // the new version that waits, now and not only when the window is closed
		_, err := engine.PutInPlace(a.dir, a.exe)
		switch {
		case err == nil:
			err = a.again(false)
		case !engine.Elevated() && errors.Is(err, fs.ErrPermission):
			err = a.again(true, "-update", a.dir)
		}
		if err != nil {
			return nil, err, true
		}
		a.quit()
		return struct{}{}, nil, true
	}
	return nil, nil, false
}

// again starts the program once more. The new one waits until this one has ended.
func (a *App) again(admin bool, more ...string) error {
	return start(a.exe, admin, append([]string{"-wait", strconv.Itoa(os.Getpid())}, more...)...)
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
	a := &App{dir: dataDir(filepath.Join(home, "NabuClean"), exe), exe: exe, ready: make(chan struct{})}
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
