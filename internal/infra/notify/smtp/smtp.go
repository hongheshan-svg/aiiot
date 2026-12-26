// Package smtp sends mail through an SMTP server. Importing it registers
// "smtp".
//
// The connection goes through the egress guard, like every call to an address
// that can be configured. It is encrypted from the start (port 465) or by
// STARTTLS (587); without encryption only to this machine.
package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/mail"
	netsmtp "net/smtp"
	"net/textproto"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

// Name is the driver name.
const Name = "smtp"

// The ways a connection is encrypted.
const (
	SecurityTLS      = "tls"
	SecurityStartTLS = "starttls"
	SecurityNone     = "none" // to this machine only
)

const (
	defaultPort = 465
	timeout     = 30 * time.Second
	maxReply    = 1 << 16
)

// ports are those a mail server may be reached at besides what the guard
// allows anyway.
var ports = []int{25, 465, 587, 2525}

// Config is the settings of the driver. The secret is the password.
type Config struct {
	Host     string `json:"host"`
	Port     int    `json:"port,omitempty"`
	Security string `json:"security,omitempty"`
	Username string `json:"username,omitempty"`
	From     string `json:"from"`
	FromName string `json:"from_name,omitempty"`

	password string
	// Egress guards the connection; nil means egress.Default.
	Egress *egress.Guard `json:"-"`
	// RootCAs replaces the system's certificates, for tests.
	RootCAs *x509.CertPool `json:"-"`
}

func init() {
	notify.RegisterMail(Name, func(_ context.Context, c notify.Config, _ notify.Env) (notify.Mailer, error) {
		var cfg Config
		if len(bytes.TrimSpace(c.Settings)) > 0 {
			dec := json.NewDecoder(bytes.NewReader(c.Settings))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&cfg); err != nil {
				return nil, errors.New("smtp: the settings have an unknown field or a wrong type")
			}
		}
		cfg.password = c.Secret
		return New(cfg)
	})
	option := func(v, zh, en string) service.Option { return service.Option{Value: v, Name: service.T(zh, en)} }
	service.Describe(service.Provider{
		Name: Name, Kinds: []service.Kind{service.Email}, Testable: true,
		Title:   service.T("SMTP 邮件服务器", "SMTP mail server"),
		Purpose: service.T("发送邮件。", "Sends mail."),
		Fields: []service.Field{
			{ID: "host", Type: service.Host, Required: true, Name: service.T("服务器地址", "Server")},
			{ID: "port", Type: service.Integer, Default: defaultPort, Name: service.T("端口", "Port")},
			{ID: "security", Type: service.Choice, Default: SecurityTLS, Name: service.T("加密方式", "Encryption"),
				Choices: []service.Option{
					option(SecurityTLS, "TLS（通常是 465 端口）", "TLS (usually port 465)"),
					option(SecurityStartTLS, "STARTTLS（通常是 587 端口）", "STARTTLS (usually port 587)"),
					{Value: SecurityNone, Name: service.T("不加密（仅限本机）", "None (this machine only)"), PlatformOnly: true},
				}},
			{ID: "username", Type: service.String, Name: service.T("用户名", "User name"), RequiredOfTenants: true},
			{ID: service.SecretID, Type: service.String, Secret: true, RequiredOfTenants: true,
				Name: service.T("密码或授权码", "Password or app password")},
			{ID: "from", Type: service.String, Required: true, Name: service.T("发件地址", "Sender address")},
			{ID: "from_name", Type: service.String, Name: service.T("发件人名称", "Sender name")},
		},
	})
}

// Mailer sends mail through one server. It opens a connection per message.
type Mailer struct {
	cfg  Config
	from mail.Address
}

