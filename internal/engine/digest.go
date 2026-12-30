package engine

// WantsSolid tells whether the user chose the plain window.
func (e *Engine) WantsSolid() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings.Opaque
}

// Trial is one try of the self-test.
type Trial struct {
	Name string
	Do   func() string
}

// Digest shortens the result of a scan to its numbers, for the self-test. No paths of personal files, no pictures.
func Digest(r any) any {
	switch x := r.(type) {
	case Cleanup:
		m := map[string]any{"bytes": x.Bytes, "recommended": x.Recommended}
		for _, g := range x.Groups {
			l := []map[string]any{}
			for _, i := range g.Items {
				l = append(l, map[string]any{"id": i.ID, "bytes": i.Bytes, "count": i.Count, "selected": i.Selected, "locked": i.Locked, "note": i.Note, "icon": i.Icon != ""})
			}
			m[g.ID] = l
		}
		return m
	case Protection:
		x.Threats = nil
		return x
	case Performance:
		icons := 0
		for _, s := range x.Startup {
			if s.Icon != "" {
				icons++
			}
		}
		return map[string]any{"recommended": x.Recommended, "tasks": x.Tasks, "startup": len(x.Startup), "icons": icons, "processes": len(x.Processes), "uptime": x.Uptime, "memory": x.Memory}
	case Apps:
		icons := 0
		for _, a := range x.Apps {
			if a.Icon != "" {
				icons++
			}
		}
		return map[string]any{"apps": len(x.Apps), "icons": icons, "updates": len(x.Updates), "unknown": x.Unknown}
	case Clutter:
		return map[string]any{"bytes": x.Bytes, "duplicates": x.DupCount, "sets": len(x.Dups), "large": len(x.Large), "downloads": len(x.Downloads)}
	case Extras:
		m := map[string]any{"bytes": x.Bytes, "later": x.Later, "switches": x.Switches, "names": x.Names, "boots": x.Boots, "devices": x.Devices}
		for i := range x.Boots.Slow {
			x.Boots.Slow[i].Icon, x.Boots.Slow[i].Path = "", ""
		}
		zip, space, menu, crashes := []map[string]any{}, []map[string]any{}, []map[string]any{}, []map[string]any{}
		for _, s := range x.Squeeze {
			zip = append(zip, map[string]any{"name": s.Name, "size": s.Size, "bytes": s.Bytes, "game": s.Game, "done": s.Done, "open": s.Open, "icon": s.Icon != ""})
		}
		for _, h := range x.Space {
			space = append(space, map[string]any{"kind": h.Kind, "name": h.Name, "detail": h.Detail, "bytes": h.Bytes, "size": h.Size, "want": h.Want, "restart": h.Restart, "busy": h.Busy, "time": h.Time})
		}
		for _, i := range x.Menu {
			menu = append(menu, map[string]any{"name": i.Name, "maker": i.Maker, "where": i.Where, "on": i.On, "known": i.Known, "icon": i.Icon != ""})
		}
		for _, c := range x.Crashes {
			crashes = append(crashes, map[string]any{"kind": c.Kind, "name": c.Name, "code": c.Code, "why": c.Why, "file": c.File, "count": c.Count})
		}
		m["squeeze"], m["space"], m["menu"], m["crashes"] = zip, space, menu, crashes
		return m
	case Cloud:
		return map[string]any{"bytes": x.Bytes, "accounts": len(x.Accounts)}
	}
	return r
}
