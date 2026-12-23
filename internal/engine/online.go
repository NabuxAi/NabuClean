package engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"nabuclean/internal/release"
)

// This file is the only part of NabuClean that talks to its maker's server, and it does two things there: it looks
// once a day for a newer version, and it tells what kind of PC it runs on if, and only if, the user has said yes.

// homes are the two addresses of that server, abroad and in Iran.
var homes = []string{"https://clean.nabuxai.com", "https://clean.nabuxai.ir"}

const daily = 20 * time.Hour

// Facts is everything that is ever told about a PC. The privacy page of the website lists the same.
type Facts struct {
	Version  string      `json:"version"`
	Windows  string      `json:"windows"`
	Build    string      `json:"build"`
	CPU      string      `json:"cpu"`
	Cores    int         `json:"cores"`
	Threads  int         `json:"threads"`
	Memory   int         `json:"memory"` // GB
	Graphics []string    `json:"graphics"`
	Drives   []FactDrive `json:"drives"`
	Screen   string      `json:"screen"`
	Scale    int         `json:"scale"` // percent
	Laptop   bool        `json:"laptop"`
	Lang     string      `json:"lang"`
	Region   string      `json:"region"`
}

// FactDrive is a drive without its name, letter or number.
type FactDrive struct {
	Kind string `json:"kind"` // nvme, ssd, hdd, usb
	Size int    `json:"size"` // GB
}

// News is what the window shows about new versions.
type News struct {
	State   string            `json:"state"` // "", asking, current, loading, ready, failed
	Version string            `json:"version,omitempty"`
	Notes   map[string]string `json:"notes,omitempty"`
	Pct     float64           `json:"pct,omitempty"`
}

// memo is what the program remembers between two starts about its talks with the server.
type memo struct {
	ID     string   `json:"id,omitempty"`     // made up, tells one installation from the next; only while allowed
	Told   string   `json:"told,omitempty"`   // the day of the last facts
	Forget []string `json:"forget,omitempty"` // to be deleted on the server
	Asked  int64    `json:"asked,omitempty"`  // when a newer version was last looked for
}

var web = &http.Client{Timeout: 10 * time.Minute, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 12 * time.Second, ResponseHeaderTimeout: 20 * time.Second, IdleConnTimeout: time.Minute}}

// Online starts the daily look for a new version and, if allowed, the daily facts. It never holds the window up.
func (e *Engine) Online(ctx context.Context) {
	e.live.Store(true)
	go func() {
		t := time.NewTimer(6 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			e.erase(ctx)
			e.tell(ctx)
			e.look(ctx, false)
			t.Reset(time.Hour)
		}
	}()
}

// near puts the address first that is likely to answer faster.
func near() []string {
	l := slices.Clone(homes)
	if region() == "IR" {
		slices.Reverse(l)
	}
	return l
}

func ask1(ctx context.Context, method, url string, body []byte, head ...string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "NabuClean/"+Version)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(head); i += 2 {
		r.Header.Set(head[i], head[i+1])
	}
	return web.Do(r)
}

// post sends something small to the first address that answers.
func post(ctx context.Context, path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	for _, h := range near() {
		var res *http.Response
		if res, err = ask1(ctx, http.MethodPost, h+path, b); err != nil {
			continue
		}
		res.Body.Close()
		if res.StatusCode/100 == 2 {
			return nil
		}
		err = errors.New(res.Status)
	}
	return err
}

func (e *Engine) remember() { _ = e.save("online.json", e.memo) }

// tell sends the facts, at most once a day and never without a yes.
func (e *Engine) tell(ctx context.Context) {
	today := time.Now().UTC().Format("2006-01-02")
	e.mu.Lock()
	if e.settings.Stats == nil || !*e.settings.Stats || e.memo.Told == today {
		e.mu.Unlock()
		return
	}
	if e.memo.ID == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		e.memo.ID = hex.EncodeToString(b)
		e.remember()
	}
	id := e.memo.ID
	e.mu.Unlock()
	if post(ctx, "/api/hello", map[string]any{"id": id, "system": e.facts()}) != nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.memo.ID == id { // not switched off in the meantime
		e.memo.Told = today
		e.remember()
	}
}

