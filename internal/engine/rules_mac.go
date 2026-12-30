//go:build darwin && mac

package engine

import (
	"path/filepath"
	"regexp"
	"strings"
)

// The cleaning list for a Mac. Only what a program can fetch or compute again is on it, and only in places Apple or the
// maker of the program names as a cache. Folders in "Caches" that belong to no installed app are left alone, because
// nobody can say what they are.

func (b *book) places() {
	add, dev := b.add, b.dev
	d := func(p string) spot { return spot{dir: p} }
	caches, support := library("Caches"), library("Application Support")

	// the temp folder also has the working folders of macOS itself; those stay
	add("system", "user_temp", true, false, "recent", spot{dir: tempDir(), temp: true, age: tempAge, not: regexp.MustCompile(`(?i)^(com\.apple\.|TemporaryItems$|\.)`)})
	reports := library("Logs", "DiagnosticReports")
	add("system", "crash", true, false, "", d(reports))
	add("system", "logs", true, false, "", spot{dir: library("Logs"), age: 30 * day, keep: []string{"DiagnosticReports"}})
	add("system", "firmware", false, false, "again", d(library("iTunes", "iPhone Software Updates")), d(library("iTunes", "iPad Software Updates")))

	for _, a := range macCaches(caches, support) {
		r := b.app(a.appCache)
		if r == nil {
			continue
		}
		if a.app != "" {
			r.Icon = iconOf(a.app)
			for _, o := range appsOpen() {
				if samePath(o.Path, a.app) {
					r.Note, r.Locked, r.Selected = "open", true, false
				}
			}
		}
	}

	dev("homebrew", filepath.Join(caches, "Homebrew"))
	dev("npm", home(".npm", "_cacache"))
	dev("yarn", filepath.Join(caches, "Yarn"), home(".yarn", "berry", "cache"))
	dev("pnpm", library("pnpm", "store"), filepath.Join(caches, "pnpm"))
	dev("bun", home(".bun", "install", "cache"))
	dev("pip", filepath.Join(caches, "pip"))
	dev("uv", home(".cache", "uv"))
	dev("nuget", home(".nuget", "packages"))
	dev("gradle", home(".gradle", "caches"), home(".gradle", "wrapper", "dists"))
	dev("cargo", home(".cargo", "registry", "cache"), home(".cargo", "registry", "src"))
	dev("gobuild", filepath.Join(caches, "go-build"))
	dev("playwright", filepath.Join(caches, "ms-playwright"))
	dev("composer", filepath.Join(caches, "composer"), home(".composer", "cache"))
	dev("cocoapods", filepath.Join(caches, "CocoaPods"))
	dev("swiftpm", filepath.Join(caches, "org.swift.swiftpm"))
	dev("pub", home(".pub-cache", "hosted"))
	dev("jetbrains", filepath.Join(caches, "JetBrains"))
	dev("xcode", library("Developer", "Xcode", "DerivedData"))
	dev("xcdevice", library("Developer", "Xcode", "iOS DeviceSupport"), library("Developer", "Xcode", "watchOS DeviceSupport"))
	dev("xcsim", library("Developer", "CoreSimulator", "Caches"))
}

type macCache struct {
	appCache
	app string // where the app lies
}

// browsers keep their pages in "Caches" and the rest of their caches beside the profile.
var macBrowsers = []struct{ name, dir string }{
	{"Google Chrome", "Google/Chrome"}, {"Chrome Beta", "Google/Chrome Beta"}, {"Chrome Canary", "Google/Chrome Canary"}, {"Microsoft Edge", "Microsoft Edge"},
	{"Brave", "BraveSoftware/Brave-Browser"}, {"Vivaldi", "Vivaldi"}, {"Yandex Browser", "Yandex/YandexBrowser"}, {"Chromium", "Chromium"}, {"Opera", "com.operasoftware.Opera"}, {"Arc", "Arc/User Data"},
}

