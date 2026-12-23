package engine

import (
	"cmp"
	"context"
	"html"
	"regexp"
	"slices"
	"strings"
)

// MenuItem is something a program has put into the menu of the right mouse button.
type MenuItem struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Maker string   `json:"maker,omitempty"`
	Icon  string   `json:"icon,omitempty"`
	Where []string `json:"where"`           // files, folders, back (the empty part of a window) or drives
	Known string   `json:"known,omitempty"` // a part of Windows itself, the window has a name for it
	On    bool     `json:"on"`
	verbs []string // the keys of a simple command, below Software\Classes
	class string   // or the number of a part that is loaded into the Explorer
}

// menuPlaces: where a program can register for the menu, and for what.
var menuPlaces = []struct{ key, where string }{
	{`*`, "files"}, {`AllFilesystemObjects`, "files"}, {`Folder`, "folders"}, {`Directory`, "folders"},
	{`Directory\Background`, "back"}, {`DesktopBackground`, "back"}, {`Drive`, "drives"},
}

// menuOfWindows are the parts of Windows itself that many people never use. Everything else of Microsoft's stays out of
// the list, because copying and opening files is done by such parts too.
var menuOfWindows = map[string]string{
	"{e2bf9676-5f8f-435c-97eb-11607a5bedf7}": "share", "{f81e9010-6ea4-11ce-a7ff-00aa003ca9f6}": "access",
	"{3dad6c5d-2167-4cae-9914-f99e41c12cfa}": "library", "{596ab062-b4d2-4215-9f74-e9109b0a8153}": "versions",
	"{7ad84985-87b4-4a16-be58-8b72a5b390f7}": "cast", "{1d27f844-3a1f-4410-85ac-14651078412d}": "compat",
}

var (
	classID     = regexp.MustCompile(`(?i)^\{[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\}$`)
	menuType    = regexp.MustCompile(`(?s)<(?:\w+:)?ItemType\b[^>]*?\bType="([^"]*)"[^>]*>(.*?)</(?:\w+:)?ItemType>`)
	menuVerb    = regexp.MustCompile(`(?s)<(?:\w+:)?Verb\b[^>]*?\bClsid="\{?([0-9A-Fa-f-]{36})\}?"`)
	menuClassic = regexp.MustCompile(`(?s)<(?:\w+:)?ExtensionHandler\b([^>]*)>`)
	anyType     = regexp.MustCompile(`\bType="([^"]*)"`)
	anyClass    = regexp.MustCompile(`\bClsid="\{?([0-9A-Fa-f-]{36})\}?"`)
	smallLogo   = regexp.MustCompile(`\bSquare44x44Logo="([^"]+)"`)
	madeBy      = regexp.MustCompile(`<PublisherDisplayName>\s*([^<]*?)\s*</PublisherDisplayName>`)
	nextWord    = regexp.MustCompile(`([\p{Ll}\d])(\p{Lu})|(\p{Lu})(\p{Lu}\p{Ll})`)
)

const shortResource = "ms-resource:"

// resourceNames puts a short name such as "ms-resource:AppName" into the full ones Windows understands. An app can keep
// its words in one of two places. Nothing comes back for a name that is written out.
func resourceNames(full, s string) []string {
	if len(s) < len(shortResource) || !strings.EqualFold(s[:len(shortResource)], shortResource) {
		return nil
	}
	name, _, _ := strings.Cut(full, "_")
	key := s[len(shortResource):]
	var l []string
	switch {
	case strings.HasPrefix(key, "///"):
		l = []string{"//" + name + key[2:]}
	case strings.HasPrefix(key, "//"):
		l = []string{key}
	case strings.HasPrefix(key, "/"):
		l = []string{"//" + name + key}
	default:
		l = []string{"//" + name + "/resources/" + key, "//" + name + "/" + key}
	}
	for i := range l {
		l[i] = "@{" + full + "?" + shortResource + l[i] + "}"
	}
	return l
}

// ofPackage gives the words of an app from the Store, which can stand in its resources. say asks Windows for those.
func ofPackage(full, s string, say func(string) string) string {
	l := resourceNames(full, s)
	if l == nil {
		return say(s)
	}
	for _, x := range l {
		if t := strings.TrimSpace(say(x)); t != "" && resourceNames(full, t) == nil {
			return t
		}
	}
	return ""
}

