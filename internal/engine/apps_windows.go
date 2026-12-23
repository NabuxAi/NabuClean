package engine

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// programs reads the same list the Windows settings show.
func programs() []program {
	var out []program
	seen := map[string]bool{}
	read := func(root registry.Key, where string, view uint32) {
		const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
		k, err := registry.OpenKey(root, key, registry.ENUMERATE_SUB_KEYS|view)
		if err != nil {
			return
		}
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			s, err := registry.OpenKey(root, key+`\`+n, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			str := func(v string) string { x, _, _ := s.GetStringValue(v); return strings.TrimSpace(x) }
			num := func(v string) uint64 { x, _, _ := s.GetIntegerValue(v); return x }
			p := program{App: App{ID: where + "|" + n, Name: str("DisplayName"), Publisher: str("Publisher"), Version: str("DisplayVersion"), Bytes: int64(num("EstimatedSize")) << 10}, command: str("UninstallString"), picture: str("DisplayIcon"), location: strings.Trim(expand(str("InstallLocation")), `"`)}
			hidden := num("SystemComponent") == 1 || str("ParentKeyName") != "" || str("ReleaseType") == "Update" || str("ReleaseType") == "Hotfix" || str("ReleaseType") == "Security Update"
			if t, err := time.ParseInLocation("20060102", str("InstallDate"), time.Local); err == nil {
				p.Installed = t.Unix()
			} else if in, err := s.Stat(); err == nil {
				p.Installed = in.ModTime().Unix()
			}
			s.Close()
			if p.Name == "" || p.command == "" || hidden {
				continue
			}
			same := strings.ToLower(p.Name + "|" + p.Version)
			if seen[same] {
				continue
			}
			seen[same] = true
			if filepath.IsAbs(p.location) && isDir(p.location) {
				p.Path = filepath.Clean(p.location)
			}
			if p.picture == "" {
				if f, _ := commandFile(p.command); filepath.IsAbs(f) && !strings.Contains(strings.ToLower(f), "msiexec") {
					p.picture = f
				}
			}
			out = append(out, p)
		}
	}
	read(registry.LOCAL_MACHINE, "pc", registry.WOW64_64KEY)
	read(registry.LOCAL_MACHINE, "pc32", registry.WOW64_32KEY)
	read(registry.CURRENT_USER, "user", registry.WOW64_64KEY)
	return out
}

var programsOnce = sync.OnceValue(programs)

// appIcon finds the picture of a program by its name.
func appIcon(name string) string {
	exe := map[string]string{"Google Chrome": "chrome.exe", "Microsoft Edge": "msedge.exe", "Firefox": "firefox.exe", "Brave": "brave.exe", "Vivaldi": "vivaldi.exe", "Opera": "opera.exe", "Spotify": "Spotify.exe", "Microsoft Teams": "ms-teams.exe"}[name]
	if exe != "" {
		for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
			if p := strings.Trim(regText(root, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\`+exe, ""), `"`); p != "" {
				if s := iconOf(p); s != "" {
					return s
				}
			}
		}
	}
	low := strings.ToLower(name)
	if low == "vs code" {
		low = "microsoft visual studio code"
	}
	for _, exact := range []bool{true, false} {
		for _, p := range programsOnce() {
			n := strings.ToLower(p.Name)
			if n == low || (!exact && len(low) > 3 && strings.HasPrefix(n, low)) {
				if s := iconOf(p.picture); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func winget() string {
	p := dirOf("LOCALAPPDATA", "Microsoft", "WindowsApps", "winget.exe")
	if p == "" || !exists(p) {
		return ""
	}
	return p
}

func findUpdates(ctx context.Context) ([]Update, error) {
	exe := winget()
	if exe == "" {
		return nil, errors.New("winget is not on this PC")
	}
	c := quiet(&exec.Cmd{Path: exe, Args: []string{exe, "upgrade", "--accept-source-agreements", "--disable-interactivity"}})
	out, err := runWith(ctx, c)
	l := parseWinget(out)
	if len(l) == 0 && err != nil {
		return nil, errors.New(lastLine(out, err))
	}
	return l, nil
}

func installUpdate(ctx context.Context, id string) error {
	exe := winget()
	if exe == "" {
		return errors.New("winget is not on this PC")
	}
	args := []string{exe, "upgrade", "--id"}
	if short, cut := strings.CutSuffix(id, "…"); cut {
		args = append(args, short)
	} else {
		args = append(args, id, "--exact")
	}
	args = append(args, "--silent", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity")
	out, err := runWith(ctx, quiet(&exec.Cmd{Path: exe, Args: args}))
	if err == nil {
		return nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		switch uint32(ee.ExitCode()) {
		case 0x8A15002B: // nothing newer any more
			return nil
		case 0x8A150102, 0x8A150103, 0x8A15010A, 0x8A15010B, 3010, 1641: // installed, wants a restart
			return nil
		}
		return fmt.Errorf("%s (%x)", lastLine(out, err), uint32(ee.ExitCode()))
	}
	return err
}

// runWith runs a prepared program and ends it when the job is stopped.
func runWith(ctx context.Context, c *exec.Cmd) (string, error) {
	var b strings.Builder
	c.Stdout, c.Stderr = &b, &b
	if err := c.Start(); err != nil {
		return "", err
	}
	end := make(chan error, 1)
	go func() { end <- c.Wait() }()
	select {
	case err := <-end:
		return b.String(), err
	case <-ctx.Done():
		_ = c.Process.Kill()
		<-end
		return b.String(), ctx.Err()
	}
}

var msiInstall = regexp.MustCompile(`(?i)/I\s*\{`)

func startUninstaller(command string) error {
	file, args := commandFile(command)
	if strings.Contains(strings.ToLower(filepath.Base(file)), "msiexec") {
		args = msiInstall.ReplaceAllString(args, "/X{")
	}
	dir := ""
	if filepath.IsAbs(file) {
		dir = filepath.Dir(file)
	}
	return windows.ShellExecute(windows.Handle(ownWindow()), nil, u16(file), u16(args), u16(dir), windows.SW_SHOWNORMAL)
}
