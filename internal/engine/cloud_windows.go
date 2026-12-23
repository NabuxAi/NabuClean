package engine

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// syncRoots lists the cloud folders that Windows knows as such: OneDrive, Dropbox, iCloud and others.
func syncRoots() []CloudAccount {
	var out []CloudAccount
	add := func(id, name, path string) {
		path = expand(path)
		if path == "" || !isDir(path) {
			return
		}
		for _, a := range out {
			if samePath(a.Path, path) {
				return
			}
		}
		out = append(out, CloudAccount{ID: id, Name: name, Path: filepath.Clean(path)})
	}
	sid := ""
	if u, err := windows.GetCurrentProcessToken().GetTokenUser(); err == nil {
		sid = u.User.Sid.String()
	}
	const key = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\SyncRootManager`
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, key, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			path := regText(registry.LOCAL_MACHINE, key+`\`+n+`\UserSyncRoots`, sid)
			name := regText(registry.LOCAL_MACHINE, key+`\`+n, "DisplayNameResource")
			if name == "" || strings.HasPrefix(name, "@") {
				name, _, _ = strings.Cut(n, "!")
			}
			add("sync:"+n, name, path)
		}
	}
	const one = `Software\Microsoft\OneDrive\Accounts`
	if k, err := registry.OpenKey(registry.CURRENT_USER, one, registry.ENUMERATE_SUB_KEYS); err == nil {
		names, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range names {
			add("onedrive:"+n, "OneDrive", regText(registry.CURRENT_USER, one+`\`+n, "UserFolder"))
		}
	}
	return out
}

func setOnlineOnly(p string) error {
	n := u16(rawPath(p))
	a, err := windows.GetFileAttributes(n)
	if err != nil {
		return err
	}
	return windows.SetFileAttributes(n, a&^attrPinned|attrUnpinned)
}

func isOnlineOnly(p string) bool {
	a, err := windows.GetFileAttributes(u16(rawPath(p)))
	return err == nil && a&(attrRecallData|attrRecallOpen|attrOffline) != 0
}
