package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func (p *pc) turn(on bool, ids ...string) map[string]Switch {
	p.t.Helper()
	b, _ := json.Marshal(map[string]any{"ids": ids, "enabled": on})
	r, err := p.e.Call("Switch", b)
	if err != nil {
		p.t.Fatal(err)
	}
	m := map[string]Switch{}
	for _, s := range r.(Switched).Switches {
		m[s.ID] = s
	}
	for _, id := range r.(Switched).Refused {
		s := m[id]
		s.After = "refused"
		m[id] = s
	}
	return m
}

func TestSwitches(t *testing.T) {
	p := newPC(t)
	reg := func(path, name string) any { v, _ := regRead(true, path, name); return v }
	keep := map[string]any{}
	for _, k := range knobs { // under Wine this is a real registry, so everything is put back
		for _, v := range k.values {
			if v.user {
				keep[v.path+"|"+v.name], _ = regRead(true, v.path, v.name)
			}
		}
	}
	t.Cleanup(func() {
		for k, v := range keep {
			if path, name, _ := strings.Cut(k, "|"); v == nil {
				_ = regDelete(true, path, name)
			} else {
				_ = regWrite(true, path, name, v)
			}
		}
	})
	seen := map[string]bool{}
	for _, k := range knobs {
		if seen[k.id] || k.group == "" || (len(k.values) == 0) != (k.turn != nil) {
			t.Errorf("switch %s is not complete", k.id)
		}
		seen[k.id] = true
		if k.want && k.group == "comfort" {
			t.Errorf("%s is a matter of taste and not recommended", k.id)
		}
		for _, v := range k.values {
			if !k.admin && !v.user {
				t.Errorf("%s writes for the whole PC without administrator rights", k.id)
			}
			if !k.admin && strings.HasPrefix(strings.ToLower(v.path), `software\policies`) {
				t.Errorf("%s: only administrators may write policies", k.id)
			}
		}
	}

	// two of the three places were set by hand before, one of them to the good value
	_ = regWrite(true, cdmKey, "SubscribedContent-338388Enabled", no)
	_ = regWrite(true, cdmKey, "SystemPaneSuggestionsEnabled", uint32(7))
	_ = regDelete(true, explorerKey, "Start_IrisRecommendations")
	if p.turn(false, "start_ads")["start_ads"].On {
		t.Error("it is on although two of three values are missing")
	}
	if s := p.turn(true, "start_ads")["start_ads"]; !s.On || reg(explorerKey, "Start_IrisRecommendations") != no || reg(cdmKey, "SystemPaneSuggestionsEnabled") != no {
		t.Errorf("turned on: %+v", s)
	}
	if s := p.turn(false, "start_ads")["start_ads"]; s.On || reg(cdmKey, "SystemPaneSuggestionsEnabled") != uint32(7) || reg(explorerKey, "Start_IrisRecommendations") != yep || reg(cdmKey, "SubscribedContent-338388Enabled") != yep {
		t.Errorf("turned off: %+v, %v %v %v", s, reg(cdmKey, "SystemPaneSuggestionsEnabled"), reg(explorerKey, "Start_IrisRecommendations"), reg(cdmKey, "SubscribedContent-338388Enabled"))
	}
	// a value that Windows does not have by itself goes away again
	p.turn(true, "languages")
	if reg(`Control Panel\International\User Profile`, "HttpAcceptLanguageOptOut") != yep {
		t.Error("languages were not turned on")
	}
	p.turn(false, "languages")
	if v := reg(`Control Panel\International\User Profile`, "HttpAcceptLanguageOptOut"); v != nil {
		t.Errorf("languages: %v is still written there", v)
	}
	// a key
	if windowsBuild() >= 22000 {
		if s := p.turn(true, "old_menu")["old_menu"]; !s.On || !regHas(true, oldMenuKey+`\InprocServer32`) {
			t.Errorf("old menu %+v", s)
		}
		if s := p.turn(false, "old_menu")["old_menu"]; s.On || regHas(true, oldMenuKey+`\InprocServer32`) || regHas(true, oldMenuKey) {
			t.Errorf("old menu, back %+v", s)
		}
	}
	// a text
	if s := p.turn(true, "sticky_keys")["sticky_keys"]; !s.On || reg(`Control Panel\Accessibility\StickyKeys`, "Flags") != "506" {
		t.Errorf("sticky keys %+v", s)
	}
	p.turn(false, "sticky_keys")
	// many at once; those that need more rights are named and change nothing
	var ids []string
	for _, s := range switches() {
		if s.Want {
			ids = append(ids, s.ID)
		}
	}
	for id, s := range p.turn(true, ids...) {
		if s.On == s.Locked || (s.After == "refused") != s.Locked {
			t.Errorf("recommended %s: %+v", id, s)
		}
	}
	for id, s := range p.turn(false, ids...) {
		if s.On {
			t.Errorf("%s stays on: %+v", id, s)
		}
	}
	if _, err := p.e.Call("Switch", []byte(`{"ids":["format"],"enabled":true}`)); err == nil {
		t.Error("an unknown switch was accepted")
	}
	groups := []string{}
	for _, s := range switches() {
		if !slices.Contains(groups, s.Group) {
			groups = append(groups, s.Group)
		}
	}
	if !slices.Equal(groups, []string{"ads", "privacy", "ai", "comfort"}) {
		t.Error("groups", groups)
	}
}
