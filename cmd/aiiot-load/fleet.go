package main

// The simulated devices: package sim plays each of them.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// backoff spreads the return of many devices that lost their node at once, as
// firmware does.
func backoff(attempt int) time.Duration {
	d := min(time.Second<<min(attempt, 4), 10*time.Second)
	return d/2 + rand.N(d)
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

type fleet struct {
	rec    *recorder
	toys   atomic.Int64 // connected now
	dtus   atomic.Int64
	server string
	http   *http.Client
	listen sim.ListenMode // of talking toys
	speech []int16

	mu     sync.Mutex
	meters []meterRef // of connected DTUs and others
	storm  stormClock
}

type meterRef struct {
	id     string
	online *atomic.Bool
}

// stormClock measures how long it takes until all that were lost are back.
type stormClock struct {
	lost      int
	since     time.Time
	recovered time.Duration // of the last wave
}

func (f *fleet) lost() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if f.storm.lost == 0 {
		f.storm.since = now
	}
	f.storm.lost++
	f.rec.count("disconnects")
	return now
}

func (f *fleet) back(since time.Time) {
	f.rec.took("reconnect", time.Since(since))
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.storm.lost--; f.storm.lost == 0 {
		f.storm.recovered = max(f.storm.recovered, time.Since(f.storm.since))
	}
}

// toy plays one device until ctx ends: it checks in, opens a session and either
// talks, with a pause after each turn, or stays idle.
func (f *fleet) toy(ctx context.Context, productKey string, id sim.Identity, talks bool, every time.Duration) {
	var lostAt time.Time
	for attempt := 0; ctx.Err() == nil; attempt++ {
		if attempt > 0 && !pause(ctx, backoff(attempt-1)) {
			return
		}
		d, err := sim.NewDevice(sim.Config{
			Identity: id, OTAURL: f.server + "/d/" + productKey + "/xiaozhi/ota/", HTTPClient: f.http,
			Scenario: sim.Scenario{Mode: f.listen, Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}},
			Timeouts: sim.Timeouts{Hello: 15 * time.Second, Reply: 20 * time.Second},
		})
		if err != nil {
			f.rec.failed("toy", err)
			return
		}
		start := time.Now()
		if _, err := d.Boot(ctx); err != nil {
			if ctx.Err() == nil {
				f.rec.failed("check-in", err)
			}
			continue
		}
		f.rec.took("check_in", time.Since(start))
		s, err := d.Connect(ctx)
		if err != nil {
			if ctx.Err() == nil {
				f.rec.failed("connect", err)
			}
			continue
		}
		f.rec.took("toy_connect", time.Since(start))
		if !lostAt.IsZero() {
			f.back(lostAt)
			lostAt = time.Time{}
		}
		attempt = 0
		f.toys.Add(1)
		err = f.converse(ctx, s, talks, every)
		f.toys.Add(-1)
		_ = s.Close()
		if ctx.Err() != nil {
			return
		}
		f.rec.failed("session", err)
		lostAt = f.lost()
	}
}

func (f *fleet) converse(ctx context.Context, s *sim.Session, talks bool, every time.Duration) error {
	if !talks {
		return s.Wait(ctx, math.MaxInt64/2)
	}
	if err := s.Wait(ctx, rand.N(every)); err != nil { // not all at once
		return err
	}
	for {
		turn, err := s.Turn(ctx, f.speech)
		if err != nil {
			if errors.Is(err, sim.ErrConnectionClosed) || ctx.Err() != nil {
				return err
			}
			f.rec.failed("turn", err)
		} else {
			f.rec.count("turns")
			if v := turn.FirstAudioMS; v != nil {
				f.rec.ms("first_sound", *v)
			}
		}
		if err := s.Wait(ctx, every); err != nil {
			return err
		}
	}
}

// mqttToy plays one toy that uses MQTT, as the firmware does: it checks in when
// it is switched on, stays connected, and after a loss connects again with the
// same credential, always after the same wait. A talking one opens a UDP
// channel for each conversation.
func (f *fleet) mqttToy(ctx context.Context, productKey string, id sim.Identity, talks bool, every, retry time.Duration) {
	d, err := sim.NewDevice(sim.Config{
		Identity: id, OTAURL: f.server + "/d/" + productKey + "/xiaozhi/ota/", HTTPClient: f.http,
		Transport: sim.TransportMQTT,
		Scenario:  sim.Scenario{Mode: f.listen, Expect: []string{sim.ExpectSTT, sim.ExpectTTS, sim.ExpectAudio}},
		Timeouts:  sim.Timeouts{Hello: 15 * time.Second, Reply: 20 * time.Second},
	})
	if err != nil {
		f.rec.failed("toy", err)
		return
	}
	defer d.Disconnect()
	for attempt := 0; ctx.Err() == nil; attempt++ {
		start := time.Now()
		if _, err := d.Boot(ctx); err != nil {
			if ctx.Err() == nil {
				f.rec.failed("check-in", err)
				pause(ctx, backoff(attempt))
			}
			continue
		}
		f.rec.took("check_in", time.Since(start))
		break
	}
	var lostAt time.Time
	for ctx.Err() == nil {
		start := time.Now()
		if err := d.ConnectBroker(ctx); err != nil {
			if ctx.Err() == nil {
				f.rec.failed("mqtt connect", err)
				pause(ctx, retry)
			}
			continue
		}
		f.rec.took("mqtt_connect", time.Since(start))
		if !lostAt.IsZero() {
			f.back(lostAt)
			lostAt = time.Time{}
		}
		f.toys.Add(1)
		err := f.stayOn(ctx, d, talks, every)
		f.toys.Add(-1)
		if ctx.Err() != nil {
			return
		}
		f.rec.failed("mqtt", err)
		lostAt = f.lost()
		d.Disconnect()
		pause(ctx, retry)
	}
}

