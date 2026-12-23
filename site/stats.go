package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// system is what one installed NabuClean says about its computer, after its owner has allowed it. Nothing else is
// accepted: no name, no address, no file. The number is made up by the program itself and stands for nothing.
type system struct {
	Version  string   `json:"version"`
	Windows  string   `json:"windows"` // Windows 11 Pro
	Build    string   `json:"build"`   // 26300.1200
	CPU      string   `json:"cpu"`
	Cores    int      `json:"cores"`
	Threads  int      `json:"threads"`
	Memory   int      `json:"memory"` // GB
	Graphics []string `json:"graphics"`
	Drives   []drive  `json:"drives"`
	Screen   string   `json:"screen"` // 1920x1080
	Scale    int      `json:"scale"`  // percent
	Laptop   bool     `json:"laptop"`
	Lang     string   `json:"lang"`   // of the program
	Region   string   `json:"region"` // as set in Windows: IR
}

type drive struct {
	Kind string `json:"kind"` // nvme, ssd, hdd, usb
	Size int    `json:"size"` // GB
}

type install struct {
	System system `json:"system"`
	First  string `json:"first"` // day
	Last   string `json:"last"`
	Days   int    `json:"days"` // on how many days it was used
}

type counts struct {
	Installs  map[string]*install       `json:"installs"`
	Active    map[string]int            `json:"active"`    // day → programs that said hello
	New       map[string]int            `json:"new"`       // day → for the first time
	Downloads map[string]map[string]int `json:"downloads"` // day → language → times
}

type stats struct {
	path string
	now  func() time.Time

	mu    sync.Mutex
	c     counts
	dirty bool
	timer *time.Timer
}

const mostInstalls = 300_000

func openStats(path string) (*stats, error) {
	s := &stats{path: path, now: time.Now}
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &s.c)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err // better not to start than to begin again at zero
	}
	if s.c.Installs == nil {
		s.c.Installs = map[string]*install{}
	}
	for _, m := range []*map[string]int{&s.c.Active, &s.c.New} {
		if *m == nil {
			*m = map[string]int{}
		}
	}
	if s.c.Downloads == nil {
		s.c.Downloads = map[string]map[string]int{}
	}
	return s, os.MkdirAll(filepath.Dir(path), 0o755)
}

func (s *stats) day() string { return s.now().UTC().Format("2006-01-02") }

// changed writes everything down a little later, so that a busy minute costs one write. The lock is held.
func (s *stats) changed() {
	s.dirty = true
	if s.timer == nil {
		s.timer = time.AfterFunc(5*time.Second+time.Duration(len(s.c.Installs))*time.Millisecond/2, s.write)
	}
}

func (s *stats) write() {
	s.mu.Lock()
	s.timer = nil
	if !s.dirty {
		s.mu.Unlock()
		return
	}
	s.dirty = false
	b, err := json.Marshal(s.c)
	s.mu.Unlock()
	if err == nil {
		err = os.WriteFile(s.path+".new", b, 0o600)
	}
	if err == nil {
		err = os.Rename(s.path+".new", s.path)
	}
	if err != nil {
		log.Printf("the statistics cannot be written: %v", err)
	}
}

func (s *stats) close() { s.write() }

func (s *stats) download(lang string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.day()
	if s.c.Downloads[d] == nil {
		s.c.Downloads[d] = map[string]int{}
	}
	s.c.Downloads[d][lang]++
	s.changed()
}

func (s *stats) hello(id string, sys system) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.day()
	in := s.c.Installs[id]
	if in == nil {
		if len(s.c.Installs) >= mostInstalls {
			return
		}
		in = &install{First: d}
		s.c.Installs[id] = in
		s.c.New[d]++
	}
	if in.Last != d {
		in.Last = d
		in.Days++
		s.c.Active[d]++
	}
	in.System = sys
	s.changed()
}

func (s *stats) forget(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.c.Installs[id] != nil {
		delete(s.c.Installs, id)
		s.changed()
	}
}

var (
	idForm      = regexp.MustCompile(`^[0-9a-f]{32}$`)
	buildForm   = regexp.MustCompile(`^\d{1,6}(\.\d{1,6})?$`)
	versionForm = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)
	screenForm  = regexp.MustCompile(`^\d{3,5}x\d{3,5}$`)
	regionForm  = regexp.MustCompile(`^[A-Z]{2}$`)
)

func short(s string, n int) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
	}
	return s
}

func between(n, low, high int) int { return max(low, min(high, n)) }

func only(s string, form *regexp.Regexp) string {
	if form.MatchString(s) {
		return s
	}
	return ""
}

// tidy brings whatever arrived into the form above.
func (y *system) tidy() {
	y.Version, y.Build, y.Screen, y.Region = only(y.Version, versionForm), only(y.Build, buildForm), only(y.Screen, screenForm), only(y.Region, regionForm)
	y.Windows, y.CPU = short(y.Windows, 48), short(y.CPU, 80)
	y.Cores, y.Threads, y.Memory, y.Scale = between(y.Cores, 0, 512), between(y.Threads, 0, 1024), between(y.Memory, 0, 8192), between(y.Scale, 0, 500)
	if len(y.Graphics) > 4 {
		y.Graphics = y.Graphics[:4]
	}
	for i, g := range y.Graphics {
		y.Graphics[i] = short(g, 80)
	}
	if len(y.Drives) > 24 {
		y.Drives = y.Drives[:24]
	}
	for i := range y.Drives {
		if !slices.Contains([]string{"nvme", "ssd", "hdd", "usb"}, y.Drives[i].Kind) {
			y.Drives[i].Kind = ""
		}
		y.Drives[i].Size = between(y.Drives[i].Size, 0, 200_000)
	}
	if y.Lang != "fa" {
		y.Lang = "en"
	}
}

// hello takes in the few facts, once a day from every program that is allowed to send them.
func (s *site) hello(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID     string `json:"id"`
		System system `json:"system"`
	}
	if !s.ask(w, r, "hello", 60, &q) {
		return
	}
	if !idForm.MatchString(q.ID) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	q.System.tidy()
	s.stats.hello(q.ID, q.System)
	w.WriteHeader(http.StatusNoContent)
}

// forget deletes what one program has told, as soon as its owner switches the statistics off.
func (s *site) forget(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID string `json:"id"`
	}
	if !s.ask(w, r, "forget", 60, &q) {
		return
	}
	s.stats.forget(q.ID)
	w.WriteHeader(http.StatusNoContent)
}

// ask reads a small JSON question and keeps one address from asking too often.
func (s *site) ask(w http.ResponseWriter, r *http.Request, what string, most int, q any) bool {
	return s.askLong(w, r, what, most, 16<<10, q)
}

func (s *site) askLong(w http.ResponseWriter, r *http.Request, what string, most int, size int64, q any) bool {
	if !s.limit.allow(what+" "+s.client(r), most) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return false
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, size))
	if err == nil {
		err = json.Unmarshal(b, q)
	}
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}
