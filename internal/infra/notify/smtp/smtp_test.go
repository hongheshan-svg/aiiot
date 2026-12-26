package smtp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/egress"
	"github.com/hongheshan-svg/aiiot/internal/infra/notify"
	"github.com/hongheshan-svg/aiiot/internal/infra/service"
)

const password = "planted-mail-password"

type server struct {
	mu   sync.Mutex
	data strings.Builder
	port int
}

// stand in is a mail server that takes one password.
func standIn(t *testing.T) *server {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = l.Close() })
	s := &server{port: l.Addr().(*net.TCPAddr).Port}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *server) serve(c net.Conn) {
	defer func() { _ = c.Close() }()
	say := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	say("220 ready")
	in := bufio.NewScanner(c)
	data := false
	for in.Scan() {
		line := in.Text()
		switch {
		case data && line == ".":
			data = false
			say("250 ok")
		case data:
			s.mu.Lock()
			s.data.WriteString(line + "\n")
			s.mu.Unlock()
		case strings.HasPrefix(line, "EHLO"):
			say("250-stand-in")
			say("250 AUTH PLAIN")
		case strings.HasPrefix(line, "AUTH PLAIN "):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			if string(raw) == "\x00bot\x00"+password {
				say("235 ok")
			} else {
				// As some servers do, the command is quoted back.
				say("535 5.7.8 wrong: " + string(raw) + " in " + line)
			}
		case line == "DATA":
			data = true
			say("354 go")
		case line == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func open(t *testing.T, port int, secret string) notify.Mailer {
	settings, err := json.Marshal(map[string]any{"host": "127.0.0.1", "port": port, "security": "none",
		"username": "bot", "from": "bot@example.com", "from_name": "测试"})
	require.NoError(t, err)
	// The demo-style policy that allows this machine.
	egress.SetPolicy(egress.Options{AllowPrivate: true})
	t.Cleanup(func() { egress.SetPolicy(egress.Options{}) })
	m, err := notify.OpenMail(context.Background(), Name, notify.Config{Settings: settings, Secret: secret}, notify.Env{})
	require.NoError(t, err)
	return m
}

var message = notify.Mail{To: "someone@example.com", Subject: "Hi\r\nBcc: x@example.com", Text: "验证码 123456"}

func TestSend(t *testing.T) {
	s := standIn(t)
	require.NoError(t, open(t, s.port, password).Send(context.Background(), message))
	s.mu.Lock()
	defer s.mu.Unlock()
	got := s.data.String()
	require.Contains(t, got, "Content-Transfer-Encoding: base64")
	require.Contains(t, got, base64.StdEncoding.EncodeToString([]byte(message.Text)))
	require.NotContains(t, got, "\nBcc:", "a subject cannot add a header")
}

func TestFailures(t *testing.T) {
	s := standIn(t)
	ctx := context.Background()
	reason := func(err error) service.Reason {
		var f *service.Failure
		require.ErrorAs(t, err, &f)
		require.NotContains(t, f.Error(), "planted")
		require.NotContains(t, service.Clean(f.Message, "planted-wrong-password"), "planted-wrong")
		return f.Reason
	}
	require.Equal(t, service.WrongKey, reason(open(t, s.port, "planted-wrong-password").Send(ctx, message)))

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := l.Addr().(*net.TCPAddr).Port
	require.NoError(t, l.Close())
	require.Equal(t, service.Network, reason(open(t, closed, password).Send(ctx, message)))

	// The guard refuses this machine unless the server is set to allow it.
	m, err := New(Config{Host: "127.0.0.1", Port: s.port, Security: SecurityNone, From: "a@example.com",
		Egress: egress.New(egress.Options{})})
	require.NoError(t, err)
	require.Equal(t, service.WrongAddress, reason(m.Send(ctx, message)))
}

// A server that quotes the command back would otherwise hand the user name and
// password, in base64, to whoever runs the test.
func TestAFailedSignInKeepsNothingTheServerSaid(t *testing.T) {
	s := standIn(t)
	var f *service.Failure
	require.ErrorAs(t, open(t, s.port, "planted-wrong-password").Send(context.Background(), message), &f)
	require.Equal(t, service.WrongKey, f.Reason)
	require.Equal(t, "535", f.Message)
	sent := base64.StdEncoding.EncodeToString([]byte("\x00bot\x00planted-wrong-password"))
	require.NotContains(t, f.Error(), sent[:12])
}

func TestATenantMustSignInEncrypted(t *testing.T) {
	d, ok := service.Lookup(service.Email, Name)
	require.True(t, ok)
	asked := map[string]bool{}
	for _, f := range d.Fields {
		asked[f.ID] = f.RequiredOfTenants
		for _, c := range f.Choices {
			require.Equal(t, c.Value == SecurityNone, c.PlatformOnly, c.Value)
		}
	}
	require.True(t, asked["username"] && asked[service.SecretID])
}

func TestNewRefuses(t *testing.T) {
	for name, c := range map[string]Config{
		"plain to elsewhere": {Host: "mail.example.com", Security: SecurityNone, From: "a@example.com"},
		"url as host":        {Host: "smtp://mail.example.com", From: "a@example.com"},
		"port":               {Host: "h", Port: 70000, From: "a@example.com"},
		"from":               {Host: "h", From: "A <a@example.com>"},
		"user alone":         {Host: "h", Username: "u", From: "a@example.com"},
		"security":           {Host: "h", Security: "ssl", From: "a@example.com"},
	} {
		_, err := New(c)
		require.Error(t, err, name+strconv.Itoa(c.Port))
	}
}
