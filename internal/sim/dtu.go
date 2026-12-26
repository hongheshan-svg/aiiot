package sim

// A simulated transparent DTU, the platform's own gateway hardware: the opening
// of docs/protocol-dtu.md, the keep-alive, and an RS-485 bus with meters. It is
// written from that document and shares no code with the adapter.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/modbus"
)

// DTUConfig describes a simulated DTU.
type DTUConfig struct {
	// Address is the host:port of the platform's DTU listener.
	Address string
	Product string
	Serial  string
	// Key is the HMAC key of the serial number, as `aiiotd device serial-key`
	// prints it.
	Key    []byte
	Meters []*Meter
	// Firmware, if set, makes the DTU one with firmware of its own that takes
	// upgrades: its version, reported in the opening.
	Firmware string
	Board    string
	// Upgrade is what it does with an offered firmware; see UpgradeInstall.
	Upgrade    UpgradeBehavior
	HTTPClient *http.Client
	// TLS, if set, makes the DTU connect with TLS and verify the server as it
	// says; see TLSConfig.
	TLS *tls.Config
	// Retry is the wait before connecting again; default 1s.
	Retry time.Duration
	// Logf, if set, receives progress. It never receives the key.
	Logf func(format string, a ...any)
}

// DTU is a simulated DTU.
type DTU struct {
	cfg DTUConfig

	mu       sync.Mutex
	conn     net.Conn
	down     bool          // dropped and not to reconnect
	resume   chan struct{} // closed by Resume
	sessions int
	version  string
	upgrade  bool   // one is being worked on
	report   []byte // to send after the next opening
}

// ErrRefused is wrapped by the errors of a refused opening.
var ErrRefused = errors.New("sim: the platform refused the DTU")

// NewDTU returns a DTU that has not connected yet.
func NewDTU(c DTUConfig) (*DTU, error) {
	if c.Address == "" || c.Product == "" || c.Serial == "" || len(c.Key) == 0 {
		return nil, errors.New("sim: a DTU needs an address, a product, a serial number and a key")
	}
	if c.Retry <= 0 {
		c.Retry = time.Second
	}
	if c.Logf == nil {
		c.Logf = func(string, ...any) {}
	}
	if c.HTTPClient == nil {
		c.HTTPClient = http.DefaultClient
	}
	return &DTU{cfg: c, resume: make(chan struct{}), version: c.Firmware}, nil
}

// Opening is the first line of a DTU.
func Opening(product, serial string, key []byte, at time.Time, nonce string) []byte {
	return opening(product, serial, key, at, nonce, nil)
}

// opening adds to the first line what the MAC does not cover.
func opening(product, serial string, key []byte, at time.Time, nonce string, more map[string]any) []byte {
	ts := at.Unix()
	m := hmac.New(sha256.New, key)
	fmt.Fprintf(m, "aiiot-dtu-hello-v1\n%s\n%s\n%d\n%s", product, serial, ts, nonce)
	line := map[string]any{
		"dtu": 1, "product": product, "serial": serial, "ts": ts, "nonce": nonce, "mac": hex.EncodeToString(m.Sum(nil)),
	}
	maps.Copy(line, more)
	b, err := json.Marshal(line)
	if err != nil {
		panic(err) // strings and numbers only
	}
	return append(b, '\n')
}

// Heartbeat is the keep-alive.
var Heartbeat = []byte{0xFF, 'H', 'B', '\n'}

// DTUAnswer is the platform's answer to the opening.
type DTUAnswer struct {
	OK         bool   `json:"ok"`
	Error      string `json:"error"`
	Time       int64  `json:"time"`
	HeartbeatS int    `json:"heartbeat_s"`
	Proof      string `json:"proof"`
}

// Run connects and serves the bus, again after every loss of the connection,
// until ctx ends. It returns early with an error if the platform refuses the
// DTU for a reason that will not go away.
func (d *DTU) Run(ctx context.Context) error {
	for {
		d.mu.Lock()
		down, resume := d.down, d.resume
		d.mu.Unlock()
		if down {
			select {
			case <-ctx.Done():
				return nil
			case <-resume:
				continue
			}
		}
		err := d.session(ctx)
		if ctx.Err() != nil {
			return nil
		}
		var refused refusal
		if errors.As(err, &refused) && (refused == "unauthorized" || refused == "forbidden" || refused == "bad_request") {
			return err
		}
		d.cfg.Logf("dtu: %v", err)
		select {
		case <-ctx.Done():
			return nil
		case <-resume:
		case <-time.After(d.cfg.Retry):
		}
	}
}

