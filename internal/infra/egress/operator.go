package egress

// Some services are not a vendor's: whoever runs the server also runs them,
// usually beside it on a private address, the speaker embedding service for one.
// The address of such a service, set for the platform by its own administrator,
// is dialled under the guards below. An address that a tenant chose is never:
// it goes through Default like any other.

import (
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// metadata are the addresses at which clouds serve a machine its credentials
// that are not link-local ones.
var metadata = []netip.Addr{
	netip.MustParseAddr("168.63.129.16"),   // Azure
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
	netip.MustParseAddr("fd00:ec2::254"),   // AWS
}

var (
	operator        = newOperator(false)
	operatorPrivate = newOperator(true)
)

// Operator returns the guard for an encrypted connection to the operator's own
// service: any address but those of cloud metadata services, link-local,
// multicast and unspecified ones. Only the files that test/arch lists may use
// it, and only for an address of the platform's own set-up.
func Operator() *Guard { return operator }

// OperatorPrivate is Operator for a connection that is not encrypted: it dials
// addresses of this host and of private networks only, so that nothing is sent
// in the clear across the internet.
func OperatorPrivate() *Guard { return operatorPrivate }

func checkOperator(address string, privateOnly bool) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return refuse("%s is not an address that can be checked", address)
	}
	a := ap.Addr().Unmap()
	if nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte(b[12:]))
	}
	switch {
	case a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() || a.Zone() != "":
		return refuse("%s cannot be the address of a service", a)
	}
	for _, m := range metadata {
		if a == m {
			return refuse("%s is the address of a cloud's metadata service", a)
		}
	}
	if privateOnly && Public(a) {
		return refuse("%s is a public address, which needs https", a)
	}
	return nil
}

func newOperator(privateOnly bool) *Guard {
	control := func(_, address string, _ syscall.RawConn) error { return checkOperator(address, privateOnly) }
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second, Control: control}
	t := &http.Transport{
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           100,
		MaxIdleConnsPerHost:    32,
		IdleConnTimeout:        60 * time.Second,
		TLSHandshakeTimeout:    10 * time.Second,
		MaxResponseHeaderBytes: maxHeaderBytes,
	}
	return &Guard{client: &http.Client{
		Transport:     limiter{t},
		CheckRedirect: func(*http.Request, []*http.Request) error { return ErrRedirect },
	}}
}
