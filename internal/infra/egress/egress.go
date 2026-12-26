// Package egress guards the connections the server opens to addresses that a
// tenant can configure, such as the base URL of a model vendor. Without a guard
// a tenant administrator could make the server send requests to hosts of its
// own network, or to the metadata service of a cloud machine.
//
// # What is refused
//
// Every address that is not publicly routable, see Public; every address of an
// interface of this host, public ones included; the networks the operator
// lists; and every port but 443 and those the operator lists. The check is made
// on the address that is actually dialled, after name resolution, so that a name
// resolving to a private address, and a later resolution that differs from an
// earlier one, are covered. An address that reaches this host or its network
// without being on an interface, such as the public address of a NAT or a
// NAT64 prefix of the operator's own, is known only from the list.
//
// # Size
//
// Responses are bounded as well, see Limits.
//
// # Redirects
//
// Redirects are not followed. No vendor API used here redirects, and following
// one would send the request, with the conversation in it, to a host that was
// not configured; net/http also forwards headers it does not know to be
// sensitive, such as X-Api-Key, to another host.
//
// # Proxies
//
// Through a proxy the server dials only the proxy, and the proxy resolves the
// vendor's name, so the address cannot be checked. A guard therefore ignores
// HTTPS_PROXY, HTTP_PROXY and NO_PROXY. Only a guard that allows private
// addresses, where there is nothing left to check, honours them.
package egress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"sync/atomic"
	"syscall"
	"time"
)

// The names of the server settings: Setting allows private addresses, and with
// it every check below is off; SettingNetworks refuses more addresses and
// SettingPorts allows more ports.
const (
	Setting         = "voice.allow_private_vendor_addresses"
	SettingNetworks = "voice.blocked_vendor_networks"
	SettingPorts    = "voice.extra_vendor_ports"
)

var (
	// ErrNotPublic matches the refusal of an address.
	ErrNotPublic = errors.New("egress: the address is not publicly routable")
	// ErrRedirect is the answer to a redirect.
	ErrRedirect = errors.New("egress: the server answered with a redirect, which is not followed")
)

// Refused reports whether err is a refusal of this package. Trying the same
// again cannot succeed.
func Refused(err error) bool {
	return errors.Is(err, ErrNotPublic) || errors.Is(err, ErrRedirect)
}

// refusal is an address or a port that is not dialled.
type refusal struct{ reason string }

func (e refusal) Error() string { return "egress: " + e.reason }

func (e refusal) Is(target error) bool { return target == ErrNotPublic }

func refuse(format string, a ...any) error { return refusal{fmt.Sprintf(format, a...)} }

var (
	// Special-purpose IPv4 ranges of the IANA registry, multicast and reserved
	// space, and the one public address at which a cloud serves its own hosts.
	denied4 = prefixes(
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
		"172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
		"168.63.129.16/32", // Azure
	)
	// Of IPv6 only global unicast is public, which leaves out loopback,
	// unique-local, link-local, site-local and multicast addresses.
	global6 = netip.MustParsePrefix("2000::/3")
	// Within it: protocol assignments (Teredo among them), documentation and
	// 6to4, which carries an IPv4 address of any kind.
	denied6 = prefixes("2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20")
	// The NAT64 prefix, through which an IPv6-only host reaches IPv4.
	nat64 = netip.MustParsePrefix("64:ff9b::/96")
)

func prefixes(list ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(list))
	for i, s := range list {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// Public reports whether a is publicly routable. An IPv4-mapped or NAT64
// address is judged by the IPv4 address in it.
func Public(a netip.Addr) bool {
	if !a.IsValid() || a.Zone() != "" {
		return false
	}
	a = a.Unmap()
	denied := denied4
	if a.Is6() {
		if nat64.Contains(a) {
			b := a.As16()
			return Public(netip.AddrFrom4([4]byte(b[12:])))
		}
		if !global6.Contains(a) {
			return false
		}
		denied = denied6
	}
	for _, p := range denied {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// Options configure a Guard.
type Options struct {
	// AllowPrivate turns the address and port checks off and honours the proxy
	// settings of the environment.
	AllowPrivate bool
	// BlockedNetworks are refused besides what is refused anyway.
	BlockedNetworks []netip.Prefix
	// ExtraPorts may be dialled besides 443.
	ExtraPorts []int
	// LocalAddrs replaces the list of the addresses of this host, for tests.
	LocalAddrs func() ([]net.Addr, error)
	// Resolve replaces the system's name resolution, for tests.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
}

// Guard opens connections under one policy. It is safe for concurrent use, and
// its connections are pooled.
type Guard struct {
	client  *http.Client
	options Options
}

// New returns a Guard.
func New(o Options) *Guard {
	if o.LocalAddrs == nil {
		o.LocalAddrs = net.InterfaceAddrs
	}
	g := &Guard{options: o}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,

		MaxResponseHeaderBytes: maxHeaderBytes,
	}
	if o.AllowPrivate {
		t.Proxy = http.ProxyFromEnvironment
	} else {
		dialer.Control = g.check
	}
	t.DialContext = dialer.DialContext
	if o.Resolve != nil {
		t.DialContext = resolving(dialer, o.Resolve)
	}
	g.client = &http.Client{
		Transport:     limiter{t},
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRedirect },
	}
	return g
}

// DialContext connects to a service that does not speak HTTP, such as a mail
// server, under the same checks, with these ports allowed besides.
func (g *Guard) DialContext(ctx context.Context, network, address string, ports ...int) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	if !g.options.AllowPrivate {
		dialer.Control = func(_, address string, _ syscall.RawConn) error { return g.checkAddress(address, ports) }
	}
	if g.options.Resolve != nil {
		return resolving(dialer, g.options.Resolve)(ctx, network, address)
	}
	return dialer.DialContext(ctx, network, address)
}

