package engine

import (
	"cmp"
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// NameServer is a service that finds the addresses of websites.
type NameServer struct {
	ID   string   `json:"id"` // a known service, or "now" for the present one when we do not know it
	IPs  []string `json:"ips"`
	MS   float64  `json:"ms"`   // how long an answer takes, 0 without any
	Lost int      `json:"lost"` // questions of a hundred that got no answer
	Bent bool     `json:"bent"` // gave a false address for a site that is closed here
	Now  bool     `json:"now"`
	Iran bool     `json:"iran,omitempty"`
	v6   []string
}

// NameServers is what the window shows about them.
type NameServers struct {
	Adapter string       `json:"adapter"` // "Wi-Fi", or empty without a network
	Auto    bool         `json:"auto"`    // the router says which ones to use
	VPN     bool         `json:"vpn"`     // a tunnel is open and brings its own
	Six     bool         `json:"six"`     // the network also gives servers for the new kind of address
	Changed bool         `json:"changed"` // we set them, and there is a way back
	Locked  bool         `json:"locked"`
	Best    string       `json:"best"`
	List    []NameServer `json:"list"`
}

var nameServices = []NameServer{
	{ID: "shecan", IPs: []string{"178.22.122.100", "185.51.200.2"}, Iran: true},
	{ID: "electro", IPs: []string{"78.157.42.100", "78.157.42.101"}, Iran: true},
	{ID: "radar", IPs: []string{"10.202.10.10", "10.202.10.11"}, Iran: true},
	{ID: "403", IPs: []string{"10.202.10.202", "10.202.10.102"}, Iran: true},
	{ID: "begzar", IPs: []string{"185.55.226.26", "185.55.225.25"}, Iran: true},
	{ID: "cloudflare", IPs: []string{"1.1.1.1", "1.0.0.1"}, v6: []string{"2606:4700:4700::1111", "2606:4700:4700::1001"}},
	{ID: "google", IPs: []string{"8.8.8.8", "8.8.4.4"}, v6: []string{"2001:4860:4860::8888", "2001:4860:4860::8844"}},
	{ID: "quad9", IPs: []string{"9.9.9.9", "149.112.112.112"}, v6: []string{"2620:fe::fe", "2620:fe::9"}},
	{ID: "adguard", IPs: []string{"94.140.14.14", "94.140.15.15"}, v6: []string{"2a10:50c0::ad1:ff", "2a10:50c0::ad2:ff"}},
	{ID: "opendns", IPs: []string{"208.67.222.222", "208.67.220.220"}, v6: []string{"2620:119:35::35", "2620:119:53::53"}},
}

// askFor are sites that every server knows by heart, so that only the way there is measured.
var askFor = []string{"www.google.com.", "www.youtube.com.", "www.instagram.com.", "en.wikipedia.org.", "github.com.", "www.microsoft.com.", "www.cloudflare.com.", "www.digikala.com."}

// adapter is the connection of this PC to the network.
type adapter struct {
	guid, name  string
	four, six   []string // name servers in use, for both kinds of addresses
	set4, set6  string   // what is written there by hand, empty when the router decides
	vpn, manual bool     // manual: this Windows can be told by a program
}

// card is what Windows tells about one connection that has a router and name servers.
type card struct {
	index, metric uint32
	real          bool   // a part of the PC, not one that a program plays
	what          string // what its driver calls it, in small letters
}

// switchCards are played by Windows itself and take the place of the real one: a switch of Hyper-V, a bridge or a team.
var switchCards = []string{"hyper-v", "multiplexor", "mac bridge"}

// pickCard finds the connection whose name servers this PC uses. way is the one that a question to the internet takes; when
// that is a tunnel, the card below it is meant. Programs such as ZeroTier play cards too, and those never count.
func pickCard(l []card, way uint32) (best int, tunnel bool) {
	best = -1
	worth := func(c card) int {
		switch {
		case c.real:
			return 2
		case slices.ContainsFunc(switchCards, func(s string) bool { return strings.Contains(c.what, s) }):
			return 1
		}
		return 0
	}
	for i, c := range l {
		if worth(c) == 0 {
			continue
		}
		if c.index == way {
			return i, false
		}
		if best < 0 || worth(c) > worth(l[best]) || worth(c) == worth(l[best]) && c.metric < l[best].metric {
			best = i
		}
	}
	return best, best >= 0 && way != 0
}

// askName asks one server for one site.
func askName(c net.Conn, name string, limit time.Duration) (ms float64, found []netip.Addr, ok bool) {
	n, err := dnsmessage.NewName(name)
	if err != nil {
		return 0, nil, false
	}
	id := uint16(rand.Uint32())
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: id, RecursionDesired: true})
	if b.StartQuestions() != nil || b.Question(dnsmessage.Question{Name: n, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}) != nil {
		return 0, nil, false
	}
	msg, err := b.Finish()
	if err != nil {
		return 0, nil, false
	}
	start := time.Now()
	_ = c.SetDeadline(start.Add(limit))
	if _, err := c.Write(msg); err != nil {
		return 0, nil, false
	}
	buf := make([]byte, 4096)
	for {
		size, err := c.Read(buf)
		if err != nil {
			return 0, nil, false
		}
		took := float64(time.Since(start).Microseconds()) / 1000
		var p dnsmessage.Parser
		h, err := p.Start(buf[:size])
		if err != nil || h.ID != id || !h.Response { // a late answer to an earlier question
			continue
		}
		if h.RCode != dnsmessage.RCodeSuccess || p.SkipAllQuestions() != nil {
			return took, nil, false
		}
		for {
			a, err := p.AnswerHeader()
			if err != nil {
				return took, found, true
			}
			if a.Type != dnsmessage.TypeA {
				if p.SkipAnswer() != nil {
					return took, found, true
				}
				continue
			}
			r, err := p.AResource()
			if err != nil {
				return took, found, true
			}
			found = append(found, netip.AddrFrom4(r.A))
		}
	}
}

