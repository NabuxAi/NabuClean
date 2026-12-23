package engine

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nabuclean/internal/release"
)

// maker plays the server: it hands out one version and writes down what it is told.
type maker struct {
	*httptest.Server
	mu       sync.Mutex
	exe      []byte
	latest   []byte
	cutAfter int // the first transfer breaks off here
	hellos   []string
	forgot   []string
	asked    atomic.Int32
	ranges   []string
}

func newMaker(t *testing.T, version string, exe []byte) (*maker, ed25519.PrivateKey) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	m := &maker{exe: exe, latest: signedFor(t, version, exe, key)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/latest", func(w http.ResponseWriter, _ *http.Request) { m.asked.Add(1); _, _ = w.Write(m.latest) })
	mux.HandleFunc("GET /download/{version}/NabuClean.exe", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		cut := m.cutAfter
		m.cutAfter = 0
		m.ranges = append(m.ranges, r.Header.Get("Range"))
		m.mu.Unlock()
		if cut > 0 {
			w.Header().Set("Content-Length", "999999999")
			_, _ = w.Write(m.exe[:cut])
			return // the connection breaks
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(m.exe))
	})
	write := func(l *[]string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			b, _ := io.ReadAll(r.Body)
			m.mu.Lock()
			*l = append(*l, string(b))
			m.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	}
	mux.HandleFunc("POST /api/hello", write(&m.hellos))
	mux.HandleFunc("POST /api/forget", write(&m.forgot))
	m.Server = httptest.NewServer(mux)
	was, wasSigners := homes, signers
	homes, signers = []string{"http://127.0.0.1:1", m.URL}, []string{base64.StdEncoding.EncodeToString(pub)} // the first address is dead
	t.Cleanup(func() { m.Close(); homes, signers = was, wasSigners })
	return m, key
}

func signedFor(t *testing.T, version string, exe []byte, key ed25519.PrivateKey) []byte {
	t.Helper()
	version, trial := strings.CutSuffix(version, " trial")
	sum := sha256.Sum256(exe)
	st, err := release.Statement(release.Release{Version: version, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(exe)), Date: "2026-12-23", Notes: map[string]string{"en": "Better"}, Trial: trial})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(release.Signed{Statement: st, Signature: ed25519.Sign(key, st)})
	return b
}

// A version that is only being tried is never fetched, not even when the website offers it by mistake.
func TestUpdateNotToTrial(t *testing.T) {
	m, _ := newMaker(t, "9.0.1 trial", bytes.Repeat([]byte("trial "), 1000))
	dir := t.TempDir()
	e := New(dir, func(Event) {})
	e.look(context.Background(), true)
	if n := e.news(); n.State == "ready" || n.State == "loading" || len(m.ranges) > 0 {
		t.Errorf("a trial was taken: %+v, %v", n, m.ranges)
	}
}

func TestUpdate(t *testing.T) {
	exe := bytes.Repeat([]byte("new program "), 200_000)
	m, _ := newMaker(t, "9.0.1", exe)
	m.cutAfter = 700_000
	dir, home := t.TempDir(), t.TempDir()
	var mu sync.Mutex
	var states []string
	e := New(dir, func(ev Event) {
		if n, ok := ev.Result.(News); ok && ev.Type == "news" {
			mu.Lock()
			defer mu.Unlock()
			if len(states) == 0 || states[len(states)-1] != n.State {
				states = append(states, n.State)
			}
		}
	})
	e.look(context.Background(), false)
	if n := e.news(); n.State != "ready" || n.Version != "9.0.1" || n.Notes["en"] != "Better" {
		t.Fatalf("news: %+v, states %v", n, states)
	}
	if got := strings.Join(states, " "); got != "loading ready" {
		t.Errorf("states: %s", got)
	}
	if len(m.ranges) != 2 || m.ranges[0] != "bytes=0-" || m.ranges[1] != "bytes=700000-" {
		t.Errorf("the broken transfer did not go on where it stopped: %v", m.ranges)
	}
	// not again on the same day, unless asked
	e.look(context.Background(), false)
	if m.asked.Load() != 1 {
		t.Errorf("asked %d times", m.asked.Load())
	}

	prog := filepath.Join(home, "My Clean.exe")
	if err := os.WriteFile(prog, []byte("old program"), 0o755); err != nil {
		t.Fatal(err)
	}
	v, err := PutInPlace(dir, prog)
	if err != nil || v != "9.0.1" {
		t.Fatalf("put in place: %q %v", v, err)
	}
	if b, _ := os.ReadFile(prog); !bytes.Equal(b, exe) {
		t.Error("the new program is not in its place")
	}
	if l, _ := os.ReadDir(home); len(l) > 2 { // the old one may lie beside it when the folders are on two drives
		t.Errorf("left over: %v", l)
	}
	if _, err := PutInPlace(dir, prog); !errors.Is(err, ErrNothing) {
		t.Errorf("a second time: %v", err)
	}
	SweepOld(dir, prog)
	if l, _ := filepath.Glob(filepath.Join(dir, "update", "*")); len(l) != 0 {
		t.Errorf("the folder of the updates is not empty: %v", l)
	}
	if l, _ := os.ReadDir(home); len(l) != 1 {
		t.Errorf("not swept: %v", l)
	}
}