type refusal string

func (r refusal) Error() string { return ErrRefused.Error() + ": " + string(r) }
func (r refusal) Unwrap() error { return ErrRefused }

// Drop closes the connection and stays away until Resume.
func (d *DTU) Drop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.down = true
	if d.conn != nil {
		_ = d.conn.Close()
	}
}

// Resume connects again after Drop.
func (d *DTU) Resume() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down {
		d.down = false
		close(d.resume)
		d.resume = make(chan struct{})
	}
}

// Sessions is how many openings the platform has accepted.
func (d *DTU) Sessions() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sessions
}

// TLSConfig verifies the server against the certificates of the PEM file at
// caFile, and nothing else.
func TLSConfig(caFile string) (*tls.Config, error) {
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("sim: read the CA file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("sim: %s holds no certificate", caFile)
	}
	return &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}, nil
}

func (d *DTU) dial(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	if d.cfg.TLS == nil {
		return dialer.DialContext(ctx, "tcp", d.cfg.Address)
	}
	return (&tls.Dialer{NetDialer: dialer, Config: d.cfg.TLS}).DialContext(ctx, "tcp", d.cfg.Address)
}

func (d *DTU) session(ctx context.Context) error {
	c, err := d.dial(ctx)
	if err != nil {
		return fmt.Errorf("sim: connect: %w", err)
	}
	defer c.Close()
	d.mu.Lock()
	if d.down {
		d.mu.Unlock()
		return nil
	}
	d.conn = c
	d.mu.Unlock()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(ctx, func() { _ = c.Close() })()

	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return err
	}
	nonce := hex.EncodeToString(random)
	if err := c.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		return err
	}
	var more map[string]any
	if version := d.Version(); version != "" {
		more = map[string]any{"upgrade": 1, "fw": version, "board": d.cfg.Board}
	}
	if _, err := c.Write(opening(d.cfg.Product, d.cfg.Serial, d.cfg.Key, time.Now(), nonce, more)); err != nil {
		return fmt.Errorf("sim: opening: %w", err)
	}
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("sim: no answer to the opening: %w", err)
	}
	var a DTUAnswer
	if err := json.Unmarshal(line, &a); err != nil {
		return fmt.Errorf("sim: answer: %w", err)
	}
	if !a.OK {
		return refusal(a.Error)
	}
	m := hmac.New(sha256.New, d.cfg.Key)
	fmt.Fprintf(m, "aiiot-dtu-accept-v1\n%s\n%d", nonce, a.Time)
	if proof, err := hex.DecodeString(a.Proof); err != nil || !hmac.Equal(proof, m.Sum(nil)) {
		return errors.New("sim: the platform did not prove that it holds the key")
	}
	if err := c.SetDeadline(time.Time{}); err != nil {
		return err
	}
	d.mu.Lock()
	d.sessions++
	d.mu.Unlock()
	d.cfg.Logf("dtu: accepted")

	var writing sync.Mutex // a keep-alive never goes into the middle of a frame
	send := func(b []byte) {
		writing.Lock()
		defer writing.Unlock()
		_, _ = c.Write(b)
	}
	var background sync.WaitGroup
	defer background.Wait()
	defer cancel()
	d.mu.Lock()
	report := d.report
	d.report = nil
	d.mu.Unlock()
	if report != nil {
		send(report)
	}
	every := time.Duration(a.HeartbeatS) * time.Second
	if every > 0 {
		background.Go(func() {
			t := time.NewTicker(every)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					send(Heartbeat)
				}
			}
		})
	}

	var buf []byte
	chunk := make([]byte, 512)
	for {
		n, err := r.Read(chunk)
		if err != nil {
			return fmt.Errorf("sim: connection: %w", err)
		}
		buf = append(buf, chunk[:n]...)
		for {
			if len(buf) > 0 && buf[0] == 0xFF { // a line of the platform, not a request
				line, rest, whole := bytes.Cut(buf, []byte{'\n'})
				if !whole {
					break
				}
				if body, ok := bytes.CutPrefix(line, []byte("\xffUG ")); ok {
					var u dtuUpgrade
					if json.Unmarshal(body, &u) == nil && d.begin() {
						// Not under the session: the restart ends that.
						background.Go(func() { d.install(context.WithoutCancel(ctx), c, u, send) })
					}
				}
				buf = bytes.Clone(rest)
				continue
			}
			size, ok := requestSize(buf)
			if !ok { // not a request: a serial bus would ignore it
				buf = nil
				break
			}
			if size == 0 || len(buf) < size {
				break
			}
			frame := buf[:size]
			buf = buf[size:]
			if modbus.CRC(frame[:size-2]) != binary.LittleEndian.Uint16(frame[size-2:]) {
				continue
			}
			for _, meter := range d.cfg.Meters {
				if meter.Unit != frame[0] {
					continue
				}
				reply, delay := meter.reply(frame[1 : size-2])
				switch {
				case reply == nil:
				case delay > 0:
					background.Go(func() {
						select {
						case <-ctx.Done():
						case <-time.After(delay):
							send(reply)
						}
					})
				default:
					send(reply)
				}
			}
		}
	}
}

