package service

import (
	"crypto/tls"
	"errors"
	"net"
)

// Misaddressed reports whether a call failed because the address leads nowhere,
// or to something else: the name does not resolve, or the certificate is not
// that of the host.
func Misaddressed(err error) bool {
	var dns *net.DNSError
	var cert *tls.CertificateVerificationError
	return errors.As(err, &dns) || errors.As(err, &cert)
}
