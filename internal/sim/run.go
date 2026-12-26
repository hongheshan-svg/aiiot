package sim

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
)

// Result is the outcome of one device's scenario.
type Result struct {
	Device  string
	HelloMS float64
	Turns   []*TurnResult
	// Ack is the reply to the wake word, if one was awaited.
	Ack *TurnResult
	// SampleRate of the reply audio; zero if never connected.
	SampleRate int
	Err        error
}

// Audio concatenates the decoded replies.
func (r *Result) Audio() []int16 {
	var out []int16
	for _, t := range r.Turns {
		out = append(out, t.Audio...)
	}
	return out
}

// Run boots the device (unless a websocket URL is configured), connects and
// plays the scenario. Result.Err holds the first failure.
func (d *Device) Run(ctx context.Context) *Result {
	r := &Result{Device: d.cfg.Identity.MAC}
	r.Err = d.run(ctx, r)
	// Told to restart for an upgrade: it boots again and plays the scenario.
	for range maxInstalls {
		if !errors.Is(r.Err, ErrRebootRequested) || d.cfg.Upgrade == UpgradeSkip {
			break
		}
		r.Turns = nil
		r.Err = d.run(ctx, r)
	}
	ev := Event{Dir: DirLocal, Type: "result", State: "ok"}
	if r.Err != nil {
		ev.State, ev.Error = "failed", r.Err.Error()
		d.logf("failed: %v", r.Err)
	} else {
		d.logf("done")
	}
	d.emit(ev)
	return r
}

func (d *Device) run(ctx context.Context, r *Result) (err error) {
	if d.mqtt != nil {
		if _, err := d.Boot(ctx); err != nil {
			return err
		}
		// What it is told to restart for stays with the connection that told it.
		d.mqtt.restarted()
		if len(d.mqttSettings) == 0 {
			return errors.New("sim: the OTA response has no mqtt section, so the firmware would use websocket")
		}
		if err := d.ConnectBroker(ctx); err != nil {
			return err
		}
		defer d.Disconnect()
	} else if d.cfg.WebSocketURL == "" {
		ota, err := d.Boot(ctx)
		if err != nil {
			return err
		}
		if ota.MQTT != nil && !d.cfg.IgnoreMQTT {
			return errors.New("sim: the OTA response has an mqtt section, so the firmware would use MQTT, not websocket")
		}
		if ota.WebSocket == nil {
			return errors.New("sim: the OTA response has no websocket section, so the firmware would use MQTT")
		}
	}
	s, err := d.Connect(ctx)
	if err != nil {
		return err
	}
	defer func() {
		// A server closing first is not a failure once the scenario is done.
		_ = s.Close()
	}()
	r.HelloMS, r.SampleRate = s.HelloMS, s.hello.SampleRate
	sc := d.cfg.Scenario
	if sc.Idle != 0 {
		defer func() {
			if err == nil {
				_ = s.Close()
				err = d.Idle(ctx, sc.Idle)
			}
		}()
	}
	if sc.WakeWord != "" {
		ack, err := s.Wake(ctx)
		r.Ack = ack
		if err != nil {
			return err
		}
	}
	for range sc.Turns {
		t, err := s.Turn(ctx, sc.Speech)
		r.Turns = append(r.Turns, t)
		if err != nil {
			return err
		}
	}
	if sc.Linger > 0 {
		// The firmware just goes idle when the server closes the channel.
		if err := s.Wait(ctx, sc.Linger); err != nil && !errors.Is(err, ErrConnectionClosed) {
			return err
		}
	}
	return nil
}

// Percentiles summarizes latencies in milliseconds (nearest rank).
type Percentiles struct {
	Count int     `json:"count"`
	P50   float64 `json:"p50"`
	P90   float64 `json:"p90"`
	P99   float64 `json:"p99"`
	Max   float64 `json:"max"`
}

func percentiles(v []float64) Percentiles {
	if len(v) == 0 {
		return Percentiles{}
	}
	slices.Sort(v)
	at := func(p float64) float64 { return v[max(0, int(math.Ceil(p*float64(len(v))))-1)] }
	return Percentiles{len(v), at(0.5), at(0.9), at(0.99), v[len(v)-1]}
}

// Summary aggregates a fleet run.
type Summary struct {
	Devices   int                    `json:"devices"`
	Succeeded int                    `json:"succeeded"`
	Failed    int                    `json:"failed"`
	Errors    map[string]int         `json:"errors,omitempty"`
	Latency   map[string]Percentiles `json:"latency_ms"`
}

// Summarize aggregates results. Latencies are keyed hello, stt, tts_start and
// first_audio.
func Summarize(results []*Result) Summary {
	s := Summary{Devices: len(results), Errors: map[string]int{}, Latency: map[string]Percentiles{}}
	values := map[string][]float64{}
	add := func(k string, v *float64) {
		if v != nil {
			values[k] = append(values[k], *v)
		}
	}
	for _, r := range results {
		if r.Err != nil {
			s.Failed++
			s.Errors[r.Err.Error()]++
		} else {
			s.Succeeded++
		}
		if r.SampleRate != 0 {
			add("hello", &r.HelloMS)
		}
		for _, t := range r.Turns {
			add("stt", t.STTMS)
			add("tts_start", t.TTSStartMS)
			add("first_audio", t.FirstAudioMS)
		}
	}
	for k, v := range values {
		s.Latency[k] = percentiles(v)
	}
	return s
}

// RunFleet runs the devices concurrently and returns their results in order.
func RunFleet(ctx context.Context, devices []*Device) []*Result {
	results := make([]*Result, len(devices))
	var wg sync.WaitGroup
	for i, d := range devices {
		wg.Go(func() { results[i] = d.Run(ctx) })
	}
	wg.Wait()
	return results
}
