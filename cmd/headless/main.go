// Command headless runs one scan of NabuClean's engine without a window and, only when asked, cleans the chosen lines of it.
//
//	headless -scan cleanup                    writes what was found, with all paths
//	headless -scan cleanup -clean a,b,c       cleans these ids afterwards, exactly as the window would
//	headless -scan cleanup -clean ticked      cleans what is ticked beforehand
//
// It is for people who build NabuClean: they see on a real PC what the rules find and what they miss.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nabuclean/internal/engine"
)

func main() {
	scan := flag.String("scan", "cleanup", "the page to look at: cleanup, windows, clutter")
	clean := flag.String("clean", "", "ids to clean, with commas between them, or: ticked")
	ids := flag.String("ids", "", "a file with one id in each line, instead of -clean")
	out := flag.String("out", "", "write the report to this file")
	home, _ := os.UserCacheDir()
	dir := flag.String("data", filepath.Join(home, "NabuClean"), "folder of the engine, where its history is")
	flag.Parse()

	ends := make(chan engine.Event, 16)
	e := engine.New(*dir, func(ev engine.Event) {
		if ev.Type != "progress" {
			ends <- ev
		}
	})
	do := func(kind string, args any) engine.Event {
		a, _ := json.Marshal(map[string]any{"job": kind, "kind": kind, "module": *scan, "args": args})
		if _, err := e.Call("Start", a); err != nil {
			fail(err)
		}
		ev := <-ends
		if ev.Error != "" {
			fail(fmt.Errorf("%s: %s", kind, ev.Error))
		}
		return ev
	}

	t := time.Now()
	found := do("scan", map[string]any{})
	report := map[string]any{"seconds": time.Since(t).Seconds(), "found": found.Result}

	want := strings.FieldsFunc(*clean, func(r rune) bool { return r == ',' })
	if *ids != "" {
		b, err := os.ReadFile(*ids)
		if err != nil {
			fail(err)
		}
		for l := range strings.Lines(string(b)) {
			if l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff")); l != "" {
				want = append(want, l)
			}
		}
	}
	if len(want) == 1 && want[0] == "ticked" {
		want = nil
		if c, ok := found.Result.(engine.Cleanup); ok {
			for _, g := range c.Groups {
				for _, i := range g.Items {
					if i.Selected && !i.Locked {
						want = append(want, i.ID)
					}
				}
			}
		}
	}
	if len(want) > 0 {
		report["cleaned"] = do("run", map[string]any{"items": want}).Result
	}
	b, err := json.MarshalIndent(report, "", " ")
	if err != nil {
		fail(err)
	}
	if *out == "" {
		fmt.Println(string(b))
		return
	}
	if err := os.WriteFile(*out, b, 0o600); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
