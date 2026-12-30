//go:build darwin && mac

// NabuClean on a Mac. This file opens the window; everything it does to the computer is in internal/engine.
package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"nabuclean/internal/engine"
)

const wholeDrive = "/"

// own answers what only a Mac has. Full access is a switch in System Settings that nobody but the user can turn on.
func (a *App) own(method string) (any, error, bool) {
	if method != "Elevate" {
		return nil, nil, false
	}
	return struct{}{}, exec.Command("/usr/bin/open", engine.FullAccessPage).Run(), true
}

func main() {
	check := flag.String("selftest", "", "look at everything, change nothing, write the numbers to this file and end")
	only := flag.String("only", "", "with -selftest: only these parts, such as lens,apps")
	flag.Parse()

	// not in Caches: the history and the way back after sorting must outlive every cleaner
	home, err := os.UserConfigDir()
	if err != nil {
		fail(err)
	}
	exe, err := os.Executable()
	if err != nil {
		fail(err)
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // NabuClean.app, the program lies in Contents/MacOS
	a := &App{dir: dataDir(filepath.Join(home, "NabuClean"), bundle), ready: make(chan struct{})}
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
	assets, err := fs.Sub(files, "ui/dist")
	if err != nil {
		fail(err)
	}
	const width, height = 1200, 756
	err = wails.Run(&options.App{
		Title:              "NabuClean",
		Width:              width,
		Height:             height,
		MinWidth:           900,
		MinHeight:          580,
		BackgroundColour:   &options.RGBA{R: 24, G: 16, B: 52, A: 255},
		AssetServer:        &assetserver.Options{Assets: assets},
		LogLevelProduction: logger.ERROR,
		Menu:               menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu()),
		OnStartup: func(ctx context.Context) {
			a.ctx = ctx
			close(a.ready)
		},
		OnShutdown: func(context.Context) { a.engine.StopAll() },
		Bind:       []any{a},
		Mac: &mac.Options{
			TitleBar:   mac.TitleBarHiddenInset(),
			Appearance: mac.NSAppearanceNameDarkAqua,
		},
	})
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "NabuClean:", err)
	os.Exit(1)
}
