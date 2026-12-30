package engine

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// server stands in for ours and keeps what it was asked.
func server(t *testing.T, answer func(path string, q map[string]any) (int, any)) *[]string {
	t.Helper()
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q map[string]any
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
			t.Error(err)
		}
		b, _ := json.Marshal(q)
		asked = append(asked, string(b))
		code, v := answer(r.URL.Path, q)
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}))
	old := homes
	homes = []string{srv.URL}
	t.Cleanup(func() { srv.Close(); homes = old })
	return &asked
}

func TestAssistant(t *testing.T) {
	p := newPC(t)
	code := 200
	asked := server(t, func(path string, q map[string]any) (int, any) {
		if path == "/api/explain" {
			return code, Explanation{What: "A cache", Safe: "yes", Why: "It comes back"}
		}
		return code, Advice{Answer: "Empty the bin", Open: []string{"cleanup:bins"}}
	})
	inside := filepath.Join(env("USERPROFILE"), "Library", "Caches", "x")
	item, _ := json.Marshal(map[string]any{"name": "x", "path": inside, "about": "in " + inside, "bytes": 3 << 20, "lang": "en"})
	question := json.RawMessage(`{"question":"Why?","facts":{"free":3}}`)

	// nothing is asked before it is allowed
	for m, a := range map[string]json.RawMessage{"Explain": item, "Ask": question} {
		if _, err := p.e.Call(m, a); err == nil || err.Error() != "ask:off" {
			t.Errorf("%s without permission: %v", m, err)
		}
	}
	if len(*asked) != 0 {
		t.Fatalf("asked without permission: %v", *asked)
	}
	if _, err := p.e.Call("SaveSettings", json.RawMessage(`{"ask":true}`)); err != nil {
		t.Fatal(err)
	}
	r, err := p.e.Call("Explain", item)
	if x, ok := r.(Explanation); err != nil || !ok || x.Safe != "yes" {
		t.Errorf("%v %v", r, err)
	}
	if b := (*asked)[0]; strings.Contains(b, filepath.Base(env("USERPROFILE"))+string(filepath.Separator)) || !strings.Contains(b, `"mb":3`) || !strings.Contains(b, `"place":"~`) || !strings.Contains(b, `"os":"`+platform) {
		t.Error(b)
	}
	r, err = p.e.Call("Ask", question)
	if x, ok := r.(*Advice); err != nil || !ok || x.Answer != "Empty the bin" || len(x.Open) != 1 {
		t.Errorf("%v %v", r, err)
	}
	for c, want := range map[int]string{429: "ask:busy", 502: "ask:offline"} {
		code = c
		if _, err := p.e.Call("Ask", question); err == nil || err.Error() != want {
			t.Errorf("%d: %v", c, err)
		}
	}
}

func TestAnonymous(t *testing.T) {
	newPC(t)
	home := env("USERPROFILE")
	for in, want := range map[string]string{
		home:                          "~",
		filepath.Join(home, "a"):      "~" + string(filepath.Separator) + "a",
		`C:\Users\Kim\AppData\x`:      `C:\Users\…\AppData\x`,
		"/Users/kim/Library/x":        "/Users/…/Library/x",
		"/Applications/Pages.app":     "/Applications/Pages.app",
		`"C:\Program Files\a.exe" /q`: `"C:\Program Files\a.exe" /q`,
	} {
		if got := anonymous(in); got != want {
			t.Errorf("%s: %s, expected %s", in, got, want)
		}
	}
}

// The wish goes along, and names a model has left out are asked once more.
func TestSortSecondLook(t *testing.T) {
	p := newPC(t)
	for _, n := range []string{"alpha", "beta", "gamma", "delta", "epsilon", "zeta"} {
		p.write(fmt.Sprintf("Loose/%s.pdf", n), []byte(n), 0)
	}
	asked := server(t, func(_ string, q map[string]any) (int, any) {
		return 200, map[string]any{"folders": []any{map[string]any{"name": "Greek", "files": []int{0}}}}
	})
	r, _ := p.job("scan", "sort", map[string]any{"path": p.path("Loose"), "way": "ai", "lang": "en", "wish": " by letter "})
	if s := r.(Sorting); len(s.Folders) != 1 || len(s.Folders[0].Files) != 2 || len(s.Rest) != 4 {
		t.Errorf("%+v", s)
	}
	if len(*asked) != 2 || !strings.Contains((*asked)[0], `"wish":"by letter"`) || strings.Contains((*asked)[1], "alpha") || !strings.Contains((*asked)[1], `"names":["Greek"]`) {
		t.Errorf("%v", *asked)
	}
}