func macCaches(caches, support string) []macCache {
	var order []string
	by := map[string]*macCache{}
	put := func(name, group, app string, s []spot) {
		if len(s) == 0 || name == "" {
			return
		}
		k := plainName(name)
		if by[k] == nil {
			by[k] = &macCache{appCache: appCache{name: name, group: group}}
			order = append(order, k)
		}
		by[k].spots = append(by[k].spots, s...)
		if app != "" {
			by[k].app = app
		}
	}
	installed := map[string]program{}
	for _, p := range programs() {
		installed[strings.ToLower(p.sign)] = p
	}
	byName := func(n string) string {
		for _, p := range installed {
			if plainName(p.Name) == plainName(n) {
				return p.location
			}
		}
		return ""
	}

	taken := map[string]bool{}
	for _, m := range macBrowsers {
		s := append(profileCaches(filepath.Join(support, m.dir)), profileCaches(filepath.Join(caches, m.dir))...)
		app := byName(m.name)
		if app == "" {
			app = byName(m.name + " Browser")
		}
		put(m.name, "browser", app, s)
		taken[strings.ToLower(strings.Split(m.dir, "/")[0])] = true
	}
	var fox []spot
	for _, p := range children(filepath.Join(caches, "Firefox", "Profiles")) {
		fox = append(fox, existing(filepath.Join(p.path, "cache2"), filepath.Join(p.path, "startupCache"), filepath.Join(p.path, "thumbnails"))...)
	}
	put("Firefox", "browser", byName("Firefox"), fox)
	safari := existing(filepath.Join(caches, "com.apple.Safari"))
	if elevated() {
		safari = append(safari, existing(library("Containers", "com.apple.Safari", "Data", "Library", "Caches"))...)
	}
	put("Safari", "browser", "/Applications/Safari.app", safari)

	// every other program built on Chromium gives itself away by its cache folders
	for _, p := range children(support) {
		if taken[strings.ToLower(p.name)] || strings.EqualFold(p.name, "NabuClean") {
			continue
		}
		name, app := pretty(p.name), byName(p.name)
		if strings.EqualFold(p.name, "Code") {
			name, app = "Visual Studio Code", byName("Visual Studio Code")
		}
		s := electron(p.path)
		if len(s) > 0 {
			s = append(s, existing(filepath.Join(p.path, "CachedData"), filepath.Join(p.path, "CachedExtensionVSIXs"))...)
		}
		put(name, "apps", app, s)
	}

	// the folders in "Caches" that carry the sign of an installed app
	for _, p := range children(caches) {
		id := strings.ToLower(strings.TrimSuffix(p.name, ".ShipIt"))
		a, ok := installed[id]
		if !ok || strings.HasPrefix(id, "com.apple.") || strings.HasPrefix(id, "com.nabuxai.nabuclean") {
			continue
		}
		put(a.Name, "apps", a.location, []spot{{dir: p.path}})
	}
	if elevated() { // apps from the App Store keep theirs in a box of their own
		for _, p := range children(library("Containers")) {
			a, ok := installed[strings.ToLower(p.name)]
			if !ok || strings.HasPrefix(strings.ToLower(p.name), "com.apple.") {
				continue
			}
			put(a.Name, "apps", a.location, existing(filepath.Join(p.path, "Data", "Library", "Caches")))
		}
	}
	var out []macCache
	for _, k := range order {
		out = append(out, *by[k])
	}
	return out
}

// plainName makes "Cherry Studio", "CherryStudio" and "cherry-studio" the same.
func plainName(s string) string {
	return strings.NewReplacer(" ", "", "-", "", "_", "").Replace(strings.ToLower(s))
}

// children are the real folders in a folder.
func children(dir string) []entry {
	list, _ := readDir(dir)
	var out []entry
	for _, x := range list {
		if x.dir && !x.link && !x.cloud {
			out = append(out, x)
		}
	}
	return out
}

func appIcon(string) string { return "" } // places() knows the app itself
