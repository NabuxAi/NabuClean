package engine

import (
	"cmp"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var procLoadIndirect = windows.NewLazySystemDLL("shlwapi.dll").NewProc("SHLoadIndirectString")

// regTidy takes a key away when nothing is left in it.
func regTidy(user bool, path string) {
	k, err := registry.OpenKey(hive(user), path, registry.QUERY_VALUE|registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return
	}
	in, err := k.Stat()
	k.Close()
	if err == nil && in.SubKeyCount == 0 && in.ValueCount == 0 {
		up, last := filepath.Split(path)
		if k, err := registry.OpenKey(hive(user), strings.TrimSuffix(up, `\`), registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY); err == nil {
			_ = registry.DeleteKey(k, last)
			k.Close()
		}
	}
}

// What kinds of files and which commands there are stands in two places: for this user, and for everybody.
var classRoots = []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE}

func classKeys(path string) []string {
	var out []string
	for _, root := range classRoots {
		k, err := registry.OpenKey(root, classesKey+path, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
		if err != nil {
			continue
		}
		l, _ := k.ReadSubKeyNames(-1)
		k.Close()
		for _, n := range l {
			if !slices.ContainsFunc(out, func(x string) bool { return strings.EqualFold(x, n) }) {
				out = append(out, n)
			}
		}
	}
	return out
}

func classHas(path, name string) bool {
	return slices.ContainsFunc(classRoots, func(root registry.Key) bool {
		k, err := registry.OpenKey(root, classesKey+path, registry.QUERY_VALUE|registry.WOW64_64KEY)
		if err != nil {
			return false
		}
		defer k.Close()
		_, _, err = k.GetValue(name, nil)
		return err == nil
	})
}

func classText(path, name string) string {
	return cmp.Or(regText(classRoots[0], classesKey+path, name), regText(classRoots[1], classesKey+path, name))
}

// spoken turns "@file,-12" and "@{package?ms-resource://…}" into the words behind it.
func spoken(s string) string {
	if !strings.HasPrefix(s, "@") {
		return s
	}
	var buf [512]uint16
	if r, _, _ := procLoadIndirect.Call(uintptr(unsafe.Pointer(u16(s))), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0); r != 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:])
}

// menuItems lists what programs have added to the menu of the right mouse button.
func menuItems(ctx context.Context) []MenuItem {
	out := []MenuItem{}
	end := lap("menu entries")
	byID := map[string]int{}
	add := func(id, where string, first func() (MenuItem, bool)) *MenuItem {
		i, ok := byID[id]
		if !ok {
			m, ok := first()
			if !ok {
				byID[id] = -1
				return nil
			}
			m.ID, i = id, len(out)
			byID[id] = i
			out = append(out, m)
		}
		if i < 0 {
			return nil
		}
		if where != "" && !slices.Contains(out[i].Where, where) {
			out[i].Where = append(out[i].Where, where)
		}
		return &out[i]
	}
	blocked := map[string]bool{}
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		if k, err := registry.OpenKey(root, blockedKey, registry.QUERY_VALUE|registry.WOW64_64KEY); err == nil {
			l, _ := k.ReadValueNames(-1)
			k.Close()
			for _, n := range l {
				blocked[strings.ToLower(n)] = true
			}
		}
	}
	windir := env("SystemRoot")
	installed := programsOnce()
	files := map[string]string{} // id to the program file that shows its face
	owner := func(file string) (program, bool) {
		for _, p := range installed {
			if p.Path != "" && len(p.Path) > 4 && within(file, p.Path) {
				return p, true
			}
		}
		return program{}, false
	}

	for _, place := range menuPlaces {
		// parts that are loaded into the Explorer
		const handlers = `\shellex\ContextMenuHandlers`
		for _, n := range classKeys(place.key + handlers) {
			class := strings.TrimSpace(classText(place.key+handlers+`\`+n, ""))
			if !classID.MatchString(class) {
				class = n
			}
			if !classID.MatchString(class) {
				continue
			}
			if ctx.Err() != nil {
				return out
			}
			low := strings.ToLower(class)
			add(low, place.where, func() (MenuItem, bool) {
				m := MenuItem{class: class, On: !blocked[low], Known: menuOfWindows[low]}
				if m.Known != "" {
					m.Name = strings.Trim(n, "{}")
					return m, true
				}
				file := expand(strings.Trim(classText(`CLSID\`+class+`\InprocServer32`, ""), `"`))
				if !filepath.IsAbs(file) || !exists(file) {
					return m, false
				}
				name, maker := described(file)
				if within(file, windir) && (maker == "" || strings.HasPrefix(maker, "Microsoft")) {
					return m, false
				}
				m.Name, m.Maker = name, maker
				if p, ok := owner(file); ok {
					m.Name, m.Maker, m.Icon = p.Name, cmp.Or(p.Publisher, maker), iconOf(p.picture)
				} else if m.Name == "" && !classID.MatchString(n) {
					m.Name = n
				}
				if m.Icon == "" {
					files[low] = biggestProgram(filepath.Dir(file))
				}
				return m, m.Name != ""
			})
		}
		// simple commands
		for _, n := range classKeys(place.key + `\shell`) {
			if ctx.Err() != nil {
				return out
			}
			key := place.key + `\shell\` + n
			picture := classText(key, "Icon")
			file, _ := commandFile(classText(key+`\command`, ""))
			if file == "" && (classHas(key, "SubCommands") || classHas(key, "ExtendedSubCommandsKey")) {
				file, _ = commandFile(strings.Split(picture, ",")[0])
			}
			if !filepath.IsAbs(file) || within(file, windir) || !exists(file) {
				continue
			}
			if slices.ContainsFunc([]string{"Extended", "ProgrammaticAccessOnly", "HideBasedOnVelocityId", "ShowBasedOnVelocityId"}, func(v string) bool { return classHas(key, v) }) {
				continue // hardly ever seen
			}
			name := strings.ReplaceAll(cmp.Or(spoken(cmp.Or(classText(key, "MUIVerb"), classText(key, ""))), n), "&", "")
			id := "verb:" + strings.ToLower(name+"|"+file)
			m := add(id, place.where, func() (MenuItem, bool) {
				files[id] = file
				return MenuItem{Name: name, Icon: iconOf(picture), On: true}, true
			})
			m.verbs = append(m.verbs, key)
			m.On = m.On && !classHas(key, hiddenVerb)
		}
	}

	// apps from the Store, which fill the short menu of Windows 11
	end()
	end = lap("menu store")
	for _, p := range storePackages() {
		if ctx.Err() != nil {
			return out
		}
		key := packagesKey + `\` + p
		root := regText(registry.CURRENT_USER, key, "PackageRootFolder")
		if !filepath.IsAbs(root) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, "AppxManifest.xml"))
		if err != nil || len(b) > 4<<20 {
			continue
		}
		manifest := string(b)
		for class, where := range menuOfPackage(manifest) {
			for _, w := range where {
				add(class, w, func() (MenuItem, bool) {
					m := MenuItem{class: class, On: !blocked[class], Icon: packageLogo(root, manifest), Maker: makerOfPackage(p, manifest, spoken)}
					m.Name = cmp.Or(ofPackage(p, regText(registry.CURRENT_USER, key, "DisplayName"), spoken), friendly(p))
					return m, true
				})
			}
		}
	}

	end()
	end = lap("menu icons")
	defer func() { end() }()
	var ask []string
	for _, f := range files {
		ask = append(ask, f)
	}
	all := faces(ctx, ask, 5*time.Second, func(string) {})
	for id, f := range files {
		if i := byID[id]; i >= 0 && i < len(out) {
			x := all[strings.ToLower(f)]
			out[i].Icon, out[i].Maker = cmp.Or(out[i].Icon, x.icon), cmp.Or(out[i].Maker, x.maker)
		}
	}
	sortMenu(out)
	return out
}

// biggestProgram looks beside a part for the program it belongs to. The biggest one is hardly ever the uninstaller.
func biggestProgram(dir string) string {
	for range 2 {
		best, size := "", int64(0)
		l, _ := os.ReadDir(dir)
		for _, x := range l {
			if strings.EqualFold(filepath.Ext(x.Name()), ".exe") && !strings.HasPrefix(strings.ToLower(x.Name()), "unins") {
				if in, err := x.Info(); err == nil && in.Size() > size {
					best, size = filepath.Join(dir, x.Name()), in.Size()
				}
			}
		}
		if best != "" {
			return best
		}
		dir = filepath.Dir(dir)
	}
	return ""
}

// packageLogo reads the small picture of an app from the Store.
func packageLogo(root, manifest string) string {
	m := smallLogo.FindStringSubmatch(manifest)
	if m == nil {
		return ""
	}
	file := filepath.Join(root, m[1])
	if !within(file, root) {
		return ""
	}
	base, ext := strings.TrimSuffix(file, filepath.Ext(file)), filepath.Ext(file)
	for _, s := range []string{".targetsize-48_altform-unplated", ".targetsize-48", ".scale-200", ".scale-100", ""} {
		if b, err := os.ReadFile(base + s + ext); err == nil && len(b) > 8 && len(b) < 96<<10 && strings.HasPrefix(string(b), "\x89PNG") {
			return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
		}
	}
	return ""
}
