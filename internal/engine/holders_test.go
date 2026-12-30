package engine

import (
	"encoding/json"
	"testing"
)

func (p *pc) held(path string) Held {
	p.t.Helper()
	b, _ := json.Marshal(map[string]string{"path": path})
	r, err := p.e.Call("Holders", b)
	if err != nil {
		p.t.Fatal(err)
	}
	return r.(Held)
}

func TestHolders(t *testing.T) {
	windowsList(t) // here the test itself has the file open, and a Mac does not count that
	p := newPC(t)
	p.put("work/deep/report.docx", 100)
	p.put("work/free.txt", 100)
	letGo := holdOpen(t, p.path("work/deep/report.docx"))
	h := p.held(p.path("work/deep/report.docx"))
	if onWine() {
		t.Skip("Wine does not know who holds a file")
	}
	if len(h.Holders) != 1 || h.Holders[0].Name == "" || h.Holders[0].Count != 1 {
		t.Fatalf("file: %+v", h)
	}
	if h := p.held(p.path("work")); len(h.Holders) != 1 {
		t.Errorf("folder: %+v", h)
	}
	if h := p.held(p.path("work/free.txt")); len(h.Holders) != 0 || h.Holders == nil {
		t.Errorf("nobody has it open: %+v", h)
	}
	p.e.mu.Lock()
	pids := p.e.procs[h.Holders[0].ID]
	p.e.mu.Unlock()
	if len(pids) != 1 {
		t.Errorf("the program cannot be closed from the window: %v", pids)
	}
	letGo()
	if h := p.held(p.path("work/deep/report.docx")); len(h.Holders) != 0 {
		t.Errorf("after closing: %+v", h)
	}
	if _, err := p.e.Call("Holders", []byte(`{"path":"/no/such/file"}`)); err == nil {
		t.Error("a file that does not exist")
	}
}
