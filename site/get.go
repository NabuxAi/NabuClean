package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"nabuclean/internal/release"
)

// Who wants the program leaves an email address first and gets a link of their own for it. Programs that are already
// installed fetch their updates without one: they say who they are, and nobody could type an address for them.

type reader struct {
	Email string `json:"email"`
	First string `json:"first"` // day
	Last  string `json:"last"`
	Lang  string `json:"lang"`
	News  bool   `json:"news"` // wants to hear of new versions
}

// readers are the addresses. Every line of the file is one visit, so that nothing is lost when the power goes; at the
// start the lines are brought together again.
type readers struct {
	path string
	now  func() time.Time
	mu   sync.Mutex
	all  map[string]*reader
}

const mostReaders = 500_000

func openReaders(path string) (*readers, error) {
	l := &readers{path: path, now: time.Now, all: map[string]*reader{}}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err != nil {
		return nil, err
	}
	in := bufio.NewScanner(bytes.NewReader(b))
	for in.Scan() {
		var r reader
		if json.Unmarshal(in.Bytes(), &r) != nil || r.Email == "" { // the end of a line that was cut off
			continue
		}
		l.join(r)
	}
	if err := in.Err(); err != nil {
		return nil, err
	}
	return l, l.rewrite()
}

func (l *readers) join(r reader) {
	old := l.all[r.Email]
	if old == nil {
		l.all[r.Email] = &r
		return
	}
	old.Last, old.Lang, old.News = max(old.Last, r.Last), r.Lang, old.News || r.News
}

func (l *readers) add(email, lang string, news bool) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	d := l.now().UTC().Format("2006-01-02")
	old := l.all[email]
	if old == nil && len(l.all) >= mostReaders {
		return errors.New("the list of addresses is full")
	}
	if old != nil && old.Last == d && old.Lang == lang && (old.News || !news) {
		return nil
	}
	r := reader{email, d, d, lang, news}
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		l.join(r)
	}
	return err
}

func (l *readers) remove(email string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.all[email]
	if old == nil {
		return nil
	}
	delete(l.all, email)
	if err := l.rewrite(); err != nil {
		l.all[email] = old
		return err
	}
	return nil
}

func (l *readers) rewrite() error {
	var b bytes.Buffer
	for _, r := range l.sorted() {
		line, err := json.Marshal(r)
		if err != nil {
			return err
		}
		b.Write(append(line, '\n'))
	}
	if err := os.WriteFile(l.path+".new", b.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(l.path+".new", l.path)
}

// sorted has the newest first. The lock is held.
func (l *readers) sorted() []reader {
	out := make([]reader, 0, len(l.all))
	for _, r := range l.all {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b reader) int {
		if c := strings.Compare(b.First, a.First); c != 0 {
			return c
		}
		return strings.Compare(a.Email, b.Email)
	})
	return out
}

func (l *readers) list() []reader {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sorted()
}

var emailForm = regexp.MustCompile("^[a-z0-9!#$%&'*+/=?^_`{|}~-]+(\\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*@([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z][a-z0-9-]{0,61}[a-z0-9]$")

// readEmail gives the address in one spelling, or nothing when it cannot be one.
func readEmail(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	name, _, _ := strings.Cut(s, "@")
	if len(s) > 254 || len(name) > 64 || !emailForm.MatchString(s) {
		return ""
	}
	return s
}

// takesMail asks whether the part behind the @ can receive mail. Only a clear no counts: when the name servers do not
// answer, the visitor must not pay for it.
func takesMail(ctx context.Context, domain string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	missing := func(err error) bool {
		var e *net.DNSError
		return errors.As(err, &e) && e.IsNotFound
	}
	mx, err := net.DefaultResolver.LookupMX(ctx, domain+".")
	if err == nil {
		return len(mx) == 0 || mx[0].Host != "." // a single dot says: never any mail
	}
	if !missing(err) {
		return true
	}
	_, err = net.DefaultResolver.LookupHost(ctx, domain+".") // mail may also go to the computer itself
	return !missing(err)
}

/* ---- the link ---- */

const linkFor = 7 * 24 * time.Hour