// bent: no public site lives at such an address. Iran sends people who ask for a closed site to 10.10.34.x.
func bent(l []netip.Addr) bool {
	return slices.ContainsFunc(l, func(a netip.Addr) bool { return a.IsPrivate() || a.IsLoopback() || a.IsUnspecified() })
}

var askLimit = 1200 * time.Millisecond

func dialNames(ctx context.Context, ip string) (net.Conn, error) {
	if _, err := netip.ParseAddr(ip); err == nil {
		ip = net.JoinHostPort(ip, "53")
	}
	return (&net.Dialer{}).DialContext(ctx, "udp", ip)
}

// measureNames asks for all sites and gives the time in the middle, so that a single slow answer does not count.
func measureNames(ctx context.Context, ip string) (ms float64, lost int, isBent bool) {
	c, err := dialNames(ctx, ip)
	if err != nil {
		return 0, 100, false
	}
	defer c.Close()
	var times []float64
	missed := 0
	askName(c, askFor[0], askLimit) // the first question also opens the way through the router
	for i, n := range askFor {
		if ctx.Err() != nil || (i >= 2 && len(times) == 0) {
			missed = len(askFor)
			break
		}
		took, found, ok := askName(c, n, askLimit)
		if !ok {
			missed++
			continue
		}
		times = append(times, took)
		isBent = isBent || bent(found)
	}
	if len(times) == 0 {
		return 0, 100, false
	}
	slices.Sort(times)
	return max(0.1, float64(int(times[len(times)/2]*10+0.5))/10), missed * 100 / len(askFor), isBent
}

func sameServers(a, b []string) bool { return len(a) > 0 && slices.Contains(b, a[0]) }

// nameServers measures all services side by side, and what is in use now.
func (e *Engine) nameServers(ctx context.Context) NameServers {
	a, ok := mainAdapter()
	if !ok {
		return NameServers{List: []NameServer{}}
	}
	l := slices.Clone(nameServices)
	known := false
	for i := range l {
		l[i].Now = sameServers(a.four, l[i].IPs)
		known = known || l[i].Now
	}
	if !known && len(a.four) > 0 {
		l = append([]NameServer{{ID: "now", IPs: a.four, Now: true}}, l...)
	}
	var wg sync.WaitGroup
	for i := range l {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := &l[i]
			for k, ip := range s.IPs[:min(2, len(s.IPs))] {
				ms, lost, isBent := measureNames(ctx, ip)
				if k == 0 || (s.MS == 0 && ms > 0) {
					s.MS, s.Lost, s.Bent = ms, lost, isBent
				}
				if s.MS > 0 {
					return
				}
			}
		}()
	}
	wg.Wait()
	// what cannot be reached from here is of no use to anybody
	l = slices.DeleteFunc(l, func(s NameServer) bool { return s.MS == 0 && !s.Now })
	slices.SortStableFunc(l, func(x, y NameServer) int {
		if (x.MS == 0) != (y.MS == 0) {
			return cmp.Compare(y.MS, x.MS)
		}
		return cmp.Compare(x.MS, y.MS)
	})
	e.mu.Lock()
	e.names = l
	e.mu.Unlock()
	return e.namesNow(a)
}

