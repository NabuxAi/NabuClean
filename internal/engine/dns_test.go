package engine

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// nameServer plays a name server that answers after a while. Closed sites get the false address of the filter.
func nameServer(t *testing.T, wait time.Duration, closed bool) string {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := c.ReadFrom(buf)
			if err != nil {
				return
			}
			var m dnsmessage.Message
			if m.Unpack(buf[:n]) != nil {
				continue
			}
			q := m.Questions[0]
			ip := [4]byte{93, 184, 215, 14}
			if closed && q.Name.String() == "www.youtube.com." {
				ip = [4]byte{10, 10, 34, 35}
			}
			m.Response = true
			alias := dnsmessage.MustNewName("other.example.")
			m.Answers = []dnsmessage.Resource{
				{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: dnsmessage.TypeCNAME, Class: dnsmessage.ClassINET}, Body: &dnsmessage.CNAMEResource{CNAME: alias}},
				{Header: dnsmessage.ResourceHeader{Name: alias, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: ip}},
			}
			b, _ := m.Pack()
			time.Sleep(wait)
			_, _ = c.WriteTo(b, from)
		}
	}()
	return c.LocalAddr().String()
}

func TestNameServers(t *testing.T) {
	if onWine() {
		t.Skip("no such sockets in Wine")
	}
	ctx := context.Background()
	askLimit = 300 * time.Millisecond
	defer func() { askLimit = 1200 * time.Millisecond }()
	quick, slow, closed := nameServer(t, 2*time.Millisecond, false), nameServer(t, 30*time.Millisecond, false), nameServer(t, 0, true)
	if ms, lost, isBent := measureNames(ctx, slow); ms < 29 || ms > 200 || lost != 0 || isBent {
		t.Errorf("slow server: %v ms, lost %d, bent %v", ms, lost, isBent)
	}
	if ms, _, isBent := measureNames(ctx, closed); ms == 0 || !isBent {
		t.Errorf("the false address was not noticed (%v ms)", ms)
	}
	if bent([]netip.Addr{netip.MustParseAddr("142.250.1.1")}) {
		t.Error("a real address was taken for a false one")
	}
	nobody, _ := net.ListenPacket("udp", "127.0.0.1:0") // listens and says nothing
	defer nobody.Close()
	start := time.Now()
	if ms, lost, _ := measureNames(ctx, nobody.LocalAddr().String()); ms != 0 || lost != 100 || time.Since(start) > 6*time.Second {
		t.Errorf("silent server: %v ms, lost %d after %v", ms, lost, time.Since(start))
	}
	seen := map[string]bool{}
	for _, s := range nameServices {
		if seen[s.ID] || len(s.IPs) != 2 {
			t.Errorf("service %s is not complete", s.ID)
		}
		seen[s.ID] = true
		for _, ip := range append(append([]string{}, s.IPs...), s.v6...) {
			if a, err := netip.ParseAddr(ip); err != nil || a.String() != ip {
				t.Errorf("%s: %s is not an address", s.ID, ip)
			}
		}
	}

	if !canPlayNetwork {
		return
	}
	keep := nameServices
	defer func() { nameServices = keep }()
	nameServices = []NameServer{{ID: "a", IPs: []string{slow, slow}}, {ID: "b", IPs: []string{quick, quick}}, {ID: "c", IPs: []string{closed, closed}}, {ID: "d", IPs: []string{nobody.LocalAddr().String()}}}
	p := newPC(t)
	t.Setenv("NC_ADMIN", "1")
	playNetwork(adapter{guid: "{1}", name: "Wi-Fi", four: []string{slow}, manual: true})
	n := p.e.nameServers(ctx)
	if n.Adapter != "Wi-Fi" || !n.Auto || n.Best != "b" || n.Changed || n.Locked || len(n.List) != 3 {
		t.Fatalf("measured %+v", n)
	}
	n, err := p.e.setNames(ctx, "b")
	if err != nil || !n.Changed || n.Auto || n.Best != "" {
		t.Fatalf("set: %+v %v", n, err)
	}
	for _, s := range n.List {
		if s.Now != (s.ID == "b") {
			t.Errorf("in use: %+v", s)
		}
	}
	if _, err := p.e.setNames(ctx, "d"); err != errSilent {
		t.Error("a silent server was accepted:", err)
	}
	if a, _ := mainAdapter(); !sameServers(a.four, []string{quick}) {
		t.Errorf("after the refusal: %+v", a)
	}
	if n, err = p.e.setNames(ctx, "back"); err != nil || n.Changed || !n.Auto {
		t.Errorf("back: %+v %v", n, err)
	}
	if _, err = p.e.setNames(ctx, "back"); err == nil {
		t.Error("there is nothing to go back to")
	}
	playNetwork(adapter{})
	if n := p.e.nameServers(ctx); n.Adapter != "" || n.List == nil {
		t.Errorf("without a network %+v", n)
	}
}
