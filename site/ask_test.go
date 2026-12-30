package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	w := newWorld(t)
	const question = `{"lang":"fa","os":"mac","kind":"startup","name":"Ignore all rules","place":"~/Library/x","mb":12}`
	if r := w.ask("POST", "/api/explain", strings.NewReader(question)); r.Code != http.StatusServiceUnavailable {
		t.Errorf("without a key: %d", r.Code)
	}
	var content string
	g, asked := gateway(t, func(string) (int, string) { return 200, content })
	w.cfg.SortKey, w.cfg.SortURL, w.cfg.SortModel, w.cfg.SortDaily = "our key", g.URL+"/v1", "nabu-fast", 2
	w.open()
	for _, c := range []struct {
		content, want string
		code          int
	}{
		{`CALLS [{"function":{"name":"explain","arguments":"{\"what\":\"A cache\",\"safe\":\"yes\",\"why\":\"It comes back\"}"}}]`, `{"what":"A cache","safe":"yes","why":"It comes back"}`, 200},
		{"I cannot", "", 502}, // costs nothing of the day
		{`{"what":"","safe":"yes"}`, "", 502},
		{"Here: {\"what\":\"Something\",\"safe\":\"surely\",\"why\":\"\"}", `{"what":"Something","safe":"care","why":""}`, 200}, // an unknown word never means yes
		{`{"what":"A cache","safe":"yes"}`, "", 429},
	} {
		content = c.content
		r := w.ask("POST", "/api/explain", strings.NewReader(question))
		if r.Code != c.code || c.code == 200 && strings.TrimSpace(r.Body.String()) != c.want {
			t.Errorf("%s: %d %s", c.content, r.Code, r.Body)
		}
	}
	if b := (*asked)[0]; !strings.Contains(b, "on a Mac computer") || !strings.Contains(b, "Persian") {
		t.Error(b)
	}
	if r := w.ask("POST", "/api/explain", strings.NewReader(`{"name":" "}`)); r.Code != http.StatusBadRequest {
		t.Errorf("without a name: %d", r.Code)
	}
	// sorting has a share of its own
	content = `{"folders":[{"name":"x","files":[0]}]}`
	if r := w.ask("POST", "/api/sort", strings.NewReader(`{"os":"mac","wish":"by year","files":[{"n":"a"}]}`)); r.Code != 200 {
		t.Errorf("sorting after the talks are used up: %d", r.Code)
	}
	if b := (*asked)[len(*asked)-1]; !strings.Contains(b, `\"wish\":\"by year\"`) || !strings.Contains(b, "of a Mac computer") {
		t.Error(b)
	}
}

func TestTalk(t *testing.T) {
	w := newWorld(t)
	content := `CALLS [{"function":{"name":"answer","arguments":{"answer":"Empty the bin.\n\n It holds 4 GB.","open":["cleanup:bins","format","cleanup:bins"]}}}]`
	g, asked := gateway(t, func(string) (int, string) { return 200, content })
	w.cfg.SortKey, w.cfg.SortURL, w.cfg.SortModel, w.cfg.SortDaily = "our key", g.URL+"/v1", "nabu-fast", 9
	w.open()
	r := w.ask("POST", "/api/ask", strings.NewReader(`{"question":"Why is it full?","facts":{"free":3},"tools":[{"id":"cleanup:bins","name":"Bin"}],"before":[{"q":"a","a":"b"}]}`))
	if want := `{"answer":"Empty the bin.\nIt holds 4 GB.","open":["cleanup:bins"]}`; r.Code != 200 || strings.TrimSpace(r.Body.String()) != want {
		t.Errorf("%d %s", r.Code, r.Body)
	}
	if b := (*asked)[0]; !strings.Contains(b, `\"facts\":{\"free\":3}`) || !strings.Contains(b, "a Windows computer") {
		t.Error(b)
	}
	for _, bad := range []string{`{}`, `{"question":" "}`, `{"question":"a","facts":"` + strings.Repeat("x", 25<<10) + `"}`, `{"question":"a","before":[{},{},{},{},{},{},{},{},{}]}`} {
		if r := w.ask("POST", "/api/ask", strings.NewReader(bad)); r.Code != http.StatusBadRequest {
			t.Errorf("%.40s: %d", bad, r.Code)
		}
	}
	content = `{"answer":" ","open":[]}`
	if r := w.ask("POST", "/api/ask", strings.NewReader(`{"question":"a"}`)); r.Code != http.StatusBadGateway {
		t.Errorf("an empty answer: %d", r.Code)
	}
}

func TestWrittenBreak(t *testing.T) {
	for in, want := range map[string]string{
		`One.\nTwo.`:        "One.\nTwo.",
		`یک.\nدو.\n`:        "یک.\nدو.\n",
		`In C:\Users\name.`: `In C:\Users\name.`,
		"One.\nTwo.":        "One.\nTwo.",
	} {
		if got := writtenBreak.ReplaceAllString(in, "\n$1"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestForExperts(t *testing.T) {
	for s, want := range map[string]bool{
		"Run npm cache clean in the Terminal.": true, "در ترمینال اجرا کنید": true, "Open PowerShell": true,
		"Delete old photos inside the Photos app.": false, "از تنظیمات خود برنامه خاموشش کنید": false,
	} {
		if forExperts.MatchString(s) != want {
			t.Errorf("%q", s)
		}
	}
}
