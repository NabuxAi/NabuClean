package engine

import (
	"errors"
	"slices"
	"sync"
)

// Switch is one thing about Windows that can be set right with a click. On always means the better state: the
// advertising is gone, the button is back.
type Switch struct {
	ID     string `json:"id"`
	Group  string `json:"group"`
	On     bool   `json:"on"`
	Want   bool   `json:"want,omitempty"` // we recommend it to everybody
	Locked bool   `json:"locked,omitempty"`
	After  string `json:"after,omitempty"` // what has to start again before it shows: "explorer" or "windows"
}

// regValue is one value in the registry of Windows.
type regValue struct {
	user  bool // belongs to the user, otherwise to the PC
	path  string
	name  string
	good  any // uint32 or string; nil: the key itself has to be there
	plain any // what counts for Windows while nothing is written; nil: nothing does, so the value goes away again
}

func (v regValue) isGood() bool {
	if v.good == nil {
		return regHas(v.user, v.path)
	}
	got, ok := regRead(v.user, v.path, v.name)
	if !ok {
		got = v.plain
	}
	return got == v.good
}

type knob struct {
	id, group string
	want      bool
	admin     bool
	min, max  int // builds of Windows that know it
	after     string
	values    []regValue
	same      []regValue // the user may have set it in the Settings of Windows, which writes to another place
	state     func() bool
	turn      func(on bool) error
}