func TestUpdateRefused(t *testing.T) {
	exe := []byte("new program")
	_, stranger, _ := ed25519.GenerateKey(nil)
	for name, change := range map[string]func(*maker, ed25519.PrivateKey){
		"signed by a stranger": func(m *maker, _ ed25519.PrivateKey) { m.latest = signedFor(t, "9.0.1", exe, stranger) },
		"another program":      func(m *maker, _ ed25519.PrivateKey) { m.exe = []byte("bad program") },
		"longer program":       func(m *maker, _ ed25519.PrivateKey) { m.exe = []byte("new program and more") },
		"an older version":     func(m *maker, k ed25519.PrivateKey) { m.latest = signedFor(t, "0.9.9", exe, k) },
		"the same version":     func(m *maker, k ed25519.PrivateKey) { m.latest = signedFor(t, Version, exe, k) },
	} {
		t.Run(name, func(t *testing.T) {
			m, key := newMaker(t, "9.0.1", exe)
			change(m, key)
			dir := t.TempDir()
			e := New(dir, func(Event) {})
			e.look(context.Background(), true)
			if n := e.news(); n.State == "ready" || n.State == "loading" || n.State == "asking" {
				t.Errorf("news: %+v", n)
			}
			prog := filepath.Join(dir, "p.exe")
			_ = os.WriteFile(prog, []byte("old"), 0o755)
			if _, err := PutInPlace(dir, prog); !errors.Is(err, ErrNothing) {
				t.Errorf("put in place: %v", err)
			}
			if b, _ := os.ReadFile(prog); string(b) != "old" {
				t.Error("the program was exchanged")
			}
		})
	}
	t.Run("changed on the disk", func(t *testing.T) {
		_, _ = newMaker(t, "9.0.1", exe)
		dir := t.TempDir()
		e := New(dir, func(Event) {})
		e.look(context.Background(), true)
		if err := os.WriteFile(filepath.Join(dir, "update", "9.0.1.exe"), []byte("evil program"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := PutInPlace(dir, filepath.Join(dir, "p.exe")); !errors.Is(err, ErrNothing) {
			t.Errorf("put in place: %v", err)
		}
	})
	t.Run("switched off", func(t *testing.T) {
		m, _ := newMaker(t, "9.0.1", exe)
		e := New(t.TempDir(), func(Event) {})
		e.settings.NoUpdate = true
		e.look(context.Background(), false)
		if m.asked.Load() != 0 {
			t.Error("asked although it is switched off")
		}
		e.look(context.Background(), true)
		if e.news().State != "ready" {
			t.Errorf("asked by hand: %+v", e.news())
		}
	})
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("did not happen: %s", what)
}

func TestFacts(t *testing.T) {
	m, _ := newMaker(t, "1.0.0", []byte("x"))
	count := func(l *[]string) int { m.mu.Lock(); defer m.mu.Unlock(); return len(*l) }
	dir := t.TempDir()
	e := New(dir, func(Event) {})
	e.live.Store(true)
	save := func(s string) {
		t.Helper()
		if _, err := e.Call("SaveSettings", json.RawMessage(s)); err != nil {
			t.Fatal(err)
		}
	}
	// nobody was asked yet, then the answer is no
	e.tell(context.Background())
	save(`{"stats":false}`)
	e.tell(context.Background())
	if n := count(&m.hellos); n != 0 {
		t.Fatalf("%d messages without a yes", n)
	}
	if exists(filepath.Join(dir, "online.json")) {
		t.Error("a number was made up without a yes")
	}
	save(`{"stats":true}`)
	eventually(t, "the first message", func() bool { return count(&m.hellos) == 1 })
	eventually(t, "the memo of the day", func() bool { e.mu.Lock(); defer e.mu.Unlock(); return e.memo.Told != "" })
	e.tell(context.Background())
	e = New(dir, func(Event) {})
	e.live.Store(true)
	e.tell(context.Background())
	if n := count(&m.hellos); n != 1 {
		t.Errorf("%d messages on one day", n)
	}
	var q struct {
		ID     string
		System map[string]any
	}
	if err := json.Unmarshal([]byte(m.hellos[0]), &q); err != nil || len(q.ID) != 32 || q.System["version"] != Version {
		t.Errorf("message: %s", m.hellos[0])
	}
	for k := range q.System {
		if !strings.Contains(" version windows build cpu cores threads memory graphics drives screen scale laptop lang region ", " "+k+" ") {
			t.Errorf("%s is sent, but the privacy page does not say so", k)
		}
	}
	// the user changes his mind while the server cannot be reached: the wish must survive a restart
	alive := homes
	homes = []string{"http://127.0.0.1:1"}
	save(`{"stats":false}`)
	time.Sleep(50 * time.Millisecond)
	e = New(dir, func(Event) {})
	if len(e.memo.Forget) != 1 || e.memo.ID != "" {
		t.Fatalf("memo: %+v", e.memo)
	}
	homes = alive
	e.erase(context.Background())
	if n := count(&m.forgot); n != 1 || !strings.Contains(m.forgot[0], q.ID) {
		t.Errorf("deleted: %v", m.forgot)
	}
	e = New(dir, func(Event) {})
	if len(e.memo.Forget) != 0 {
		t.Error("the wish is still written down")
	}
}
