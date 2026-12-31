package engine

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// Item is one line of the cleanup list.
type Item struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	Bytes    int64  `json:"bytes"`
	Count    int64  `json:"count"`
	Selected bool   `json:"selected"`
	Locked   bool   `json:"locked,omitempty"` // cannot be cleaned without administrator rights
	Admin    bool   `json:"admin,omitempty"`
	Note     string `json:"note,omitempty"`
	Path     string `json:"path,omitempty"`
	Icon     string `json:"icon,omitempty"`
	Drive    string `json:"drive,omitempty"`
	Kind     string `json:"kind,omitempty"` // many small files of this ending in one line
}

// Group holds the items of one kind.
type Group struct {
	ID    string `json:"id"`
	Items []Item `json:"items"`
}

// Cleanup is the result of a junk scan.
type Cleanup struct {
	Bytes       int64   `json:"bytes"`
	Recommended int64   `json:"recommended"`
	Count       int64   `json:"count"`
	Groups      []Group `json:"groups"`
}

// spot is one place on disk whose content may go.
type spot struct {
	dir  string
	mask *regexp.Regexp // only files of this name, directly in dir
	age  time.Duration  // only files older than this
	keep []string       // names directly in dir that stay
	self bool           // dir itself goes as well
	temp bool           // judge every entry of dir as a whole, see tempEntries
	file bool           // dir is a single file
	only string         // with temp: just this entry
	kind string         // with temp: just the small files of this ending that may be somebody's own
	not  *regexp.Regexp // with temp: entries of this name stay
	deep bool           // with temp: dir is a crowded folder in the temp folder, big entries of it go along

	part   int    // programs may run from here: the parts they use stay, each this many levels below dir
	links  bool   // files here may have more names elsewhere, only what really comes back is counted
	asleep string // only while no program runs from this folder
}

type rule struct {
	Item
	group string
	spots []spot
	run   func(context.Context) error // cleaned by a Windows function instead of file by file
	bytes int64
}

var env = os.Getenv

func dirOf(name string, more ...string) string {
	v := env(name)
	if v == "" {
		return ""
	}
	return filepath.Join(append([]string{v}, more...)...)
}

const day = 24 * time.Hour

// tempAge: newer files in the temp folders may still be needed by a program that is running or installing.
const tempAge = 3 * day

// bigTemp: a temp entry above this size is listed by itself and not chosen beforehand.
const bigTemp = 300 << 20

func lower() string { return filepath.Join(filepath.Dir(env("LOCALAPPDATA")), "LocalLow") }

// book collects the rules.
type book struct {
	e     *Engine
	out   []*rule
	alive func() ([]string, bool)
}

func (e *Engine) rules() []*rule {
	b := &book{e: e, alive: sync.OnceValues(programsAlive)}
	b.places()
	return b.out
}

func (b *book) add(group, id string, selected, admin bool, note string, spots ...spot) *rule {
	var ok []spot
	for _, s := range spots {
		if s.dir == "" || !filepath.IsAbs(s.dir) || b.e.excluded(s.dir) {
			continue
		}
		if exists(s.dir) {
			ok = append(ok, s)
		}
	}
	if len(ok) == 0 {
		return nil
	}
	r := &rule{group: group, spots: ok, Item: Item{ID: id, Selected: selected, Admin: admin, Note: note, Path: ok[0].dir}}
	if admin && !elevated() {
		r.Locked, r.Selected = true, false
	}
	b.out = append(b.out, r)
	return r
}

// app adds the caches of one program. An open one keeps an index of these files: half a cache is worse than none.
func (b *book) app(a appCache) *rule {
	r := b.add(a.group, "app:"+a.name, true, false, "", a.spots...)
	if r == nil {
		return nil
	}
	r.Name = a.name
	r.Icon = appIcon(a.name)
	for _, s := range r.spots {
		if inUse(s.dir) || usedInside(s.dir) {
			r.Note, r.Locked, r.Selected = "open", true, false
			break
		}
	}
	return r
}

// dev adds the store of a developer tool. It is never chosen beforehand: everything in there has to be downloaded again.
func (b *book) dev(id string, dirs ...string) { b.devParts(id, 1, dirs...) }