// changed is called with the lock held when the user has said yes or no to the facts.
func (e *Engine) changed(was, now *bool) {
	if e.memo.ID != "" && (now == nil || !*now) {
		e.memo.Forget = append(e.memo.Forget, e.memo.ID)
		e.memo.ID, e.memo.Told = "", ""
		e.remember()
		go e.erase(context.Background())
	}
	if now != nil && *now && (was == nil || !*was) && e.live.Load() {
		go e.tell(context.Background())
	}
}

// erase has everything deleted that was told before the user said no. It is tried again until it has worked.
func (e *Engine) erase(ctx context.Context) {
	e.mu.Lock()
	l := slices.Clone(e.memo.Forget)
	e.mu.Unlock()
	for _, id := range l {
		if post(ctx, "/api/forget", map[string]string{"id": id}) != nil {
			return
		}
		e.mu.Lock()
		e.memo.Forget = slices.DeleteFunc(e.memo.Forget, func(x string) bool { return x == id })
		e.remember()
		e.mu.Unlock()
	}
}

// ---- new versions -------------------------------------------------------------------------------------

func (e *Engine) news() News {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.latest
}

func (e *Engine) say(n News) {
	e.mu.Lock()
	e.latest = n
	e.mu.Unlock()
	e.emit(Event{Type: "news", Result: n})
}

func (e *Engine) updateDir() string { return filepath.Join(e.dir, "update") }

// waiting finds the newest version that has been fetched completely and is still exactly what was signed.
func waiting(dir string) (raw []byte, file string, best *release.Release) {
	l, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, p := range l {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		r, err := release.Open(b, signers)
		if err != nil || r.Trial || !release.Newer(r.Version, Version) || (best != nil && !release.Newer(r.Version, best.Version)) {
			continue
		}
		f := filepath.Join(dir, r.Version+".exe")
		if sum, n, err := sumOf(f); err != nil || sum != r.SHA256 || n != r.Size {
			continue
		}
		raw, file, best = b, f, r
	}
	return raw, file, best
}

// signers is nil outside the tests: then the keys built into the program count.
var signers []string

func sumOf(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), n, err
}

// look asks for the newest version and fetches it. asked means that the user pressed the button.
func (e *Engine) look(ctx context.Context, asked bool) {
	if !e.looking.TryLock() {
		return
	}
	defer e.looking.Unlock()
	e.mu.Lock()
	off, last := e.settings.NoUpdate, time.Unix(e.memo.Asked, 0)
	e.mu.Unlock()
	_, _, have := waiting(e.updateDir())
	if have != nil {
		e.say(News{State: "ready", Version: have.Version, Notes: have.Notes})
	}
	if since := time.Since(last); !asked && (off || (since >= 0 && since < daily)) {
		return
	}
	if asked && have == nil {
		e.say(News{State: "asking"})
	}
	raw, r, err := newest(ctx)
	if err != nil {
		if asked && have == nil {
			e.say(News{State: "failed"})
		}
		return
	}
	e.mu.Lock()
	e.memo.Asked = time.Now().Unix()
	e.remember()
	e.mu.Unlock()
	if !release.Newer(r.Version, Version) {
		e.say(News{State: "current"})
		return
	}
	if have != nil && !release.Newer(r.Version, have.Version) {
		return
	}
	n := News{State: "loading", Version: r.Version, Notes: r.Notes}
	if have == nil {
		e.say(n)
	}
	err = fetch(ctx, e.updateDir(), raw, r, func(pct float64) {
		if n.Pct = pct; have == nil {
			e.say(n)
		}
	})
	switch {
	case err == nil:
		e.say(News{State: "ready", Version: r.Version, Notes: r.Notes})
	case have == nil:
		e.Note("update " + r.Version + ": " + err.Error())
		e.mu.Lock()
		e.memo.Asked = 0 // go on at the next chance
		e.remember()
		e.mu.Unlock()
		e.say(News{State: "failed", Version: r.Version})
	}
}

// newest returns what the first answering address says, provided that the signature is right.
func newest(ctx context.Context) (raw []byte, r *release.Release, err error) {
	for _, h := range near() {
		var res *http.Response
		if res, err = ask1(ctx, http.MethodGet, h+"/api/latest", nil); err != nil {
			continue
		}
		raw, err = io.ReadAll(io.LimitReader(res.Body, 64<<10))
		res.Body.Close()
		if err == nil && res.StatusCode != http.StatusOK {
			err = errors.New(res.Status)
		}
		if err != nil {
			continue
		}
		if r, err = release.Open(raw, signers); err == nil && r.Trial {
			err = errors.New("this version is only being tried")
		}
		if err == nil {
			return raw, r, nil
		}
	}
	return nil, nil, err
}

