// The website of NabuClean: the page itself, the download, the signed updates and the anonymous statistics.
// One small program without outside packages; everything it must remember lies in one folder.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type config struct {
	Addr     string
	Dist     string // the built pages
	Data     string // releases and statistics
	OriginEn string
	OriginFa string
	AdminKey string   // empty: no dashboard
	Mirrors  []string // addresses of our own mirrors, which may say who the visitor is
	Keys     []string // public release keys, only tests set them

	SortKey   string // our key for the gateway with the language models; empty: no sorting
	SortURL   string
	SortModel string
	SortDaily int
}

func env(name, or string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return or
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	if len(os.Args) > 1 && os.Args[1] == "-health" {
		// asked by the container itself, there is no curl in the image
		c := http.Client{Timeout: 3 * time.Second}
		r, err := c.Get("http://127.0.0.1" + port(env("ADDR", ":8080")) + "/healthz")
		if err != nil || r.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		return
	}
	cfg := config{
		Addr: env("ADDR", ":8080"), Dist: env("DIST", "dist"), Data: env("DATA", "data"),
		OriginEn: env("ORIGIN_EN", "https://clean.nabuxai.com"), OriginFa: env("ORIGIN_FA", "https://clean.nabuxai.ir"),
		AdminKey: env("ADMIN_KEY", ""), Mirrors: strings.Fields(strings.ReplaceAll(env("MIRRORS", ""), ",", " ")),
	}
	cfg.SortKey, cfg.SortURL, cfg.SortModel = env("NABUGATE_KEY", ""), env("NABUGATE_URL", "https://gate.nabuxai.com/v1"), env("SORT_MODEL", "nabu-fast")
	var err error
	if cfg.SortDaily, err = strconv.Atoi(env("SORT_DAILY", "600")); err != nil {
		log.Fatal("SORT_DAILY is not a number")
	}
	s, err := newSite(cfg, os.DirFS(cfg.Dist))
	if err != nil {
		log.Fatal(err)
	}
	srv := &http.Server{Addr: cfg.Addr, Handler: s, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	log.Printf("listening on %s, data in %s", cfg.Addr, filepath.Clean(cfg.Data))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	s.stats.close()
}

func port(addr string) string {
	if i := strings.LastIndexByte(addr, ':'); i >= 0 {
		return addr[i:]
	}
	return ":8080"
}
