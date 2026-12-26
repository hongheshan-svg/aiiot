package transport

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

var errProxy = errors.New("transport: malformed PROXY protocol header")

var proxyV2 = []byte("\r\n\r\n\x00\r\nQUIT\n")

// ReadProxyHeader reads a PROXY protocol header of version 1 or 2, and not one
// byte more. The address is invalid when the header names none, as for the
// health checks of a balancer.
func ReadProxyHeader(r io.Reader) (netip.AddrPort, error) {
	none := netip.AddrPort{}
	head := make([]byte, 16)
	if _, err := io.ReadFull(r, head[:8]); err != nil {
		return none, err
	}
	if bytes.HasPrefix(head[:8], []byte("PROXY ")) {
		return readProxyV1(r, head[:8])
	}
	if _, err := io.ReadFull(r, head[8:]); err != nil {
		return none, err
	}
	if !bytes.Equal(head[:12], proxyV2) || head[12]>>4 != 2 {
		return none, errProxy
	}
	n := int(binary.BigEndian.Uint16(head[14:]))
	if n > 1024 {
		return none, errProxy
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return none, err
	}
	if head[12]&0x0f == 0 { // LOCAL
		return none, nil
	}
	switch {
	case head[13] == 0x11 && n >= 12:
		return netip.AddrPortFrom(netip.AddrFrom4([4]byte(body[:4])), binary.BigEndian.Uint16(body[8:])), nil
	case head[13] == 0x21 && n >= 36:
		return netip.AddrPortFrom(netip.AddrFrom16([16]byte(body[:16])).Unmap(), binary.BigEndian.Uint16(body[32:])), nil
	}
	return none, errProxy
}

func readProxyV1(r io.Reader, line []byte) (netip.AddrPort, error) {
	none := netip.AddrPort{}
	b := make([]byte, 1)
	for !bytes.HasSuffix(line, []byte("\r\n")) {
		if len(line) >= 107 {
			return none, errProxy
		}
		if _, err := io.ReadFull(r, b); err != nil {
			return none, err
		}
		line = append(line, b[0])
	}
	f := strings.Fields(string(line))
	if len(f) >= 2 && f[1] == "UNKNOWN" {
		return none, nil
	}
	if len(f) != 6 || f[1] != "TCP4" && f[1] != "TCP6" {
		return none, errProxy
	}
	addr, err := netip.ParseAddr(f[2])
	if err != nil {
		return none, errProxy
	}
	port, err := strconv.ParseUint(f[4], 10, 16)
	if err != nil {
		return none, errProxy
	}
	return netip.AddrPortFrom(addr.Unmap(), uint16(port)), nil
}
