// Command egresscheck tells which vendor URLs the server would refuse to call,
// by the rules of internal/infra/egress. tool/real-trial.sh runs it before it
// starts a server.
//
// The URLs are the white-space separated words of $EGRESS_URLS, so that they
// are on no command line; $EGRESS_BLOCKED_NETWORKS and $EGRESS_EXTRA_PORTS are
// the server's voice.blocked_vendor_networks and voice.extra_vendor_ports,
// separated by commas. For every host with an address that is not public it
// prints one line, "host: kind of address". For every other refusal, which
// allowing private addresses is no answer to, it prints "refused host: reason".
// A host that does not resolve is left out: calling it reports that better.
package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	options, err := policy(os.Getenv("EGRESS_BLOCKED_NETWORKS"), os.Getenv("EGRESS_EXTRA_PORTS"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "egresscheck:", err)
		os.Exit(1)
	}
	resolve := func(ctx context.Context, host string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	}
	report(ctx, os.Stdout, strings.Fields(os.Getenv("EGRESS_URLS")), options, resolve)
}

func list(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}

func policy(networks, ports string) (egress.Options, error) {
	blocked, err := config.Voice{BlockedVendorNetworks: list(networks)}.BlockedVendorPrefixes()
	if err != nil {
		return egress.Options{}, fmt.Errorf("%s: %w", egress.SettingNetworks, err)
	}
	o := egress.Options{BlockedNetworks: blocked}
	for _, s := range list(ports) {
		p, err := strconv.Atoi(s)
		if err != nil || p < 1 || p > 65535 {
			return o, fmt.Errorf("%s: %q is not a port", egress.SettingPorts, s)
		}
		o.ExtraPorts = append(o.ExtraPorts, p)
	}
	return o, nil
}

func report(ctx context.Context, w io.Writer, urls []string, o egress.Options,
	resolve func(context.Context, string) ([]netip.Addr, error)) {
	var lines []string
	for _, raw := range urls {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" {
			continue
		}
		host := u.Hostname()
		addrs, err := resolve(ctx, host)
		if err != nil {
			continue
		}
		var line string
		if i := slices.IndexFunc(addrs, func(a netip.Addr) bool { return !egress.Public(a) }); i >= 0 {
			line = fmt.Sprintf("%s: %s", host, kind(addrs[i].Unmap()))
		} else {
			o.Resolve = func(context.Context, string) ([]netip.Addr, error) { return addrs, nil }
			if err := egress.New(o).Check(ctx, raw); err != nil {
				line = fmt.Sprintf("refused %s: %s", host, strings.TrimPrefix(err.Error(), "egress: "))
			}
		}
		if line != "" && !slices.Contains(lines, line) {
			lines = append(lines, line)
			fmt.Fprintln(w, line)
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
