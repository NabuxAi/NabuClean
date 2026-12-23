package engine

// WantsSolid tells whether the user chose the plain window.
func (e *Engine) WantsSolid() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings.Opaque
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
		return map[string]any{"apps": len(x.Apps), "icons": icons, "updates": len(x.Updates)}
	case Clutter:
		return map[string]any{"bytes": x.Bytes, "duplicates": x.DupCount, "sets": len(x.Dups), "large": len(x.Large), "downloads": len(x.Downloads)}
	case Cloud:
		return map[string]any{"bytes": x.Bytes, "accounts": len(x.Accounts)}
	}
	return r
}
