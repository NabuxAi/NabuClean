package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The dashboard of the owner: who installed the program on what kind of computer, and how often it is fetched.
// One key opens it. It is set where the service runs and is not in this repository; without a key there is no door.

const (
	cookieName = "nabuclean_admin"
	stayFor    = 30 * 24 * time.Hour
	mostRows   = 5000
)

func (s *site) adminRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		f := (*s.pages.Load())["admin"]
		if f == nil || s.cfg.AdminKey == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Robots-Tag", "noindex")
		f.send(w, r, "no-store")
	})
	m.HandleFunc("POST /admin/login", s.login)
	m.HandleFunc("POST /admin/logout", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, s.cookie(r, "", -1))
		w.WriteHeader(http.StatusNoContent)
	})
	m.HandleFunc("GET /admin/data", s.adminData)
	m.HandleFunc("GET /admin/emails.csv", s.adminEmails)
}

func (s *site) ticket(until int64) string {
	h := hmac.New(sha256.New, []byte(s.cfg.AdminKey))
	h.Write([]byte("nabuclean admin " + strconv.FormatInt(until, 10)))
	return strconv.FormatInt(until, 10) + "." + hex.EncodeToString(h.Sum(nil))
}

func (s *site) cookie(r *http.Request, value string, age int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: value, Path: "/admin", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.Header.Get("X-Forwarded-Proto") == "https"}
}

func (s *site) isOwner(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil || s.cfg.AdminKey == "" {
		return false
	}
	at, _, _ := strings.Cut(c.Value, ".")
	until, err := strconv.ParseInt(at, 10, 64)
	return err == nil && time.Now().Unix() < until && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.ticket(until))) == 1
}

func (s *site) login(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Key string `json:"key"`
	}
	// few tries for one address and few for all together, so that guessing is hopeless
	if s.cfg.AdminKey == "" || !s.limit.allow("login", 200) || !s.ask(w, r, "login", 10, &q) {
		if s.cfg.AdminKey == "" {
			http.NotFound(w, r)
		}
		return
	}
	a, b := sha256.Sum256([]byte(strings.TrimSpace(q.Key))), sha256.Sum256([]byte(s.cfg.AdminKey))
	if subtle.ConstantTimeCompare(a[:], b[:]) != 1 {
		http.Error(w, "wrong key", http.StatusForbidden)
		return
	}
	http.SetCookie(w, s.cookie(r, s.ticket(time.Now().Add(stayFor).Unix()), int(stayFor.Seconds())))
	w.WriteHeader(http.StatusNoContent)
}

type row struct {
	ID    string `json:"id"`
	First string `json:"first"`
	Last  string `json:"last"`
	Days  int    `json:"days"`
	system
}

func (s *site) adminData(w http.ResponseWriter, r *http.Request) {
	if !s.isOwner(r) {
		http.Error(w, "log in first", http.StatusUnauthorized)
		return
	}
	out := struct {
		Today     string                    `json:"today"`
		Version   string                    `json:"version"`
		Total     int                       `json:"total"`
		New       map[string]int            `json:"new"`
		Active    map[string]int            `json:"active"`
		Downloads map[string]map[string]int `json:"downloads"`
		Rows      []row                     `json:"rows"`
		Emails    []reader                  `json:"emails"` // the newest
		Readers   int                       `json:"readers"`
		News      int                       `json:"news"`
	}{New: map[string]int{}, Active: map[string]int{}, Downloads: map[string]map[string]int{}, Rows: []row{}}
	if p := s.rel.current(); p != nil {
		out.Version = p.Version
	}
	out.Emails = s.readers.list()
	out.Readers = len(out.Emails)
	for _, e := range out.Emails {
		if e.News {
			out.News++
		}
	}
	if len(out.Emails) > mostRows {
		out.Emails = out.Emails[:mostRows]
	}
	t := s.stats
	t.mu.Lock()
	out.Today, out.Total = t.day(), len(t.c.Installs)
	for d, n := range t.c.New {
		out.New[d] = n
	}
	for d, n := range t.c.Active {
		out.Active[d] = n
	}
	for d, l := range t.c.Downloads {
		out.Downloads[d] = map[string]int{}
		for k, n := range l {
			out.Downloads[d][k] = n
		}
	}
	for id, in := range t.c.Installs {
		out.Rows = append(out.Rows, row{id[:6], in.First, in.Last, in.Days, in.System})
	}
	t.mu.Unlock()
	sort.Slice(out.Rows, func(i, j int) bool {
		a, b := out.Rows[i], out.Rows[j]
		if a.Last != b.Last {
			return a.Last > b.Last
		}
		if a.First != b.First {
			return a.First > b.First
		}
		return a.ID < b.ID
	})
	if len(out.Rows) > mostRows {
		out.Rows = out.Rows[:mostRows]
	}
	reply(w, http.StatusOK, out)
}
