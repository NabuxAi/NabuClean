package main

import (
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// limiter counts how often one address did one thing in the present hour. It lives in memory only and forgets
// everything when the hour is over; no address is ever written down.
type limiter struct {
	mu   sync.Mutex
	hour int64
	n    map[string]int
	now  func() time.Time
}

func newLimiter() *limiter { return &limiter{n: map[string]int{}, now: time.Now} }

func (l *limiter) allow(what string, most int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if h := l.now().Unix() / 3600; h != l.hour {
		l.hour, l.n = h, map[string]int{}
	}
	if len(l.n) > 200_000 { // a flood of addresses must not fill the memory
		return false
	}
	l.n[what]++
	return l.n[what] <= most
}

// client is the address of the visitor. The proxy in front of this service writes it into X-Forwarded-For and throws
// away what the visitor put there; when that address is one of our own mirrors, the mirror names the visitor.
func (s *site) client(r *http.Request) string {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		ip = strings.TrimSpace(f[strings.LastIndexByte(f, ',')+1:])
	}
	if slices.Contains(s.cfg.Mirrors, ip) {
		if v := strings.TrimSpace(r.Header.Get("X-Nabu-Client-IP")); v != "" {
			ip = strings.TrimSpace(v[strings.LastIndexByte(v, ',')+1:])
		}
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return "unknown"
	}
	if a = a.Unmap(); a.Is6() { // one household has a whole /64
		if p, err := a.WithZone("").Prefix(64); err == nil {
			return p.String()
		}
	}
	return a.String()
}
