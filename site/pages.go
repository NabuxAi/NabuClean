package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// file is one thing that can be sent, ready made.
type file struct {
	body, packed []byte
	kind, etag   string
}

func newFile(name string, body []byte) *file {
	sum := sha256.Sum256(body)
	f := &file{body: body, kind: kinds[path.Ext(name)], etag: `"` + hex.EncodeToString(sum[:8]) + `"`}
	if f.kind == "" {
		f.kind = mime.TypeByExtension(path.Ext(name))
	}
	if f.kind == "" {
		f.kind = "application/octet-stream"
	}
	switch path.Ext(name) {
	case ".html", ".js", ".css", ".json", ".txt", ".xml", ".svg":
		var b bytes.Buffer
		z, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		_, _ = z.Write(body)
		_ = z.Close()
		if b.Len() < len(body) {
			f.packed = b.Bytes()
		}
	}
	return f
}

var kinds = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".txt": "text/plain; charset=utf-8", ".xml": "application/xml; charset=utf-8",
	".webp": "image/webp", ".webm": "video/webm", ".png": "image/png", ".jpg": "image/jpeg", ".woff2": "font/woff2", ".reel": "application/octet-stream", ".json": "application/json; charset=utf-8",
}

func (f *file) send(w http.ResponseWriter, r *http.Request, cache string) {
	h := w.Header()
	h.Set("Content-Type", f.kind)
	h.Set("Cache-Control", cache)
	h.Set("ETag", f.etag)
	body := f.body
	if f.packed != nil {
		h.Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") && r.Header.Get("Range") == "" {
			h.Set("Content-Encoding", "gzip")
			h.Set("ETag", strings.TrimSuffix(f.etag, `"`)+`-g"`)
			body = f.packed
		}
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
}

type site struct {
	cfg    config
	static map[string]*file
	raw    map[string]string // the pages before version, size and checksum are filled in
	pages  atomic.Pointer[map[string]*file]
	rel    *releases
	stats  *stats
	limit  *limiter
	sorter *sorter
	policy string
	mux    *http.ServeMux

	readers   *readers
	seal      []byte // signs the links to the file
	takesMail func(ctx context.Context, domain string) bool
}

const (
	forever = "public, max-age=31536000, immutable"
	// browsers ask again every time; our mirror may keep a page for a minute, and longer only when this server is away
	fresh = "public, max-age=0, s-maxage=60"
)

func newSite(cfg config, dist fs.FS) (*site, error) {
	s := &site{cfg: cfg, static: map[string]*file{}, raw: map[string]string{}, limit: newLimiter(), sorter: newSorter(cfg)}
	err := fs.WalkDir(dist, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(dist, p)
		if err != nil {
			return err
		}
		if strings.HasPrefix(p, "s/") {
			s.static["/"+p] = newFile(p, b)
		} else if path.Ext(p) == ".html" {
			s.raw[strings.TrimSuffix(p, ".html")] = string(b)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if s.raw["en"] == "" || s.raw["fa"] == "" {
		return nil, fmt.Errorf("the pages are missing, run node build.mjs first")
	}
	if s.rel, err = openReleases(filepath.Join(cfg.Data, "releases"), cfg.Keys); err != nil {
		return nil, err
	}
	if s.stats, err = openStats(filepath.Join(cfg.Data, "stats.json")); err != nil {
		return nil, err
	}
	if err = s.openGet(); err != nil {
		return nil, err
	}
	s.policy = policyFor(s.raw)
	s.fill()

	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, languageOf(r)) })
	m.HandleFunc("GET /en", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, "en") })
	m.HandleFunc("GET /fa", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, "fa") })
	m.HandleFunc("GET /privacy", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, "privacy-"+languageOf(r)) })
	m.HandleFunc("GET /en/privacy", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, "privacy-en") })
	m.HandleFunc("GET /fa/privacy", func(w http.ResponseWriter, r *http.Request) { s.page(w, r, "privacy-fa") })
	m.HandleFunc("GET /s/", func(w http.ResponseWriter, r *http.Request) {
		if f := s.static[r.URL.Path]; f != nil {
			f.send(w, r, forever)
			return
		}
		http.NotFound(w, r)
	})
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	m.HandleFunc("GET /robots.txt", s.robots)
	m.HandleFunc("GET /sitemap.xml", s.sitemap)
	m.HandleFunc("POST /get", s.get)
	m.HandleFunc("POST /drop", s.drop)
	m.HandleFunc("GET /download", toForm) // the address from before the links
	m.HandleFunc("GET /download/{version}/{name}", s.downloadVersion)
	m.HandleFunc("GET /api/latest", s.latest)
	m.HandleFunc("POST /api/release", s.publish)
	m.HandleFunc("POST /api/hello", s.hello)
	m.HandleFunc("POST /api/forget", s.forget)
	m.HandleFunc("POST /api/sort", s.sortFiles)
	m.HandleFunc("POST /api/explain", s.explain)
	m.HandleFunc("POST /api/ask", s.talk)
	s.adminRoutes(m)
	s.mux = m
	return s, nil
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	h.Set("Content-Security-Policy", s.policy)
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if r.Header.Get("X-Forwarded-Proto") == "https" {
		h.Set("Strict-Transport-Security", "max-age=15552000")
	}
	s.mux.ServeHTTP(w, r)
}