const (
	cdmKey      = `Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager`
	explorerKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`
	policyKey   = `Software\Policies\Microsoft\Windows\`
	oldMenuKey  = `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}`
)

func ofUser(path, name string, good, plain any) regValue {
	return regValue{true, path, name, good, plain}
}
func ofPC(path, name string, good, plain any) regValue {
	return regValue{false, path, name, good, plain}
}

const no, yep = uint32(0), uint32(1)

// knobs are the switches. Names and values are those of Windows' own Settings and of the policies Microsoft describes,
// nothing is patched and no service is stopped.
var knobs = []knob{
	// advertising
	{id: "start_ads", group: "ads", want: true, values: []regValue{ofUser(explorerKey, "Start_IrisRecommendations", no, yep), ofUser(cdmKey, "SubscribedContent-338388Enabled", no, yep), ofUser(cdmKey, "SystemPaneSuggestionsEnabled", no, yep)}},
	{id: "silent_apps", group: "ads", want: true, values: []regValue{ofUser(cdmKey, "SilentInstalledAppsEnabled", no, yep), ofUser(cdmKey, "PreInstalledAppsEnabled", no, yep), ofUser(cdmKey, "OemPreInstalledAppsEnabled", no, yep)}},
	{id: "lock_ads", group: "ads", want: true, values: []regValue{ofUser(cdmKey, "RotatingLockScreenOverlayEnabled", no, yep), ofUser(cdmKey, "SubscribedContent-338387Enabled", no, yep)}},
	{id: "settings_ads", group: "ads", want: true, values: []regValue{ofUser(cdmKey, "SubscribedContent-338393Enabled", no, yep), ofUser(cdmKey, "SubscribedContent-353694Enabled", no, yep), ofUser(cdmKey, "SubscribedContent-353696Enabled", no, yep)}},
	{id: "tips", group: "ads", want: true, values: []regValue{ofUser(cdmKey, "SubscribedContent-338389Enabled", no, yep), ofUser(cdmKey, "SoftLandingEnabled", no, yep), ofUser(cdmKey, "SubscribedContent-310093Enabled", no, yep), ofUser(`Software\Microsoft\Windows\CurrentVersion\UserProfileEngagement`, "ScoobeSystemSettingEnabled", no, yep)}},
	{id: "explorer_ads", group: "ads", want: true, values: []regValue{ofUser(explorerKey, "ShowSyncProviderNotifications", no, yep)}},
	{id: "search_ads", group: "ads", want: true, after: "explorer", values: []regValue{ofUser(`Software\Microsoft\Windows\CurrentVersion\SearchSettings`, "IsDynamicSearchBoxEnabled", no, yep)}},
	{id: "search_web", group: "ads", want: true, admin: true, after: "explorer", values: []regValue{ofUser(policyKey+`Explorer`, "DisableSearchBoxSuggestions", yep, nil)}},
	// tracking
	{id: "ad_id", group: "privacy", want: true, values: []regValue{ofUser(`Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo`, "Enabled", no, yep)}},
	{id: "telemetry", group: "privacy", want: true, admin: true, values: []regValue{ofPC(policyKey+`DataCollection`, "AllowTelemetry", yep, nil)}, same: []regValue{ofPC(`Software\Microsoft\Windows\CurrentVersion\Policies\DataCollection`, "AllowTelemetry", yep, uint32(3))}},
	{id: "tailored", group: "privacy", want: true, values: []regValue{ofUser(`Software\Microsoft\Windows\CurrentVersion\Privacy`, "TailoredExperiencesWithDiagnosticDataEnabled", no, yep)}},
	{id: "typing", group: "privacy", want: true, values: []regValue{ofUser(`Software\Microsoft\Input\TIPC`, "Enabled", no, yep), ofUser(`Software\Microsoft\InputPersonalization`, "RestrictImplicitInkCollection", yep, no), ofUser(`Software\Microsoft\InputPersonalization`, "RestrictImplicitTextCollection", yep, no)}},
	{id: "activity_feed", group: "privacy", want: true, admin: true, values: []regValue{ofPC(policyKey+`System`, "PublishUserActivities", no, nil), ofPC(policyKey+`System`, "UploadUserActivities", no, nil)}},
	{id: "sharing", group: "privacy", want: true, admin: true, values: []regValue{ofPC(policyKey+`DeliveryOptimization`, "DODownloadMode", uint32(99), nil)}, same: []regValue{ofPC(policyKey+`DeliveryOptimization`, "DODownloadMode", no, nil)}},
	{id: "feedback", group: "privacy", want: true, values: []regValue{ofUser(`Software\Microsoft\Siuf\Rules`, "NumberOfSIUFInPeriod", no, nil)}},
	{id: "languages", group: "privacy", want: true, values: []regValue{ofUser(`Control Panel\International\User Profile`, "HttpAcceptLanguageOptOut", yep, nil)}},
	{id: "launches", group: "privacy", values: []regValue{ofUser(explorerKey, "Start_TrackProgs", no, yep)}},
	// artificial intelligence
	{id: "recall", group: "ai", want: true, admin: true, min: 26100, values: []regValue{ofPC(policyKey+`WindowsAI`, "DisableAIDataAnalysis", yep, nil)}},
	{id: "click_to_do", group: "ai", want: true, admin: true, min: 26100, values: []regValue{ofPC(policyKey+`WindowsAI`, "DisableClickToDo", yep, nil)}},
	{id: "copilot", group: "ai", min: 19041, state: copilotGone, turn: turnCopilot},
	{id: "ai_apps", group: "ai", admin: true, min: 22621, values: []regValue{ofPC(`Software\Policies\WindowsNotepad`, "DisableAIFeatures", yep, nil), ofPC(paintKey, "DisableCocreator", yep, nil), ofPC(paintKey, "DisableGenerativeFill", yep, nil), ofPC(paintKey, "DisableImageCreator", yep, nil)}},
	// comfort: a matter of taste, so nothing here is recommended
	{id: "extensions", group: "comfort", after: "explorer", values: []regValue{ofUser(explorerKey, "HideFileExt", no, yep)}},
	{id: "old_menu", group: "comfort", min: 22000, after: "explorer", values: []regValue{{user: true, path: oldMenuKey + `\InprocServer32`}}},
	{id: "end_task", group: "comfort", min: 22631, values: []regValue{ofUser(explorerKey+`\TaskbarDeveloperSettings`, "TaskbarEndTask", yep, no)}},
	{id: "taskbar_left", group: "comfort", min: 22000, values: []regValue{ofUser(explorerKey, "TaskbarAl", no, yep)}},
	{id: "widgets", group: "comfort", admin: true, min: 22000, after: "explorer", values: []regValue{ofPC(`Software\Policies\Microsoft\Dsh`, "AllowNewsAndInterests", no, nil)}},
	{id: "this_pc", group: "comfort", values: []regValue{ofUser(explorerKey, "LaunchTo", yep, uint32(2))}},
	{id: "sticky_keys", group: "comfort", after: "windows", values: []regValue{ofUser(`Control Panel\Accessibility\StickyKeys`, "Flags", "506", "510")}},
	{id: "game_dvr", group: "comfort", values: []regValue{ofUser(`System\GameConfigStore`, "GameDVR_Enabled", no, yep), ofUser(`Software\Microsoft\Windows\CurrentVersion\GameDVR`, "AppCaptureEnabled", no, yep)}},
	{id: "edge_idle", group: "comfort", admin: true, values: []regValue{ofPC(`Software\Policies\Microsoft\Edge`, "StartupBoostEnabled", no, nil), ofPC(`Software\Policies\Microsoft\Edge`, "BackgroundModeEnabled", no, nil)}},
	{id: "long_paths", group: "comfort", admin: true, after: "windows", values: []regValue{ofPC(`SYSTEM\CurrentControlSet\Control\FileSystem`, "LongPathsEnabled", yep, no)}},
}

const paintKey = `Software\Microsoft\Windows\CurrentVersion\Policies\Paint`

func (k knob) isOn() bool {
	if k.state != nil {
		return k.state()
	}
	good := func(l []regValue) bool {
		return len(l) > 0 && !slices.ContainsFunc(l, func(v regValue) bool { return !v.isGood() })
	}
	return good(k.values) || good(k.same)
}

func (k knob) known(build int) bool {
	return build >= k.min && (k.max == 0 || build <= k.max)
}

func (k knob) show() Switch {
	return Switch{ID: k.id, Group: k.group, On: k.isOn(), Want: k.want, Locked: k.admin && !elevated(), After: k.after}
}

func switches() []Switch {
	l := []Switch{}
	build := windowsBuild()
	for _, k := range knobs {
		if k.known(build) {
			l = append(l, k.show())
		}
	}
	return l
}

// before is what stood in the registry before we wrote there.
type before struct {
	There bool    `json:"there"`
	Num   *uint32 `json:"num,omitempty"`
	Text  *string `json:"text,omitempty"`
}

func (b before) value() any {
	switch {
	case !b.There:
		return nil
	case b.Num != nil:
		return *b.Num
	case b.Text != nil:
		return *b.Text
	}
	return nil
}

var switching sync.Mutex

var errRefused = errors.New("Windows kept its own setting")

// Switched is the answer to the turning of switches.
type Switched struct {
	Switches []Switch `json:"switches"`
	Refused  []string `json:"refused"`
}

func (e *Engine) setSwitches(ids []string, on bool) (Switched, error) {
	switching.Lock()
	defer switching.Unlock()
	old := map[string]map[string]before{} // switch, place in the registry
	e.load("switches.json", &old)
	out := Switched{Refused: []string{}}
	build := windowsBuild()
	for _, id := range ids {
		i := slices.IndexFunc(knobs, func(k knob) bool { return k.id == id && k.known(build) })
		if i < 0 {
			return out, errUnknown
		}
		k := knobs[i]
		err := errors.New("needs administrator rights")
		if !k.admin || elevated() {
			err = k.set(on, old)
			// written down at once, so that nothing is forgotten when the program ends here
			if e2 := e.save("switches.json", old); err == nil {
				err = e2
			}
		}
		if err != nil {
			e.Note("switch " + id + ": " + err.Error())
			out.Refused = append(out.Refused, id)
		}
		out.Switches = append(out.Switches, k.show())
	}
	tellWindows()
	return out, nil
}

func (k knob) set(on bool, old map[string]map[string]before) error {
	if k.isOn() == on {
		return nil
	}
	if k.turn != nil {
		return k.turn(on)
	}
	var errs []error
	if on {
		if old[k.id] == nil {
			old[k.id] = map[string]before{}
		}
		for _, v := range k.values {
			if v.isGood() {
				continue
			}
			b := before{}
			if v.good == nil {
				errs = append(errs, regMake(v.user, v.path))
			} else {
				if got, ok := regRead(v.user, v.path, v.name); ok {
					switch x := got.(type) {
					case uint32:
						b = before{There: true, Num: &x}
					case string:
						b = before{There: true, Text: &x}
					}
				}
				errs = append(errs, regWrite(v.user, v.path, v.name, v.good))
			}
			old[k.id][v.path+`\`+v.name] = b
		}
	} else {
		for _, v := range append(slices.Clone(k.values), k.same...) {
			if v.good == nil {
				errs = append(errs, regDrop(v.user, v.path))
				continue
			}
			if !v.isGood() {
				continue
			}
			back := old[k.id][v.path+`\`+v.name].value()
			if back == nil || back == v.good {
				back = v.plain
			}
			if back == nil {
				errs = append(errs, regDelete(v.user, v.path, v.name))
			} else {
				errs = append(errs, regWrite(v.user, v.path, v.name, back))
			}
		}
		delete(old, k.id)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	if k.isOn() != on {
		return errRefused
	}
	return nil
}
