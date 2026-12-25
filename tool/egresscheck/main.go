// Command egresscheck tells which vendor hosts the server would refuse to call
// for their address, by the rule of internal/infra/egress. tool/real-trial.sh
// runs it before it starts a server.
//
// The URLs are the white-space separated words of $EGRESS_URLS, so that they
// are on no command line. For every host with an address that is not public it
// prints one line, "host: kind of address". A host that does not resolve is
// left out: calling it reports that better.
package main

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var seen []string
	for _, raw := range strings.Fields(os.Getenv("EGRESS_URLS")) {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || slices.Contains(seen, u.Hostname()) {
			continue
		}
		host := u.Hostname()
		seen = append(seen, host)
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if !egress.Public(a) {
				fmt.Printf("%s: %s\n", host, kind(a.Unmap()))
				break
			}
		}
	}
}

// kind names the class of an address that is not public, without the address.
func kind(a netip.Addr) string {
	switch {
	case a.IsLoopback():
		return "a loopback address"
	case a.IsPrivate():
		return "a private address"
	case a.IsLinkLocalUnicast():
		return "a link-local address"
	case netip.MustParsePrefix("198.18.0.0/15").Contains(a):
		return "an address of the benchmarking range, which fake-IP proxies hand out"
	}
	return "a reserved or special-purpose address"
}