// host is the name the visitor typed. The mirror in Iran asks under the other name and says which one it stands for;
// that only chooses the language, so nobody gains anything by making it up.
func host(r *http.Request) string {
	if h := r.Header.Get("X-Nabu-Mirror-Host"); h != "" {
		return strings.ToLower(h)
	}
	return strings.ToLower(r.Host)
}

func languageOf(r *http.Request) string {
	h, _, _ := strings.Cut(host(r), ":")
	if strings.HasSuffix(h, ".ir") {
		return "fa"
	}
	return "en"
}

func (s *site) page(w http.ResponseWriter, r *http.Request, name string) {
	f := (*s.pages.Load())[name]
	if f == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Language", name[len(name)-2:])
	f.send(w, r, fresh)
}

// fill writes version, size and checksum of the current release into the pages.
func (s *site) fill() {
	m := s.rel.current()
	out := map[string]*file{}
	for name, html := range s.raw {
		l := name[len(name)-2:]
		if name == "admin" {
			l = "fa"
		}
		size, version := "", ""
		if m != nil {
			mb := strconv.Itoa(int((m.Size + 5e5) / 1e6))
			version, size = m.Version, mb+" MB"
			if l == "fa" {
				version, size = persian(m.Version), persian(mb)+" مگابایت"
			}
		}
		sum := ""
		if m != nil {
			sum = m.SHA256
		}
		if m == nil { // nothing published yet: the page does not talk about a size
			html = strings.NewReplacer("One file, {size}", "One file", "یک فایل {size}ی", "یک فایل").Replace(html)
		}
		canonical, sub := s.cfg.OriginEn, ""
		if l == "fa" {
			canonical = s.cfg.OriginFa
		}
		origin := canonical
		if strings.HasPrefix(name, "privacy-") {
			sub = "/privacy"
		}
		html = strings.NewReplacer("{version}", version, "{size}", size, "{sha}", sum, "{origin}", origin,
			"{canonical}", canonical+orSlash(sub), "{site_en}", s.cfg.OriginEn+orSlash(sub), "{site_fa}", s.cfg.OriginFa+orSlash(sub)).Replace(html)
		out[name] = newFile(name+".html", []byte(html))
	}
	s.pages.Store(&out)
}

func orSlash(s string) string {
	if s == "" {
		return "/"
	}
	return s
}

func persian(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return '۰' + r - '0'
		}
		if r == '.' {
			return '٫'
		}
		return r
	}, s)
}

var inline = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// policyFor allows exactly the short scripts that stand inside the pages, and nothing from other places.
func policyFor(pages map[string]string) string {
	seen, hashes := map[string]bool{}, ""
	for _, html := range pages {
		for _, m := range inline.FindAllStringSubmatch(html, -1) {
			sum := sha256.Sum256([]byte(m[1]))
			h := " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
			if !seen[h] {
				seen[h] = true
				hashes += h
			}
		}
	}
	return "default-src 'self'; script-src 'self'" + hashes + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
}

func (s *site) robots(w http.ResponseWriter, r *http.Request) {
	o := s.cfg.OriginEn
	if languageOf(r) == "fa" {
		o = s.cfg.OriginFa
	}
	newFile("robots.txt", []byte("User-agent: *\nDisallow: /admin\nDisallow: /api/\nSitemap: "+o+"/sitemap.xml\n")).send(w, r, fresh)
}

func (s *site) sitemap(w http.ResponseWriter, r *http.Request) {
	o := s.cfg.OriginEn
	if languageOf(r) == "fa" {
		o = s.cfg.OriginFa
	}
	newFile("sitemap.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"><url><loc>`+o+`/</loc></url><url><loc>`+o+`/privacy</loc></url></urlset>`)).send(w, r, fresh)
}
