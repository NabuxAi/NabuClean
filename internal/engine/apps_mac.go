//go:build darwin && mac

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// programs lists the apps in both folders for apps, and one folder deeper, where some makers put theirs.
func programs() []program {
	var l []program
	me, _ := os.Executable()
	add := func(x entry) {
		if x.link || within(me, x.path) {
			return
		}
		b := bundleOf(x.path)
		if b.ID == "" {
			return
		}
		p := program{App: App{ID: x.path, Name: b.Name, Version: b.Version, Path: x.path}, command: x.path, picture: x.path, location: x.path, sign: b.ID}
		p.Publisher = company(signer(x.path))
		if in := x.born; in.Year() > 2000 { // some makers write 1980 into everything
			p.Installed = in.Unix()
		}
		l = append(l, p)
	}
	for _, root := range []string{"/Applications", home("Applications")} {
		for _, x := range children(root) {
			if isApp(x.name) {
				add(x)
				continue
			}
			for _, y := range children(x.path) {
				if isApp(y.name) {
					add(y)
				}
			}
		}
	}
	return l
}

func isApp(name string) bool { return strings.EqualFold(filepath.Ext(name), ".app") }

var certLine = regexp.MustCompile(`^(?:Developer ID Application|Apple Development|Apple Distribution|3rd Party Mac Developer Application|iPhone Distribution): (.+?)(?: \([A-Z0-9]+\))?$`)

// company is the name of the company in a certificate.
func company(cert string) string {
	switch m := certLine.FindStringSubmatch(cert); {
	case m != nil:
		return m[1]
	case cert == "Software Signing" || cert == "Apple Mac OS Application Signing":
		return "App Store"
	}
	return ""
}

func isOpen(app string) bool {
	for _, p := range processList() {
		if within(p.path, app) {
			return true
		}
	}
	return false
}

var bundleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)

// startUninstaller puts an app into the Trash with the settings and caches that carry exactly its sign. What it keeps in
// "Application Support" may be the user's own work, so that stays.
func startUninstaller(app string) error {
	if !isApp(app) || (!within(app, "/Applications") && !within(app, home("Applications"))) || isLink(app) {
		return errUnknown
	}
	if isOpen(app) {
		return errOpen
	}
	id := bundleOf(app).ID
	if err := recycle(app); err != nil {
		return err
	}
	if !bundleID.MatchString(id) || appOf(id) != "" && !strings.Contains(appOf(id), "/.Trash/") { // another copy is still there
		return nil
	}
	for _, p := range []string{library("Caches", id), library("HTTPStorages", id), library("WebKit", id), library("Saved Application State", id+".savedState"), library("Preferences", id+".plist")} {
		if exists(p) {
			_ = recycle(p)
		}
	}
	return nil
}

// ---- new versions, from Homebrew ----

func brew(ctx context.Context, args ...string) (string, error) {
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if !exists(p) {
			continue
		}
		c := exec.CommandContext(ctx, p, args...)
		c.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_ASK=1", "PATH="+filepath.Dir(p)+":/usr/bin:/bin:/usr/sbin:/sbin")
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // it starts others, and a stop is meant for all of them
		c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGTERM) }
		c.WaitDelay = 5 * time.Second
		var bad strings.Builder
		c.Stderr = &bad
		out, err := c.Output()
		if err != nil {
			for _, l := range strings.Split(bad.String(), "\n") {
				if s, ok := strings.CutPrefix(l, "Error: "); ok {
					err = errors.New(s)
					break
				}
			}
		}
		return string(out), err
	}
	return "", nil
}

// findUpdates asks for apps only. The tools a programmer has from Homebrew belong to the programmer.
func findUpdates(ctx context.Context) ([]Update, error) {
	out, err := brew(ctx, "outdated", "--cask", "--json=v2")
	if err != nil || out == "" {
		return nil, err
	}
	l, err := parseBrew(out)
	here := programs()
	for i := range l { // the name the app has here, not the one in the catalogue
		for _, p := range here {
			if plainName(p.Name) == plainName(l[i].Name) {
				l[i].Name = p.Name
			}
		}
	}
	return l, err
}

func parseBrew(out string) ([]Update, error) {
	var a struct {
		Casks []struct {
			Name      string          `json:"name"`
			Installed json.RawMessage `json:"installed_versions"`
			Current   string          `json:"current_version"`
		} `json:"casks"`
	}
	if err := json.Unmarshal([]byte(out[max(0, strings.Index(out, "{")):]), &a); err != nil {
		return nil, err
	}
	var l []Update
	for _, c := range a.Casks {
		var many []string
		var one string
		if json.Unmarshal(c.Installed, &many) != nil {
			_ = json.Unmarshal(c.Installed, &one)
		} else if len(many) > 0 {
			one = many[len(many)-1]
		}
		if !caskName.MatchString(c.Name) {
			continue
		}
		l = append(l, Update{ID: c.Name, Name: pretty(strings.ReplaceAll(c.Name, "-", " ")), Current: one, Available: c.Current, Selected: true})
	}
	return l, nil
}

var caskName = regexp.MustCompile(`^[a-z0-9][a-z0-9@+._/-]*$`)

func installUpdate(ctx context.Context, id string) error {
	if !caskName.MatchString(id) {
		return errUnknown
	}
	_, err := brew(ctx, "upgrade", "--cask", id)
	return err
}
