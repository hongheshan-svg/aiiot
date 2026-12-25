package sim

// A simulated transparent DTU, the platform's own gateway hardware: the opening
// of docs/protocol-dtu.md, the keep-alive, and an RS-485 bus with meters. It is
// written from that document and shares no code with the adapter.

import (
	"bufio"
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
	"net"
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
	return &DTU{cfg: c, resume: make(chan struct{})}, nil
}

// Opening is the first line of a DTU.
func Opening(product, serial string, key []byte, at time.Time, nonce string) []byte {
	ts := at.Unix()
	m := hmac.New(sha256.New, key)
	fmt.Fprintf(m, "aiiot-dtu-hello-v1\n%s\n%s\n%d\n%s", product, serial, ts, nonce)
	b, err := json.Marshal(map[string]any{
		"dtu": 1, "product": product, "serial": serial, "ts": ts, "nonce": nonce, "mac": hex.EncodeToString(m.Sum(nil)),
	})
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
	if _, err := c.Write(Opening(d.cfg.Product, d.cfg.Serial, d.cfg.Key, time.Now(), nonce)); err != nil {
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
