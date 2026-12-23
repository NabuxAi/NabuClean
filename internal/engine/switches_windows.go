package engine

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procSendTimeout = user32.NewProc("SendMessageTimeoutW")

func windowsBuild() int { return int(windows.RtlGetVersion().BuildNumber) }

func hive(user bool) registry.Key {
	if user {
		return registry.CURRENT_USER
	}
	return registry.LOCAL_MACHINE
}

// regRead gives a number or a text.
func regRead(user bool, path, name string) (any, bool) {
	k, err := registry.OpenKey(hive(user), path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return nil, false
	}
	defer k.Close()
	if n, t, err := k.GetIntegerValue(name); err == nil {
		if t == registry.DWORD {
			return uint32(n), true
		}
		return n, true
	}
	if s, _, err := k.GetStringValue(name); err == nil {
		return s, true
	}
	return nil, false
}

func regWrite(user bool, path, name string, v any) error {
	k, _, err := registry.CreateKey(hive(user), path, registry.SET_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	switch x := v.(type) {
	case uint32:
		return k.SetDWordValue(name, x)
	case string:
		return k.SetStringValue(name, x)
	}
	return errors.New("not a value for the registry")
}

func regDelete(user bool, path, name string) error {
	k, err := registry.OpenKey(hive(user), path, registry.SET_VALUE|registry.WOW64_64KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

func regHas(user bool, path string) bool { return regExists(hive(user), path) }

// regMake makes a key with an empty default value.
func regMake(user bool, path string) error { return regWrite(user, path, "", "") }

// regDrop takes a key away, and the one above it when nothing else is in there.
func regDrop(user bool, path string) error {
	del := func(p string) error {
		up, last := filepath.Split(p)
		k, err := registry.OpenKey(hive(user), strings.TrimSuffix(up, `\`), registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
		if err != nil {
			return err
		}
		defer k.Close()
		return registry.DeleteKey(k, last)
	}
	if err := del(path); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	above := strings.TrimSuffix(filepath.Dir(path), `\`)
	if k, err := registry.OpenKey(hive(user), above, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY); err == nil {
		i, err := k.Stat()
		k.Close()
		if err == nil && i.SubKeyCount == 0 && i.ValueCount == 0 {
			_ = del(above)
		}
	}
	return nil
}

// tellWindows lets the programs that listen know that settings have changed. A hung window is not waited for.
func tellWindows() {
	go func() {
		for _, s := range []string{"Policy", "TraySettings"} {
			var r uintptr
			procSendTimeout.Call(0xffff, 0x1a, 0, uintptr(unsafe.Pointer(u16(s))), 2, 300, uintptr(unsafe.Pointer(&r)))
		}
		procChangeNotify.Call(0x08000000, 0, 0, 0)
	}()
}

// ---- apps from the Store -----------------------------------------------------------------------------

const packagesKey = `Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\Repository\Packages`

// storePackages lists the full names of the Store apps this user has.
func storePackages() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, packagesKey, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	l, _ := k.ReadSubKeyNames(-1)
	return l
}

func copilotGone() bool {
	for _, p := range storePackages() {
		if strings.HasPrefix(p, "Microsoft.Copilot_") {
			return false
		}
	}
	return true
}

// turnCopilot takes the app away from this user, or opens its page in the Store so that it can be fetched again.
func turnCopilot(on bool) error {
	if !on {
		return openSettings("ms-windows-store://pdp/?ProductId=9NHT9RB2F4HD")
	}
	return shell(90*time.Second, "Get-AppxPackage -Name Microsoft.Copilot | Remove-AppxPackage")
}

// shell lets PowerShell do what Windows offers no other way for. The text is always our own, never put together from
// anything a file or a user says.
func shell(limit time.Duration, script string) error {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := quiet(exec.CommandContext(ctx, filepath.Join(env("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; "+script))
	if out, err := c.CombinedOutput(); err != nil {
		return errors.New(lastLine(string(out), err))
	}
	return nil
}