// devParts does the same for a store whose independent parts lie depth levels below it. Some tools start programs right
// out of their store: those parts stay, the rest may go.
func (b *book) devParts(id string, depth int, dirs ...string) {
	var s []spot
	for _, p := range dirs {
		s = append(s, spot{dir: p, part: depth, links: true})
	}
	r := b.add("dev", id, false, false, "again", s...)
	if r == nil {
		return
	}
	alive, sure := b.alive()
	for _, s := range r.spots {
		if !sure || usedInside(s.dir) {
			r.Note, r.Locked = "open", true
			return
		}
		if len(heldParts(s.dir, depth, alive)) > 0 {
			r.Note = "partly"
		}
	}
}

func under(base string, more ...string) string {
	if base == "" {
		return ""
	}
	return filepath.Join(append([]string{base}, more...)...)
}

// windowsPlaces is the list for Windows.
func (b *book) windowsPlaces() {
	add, dev, j := b.add, b.dev, under
	d := func(p string) spot { return spot{dir: p} }
	old := func(p string, a time.Duration) spot { return spot{dir: p, age: a} }
	win, local, roam, data, home := env("SystemRoot"), env("LOCALAPPDATA"), env("APPDATA"), env("ProgramData"), env("USERPROFILE")
	sysDrive := env("SystemDrive")
	if sysDrive != "" {
		sysDrive += string(filepath.Separator)
	}

	// --- Windows ---------------------------------------------------------------------------------------
	add("system", "user_temp", true, false, "recent", spot{dir: tempDir(), temp: true, age: tempAge})
	add("system", "win_temp", true, true, "recent", spot{dir: j(win, "Temp"), temp: true, age: tempAge})
	add("system", "crash", true, false, "",
		d(j(local, "CrashDumps")), d(j(local, "Microsoft", "Windows", "WER", "ReportArchive")), d(j(local, "Microsoft", "Windows", "WER", "ReportQueue")), d(j(data, "Microsoft", "Windows", "WER", "ReportArchive")), d(j(data, "Microsoft", "Windows", "WER", "ReportQueue")))
	add("system", "crash_sys", true, true, "", d(j(win, "Minidump")), spot{dir: j(win, "MEMORY.DMP"), file: true}, d(j(win, "LiveKernelReports")))
	add("system", "logs", true, true, "busy", old(j(win, "Logs"), 7*day), old(j(win, "System32", "LogFiles", "WMI", "RtBackup"), 7*day))
	add("system", "thumbs", true, false, "busy", spot{dir: j(local, "Microsoft", "Windows", "Explorer"), mask: regexp.MustCompile(`(?i)^thumbcache_.*\.db$`)})
	add("system", "shader", true, false, "",
		d(j(local, "D3DSCache")), d(j(local, "NVIDIA", "DXCache")), d(j(local, "NVIDIA", "GLCache")), d(j(lower(), "NVIDIA", "PerDriverVersion", "DXCache")), d(j(data, "NVIDIA Corporation", "NV_Cache")),
		d(j(local, "AMD", "DxCache")), d(j(local, "AMD", "DxcCache")), d(j(local, "AMD", "VkCache")), d(j(local, "AMD", "GLCache")), d(j(lower(), "Intel", "ShaderCache")), d(j(local, "Intel", "ShaderCache")))
	add("system", "update", true, true, "busy", old(j(win, "SoftwareDistribution", "Download"), 10*day))
	if r := add("system", "delivery", true, true, "", d(j(win, "ServiceProfiles", "NetworkService", "AppData", "Local", "Microsoft", "Windows", "DeliveryOptimization", "Cache"))); r != nil {
		r.run = clearDelivery
	}
	add("system", "inet", true, false, "", spot{dir: j(local, "Microsoft", "Windows", "INetCache"), keep: []string{"Content.Outlook", "Content.Word", "Content.MSO"}})
	var store []spot
	if list, err := readDir(j(local, "Packages")); err == nil {
		for _, p := range list {
			if p.dir && !p.link {
				store = append(store, spot{dir: filepath.Join(p.path, "TempState"), temp: true, age: tempAge}, spot{dir: filepath.Join(p.path, "AC", "Temp"), temp: true, age: tempAge}, d(filepath.Join(p.path, "AC", "INetCache")))
			}
		}
	}
	add("system", "store", true, false, "", store...)
	add("system", "updaters", true, false, "", updaterSpots(local)...)
	add("system", "leftover", false, false, "", d(j(sysDrive, "NVIDIA", "DisplayDriver")), d(j(sysDrive, "AMD")), d(j(data, "NVIDIA Corporation", "Downloader")))
	add("system", "windows_old", false, true, "old", spot{dir: j(sysDrive, "Windows.old"), self: true}, spot{dir: j(sysDrive, "$WINDOWS.~BT"), self: true}, spot{dir: j(sysDrive, "$Windows.~WS"), self: true})

	// --- browsers and apps ----------------------------------------------------------------------------
	seen := map[string]bool{}
	for _, a := range appCaches(local, roam) {
		if seen[a.name] {
			continue
		}
		seen[a.name] = true
		b.app(a)
	}
	if r := add("apps", "app:Adobe media", false, false, "again", old(j(roam, "Adobe", "Common", "Media Cache Files"), 30*day), old(j(roam, "Adobe", "Common", "Media Cache"), 30*day)); r != nil {
		r.Name = "Adobe Media Cache"
	}

	// --- developer tools: never chosen beforehand, they are only downloaded again --------------------------
	many := func(base, pattern string, more ...string) []string { // tools of others keep caches with names like npm-cache-2
		if base == "" {
			return nil
		}
		l, _ := filepath.Glob(filepath.Join(append([]string{base, pattern}, more...)...))
		return l
	}
	dev("npm", append(many(local, "npm-cache*", "_cacache"), many(roam, "npm-cache*", "_cacache")...)...)
	dev("npx", append(many(local, "npm-cache*", "_npx"), many(roam, "npm-cache*", "_npx")...)...)
	dev("yarn", j(local, "Yarn", "Cache"), j(local, "Yarn", "Berry", "cache"))
	dev("pnpm", j(local, "pnpm", "store"), j(local, "pnpm-cache"))
	dev("pip", j(local, "pip", "cache"))
	b.devParts("uv", 2, j(local, "uv", "cache"))
	dev("nuget", j(local, "NuGet", "v3-cache"), j(home, ".nuget", "packages"))
	dev("gradle", j(home, ".gradle", "caches"), j(home, ".gradle", "wrapper", "dists"))
	dev("cargo", j(home, ".cargo", "registry", "cache"), j(home, ".cargo", "registry", "src"))
	dev("gobuild", j(local, "go-build"))
	dev("playwright", j(local, "ms-playwright"))
	dev("puppeteer", j(home, ".cache", "puppeteer"))
	dev("bun", j(home, ".bun", "install", "cache"))
	dev("pub", j(local, "Pub", "Cache", "hosted"), j(local, "Pub", "Cache", "hosted-hashes"), j(local, "Pub", "Cache", "git"))
	dev("huggingface", j(home, ".cache", "huggingface", "hub"), j(home, ".cache", "huggingface", "xet"))
	dev("composer", j(local, "Composer", "files"), j(local, "Composer", "repo"))
	var jet []spot
	if list, err := readDir(j(local, "JetBrains")); err == nil {
		for _, p := range list {
			if p.dir && !p.link {
				jet = append(jet, d(filepath.Join(p.path, "caches")), d(filepath.Join(p.path, "index")), d(filepath.Join(p.path, "log")))
			}
		}
	}
	add("dev", "jetbrains", false, false, "again", jet...)

	// --- what piles up beside the programs and projects of today: shown, never chosen beforehand ------------
	alive, sure := b.alive()
	if !sure {
		return
	}
	starts := sync.OnceValue(func() string {
		const own = `Microsoft/Windows/Start Menu/Programs/Startup`
		return startFolder(j(roam, filepath.FromSlash(own))) + startFolder(j(data, filepath.FromSlash(own))) + strings.ToLower(runKeys())
	})
	for _, base := range []string{local, j(local, "Programs")} {
		list, err := readDir(base)
		if err != nil {
			continue
		}
		for _, p := range list {
			if !p.dir || p.link {
				continue
			}
			for _, v := range oldVersions(p.path, alive, starts) {
				if r := add("apps", "old:"+v.path, false, false, "older", spot{dir: v.path, self: true, links: true, asleep: v.path}); r != nil {
					r.Name = pretty(p.name) + " " + v.name
				}
			}
		}
	}
	if home != "" {
		for _, p := range idleProjects(home, b.e.excluded, alive) {
			if r := add("dev", "idle:"+p.path, false, false, "idle", p.spots...); r != nil {
				r.Name, r.Path = p.name, p.path
			}
		}
	}
}

