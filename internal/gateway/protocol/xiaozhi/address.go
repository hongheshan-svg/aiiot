package xiaozhi

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/hongheshan-svg/aiiot/internal/gateway/transport/websocket"
)

// origin is where a request came from and how the device reached us, as far as
// we can tell.
type origin struct {
	encrypted bool       // the device's side of the connection
	ip        netip.Addr // the device's, invalid when unknown
	scheme    string     // http or https
	host      string     // host[:port]; empty when unusable
}

func (a *adapter) isTrusted(ip netip.Addr) bool {
	return slices.ContainsFunc(a.trusted, func(p netip.Prefix) bool { return p.Contains(ip) })
}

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

var hostRE = regexp.MustCompile(`^([A-Za-z0-9._-]+|\[[0-9A-Fa-f:.]+\])(:[0-9]{1,5})?$`)

// listed returns the entries of a comma-separated header, over all its lines.
func listed(h http.Header, name string) []string {
	var out []string
	for _, line := range h.Values(name) {
		for v := range strings.SplitSeq(line, ",") {
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

func last(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[len(v)-1]
}

// origin believes forwarding headers only from configured proxies. Each proxy
// appends to them, so they are read from the end.
func (a *adapter) origin(r *http.Request) origin {
	// Whether the link is encrypted is decided as for a connection.
	o := origin{scheme: "http", host: r.Host, encrypted: websocket.Encrypted(r, a.trusted)}
	if r.TLS != nil {
		o.scheme = "https"
	}
	ip, ok := parseIP(r.RemoteAddr)
	if ok {
		o.ip = ip
	}
	if ok && a.isTrusted(ip) {
		forwarded := listed(r.Header, "X-Forwarded-For")
		for _, v := range slices.Backward(forwarded) {
			next, ok := parseIP(v)
			if !ok {
				break
			}
			o.ip = next
			if !a.isTrusted(next) {
				break
			}
		}
		if p := strings.ToLower(last(listed(r.Header, "X-Forwarded-Proto"))); p == "http" || p == "https" {
			o.scheme = p
		}
		if h := last(listed(r.Header, "X-Forwarded-Host")); h != "" {
			o.host = h
		}
	}
	if len(o.host) > 260 || !hostRE.MatchString(o.host) {
		o.host = ""
	}
	return o
}

// address is the device's IP as recorded.
func (o origin) address() string {
	if !o.ip.IsValid() {
		return ""
	}
	return o.ip.String()
}

// source is what the limits on anonymous callers count: an IPv4 address, or the
// /64 of an IPv6 one, which a single host can rotate through.
func (o origin) source() string {
	if o.ip.Is6() {
		p, _ := o.ip.Prefix(64)
		return p.String()
	}
	return o.address()
}

// hostname is the host without port, lower-case.
func (o origin) hostname() string {
	h := o.host
	if name, _, err := net.SplitHostPort(h); err == nil {
		h = name
	}
	return strings.TrimSuffix(strings.ToLower(h), ".")
}

// socketURL is the WebSocket address given to a device: below http.public_url
// when that is configured, else below the address the device called. A loopback
// public_url, the built-in default, counts as not configured: no device could
// use it.
func (a *adapter) socketURL(o origin) (string, bool) {
	u, err := url.Parse(a.publicURL)
	if err != nil || u.Host == "" || isLocal(u.Hostname()) {
		if o.host == "" {
			return "", false
		}
		u = &url.URL{Scheme: o.scheme, Host: o.host}
	}
	scheme := "ws"
	if u.Scheme == "https" {
		scheme = "wss"
	}
	return scheme + "://" + u.Host + strings.TrimSuffix(u.EscapedPath(), "/") + SocketPath, true
}

// downloadBase is what download links are below for a device, chosen as for
// socketURL.
func (a *adapter) downloadBase(o origin) (string, bool) {
	u, err := url.Parse(a.publicURL)
	if err != nil || u.Host == "" || isLocal(u.Hostname()) {
		if o.host == "" {
			return "", false
		}
		return o.scheme + "://" + o.host, true
	}
	return strings.TrimRight(a.publicURL, "/"), true
}

func isLocal(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && (ip.IsLoopback() || ip.IsUnspecified())
}