// openSeal reads the key that the links are signed with, and makes it at the first start.
func openSeal(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil && len(b) == 32 {
		return b, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	b = make([]byte, 32)
	_, _ = rand.Read(b)
	return b, os.WriteFile(path, b, 0o600)
}

func (s *site) pass(until int64) string {
	h := hmac.New(sha256.New, s.seal)
	h.Write([]byte("nabuclean download " + strconv.FormatInt(until, 10)))
	return strconv.FormatInt(until, 10) + "." + hex.EncodeToString(h.Sum(nil)[:16])
}

func (s *site) mayFetch(r *http.Request) bool {
	if strings.HasPrefix(r.UserAgent(), "NabuClean/") { // an update
		return true
	}
	p := r.URL.Query().Get("p")
	at, _, _ := strings.Cut(p, ".")
	until, err := strconv.ParseInt(at, 10, 64)
	return err == nil && time.Now().Unix() < until && subtle.ConstantTimeCompare([]byte(p), []byte(s.pass(until))) == 1
}

// toForm sends whoever has no link to the place where one is given out.
func toForm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/#download", http.StatusFound)
}

// get takes the address and answers with the link. The form also works without JavaScript; then the answer leads
// straight to the file.
func (s *site) get(w http.ResponseWriter, r *http.Request) {
	script := strings.Contains(r.Header.Get("Accept"), "application/json")
	refuse := func(code int, why string) {
		if script {
			reply(w, code, map[string]string{"error": why})
			return
		}
		http.Error(w, why, code)
	}
	// a whole mobile network may share one address, so the limit is generous
	if !s.limit.allow("get "+s.client(r), 120) {
		refuse(http.StatusTooManyRequests, "busy")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		refuse(http.StatusBadRequest, "email")
		return
	}
	email := readEmail(r.PostForm.Get("email"))
	if email == "" {
		refuse(http.StatusBadRequest, "email")
		return
	}
	if !s.takesMail(r.Context(), email[strings.LastIndexByte(email, '@')+1:]) {
		refuse(http.StatusBadRequest, "domain")
		return
	}
	p := s.rel.current()
	if p == nil {
		refuse(http.StatusServiceUnavailable, "soon")
		return
	}
	lang := "en"
	if r.PostForm.Get("lang") == "fa" {
		lang = "fa"
	}
	if err := s.readers.add(email, lang, r.PostForm.Get("news") != ""); err != nil {
		log.Printf("an address cannot be written: %v", err)
		refuse(http.StatusServiceUnavailable, "later")
		return
	}
	s.stats.download(lang)
	to := "/download/" + p.Version + "/" + release.File + "?p=" + url.QueryEscape(s.pass(time.Now().Add(linkFor).Unix()))
	if script {
		reply(w, http.StatusOK, map[string]string{"url": to})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, to, http.StatusSeeOther)
}

// drop deletes an address. It answers the same whether the address was there or not.
func (s *site) drop(w http.ResponseWriter, r *http.Request) {
	if !s.limit.allow("drop "+s.client(r), 20) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if email := readEmail(r.PostForm.Get("email")); email != "" {
		if err := s.readers.remove(email); err != nil {
			log.Printf("an address cannot be deleted: %v", err)
			http.Error(w, "this did not work, please try again", http.StatusServiceUnavailable)
			return
		}
	}
	lang := "en"
	if r.PostForm.Get("lang") == "fa" {
		lang = "fa"
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/"+lang+"/privacy#gone", http.StatusSeeOther)
}

// adminEmails is the whole list as a table for Excel.
func (s *site) adminEmails(w http.ResponseWriter, r *http.Request) {
	if !s.isOwner(r) {
		http.Error(w, "log in first", http.StatusUnauthorized)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="nabuclean-emails.csv"`)
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("\ufeff"))
	c := csv.NewWriter(w)
	_ = c.Write([]string{"email", "first", "last", "lang", "news"})
	for _, e := range s.readers.list() {
		if strings.ContainsRune("=+-@", rune(e.Email[0])) { // Excel would take it for a formula
			e.Email = "'" + e.Email
		}
		_ = c.Write([]string{e.Email, e.First, e.Last, e.Lang, map[bool]string{true: "yes", false: "no"}[e.News]})
	}
	c.Flush()
}

func (s *site) openGet() (err error) {
	s.takesMail = takesMail
	if s.readers, err = openReaders(filepath.Join(s.cfg.Data, "emails.jsonl")); err != nil {
		return err
	}
	s.seal, err = openSeal(filepath.Join(s.cfg.Data, "links.key"))
	return err
}
