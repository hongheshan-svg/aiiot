package natsbus_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nkeys"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

func openError(t *testing.T, cfg config.Bus) error {
	t.Helper()
	b, err := bus.Open(testContext(t), cfg, bus.Env{NodeID: "n"})
	if err == nil {
		require.NoError(t, b.Close())
	}
	require.Error(t, err)
	return err
}

func writeFile(t *testing.T, name string, data []byte) string {
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, data, 0o600))
	return path
}

func TestBadSecurityFiles(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	junk := writeFile(t, "junk", []byte("not what you expect"))
	for name, c := range map[string]config.BusNATSCfg{
		"creds":     {CredentialsFile: missing},
		"bad creds": {CredentialsFile: junk},
		"ca":        {TLS: config.NATSTLS{CAFile: missing}},
		"bad ca":    {TLS: config.NATSTLS{CAFile: junk}},
		"cert":      {TLS: config.NATSTLS{CertFile: missing, KeyFile: junk}},
		"key":       {TLS: config.NATSTLS{CertFile: junk, KeyFile: missing}},
		"bad pair":  {TLS: config.NATSTLS{CertFile: junk, KeyFile: junk}},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := natsConfig("nats://127.0.0.1:1") // never dialled
			cfg.NATS = c
			err := openError(t, cfg)
			require.True(t, strings.Contains(err.Error(), missing) || strings.Contains(err.Error(), junk), err)
			require.ErrorContains(t, err, "bus.nats.")
		})
	}
}

func TestURLCredentials(t *testing.T) {
	password := rand.Text()
	s := startTestServer(t, func(o *server.Options) { o.Username, o.Password = "node", password })
	url := func(p string) string { return strings.Replace(s.url(), "nats://", "nats://node:"+p+"@", 1) }
	require.NoError(t, openBus(t, natsConfig(url(password))).Ping(testContext(t)))

	wrong := rand.Text()
	err := openError(t, natsConfig(url(wrong)))
	require.NotContains(t, err.Error(), wrong)
	err = openError(t, natsConfig("nats://node:"+wrong+"@127.0.0.1:bad port"))
	require.NotContains(t, err.Error(), wrong)
}

func TestJetStreamRequired(t *testing.T) {
	s := startTestServer(t, func(o *server.Options) { o.JetStream = false })
	require.ErrorContains(t, openError(t, natsConfig(s.url())), "jetstream not enabled")
}

// issue makes a certificate signed by parent, or a self-signed CA without one.
func issue(t *testing.T, parent *tls.Certificate) (certPEM, keyPEM []byte, cert tls.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	issuer, signer := tmpl, any(key)
	if parent == nil {
		tmpl.IsCA, tmpl.BasicConstraintsValid = true, true
		tmpl.KeyUsage |= x509.KeyUsageCertSign
	} else {
		issuer, signer = parent.Leaf, parent.PrivateKey
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, issuer, &key.PublicKey, signer)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM = pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	cert, err = tls.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)
	return certPEM, keyPEM, cert
}

func TestMutualTLS(t *testing.T) {
	caPEM, _, ca := issue(t, nil)
	_, _, serverCert := issue(t, &ca)
	clientPEM, clientKey, _ := issue(t, &ca)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(caPEM))
	s := startTestServer(t, func(o *server.Options) {
		o.TLSConfig = &tls.Config{Certificates: []tls.Certificate{serverCert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}
		o.TLSTimeout = 5
	})
	cfg := natsConfig(strings.Replace(s.url(), "nats://", "tls://", 1))
	cfg.NATS.TLS = config.NATSTLS{
		CAFile:   writeFile(t, "ca.pem", caPEM),
		CertFile: writeFile(t, "cert.pem", clientPEM),
		KeyFile:  writeFile(t, "key.pem", clientKey),
	}
	require.NoError(t, openBus(t, cfg).Ping(testContext(t)))
	cfg.NATS.TLS.CertFile, cfg.NATS.TLS.KeyFile = "", ""
	openError(t, cfg)
}

func TestCredentialsFile(t *testing.T) {
	operator, err := nkeys.CreateOperator()
	require.NoError(t, err)
	account, err := nkeys.CreateAccount()
	require.NoError(t, err)
	system, err := nkeys.CreateAccount()
	require.NoError(t, err)
	user, err := nkeys.CreateUser()
	require.NoError(t, err)
	public := func(k nkeys.KeyPair) string {
		p, err := k.PublicKey()
		require.NoError(t, err)
		return p
	}

	resolver := &server.MemAccResolver{}
	for _, a := range []nkeys.KeyPair{account, system} {
		claims := jwt.NewAccountClaims(public(a))
		if a == account {
			claims.Limits.JetStreamLimits = jwt.JetStreamLimits{MemoryStorage: -1, DiskStorage: -1, Streams: -1, Consumer: -1}
		}
		token, err := claims.Encode(operator)
		require.NoError(t, err)
		require.NoError(t, resolver.Store(public(a), token))
	}
	token, err := jwt.NewUserClaims(public(user)).Encode(account)
	require.NoError(t, err)
	seed, err := user.Seed()
	require.NoError(t, err)
	creds, err := jwt.FormatUserConfig(token, seed)
	require.NoError(t, err)

	s := startTestServer(t, func(o *server.Options) {
		o.TrustedKeys = []string{public(operator)}
		o.AccountResolver = resolver
		o.SystemAccount = public(system)
	})
	cfg := natsConfig(s.url())
	openError(t, cfg) // anonymous
	cfg.NATS.CredentialsFile = writeFile(t, "node.creds", creds)
	b := openBus(t, cfg)
	require.NoError(t, b.EnsureStream(testContext(t), bus.StreamConfig{Name: "s", Subjects: []string{"s"}}))
}