// New validates cfg.
func New(cfg Config) (*Mailer, error) {
	if cfg.Port == 0 {
		cfg.Port = defaultPort
	}
	if cfg.Security == "" {
		cfg.Security = SecurityTLS
	}
	switch {
	case cfg.Host == "" || strings.ContainsAny(cfg.Host, "/@ \t\r\n"):
		return nil, errors.New("smtp: host must be a host name or an IP address")
	case cfg.Port < 1 || cfg.Port > 65535:
		return nil, errors.New("smtp: port is out of range")
	case !slices.Contains([]string{SecurityTLS, SecurityStartTLS, SecurityNone}, cfg.Security):
		return nil, errors.New("smtp: security is tls, starttls or none")
	case cfg.Security == SecurityNone && !loopback(cfg.Host):
		return nil, errors.New("smtp: a connection without encryption is allowed to this machine only")
	case (cfg.Username == "") != (cfg.password == ""):
		return nil, errors.New("smtp: a user name and a password go together")
	case strings.ContainsAny(cfg.Username+cfg.FromName, "\r\n"):
		return nil, errors.New("smtp: a line break in a name")
	}
	a, err := mail.ParseAddress(cfg.From)
	if err != nil || a.Address != cfg.From {
		return nil, errors.New("smtp: from must be a mail address")
	}
	return &Mailer{cfg: cfg, from: mail.Address{Name: cfg.FromName, Address: cfg.From}}, nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// Send implements notify.Mailer. Its failures are *service.Failure.
func (m *Mailer) Send(ctx context.Context, msg notify.Mail) error {
	to, err := mail.ParseAddress(msg.To)
	if err != nil || to.Address != msg.To {
		return &service.Failure{Reason: service.Invalid, Err: errors.New("smtp: not a mail address")}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	address := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	conn, err := m.cfg.Egress.Or().DialContext(ctx, "tcp", address, ports...)
	if err != nil {
		return classify(ctx, "connect", err)
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	// A cancelled context ends the exchange at once.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	secured := &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: m.cfg.RootCAs}
	if m.cfg.Security == SecurityTLS {
		conn = tls.Client(conn, secured)
	}
	// What the server sends is held in memory line by line.
	c, err := netsmtp.NewClient(&bounded{Conn: conn, left: maxReply}, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return classify(ctx, "greet", err)
	}
	defer func() { _ = c.Close() }()
	if m.cfg.Security == SecurityStartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return &service.Failure{Reason: service.Invalid, Err: errors.New("smtp: the server offers no STARTTLS")}
		}
		if err := c.StartTLS(secured); err != nil {
			return classify(ctx, "starttls", err)
		}
	}
	if m.cfg.Username != "" {
		if err := c.Auth(m.auth(c)); err != nil {
			return signIn(ctx, err)
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return classify(ctx, "sender", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return classify(ctx, "recipient", err)
	}
	w, err := c.Data()
	if err != nil {
		return classify(ctx, "data", err)
	}
	if _, err := w.Write(m.message(*to, msg)); err != nil {
		return classify(ctx, "data", err)
	}
	if err := w.Close(); err != nil {
		return classify(ctx, "data", err)
	}
	// The message is accepted; a failing farewell changes nothing.
	_ = c.Quit()
	return nil
}

// signIn keeps nothing a server said while being signed in to, only its code:
// it may quote the command, and with it the user name and password.
func signIn(ctx context.Context, err error) error {
	var f *service.Failure
	errors.As(classify(ctx, "sign in", err), &f)
	var reply *textproto.Error
	if errors.As(err, &reply) {
		f.Message = strconv.Itoa(reply.Code)
	} else {
		f.Message, f.Err = "", errors.New("smtp: sign in failed")
	}
	return f
}

// bounded ends a connection that sends more than a mail server has reason to.
type bounded struct {
	net.Conn
	left int
}

func (b *bounded) Read(p []byte) (int, error) {
	if b.left <= 0 {
		return 0, &egress.LimitError{What: "what the mail server sent", Limit: maxReply}
	}
	n, err := b.Conn.Read(p)
	b.left -= n
	return n, err
}

// auth is PLAIN, or LOGIN for a server that offers only that.
func (m *Mailer) auth(c *netsmtp.Client) netsmtp.Auth {
	_, offered := c.Extension("AUTH")
	methods := strings.Fields(strings.ToUpper(offered))
	if slices.Contains(methods, "LOGIN") && !slices.Contains(methods, "PLAIN") {
		return &login{username: m.cfg.Username, password: m.cfg.password, host: m.cfg.Host}
	}
	return netsmtp.PlainAuth("", m.cfg.Username, m.cfg.password, m.cfg.Host)
}

type login struct{ username, password, host string }

func (a *login) Start(server *netsmtp.ServerInfo) (string, []byte, error) {
	// As PlainAuth: the password is only sent encrypted, or to this machine.
	if !server.TLS && !loopback(server.Name) || server.Name != a.host {
		return "", nil, errors.New("smtp: unencrypted connection")
	}
	return "LOGIN", nil, nil
}

func (a *login) Next(prompt []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(prompt)), "user") {
		return []byte(a.username), nil
	}
	return []byte(a.password), nil
}

func (m *Mailer) message(to mail.Address, msg notify.Mail) []byte {
	var b bytes.Buffer
	header := func(name, value string) { fmt.Fprintf(&b, "%s: %s\r\n", name, value) }
	header("From", m.from.String())
	header("To", to.String())
	header("Subject", mime.BEncoding.Encode("utf-8", strings.NewReplacer("\r", " ", "\n", " ").Replace(msg.Subject)))
	header("Date", time.Now().UTC().Format(time.RFC1123Z))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "base64")
	b.WriteString("\r\n")
	body := base64.StdEncoding.EncodeToString([]byte(msg.Text))
	for len(body) > 76 {
		b.WriteString(body[:76] + "\r\n")
		body = body[76:]
	}
	b.WriteString(body + "\r\n")
	return b.Bytes()
}

// classify says why a step failed. The server's own words are kept apart, to be
// cleaned by whoever shows them.
func classify(ctx context.Context, step string, err error) error {
	f := &service.Failure{Reason: service.Unknown, Err: fmt.Errorf("smtp: %s: %w", step, err)}
	var reply *textproto.Error
	var dns *net.DNSError
	var timedOut net.Error
	var cert *tls.CertificateVerificationError
	var header tls.RecordHeaderError
	var limit *egress.LimitError
	switch {
	case errors.As(err, &reply):
		f.Message = fmt.Sprintf("%d %s", reply.Code, reply.Msg)
		f.Err = fmt.Errorf("smtp: %s: the server answered %d", step, reply.Code)
		switch reply.Code {
		case 535, 534, 538:
			f.Reason = service.WrongKey
		case 530, 550, 551, 553, 554:
			f.Reason = service.NoPermission
		case 421, 450, 451, 452:
			f.Reason = service.Quota
		default:
			f.Reason = service.Invalid
		}
	case egress.Refused(err):
		f.Reason = service.WrongAddress
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.As(err, &timedOut) && timedOut.Timeout():
		f.Reason = service.Timeout
	case errors.As(err, &dns), errors.As(err, &cert), errors.As(err, &header):
		f.Reason = service.WrongAddress
	case errors.As(err, &limit):
		f.Reason = service.BadResponse
	case errors.As(err, new(*net.OpError)), errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		f.Reason = service.Network
	}
	return f
}