// namesNow puts the measured services together with what is set at the moment.
func (e *Engine) namesNow(a adapter) NameServers {
	old := map[string]oldNames{}
	e.load("dns.json", &old)
	_, changed := old[a.guid]
	e.mu.Lock()
	l := slices.Clone(e.names)
	e.mu.Unlock()
	var now, best NameServer
	for i := range l {
		if l[i].ID != "now" {
			l[i].Now = sameServers(a.four, l[i].IPs)
		} else {
			l[i].Now = slices.Equal(a.four, l[i].IPs)
		}
		if l[i].Now {
			now = l[i]
		}
	}
	for _, s := range l {
		if s.MS > 0 && s.Lost <= 25 && s.ID != "now" && (best.ID == "" || (best.Bent && !s.Bent)) {
			best = s
		}
	}
	// a few thousandths are not worth a change
	if best.ID != "" && now.MS > 0 && now.Lost <= 25 && now.Bent == best.Bent && now.MS < best.MS*1.3+4 {
		best.ID = ""
	}
	if l == nil {
		l = []NameServer{}
	}
	return NameServers{Adapter: a.name, Auto: a.set4 == "", VPN: a.vpn, Six: len(a.six) > 0, Changed: changed, Locked: !elevated() || !a.manual, Best: best.ID, List: l}
}

// oldNames is what was set before our first change.
type oldNames struct {
	Four string `json:"four"`
	Six  string `json:"six"`
	Both bool   `json:"both"` // we changed the servers for the new kind of address too
}

var errSilent = errors.New("the name server does not answer from here, so everything is as before")

// setNames takes a service into use, or goes "back" to what was there before. When the new server gives no answers the
// old state comes back by itself, because without a name server nothing on the internet can be found.
func (e *Engine) setNames(ctx context.Context, id string) (NameServers, error) {
	switching.Lock()
	defer switching.Unlock()
	a, ok := mainAdapter()
	if !ok {
		return NameServers{}, errors.New("no network")
	}
	if !elevated() || !a.manual {
		return NameServers{}, errors.New("needs administrator rights")
	}
	old := map[string]oldNames{}
	e.load("dns.json", &old)
	was, changed := old[a.guid]
	if id == "back" {
		if !changed {
			return NameServers{}, errUnknown
		}
		if err := setServers(a.guid, was.Four, false); err != nil {
			return NameServers{}, err
		}
		if was.Both {
			_ = setServers(a.guid, was.Six, true)
		}
		delete(old, a.guid)
		if err := e.save("dns.json", old); err != nil {
			return NameServers{}, err
		}
		flushNames()
		time.Sleep(400 * time.Millisecond) // the router's servers need a moment to come back
		a, _ = mainAdapter()
		return e.namesNow(a), nil
	}
	i := slices.IndexFunc(nameServices, func(s NameServer) bool { return s.ID == id })
	if i < 0 {
		return NameServers{}, errUnknown
	}
	s := nameServices[i]
	if !answers(ctx, s.IPs) {
		return NameServers{}, errSilent
	}
	if !changed {
		was = oldNames{Four: a.set4, Six: a.set6}
	}
	both := len(a.six) > 0 && len(s.v6) > 0
	was.Both = was.Both || both
	old[a.guid] = was
	if err := e.save("dns.json", old); err != nil { // before the change, so that the way back is never lost
		return NameServers{}, err
	}
	err := setServers(a.guid, strings.Join(s.IPs, ","), false)
	if err == nil && both {
		err = setServers(a.guid, strings.Join(s.v6, ","), true)
	}
	flushNames()
	b, _ := mainAdapter()
	if err == nil && (!sameServers(b.four, s.IPs) || !answers(ctx, s.IPs)) {
		err = errSilent
	}
	if err != nil {
		_ = setServers(a.guid, a.set4, false)
		if both {
			_ = setServers(a.guid, a.set6, true)
		}
		if !changed {
			delete(old, a.guid)
			_ = e.save("dns.json", old)
		}
		flushNames()
		return NameServers{}, err
	}
	return e.namesNow(b), nil
}

// answers: at least one of the servers gives an answer.
func answers(ctx context.Context, ips []string) bool {
	for _, ip := range ips {
		c, err := dialNames(ctx, ip)
		if err != nil {
			continue
		}
		for _, n := range askFor[:3] {
			if _, _, ok := askName(c, n, askLimit); ok {
				c.Close()
				return true
			}
		}
		c.Close()
	}
	return false
}
