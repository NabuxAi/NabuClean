package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"nabuclean/internal/release"
)

// releases are the published versions: one folder each, with the program and the signed statement about it. One more
// folder has a version that is only being tried.
type releases struct {
	dir  string
	keys []string

	publishing sync.Mutex
	mu         sync.RWMutex
	now, trial *published
}

const trials = "trial"

type published struct {
	*release.Release
	raw  *file  // the signed statement, as the programs ask for it
	path string // the program on the disk
}

func openReleases(dir string, keys []string) (*releases, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &releases{dir: dir, keys: keys}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, d := range entries {
		if !d.IsDir() || !release.Newer(d.Name(), "") {
			continue
		}
		// checked again at every start: what lies on the disk may have been touched
		p, err := l.read(d.Name())
		if err != nil {
			log.Printf("version %s is not handed out: %v", d.Name(), err)
			continue
		}
		if l.now == nil || release.Newer(p.Version, l.now.Version) {
			l.now = p
		}
	}
	if p, err := l.read(trials); err == nil && (l.now == nil || release.Newer(p.Version, l.now.Version)) {
		l.trial = p
	}
	return l, nil
}

func (l *releases) read(folder string) (*published, error) {
	b, err := os.ReadFile(filepath.Join(l.dir, folder, "release.json"))
	if err != nil {
		return nil, err
	}
	r, err := release.Open(b, l.keys)
	if err != nil {
		return nil, err
	}
	p := filepath.Join(l.dir, folder, release.File)
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	if name := map[bool]string{false: r.Version, true: trials}[r.Trial]; name != folder || hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		return nil, errors.New("the file is not the one that was signed")
	}
	return &published{r, newFile("release.json", b), p}, nil
}

func (l *releases) current() *published {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.now
}

func (l *releases) tried() *published {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.trial
}

// publish takes in a new version: first the signed statement, then the program. There is no password: only the owner
// of the release key can make a statement that is accepted here, and only for a version newer than the present one.
func (s *site) publish(w http.ResponseWriter, r *http.Request) {
	if !s.limit.allow("publish "+s.client(r), 20) {
		http.Error(w, "too many tries, wait an hour", http.StatusTooManyRequests)
		return
	}
	version, err := s.takeIn(w, r)
	if err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, release.ErrSignature) {
			code = http.StatusForbidden
		}
		log.Printf("a version was refused: %v", err)
		http.Error(w, err.Error(), code)
		return
	}
	s.fill()
	if now := s.rel.current(); now != nil && now.Version == version {
		log.Printf("version %s is published", version)
	} else {
		log.Printf("version %s can be tried", version)
	}
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, version+"\n")
}

func (s *site) takeIn(w http.ResponseWriter, r *http.Request) (string, error) {
	l := s.rel
	l.publishing.Lock()
	defer l.publishing.Unlock()
	r.Body = http.MaxBytesReader(w, r.Body, release.MaxSize+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		return "", err
	}
	part, err := parts.NextPart()
	if err != nil || part.FormName() != "release" {
		return "", errors.New("the signed statement has to come first")
	}
	raw, err := io.ReadAll(io.LimitReader(part, 64<<10))
	if err != nil {
		return "", err
	}
	v, err := release.Open(raw, l.keys)
	if err != nil {
		return "", err
	}
	if now := l.current(); now != nil && !release.Newer(v.Version, now.Version) {
		return "", errors.New("version " + now.Version + " is already out")
	}
	if part, err = parts.NextPart(); err != nil || part.FormName() != "file" {
		return "", errors.New("the program is missing")
	}
	tmp, err := os.MkdirTemp(l.dir, ".new-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	f, err := os.Create(filepath.Join(tmp, release.File))
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(part, v.Size+1))
	if e := f.Sync(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	if n != v.Size || hex.EncodeToString(h.Sum(nil)) != v.SHA256 {
		return "", errors.New("the program is not the one that was signed")
	}
	if err := os.WriteFile(filepath.Join(tmp, "release.json"), raw, 0o644); err != nil {
		return "", err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return "", err
	}
	end := filepath.Join(l.dir, v.Version)
	if v.Trial {
		end = filepath.Join(l.dir, trials)
	}
	// the trial before this one, or left over from a version that could not be read at the start
	if err := os.RemoveAll(end); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, end); err != nil {
		return "", err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	p := &published{v, newFile("release.json", raw), filepath.Join(end, release.File)}
	if v.Trial {
		l.trial = p
		return v.Version, nil
	}
	l.now = p
	if l.trial != nil && !release.Newer(l.trial.Version, v.Version) { // now it is out
		l.trial = nil
		_ = os.RemoveAll(filepath.Join(l.dir, trials))
	}
	return v.Version, nil
}

// latest is what every program asks for once a day.
func (s *site) latest(w http.ResponseWriter, r *http.Request) {
	p := s.rel.current()
	if p == nil {
		http.Error(w, "nothing is published yet", http.StatusNotFound)
		return
	}
	p.raw.send(w, r, "public, max-age=300")
}

// download leads to the file of the present version. That address never changes its content, so mirrors may keep it.
func (s *site) download(w http.ResponseWriter, r *http.Request) {
	p := s.rel.current()
	if p == nil {
		http.Error(w, "The first version is on its way, please come back soon.", http.StatusServiceUnavailable)
		return
	}
	if r.Method == http.MethodGet && s.limit.allow("download "+s.client(r), 30) {
		s.stats.download(languageOf(r))
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/download/"+p.Version+"/"+release.File, http.StatusFound)
}

func (s *site) downloadVersion(w http.ResponseWriter, r *http.Request) {
	p, keep := s.rel.current(), forever
	version := r.PathValue("version")
	if t := s.rel.tried(); t != nil && t.Version == version {
		p, keep = t, "no-store" // another trial, or the version itself, may come to the same address
	}
	if p == nil || r.PathValue("name") != release.File || !release.Newer(version, "") {
		http.NotFound(w, r)
		return
	}
	if version != p.Version {
		if release.Newer(p.Version, version) { // an old address
			http.Redirect(w, r, "/download/"+p.Version+"/"+release.File, http.StatusFound)
			return
		}
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(p.path)
	if err != nil {
		http.Error(w, "the file cannot be read", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	in, err := f.Stat()
	if err != nil {
		http.Error(w, "the file cannot be read", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/vnd.microsoft.portable-executable")
	h.Set("Content-Disposition", `attachment; filename="`+release.File+`"`)
	h.Set("Cache-Control", keep)
	h.Set("ETag", `"`+p.SHA256[:16]+`"`)
	http.ServeContent(w, r, "", in.ModTime(), f)
}

func reply(w http.ResponseWriter, code int, v any) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