// check sees the address of a socket before it connects.
func (g *Guard) check(_, address string, _ syscall.RawConn) error {
	return g.checkAddress(address, nil)
}

func (g *Guard) checkAddress(address string, ports []int) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return refuse("%s is not an address that can be checked", address)
	}
	a := ap.Addr().Unmap()
	if !Public(ap.Addr()) {
		return refuse("%s is not a publicly routable address; the server setting %s allows such vendor addresses", a, Setting)
	}
	// Behind the NAT64 prefix is an IPv4 address, which the lists name as such.
	reached := []netip.Addr{a}
	if nat64.Contains(a) {
		b := a.As16()
		reached = append(reached, netip.AddrFrom4([4]byte(b[12:])))
	}
	local, err := g.options.LocalAddrs()
	if err != nil {
		return refuse("the addresses of this host cannot be listed: %v", err)
	}
	for _, r := range reached {
		for _, l := range local {
			if addrOf(l) == r {
				return refuse("%s is an address of this server; the server setting %s allows such vendor addresses", a, Setting)
			}
		}
		for _, p := range g.options.BlockedNetworks {
			if p.Contains(r) {
				return refuse("%s is in a network that the server setting %s lists", a, SettingNetworks)
			}
		}
	}
	if port := int(ap.Port()); port != 443 && !slices.Contains(g.options.ExtraPorts, port) && !slices.Contains(ports, port) {
		return refuse("port %d is not allowed; the server setting %s allows ports besides 443", port, SettingPorts)
	}
	return nil
}

func addrOf(a net.Addr) netip.Addr {
	var ip net.IP
	switch a := a.(type) {
	case *net.IPNet:
		ip = a.IP
	case *net.IPAddr:
		ip = a.IP
	}
	out, _ := netip.AddrFromSlice(ip)
	return out.Unmap()
}

// Check resolves the host of a ws, wss, http or https URL and reports why the
// guard would refuse one of its addresses, without connecting. A name that does
// not resolve gives the resolver's error, which does not match ErrNotPublic.
func (g *Guard) Check(ctx context.Context, rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return errors.New("egress: not a URL with a host")
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" || u.Scheme == "ws" {
			port = "80"
		}
	}
	addrs := []netip.Addr{}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil {
		addrs = append(addrs, a)
	} else {
		resolve := g.options.Resolve
		if resolve == nil {
			resolve = func(ctx context.Context, host string) ([]netip.Addr, error) {
				return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
			}
		}
		if addrs, err = resolve(ctx, u.Hostname()); err != nil {
			return err
		}
	}
	if g.options.AllowPrivate {
		return nil
	}
	for _, a := range addrs {
		if err := g.check("tcp", net.JoinHostPort(a.String(), port), nil); err != nil {
			return err
		}
	}
	return nil
}

func resolving(dialer *net.Dialer, resolve func(context.Context, string) ([]netip.Addr, error)) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if _, err := netip.ParseAddr(host); err == nil {
			return dialer.DialContext(ctx, network, address)
		}
		addrs, err := resolve(ctx, host)
		if err != nil {
			return nil, err
		}
		err = fmt.Errorf("egress: no address for %s", host)
		for _, a := range addrs {
			var c net.Conn
			if c, err = dialer.DialContext(ctx, network, net.JoinHostPort(a.String(), port)); err == nil {
				return c, nil
			}
		}
		return nil, err
	}
}

// Client returns the HTTP client of the guard, for requests and for WebSocket
// handshakes. It has no time-out of its own. Do not change it.
func (g *Guard) Client() *http.Client { return g.client }

var (
	open    = New(Options{AllowPrivate: true})
	process atomic.Pointer[Guard]
)

func init() { process.Store(New(Options{})) }

// SetPolicy sets the policy of Default for the process. The server calls it
// once, before it opens any connection, with its settings. Until then nothing
// private is allowed.
func SetPolicy(o Options) {
	if o.AllowPrivate {
		process.Store(open)
		return
	}
	process.Store(New(o))
}

// Default returns the guard under the policy of the process.
func Default() *Guard { return process.Load() }

// AllowingPrivate returns a guard that allows every address, whatever the
// policy of the process is. It is for tests, and never for an address that a
// tenant chose.
func AllowingPrivate() *Guard { return open }

// Isolated returns a guard under the same policy with connections of its own,
// for a service that tells callers apart by the connection.
func (g *Guard) Isolated() *Guard { return New(g.options) }

// Or returns g, or Default if g is nil.
func (g *Guard) Or() *Guard {
	if g != nil {
		return g
	}
	return Default()
}