func tempDir() string {
	t := env("TEMP")
	if t == "" {
		t = env("TMP")
	}
	if t == "" && runtime.GOOS == "windows" {
		return dirOf("LOCALAPPDATA", "Temp")
	}
	// Windows sometimes gives the short form of the path
	if l := longPath(t); l != "" {
		t = l
	}
	// a drive root, Windows itself, or a place that holds someone's own folders is no temp folder
	if t == "" || filepath.Dir(t) == t {
		return ""
	}
	for _, p := range append([]string{env("USERPROFILE"), env("LOCALAPPDATA"), env("APPDATA"), env("SystemRoot"), env("ProgramFiles"), env("ProgramData")}, userFolders()...) {
		if p != "" && within(p, t) {
			return ""
		}
	}
	return t
}

// inUse looks whether a program holds the index of a Chromium cache open.
func inUse(dir string) bool {
	for _, n := range []string{"index", "data_0", "data_1", filepath.Join("Cache_Data", "index"), filepath.Join("Cache_Data", "data_0"), filepath.Join("Cache_Data", "data_1")} {
		if heldOpen(filepath.Join(dir, n)) {
			return true
		}
	}
	return false
}

type appCache struct {
	name, group string
	spots       []spot
}

var chromium = []struct{ name, base, dir string }{
	{"Google Chrome", "LOCALAPPDATA", `Google\Chrome\User Data`}, {"Chrome Beta", "LOCALAPPDATA", `Google\Chrome Beta\User Data`}, {"Chrome Canary", "LOCALAPPDATA", `Google\Chrome SxS\User Data`},
	{"Microsoft Edge", "LOCALAPPDATA", `Microsoft\Edge\User Data`}, {"Brave", "LOCALAPPDATA", `BraveSoftware\Brave-Browser\User Data`}, {"Vivaldi", "LOCALAPPDATA", `Vivaldi\User Data`},
	{"Yandex Browser", "LOCALAPPDATA", `Yandex\YandexBrowser\User Data`}, {"Chromium", "LOCALAPPDATA", `Chromium\User Data`}, {"Opera", "LOCALAPPDATA", `Opera Software\Opera Stable`}, {"Opera GX", "LOCALAPPDATA", `Opera Software\Opera GX Stable`},
}

