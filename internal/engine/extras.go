package engine

import (
	"context"
	"errors"
	"strings"
	"sync"
)

// Extras is what only a PC with Windows needs: the page "Windows".
type Extras struct {
	Switches []Switch     `json:"switches"`
	Squeeze  []Squeezable `json:"squeeze"`
	Later    int          `json:"later"` // so many programs were not looked at this time
	Space    []Hidden     `json:"space"`
	Names    NameServers  `json:"names"`
	Boots    Boots        `json:"boots"`
	Crashes  []Crash      `json:"crashes"`
	Menu     []MenuItem   `json:"menu"`
	Devices  []Device     `json:"devices"`
	Bytes    int64        `json:"bytes"` // the room that can be won
}

func (e *Engine) scanWindows(ctx context.Context, r *reporter, _ jobArgs) (any, error) {
	x := Extras{}
	parts := []struct {
		name  string
		share float64 // how long it takes, roughly
		do    func()
	}{
		{"switches", 0.02, func() { x.Switches = switches() }},
		{"names", 0.2, func() { x.Names = e.nameServers(ctx) }},
		{"boots", 0.08, func() { x.Boots = boots(ctx, r) }},
		{"crashes", 0.08, func() { x.Crashes = crashes(ctx, r) }},
		{"menu", 0.08, func() { x.Menu = menuItems(ctx) }},
		{"devices", 0.04, func() { x.Devices = brokenDevices() }},
		{"space", 0.15, func() { x.Space = e.hiddenSpace(ctx, r) }},
		{"squeeze", 0.35, func() { x.Squeeze, x.Later = e.squeezeList(ctx, r) }},
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sum := 0.0
	for _, p := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			end := lap("windows " + p.name)
			p.do()
			end()
			mu.Lock()
			sum += p.share
			r.at(sum)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, nil
	}
	hidden, squeezable := map[string]Hidden{}, map[string]Squeezable{}
	for _, h := range x.Space {
		hidden[h.ID] = h
		x.Bytes += h.Bytes
	}
	for _, s := range x.Squeeze {
		squeezable[s.ID] = s
		if !s.Done {
			x.Bytes += s.Bytes
		}
	}
	e.keep(ctx, func() { e.hidden, e.squeezable = hidden, squeezable })
	return x, nil
}

func (e *Engine) runWindows(ctx context.Context, r *reporter, a jobArgs) (any, error) {
	done := []string{}
	for i, id := range a.Items {
		if ctx.Err() != nil {
			break
		}
		r.begin(id)
		var won int64
		var err error
		if back, ok := strings.CutPrefix(id, "un"); ok && strings.HasPrefix(back, "zip:") {
			won, err = e.squeeze(ctx, r, back, false)
		} else if strings.HasPrefix(id, "zip:") {
			won, err = e.squeeze(ctx, r, id, true)
		} else {
			won, err = e.freeHidden(ctx, r, id)
		}
		if won > 0 {
			r.bytes.Add(won)
		}
		if err == nil {
			done = append(done, id)
			r.count.Add(1)
		} else if !errors.Is(err, context.Canceled) {
			e.Note("windows " + id + ": " + err.Error())
		}
		r.end(id, err)
		r.at(float64(i+1) / float64(len(a.Items)))
	}
	return r.outcome(done), nil
}