// fetch brings the program itself. A broken transfer goes on where it stopped, also from the other address.
func fetch(ctx context.Context, dir string, raw []byte, r *release.Release, progress func(float64)) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	part := filepath.Join(dir, r.Version+".part")
	var err error
	for try := 0; try < 6; try++ {
		if err = ctx.Err(); err != nil {
			return err
		}
		l := near()
		if err = more(ctx, l[try%len(l)]+"/download/"+r.Version+"/"+release.File, part, r.Size, progress); err != nil {
			continue
		}
		sum, n, e := sumOf(part)
		if e == nil && n == r.Size && sum == r.SHA256 {
			if err = os.Rename(part, filepath.Join(dir, r.Version+".exe")); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(dir, r.Version+".json"), raw, 0o600)
		}
		_ = os.Remove(part)
		err = errors.New("the file is not the one that was signed")
	}
	return err
}

func more(ctx context.Context, url, part string, size int64, progress func(float64)) error {
	f, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	have, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if have == size {
		return nil
	}
	if have > size {
		have = 0
	}
	res, err := ask1(ctx, http.MethodGet, url, nil, "Range", fmt.Sprintf("bytes=%d-", have))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusPartialContent && strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
	case res.StatusCode == http.StatusOK:
		have = 0
	default:
		return errors.New(res.Status)
	}
	if err := f.Truncate(have); err != nil {
		return err
	}
	if _, err := f.Seek(have, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	shown := time.Time{}
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if have += int64(n); have > size {
				return errors.New("the file is longer than it should be")
			}
			if _, err := f.Write(buf[:n]); err != nil {
				return err
			}
			if time.Since(shown) > 250*time.Millisecond {
				shown = time.Now()
				progress(float64(have) / float64(size))
			}
		}
		if err == io.EOF {
			if have < size {
				return io.ErrUnexpectedEOF
			}
			return f.Sync()
		}
		if err != nil {
			return err
		}
	}
}

// ErrNothing means that no new version waits.
var ErrNothing = errors.New("no new version is waiting")

// PutInPlace exchanges the program file for the new version that waits in dir. A running program goes on from its old
// file, which is moved out of the way. If anything fails, the old file is where it was.
func PutInPlace(dir, exe string) (version string, err error) {
	dir = filepath.Join(dir, "update")
	_, file, r := waiting(dir)
	if r == nil {
		return "", ErrNothing
	}
	next := exe + ".new"
	defer os.Remove(next)
	// what is written is checked while it is written: nobody can exchange it in between
	if err := copyChecked(file, next, r); err != nil {
		return "", err
	}
	old := filepath.Join(dir, "old.exe")
	_ = os.Remove(old)
	if os.Rename(exe, old) != nil { // the program lies on another drive
		old = exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return "", err
		}
		hide(old)
	}
	if err := os.Rename(next, exe); err != nil {
		if e := os.Rename(old, exe); e != nil {
			return "", fmt.Errorf("%w; the old program is now %s", err, old)
		}
		return "", err
	}
	_ = os.Remove(file)
	_ = os.Remove(filepath.Join(dir, r.Version+".json"))
	return r.Version, nil
}

func copyChecked(from, to string, r *release.Release) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, h), in)
	if e := out.Sync(); err == nil {
		err = e
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil && (n != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256) {
		err = errors.New("the file is not the one that was signed")
	}
	return err
}

// SweepOld removes what an exchange left behind, as soon as the old program has ended.
func SweepOld(dir, exe string) {
	dir = filepath.Join(dir, "update")
	l, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, p := range l {
		ext := filepath.Ext(p)
		if v := strings.TrimSuffix(filepath.Base(p), ext); v != "old" && !release.Newer(v, Version) {
			_ = os.Remove(p)
		}
	}
	for _, p := range []string{filepath.Join(dir, "old.exe"), exe + ".old", exe + ".new"} {
		for i := 0; i < 20 && exists(p) && os.Remove(p) != nil; i++ {
			time.Sleep(time.Second)
		}
	}
}