// Folders a Chromium based program fills with copies it can fetch or compute again. Service worker storage is left
// alone on purpose: some web apps keep downloads for offline use there.
var cacheNames = []string{"Cache", "Code Cache", "GPUCache", "DawnCache", "DawnGraphiteCache", "DawnWebGPUCache", "GrShaderCache", "ShaderCache", "GraphiteDawnCache", "Media Cache", "component_crx_cache", "extensions_crx_cache"}

func slashed(p string) string { return filepath.FromSlash(strings.ReplaceAll(p, `\`, "/")) }

func cacheSpots(dir string) []spot {
	var s []spot
	for _, n := range cacheNames {
		if p := filepath.Join(dir, n); isDir(p) {
			s = append(s, spot{dir: p})
		}
	}
	return s
}

func appCaches(local, roam string) []appCache {
	var out []appCache
	if local == "" {
		return nil
	}
	put := func(name, group string, s []spot) {
		if len(s) > 0 {
			out = append(out, appCache{name, group, s})
		}
	}
	taken := map[string]bool{}
	for _, b := range chromium {
		root := dirOf(b.base, slashed(b.dir))
		if !isDir(root) {
			continue
		}
		taken[strings.ToLower(root)] = true
		s := cacheSpots(root)
		list, _ := readDir(root)
		for _, p := range list {
			if p.dir && !p.link {
				s = append(s, cacheSpots(p.path)...)
			}
		}
		put(b.name, "browser", s)
	}
	var fox []spot
	if list, err := readDir(filepath.Join(local, "Mozilla", "Firefox", "Profiles")); err == nil {
		for _, p := range list {
			for _, n := range []string{"cache2", "startupCache", "thumbnails", "jumpListCache"} {
				if q := filepath.Join(p.path, n); p.dir && isDir(q) {
					fox = append(fox, spot{dir: q})
				}
			}
		}
	}
	put("Firefox", "browser", fox)

	put("Spotify", "apps", existing(filepath.Join(local, "Spotify", "Data"), filepath.Join(local, "Spotify", "Browser", "Cache")))
	put("Steam", "apps", existing(filepath.Join(local, "Steam", "htmlcache", "Cache"), filepath.Join(local, "Steam", "htmlcache", "Code Cache")))
	var epic []spot
	if list, err := readDir(filepath.Join(local, "EpicGamesLauncher", "Saved")); err == nil {
		for _, p := range list {
			if p.dir && strings.HasPrefix(strings.ToLower(p.name), "webcache") {
				epic = append(epic, spot{dir: p.path})
			}
		}
	}
	put("Epic Games", "apps", epic)
	put("Microsoft Teams", "apps", append(existing(filepath.Join(roam, "Microsoft", "Teams", "Cache"), filepath.Join(roam, "Microsoft", "Teams", "GPUCache"), filepath.Join(roam, "Microsoft", "Teams", "Code Cache")),
		profileCaches(filepath.Join(local, "Packages", "MSTeams_8wekyb3d8bbwe", "LocalCache", "Microsoft", "MSTeams", "EBWebView"))...))
	put("VS Code", "apps", append(cacheSpots(filepath.Join(roam, "Code")), existing(filepath.Join(roam, "Code", "CachedData"), filepath.Join(roam, "Code", "CachedExtensionVSIXs"), filepath.Join(roam, "Code", "logs"))...))

	// every other program built on Chromium gives itself away by its cache folders
	names := map[string]bool{"code": true, "microsoft": true, "google": true, "packages": true, "temp": true, "bravesoftware": true, "opera software": true, "mozilla": true, "spotify": true, "steam": true, "nabuclean": true}
	for _, base := range []string{roam, local} {
		if base == "" {
			continue
		}
		list, err := readDir(base)
		if err != nil {
			continue
		}
		sort.Slice(list, func(a, b int) bool { return strings.ToLower(list[a].name) < strings.ToLower(list[b].name) })
		for _, p := range list {
			if !p.dir || p.link || names[strings.ToLower(p.name)] || taken[strings.ToLower(p.path)] {
				continue
			}
			s := electron(p.path)
			if len(s) == 0 {
				sub, _ := readDir(p.path)
				for _, q := range sub {
					if q.dir && !q.link && !taken[strings.ToLower(q.path)] {
						s = append(s, electron(q.path)...)
					}
				}
			}
			put(pretty(p.name), "apps", s)
		}
	}
	return out
}

func existing(dirs ...string) []spot {
	var s []spot
	for _, p := range dirs {
		if isDir(p) {
			s = append(s, spot{dir: p})
		}
	}
	return s
}

func profileCaches(root string) []spot {
	s := cacheSpots(root)
	list, _ := readDir(root)
	for _, p := range list {
		if p.dir && !p.link {
			s = append(s, cacheSpots(p.path)...)
		}
	}
	return s
}

// electron returns the caches of a folder that really belongs to a Chromium based program: a cache with Chromium's
// own layout must be there, a folder that is merely called "Cache" is not enough.
func electron(dir string) []spot {
	if !isDir(filepath.Join(dir, "Cache", "Cache_Data")) && !(isDir(filepath.Join(dir, "Code Cache", "js")) && isDir(filepath.Join(dir, "GPUCache"))) {
		return nil
	}
	return cacheSpots(dir)
}

func pretty(s string) string {
	known := map[string]string{"discord": "Discord", "slack": "Slack", "figma": "Figma", "notion": "Notion", "obsidian": "Obsidian", "postman": "Postman", "whatsapp": "WhatsApp", "claude": "Claude", "cursor": "Cursor", "zoom": "Zoom", "signal": "Signal"}
	if v := known[strings.ToLower(s)]; v != "" {
		return v
	}
	if s != "" && s == strings.ToLower(s) {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return s
}
