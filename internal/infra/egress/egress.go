// Package egress guards the connections the server opens to addresses that a
// tenant can configure, such as the base URL of a model vendor. Without a guard
// a tenant administrator could make the server send requests to hosts of its
// own network, or to the metadata service of a cloud machine.
//
// # What is refused
//
// Every address that is not publicly routable, see Public. The check is made on
// the address that is actually dialled, after name resolution, so that a name
// resolving to a private address, and a later resolution that differs from an
// earlier one, are covered.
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
	"sync/atomic"
	"syscall"
	"time"
)

// Setting is the name of the server setting that allows private addresses.
const Setting = "voice.allow_private_vendor_addresses"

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

type notPublic struct{ address string }

func (e notPublic) Error() string {
	return fmt.Sprintf("egress: %s is not a publicly routable address; the server setting %s allows such vendor addresses", e.address, Setting)
}

func (e notPublic) Is(target error) bool { return target == ErrNotPublic }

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
	// AllowPrivate turns the address check off and honours the proxy settings
	// of the environment.
	AllowPrivate bool
	// Resolve replaces the system's name resolution, for tests.
	Resolve func(ctx context.Context, host string) ([]netip.Addr, error)
}

// Guard opens connections under one policy. It is safe for concurrent use, and
// its connections are pooled.
type Guard struct {
	client *http.Client
}

// New returns a Guard.
func New(o Options) *Guard {
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	t := &http.Transport{
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
	if o.AllowPrivate {
		t.Proxy = http.ProxyFromEnvironment
	} else {
		dialer.Control = check
	}
	t.DialContext = dialer.DialContext
	if o.Resolve != nil {
		t.DialContext = resolving(dialer, o.Resolve)
	}
	return &Guard{client: &http.Client{
		Transport:     t,
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRedirect },
	}}
}

// check sees the address of a socket before it connects.
func check(_, address string, _ syscall.RawConn) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return notPublic{address}
	}
	if !Public(ap.Addr()) {
		return notPublic{ap.Addr().String()}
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
	strict       = New(Options{})
	open         = New(Options{AllowPrivate: true})
	allowPrivate atomic.Bool
)

// SetAllowPrivate sets the policy of Default for the process. The server calls
// it once, before it opens any connection, with the value of Setting. It is off
// until then.
func SetAllowPrivate(allow bool) { allowPrivate.Store(allow) }

// Default returns the guard under the policy of the process.
func Default() *Guard {
	if allowPrivate.Load() {
		return open
	}
	return strict
}

// AllowingPrivate returns a guard that allows every address, whatever the
// policy of the process is. It is for tests, and never for an address that a
// tenant chose.
func AllowingPrivate() *Guard { return open }

// Or returns g, or Default if g is nil.
func (g *Guard) Or() *Guard {
	if g != nil {
		return g
	}
	return Default()
}
