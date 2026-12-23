package engine

import (
	"net/netip"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	iphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procSetNames     = iphlpapi.NewProc("SetInterfaceDnsSettings")
	procCard         = iphlpapi.NewProc("GetIfEntry2Ex")
	tcpKey, tcp6Key  = `SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\`, `SYSTEM\CurrentControlSet\Services\Tcpip6\Parameters\Interfaces\`
	flushNames       = func() { procFlushDNS.Call() }
	ethernet, wifi   = uint32(6), uint32(71)
	includeGateways  = uint32(0x80)
	skipAnyMulticast = uint32(0x2 | 0x4)
)

// mainAdapter finds the network card the internet comes through. A tunnel is only noted: its name servers belong to it.
func mainAdapter() (adapter, bool) {
	size := uint32(32 << 10)
	var first *windows.IpAdapterAddresses
	for range 4 {
		buf := make([]uint64, size/8+1)
		first = (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, includeGateways|skipAnyMulticast, 0, first, &size)
		if err == nil {
			break
		}
		first = nil
		if err != windows.ERROR_BUFFER_OVERFLOW {
			return adapter{}, false
		}
	}
	var cards []card
	var found []*windows.IpAdapterAddresses
	for x := first; x != nil; x = x.Next {
		if x.OperStatus != windows.IfOperStatusUp || (x.IfType != ethernet && x.IfType != wifi) || x.FirstGatewayAddress == nil || x.FirstDnsServerAddress == nil {
			continue
		}
		c := card{index: x.IfIndex, metric: x.Ipv4Metric, what: strings.ToLower(windows.UTF16PtrToString(x.Description))}
		c.real = hardware(c)
		cards, found = append(cards, c), append(found, x)
	}
	way := uint32(0)
	_ = windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: [4]byte{8, 8, 8, 8}}, &way)
	i, tunnel := pickCard(cards, way)
	if i < 0 {
		return adapter{}, false
	}
	best := found[i]
	a := adapter{guid: windows.BytePtrToString(best.AdapterName), name: windows.UTF16PtrToString(best.FriendlyName), vpn: tunnel, manual: procSetNames.Find() == nil}
	for d := best.FirstDnsServerAddress; d != nil; d = d.Next {
		ip, ok := netip.AddrFromSlice(d.Address.IP())
		ip = ip.Unmap()
		switch {
		case !ok || ip.IsUnspecified():
		case ip.Is4():
			a.four = append(a.four, ip.String())
		case !strings.HasPrefix(ip.String(), "fec0:"): // Windows makes these up when there are none
			a.six = append(a.six, ip.String())
		}
	}
	a.set4 = regText(registry.LOCAL_MACHINE, tcpKey+a.guid, "NameServer")
	a.set6 = regText(registry.LOCAL_MACHINE, tcp6Key+a.guid, "NameServer")
	return a, true
}

// hardware tells whether a card is a part of the PC.
func hardware(c card) bool {
	if procCard.Find() == nil {
		row := windows.MibIfRow2{InterfaceIndex: c.index}
		if windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row) == nil {
			return row.InterfaceAndOperStatusFlags&1 != 0
		}
	}
	return !slices.ContainsFunc([]string{"virtual", "tunnel", "tap-", "wintun", "vmware", "hyper-v"}, func(s string) bool { return strings.Contains(c.what, s) })
}

type nameSettings struct { // DNS_INTERFACE_SETTINGS
	version                         uint32
	flags                           uint64
	domain, servers, search         *uint16
	registration, name, llmnr, asks uint32
	profile                         *uint16
}

// setServers writes the name servers of a network card, separated by commas. An empty text leaves them to the router.
func setServers(guid, list string, six bool) error {
	id, err := windows.GUIDFromString(guid)
	if err != nil {
		return err
	}
	s := nameSettings{version: 1, flags: 0x2, servers: u16(list)}
	if six {
		s.flags |= 0x1
	}
	if r, _, _ := procSetNames.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&s))); r != 0 {
		return windows.Errno(r)
	}
	return nil
}