// requestSize is the length of the request that starts b, 0 while it cannot be
// told. It is false for a function the meters do not have.
func requestSize(b []byte) (int, bool) {
	if len(b) < 2 {
		return 0, true
	}
	switch modbus.Function(b[1]) {
	case modbus.ReadCoils, modbus.ReadDiscreteInputs, modbus.ReadHoldingRegisters, modbus.ReadInputRegisters,
		modbus.WriteSingleCoil, modbus.WriteSingleRegister:
		return 8, true
	case modbus.WriteMultipleCoils, modbus.WriteMultipleRegisters:
		if len(b) < 7 {
			return 0, true
		}
		return 9 + int(b[6]), true
	}
	return 0, false
}

// dtuUpgrade is the platform's message of an upgrade.
type dtuUpgrade struct {
	Version   string `json:"version"`
	Component string `json:"component,omitempty"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Force     bool   `json:"force"`
}

// Version is the firmware the DTU runs, "" for a transparent one.
func (d *DTU) Version() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.version
}

// begin claims the one upgrade a DTU works on at a time.
func (d *DTU) begin() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.upgrade || d.version == "" || d.cfg.Upgrade == UpgradeSkip {
		return false
	}
	d.upgrade = true
	return true
}

func otaReport(version, state, reason string) []byte {
	b, err := json.Marshal(struct {
		Version string `json:"version"`
		State   string `json:"state"`
		Error   string `json:"error,omitempty"`
	}{version, state, reason})
	if err != nil {
		panic(err) // strings only
	}
	return append(append([]byte("\xffOT "), b...), '\n')
}

// install plays one upgrade on the connection it came by.
func (d *DTU) install(ctx context.Context, c net.Conn, u dtuUpgrade, send func([]byte)) {
	defer func() {
		d.mu.Lock()
		defer d.mu.Unlock()
		d.upgrade = false
	}()
	behavior := d.cfg.Upgrade
	send(otaReport(u.Version, "downloading", ""))
	got, err := download(ctx, d.cfg.HTTPClient, u.URL, behavior == UpgradeBrokenDownload)
	if err == nil && (got.Size != u.Size || got.SHA256 != u.SHA256) {
		err = errors.New("sim: the image is not the one announced")
	}
	if err != nil {
		d.cfg.Logf("dtu: %v", err)
		send(otaReport(u.Version, "failed", "download"))
		return
	}
	switch behavior {
	case UpgradeVanish:
		d.Drop()
		return
	case UpgradeInstall:
		d.mu.Lock()
		d.version = u.Version
		d.mu.Unlock()
	case UpgradeNoBoot:
		d.mu.Lock()
		d.report = otaReport(u.Version, "failed", "rolled back")
		d.mu.Unlock()
	}
	d.cfg.Logf("dtu: restarting after %s", u.Version)
	_ = c.Close()
}