// stayOn keeps a connected MQTT toy going until its connection is lost.
func (f *fleet) stayOn(ctx context.Context, d *sim.Device, talks bool, every time.Duration) error {
	if !talks {
		return d.Idle(ctx, -1)
	}
	if err := d.Idle(ctx, rand.N(every)); err != nil { // not all at once
		return err
	}
	for {
		start := time.Now()
		s, err := d.Connect(ctx)
		if err == nil {
			f.rec.took("session_open", time.Since(start))
			var turn *sim.TurnResult
			if turn, err = s.Turn(ctx, f.speech); err == nil {
				f.rec.count("turns")
				if v := turn.FirstAudioMS; v != nil {
					f.rec.ms("first_sound", *v)
				}
			}
			_ = s.Close()
		}
		if errors.Is(err, sim.ErrConnectionClosed) {
			return err
		}
		if err != nil && ctx.Err() == nil {
			f.rec.failed("turn", err)
		}
		if err := d.Idle(ctx, every); err != nil {
			return err
		}
	}
}

// gateway is one DTU to run, with the ids of the meters behind it.
type gateway struct {
	serial string
	meters []string
}

// dtu runs one DTU until ctx ends.
func (f *fleet) dtu(ctx context.Context, address, productKey string, masterKey []byte, g gateway) {
	key, err := device.SerialKey(masterKey, productKey, g.serial)
	if err != nil {
		f.rec.failed("dtu", err)
		return
	}
	var meters []*sim.Meter
	for i := range g.meters {
		meters = append(meters, sim.DefaultMeter(byte(i+1), rand.Uint64()))
	}
	// The simulator reports a lost connection, and a failed attempt, to Logf.
	var mu sync.Mutex
	var lostAt time.Time
	online := &atomic.Bool{}
	seen := 0
	var d *sim.DTU
	d, err = sim.NewDTU(sim.DTUConfig{Address: address, Product: productKey, Serial: g.serial, Key: key,
		Meters: meters, Retry: 500*time.Millisecond + rand.N(2*time.Second),
		Logf: func(format string, a ...any) {
			mu.Lock()
			defer mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			for _, v := range a {
				if err, ok := v.(error); ok {
					f.rec.failed("dtu", err)
				}
			}
			if online.CompareAndSwap(true, false) {
				f.dtus.Add(-1)
				lostAt = f.lost()
			}
		}})
	if err != nil {
		f.rec.failed("dtu", err)
		return
	}
	f.mu.Lock()
	for _, id := range g.meters {
		f.meters = append(f.meters, meterRef{id, online})
	}
	f.mu.Unlock()
	start := time.Now()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := d.Run(ctx); err != nil {
			f.rec.failed("dtu refused", err)
		}
	}()
	t := time.NewTicker(50 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-done:
			if online.Load() {
				f.dtus.Add(-1)
			}
			return
		case <-t.C:
		}
		if n := d.Sessions(); n > seen {
			mu.Lock()
			if seen == 0 {
				f.rec.took("dtu_connect", time.Since(start))
			}
			seen = n
			if !lostAt.IsZero() {
				f.back(lostAt)
				lostAt = time.Time{}
			}
			if online.CompareAndSwap(false, true) {
				f.dtus.Add(1)
			}
			mu.Unlock()
		}
	}
}

// commands writes a setpoint of a random reachable meter rate times a second,
// through the admin API, and records how long until the device had done it.
func (f *fleet) commands(ctx context.Context, a *admin, rate float64) {
	if rate <= 0 {
		return
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	slots := make(chan struct{}, 256)
	t := time.NewTicker(max(time.Duration(float64(time.Second)/rate), time.Millisecond))
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		f.mu.Lock()
		var id string
		if n := len(f.meters); n > 0 {
			if m := f.meters[rand.IntN(n)]; m.online.Load() {
				id = m.id
			}
		}
		f.mu.Unlock()
		if id == "" {
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			f.rec.count("commands skipped: 256 already waiting")
			continue
		}
		wg.Go(func() {
			defer func() { <-slots }()
			var out struct {
				Outcome string `json:"outcome"`
				Code    string `json:"error_code"`
			}
			start := time.Now()
			err := a.call(ctx, http.MethodPost, "/devices/"+id+"/properties",
				map[string]any{"values": map[string]any{"setpoint": rand.IntN(100)}, "wait_seconds": 10}, &out)
			switch {
			case ctx.Err() != nil:
			case err != nil:
				f.rec.failed("command", err)
			default:
				f.rec.count(fmt.Sprintf("command %s %s", out.Outcome, out.Code))
				if out.Outcome == "applied" {
					f.rec.took("command_round_trip", time.Since(start))
				}
			}
		})
	}
}
