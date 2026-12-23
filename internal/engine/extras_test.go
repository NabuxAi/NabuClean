package engine

import "testing"

func TestExtras(t *testing.T) {
	p := newPC(t)
	r, ev := p.job("scan", "windows", nil)
	x, ok := r.(Extras)
	if !ok || len(x.Switches) < 15 || x.Squeeze == nil || x.Space == nil || x.Crashes == nil || x.Menu == nil || x.Devices == nil || x.Names.List == nil || x.Boots.List == nil || x.Boots.Slow == nil {
		t.Fatalf("%v %+v", ev.Error, x)
	}
	if Digest(x) == nil {
		t.Error("no numbers")
	}
	r, _ = p.job("run", "windows", map[string]any{"items": []string{"zip:nothing", "unzip:nothing", "drv:oem1.inf"}})
	o := r.(*Outcome)
	if len(o.Failed) != 3 || len(o.Items) != 0 || o.Bytes != 0 {
		t.Errorf("things that do not exist: %+v", o)
	}
}
