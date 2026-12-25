package rest

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

func parseIP(s string) (netip.Addr, bool) {
	if ap, err := netip.ParseAddrPort(s); err == nil {
		return ap.Addr().Unmap().WithZone(""), true
	}
	ip, err := netip.ParseAddr(strings.Trim(s, "[]"))
	if err != nil {
		return netip.Addr{}, false
	}
	return ip.Unmap().WithZone(""), true
}

// clientAddr believes X-Forwarded-For only from a trusted proxy. Each proxy
// appends to it, so it is read from the end up to the first address that is not
// a trusted proxy.
func clientAddr(r *http.Request, trusted []netip.Prefix) netip.Addr {
	isTrusted := func(ip netip.Addr) bool {
		return slices.ContainsFunc(trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
	}
	ip, ok := parseIP(r.RemoteAddr)
	if !ok {
		return netip.Addr{}
	}
	if !isTrusted(ip) {
		return ip
	}
	var forwarded []string
	for _, line := range r.Header.Values("X-Forwarded-For") {
		forwarded = append(forwarded, strings.Split(line, ",")...)
	}
	for _, v := range slices.Backward(forwarded) {
		next, ok := parseIP(strings.TrimSpace(v))
		if !ok {
			break
		}
		ip = next
		if !isTrusted(next) {
			break
		}
	}
	return ip
}