// friendly makes a name out of the one a package has: "Microsoft.WindowsNotepad_11.2…" becomes "Windows Notepad".
func friendly(full string) string {
	name, _, _ := strings.Cut(full, "_")
	l := strings.Split(name, ".")
	name = l[len(l)-1]
	if len(l) > 1 && slices.Contains([]string{"", "app", "desktop", "client"}, strings.ToLower(name)) {
		name = l[len(l)-2]
	}
	return strings.TrimSpace(strings.ReplaceAll(nextWord.ReplaceAllString(name, "$1$3 $2$4"), "-", " "))
}

func makerOfPackage(full, manifest string, say func(string) string) string {
	if m := madeBy.FindStringSubmatch(manifest); m != nil {
		return ofPackage(full, html.UnescapeString(m[1]), say)
	}
	return ""
}

func menuWhere(kind string) string {
	switch strings.ToLower(kind) {
	case "directory", "folder":
		return "folders"
	case `directory\background`, "desktopbackground":
		return "back"
	case "drive":
		return "drives"
	}
	return "files" // "*" or an ending such as ".jpg"
}

// menuOfPackage reads which parts an app from the Store brings for the menu: the number of the part to its places.
func menuOfPackage(manifest string) map[string][]string {
	out := map[string][]string{}
	add := func(class, kind string) {
		class = "{" + strings.ToLower(class) + "}"
		if w := menuWhere(kind); classID.MatchString(class) && !slices.Contains(out[class], w) {
			out[class] = append(out[class], w)
		}
	}
	if !strings.Contains(manifest, "ontextMenu") {
		return out
	}
	for _, t := range menuType.FindAllStringSubmatch(manifest, -1) {
		for _, v := range menuVerb.FindAllStringSubmatch(t[2], -1) {
			add(v[1], t[1])
		}
	}
	for _, h := range menuClassic.FindAllStringSubmatch(manifest, -1) {
		if t, c := anyType.FindStringSubmatch(h[1]), anyClass.FindStringSubmatch(h[1]); t != nil && c != nil {
			add(c[1], t[1])
		}
	}
	return out
}

func sortMenu(l []MenuItem) {
	order := []string{"files", "folders", "back", "drives"}
	for i := range l {
		slices.SortFunc(l[i].Where, func(a, b string) int {
			return cmp.Compare(slices.Index(order, a), slices.Index(order, b))
		})
	}
	slices.SortFunc(l, func(a, b MenuItem) int {
		return cmp.Or(compareBool(a.Known != "", b.Known != ""), cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
}

// setMenu shows or hides entries for this user. Nothing is taken out of the programs, so it always comes back.
func (e *Engine) setMenu(ids []string, on bool) ([]MenuItem, error) {
	switching.Lock()
	defer switching.Unlock()
	l := menuItems(context.Background())
	for _, id := range ids {
		i := slices.IndexFunc(l, func(m MenuItem) bool { return m.ID == id })
		if i < 0 {
			return nil, errUnknown
		}
		if l[i].On == on {
			continue
		}
		if err := l[i].turn(on); err != nil {
			e.Note("menu " + id + ": " + err.Error())
		}
	}
	tellWindows()
	return menuItems(context.Background()), nil
}

const (
	blockedKey = `Software\Microsoft\Windows\CurrentVersion\Shell Extensions\Blocked`
	classesKey = `Software\Classes\`
	hiddenVerb = "LegacyDisable"
)

func (m MenuItem) turn(on bool) error {
	if m.class != "" {
		if on {
			return regDelete(true, blockedKey, m.class)
		}
		return regWrite(true, blockedKey, m.class, m.Name)
	}
	for _, v := range m.verbs {
		if !on {
			if err := regWrite(true, classesKey+v, hiddenVerb, ""); err != nil {
				return err
			}
			continue
		}
		if err := regDelete(true, classesKey+v, hiddenVerb); err != nil {
			return err
		}
		regTidy(true, classesKey+v)
	}
	return nil
}
