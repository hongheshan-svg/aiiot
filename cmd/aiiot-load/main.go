// Command aiiot-load measures what a running deployment carries: it plays many
// devices with package sim and reports rates, latencies and what the nodes use.
//
// It needs a tenant with the agent and the demo vendors of `aiiotd setup` (a
// demo build), an administrator of it, and, for DTUs, the master key of the
// deployment. It creates the products and devices it needs and keeps them for
// the next run. See docs/cluster.md.
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/sim"
)

type options struct {
	server, dtu, user, out, ops, nats, prefix, transport, listen string
	toys, dtus, meters                                           int
	talk, ramp, commands                                         float64
	pause, poll, duration, settle, retry                         time.Duration
}

func parse(args []string, stderr io.Writer) (*options, error) {
	o := &options{}
	fs := flag.NewFlagSet("aiiot-load", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.server, "server", "http://127.0.0.1:8080", "address of the load balancer")
	fs.StringVar(&o.dtu, "dtu", "127.0.0.1:9500", "address the DTUs connect to")
	fs.StringVar(&o.user, "user", "load.admin", "administrator of the tenant; password in LOAD_ADMIN_PASSWORD")
	fs.StringVar(&o.prefix, "prefix", "load", "what the products and devices of this tool are called")
	fs.IntVar(&o.toys, "toys", 0, "xiaozhi devices that stay connected")
	fs.StringVar(&o.transport, "transport", sim.TransportMQTT, "of the toys: mqtt (with UDP audio) or ws")
	fs.StringVar(&o.listen, "listen", string(sim.ModeManual), "how a talking toy ends a turn: manual (it says so) or auto (the platform finds the end in the silence)")
	fs.DurationVar(&o.retry, "mqtt-retry", time.Minute, "how long an MQTT toy waits to reconnect; the firmware: 60s, always")
	fs.Float64Var(&o.talk, "talk", 0, "share of the toys that keep talking, 0 to 1")
	fs.DurationVar(&o.pause, "pause", 10*time.Second, "between the turns of a talking toy")
	fs.IntVar(&o.dtus, "dtus", 0, "DTUs")
	fs.IntVar(&o.meters, "meters", 2, "meters behind each DTU, four points each")
	fs.DurationVar(&o.poll, "poll", 10*time.Second, "how often each meter is read; the product keeps the first value given")
	fs.Float64Var(&o.commands, "commands", 0, "property writes per second, to meters")
	fs.Float64Var(&o.ramp, "ramp", 100, "devices started per second")
	fs.DurationVar(&o.settle, "settle", 10*time.Second, "after the ramp, before measuring")
	fs.DurationVar(&o.duration, "duration", time.Minute, "measured")
	fs.StringVar(&o.ops, "ops", "", "operations addresses of the nodes, comma separated, for /metrics")
	fs.StringVar(&o.nats, "nats", "", "monitoring addresses of the NATS servers, comma separated")
	fs.StringVar(&o.out, "json", "", "also write the report to this file; - for standard output")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}
	switch {
	case fs.NArg() > 0:
		return nil, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	case o.toys < 0 || o.dtus < 0 || o.meters < 0 || o.meters > 247:
		return nil, errors.New("-toys and -dtus must not be negative, -meters is 0 to 247")
	case o.toys+o.dtus == 0:
		return nil, errors.New("nothing to run: give -toys or -dtus")
	case o.transport != sim.TransportMQTT && o.transport != "ws":
		return nil, errors.New("-transport is mqtt or ws")
	case o.listen != string(sim.ModeManual) && o.listen != string(sim.ModeAuto):
		return nil, errors.New("-listen is manual or auto")
	case o.retry <= 0:
		return nil, errors.New("-mqtt-retry must be positive")
	case o.talk < 0 || o.talk > 1:
		return nil, errors.New("-talk is between 0 and 1")
	case o.ramp <= 0 || o.duration <= 0 || o.pause <= 0 || o.poll <= 0:
		return nil, errors.New("-ramp, -duration, -pause and -poll must be positive")
	}
	return o, nil
}

func list(s string) []string {
	return slices.DeleteFunc(strings.Split(s, ","), func(v string) bool { return v == "" })
}

type report struct {
	Toys      int                `json:"toys"`
	Talking   int                `json:"talking"`
	DTUs      int                `json:"dtus"`
	Meters    int                `json:"meters_per_dtu"`
	PollS     float64            `json:"poll_s"`
	Connected map[string]int64   `json:"connected_at_end"`
	RampS     float64            `json:"ramp_s"`
	ConnectPS float64            `json:"connections_per_s"`
	Latency   map[string]latency `json:"latency"`
	Counts    map[string]int     `json:"counts"`
	RecoveryS float64            `json:"longest_recovery_s"`
	Steady    usage              `json:"steady"`
	WholeRun  usage              `json:"whole_run"`
	SetupS    float64            `json:"setup_s"`
}

type seeded struct {
	toyProduct, dtuProduct string // keys
	toys                   []sim.Identity
	gateways               []gateway
}

func seed(ctx context.Context, a *admin, o *options) (*seeded, error) {
	out := &seeded{toyProduct: o.prefix + "-toy", dtuProduct: o.prefix + "-dtu"}
	spec := map[string]any{"name": "Load toy", "category": "ai_toy", "provisioning": "preregistered"}
	base := "02:10:00:00:00:00"
	if o.transport == sim.TransportMQTT {
		out.toyProduct, base = o.prefix+"-mqtt-toy", "02:11:00:00:00:00"
		spec["name"], spec["protocol_config"] = "Load MQTT toy", json.RawMessage(`{"transport":"mqtt"}`)
		// The cluster of deploy/cluster speaks MQTT without TLS.
		spec["allow_plaintext_control"] = true
	}
	if o.toys > 0 {
		p, err := a.product(ctx, out.toyProduct, spec)
		if err != nil {
			return nil, fmt.Errorf("toy product: %w", err)
		}
		out.toys = make([]sim.Identity, o.toys)
		err = each(ctx, o.toys, 16, func(ctx context.Context, i int) error {
			id, err := sim.NewIdentity(base, i)
			if err != nil {
				return err
			}
			out.toys[i] = id
			_, err = a.device(ctx, map[string]any{"product_id": p.ID, "device_key": id.MAC})
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("toys: %w", err)
		}
	}
	if o.dtus == 0 {
		return out, nil
	}
	gw, err := a.product(ctx, out.dtuProduct, map[string]any{"name": "Load gateway", "category": "industrial_gateway",
		"allow_plaintext_control": true})
	if err != nil {
		return nil, fmt.Errorf("gateway product: %w", err)
	}
	meter, err := a.product(ctx, o.prefix+"-meter", map[string]any{"name": "Load meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(meterModel), "protocol_config": json.RawMessage(meterTable(o.poll))})
	if err != nil {
		return nil, fmt.Errorf("meter product: %w", err)
	}
	out.gateways = make([]gateway, o.dtus)
	err = each(ctx, o.dtus, 16, func(ctx context.Context, i int) error {
		g := gateway{serial: fmt.Sprintf("%s-%06d", o.prefix, i)}
		id, err := a.device(ctx, map[string]any{"product_id": gw.ID, "device_key": g.serial})
		if err != nil {
			return err
		}
		for m := range o.meters {
			child, err := a.device(ctx, map[string]any{"product_id": meter.ID, "parent_id": id,
				"device_key": fmt.Sprintf("%s-m%d", g.serial, m+1), "address": fmt.Sprint(m + 1)})
			if err != nil {
				return err
			}
			g.meters = append(g.meters, child)
		}
		out.gateways[i] = g
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("DTUs: %w", err)
	}
	return out, nil
}

// tone is the utterance: one second of 440 Hz at 16 kHz.
func tone() []int16 {
	pcm := make([]int16, 16000)
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	return pcm
}

func run(ctx context.Context, o *options, getenv func(string) string, progress io.Writer) (*report, error) {
	a := &admin{base: o.server, user: o.user, password: getenv("LOAD_ADMIN_PASSWORD"),
		http: &http.Client{Timeout: 30 * time.Second}}
	var masterKey []byte
	if o.dtus > 0 {
		var err error
		if masterKey, err = base64.StdEncoding.DecodeString(getenv("AIIOT_SECURITY__MASTER_KEY")); err != nil || len(masterKey) != 32 {
			return nil, errors.New("DTUs need AIIOT_SECURITY__MASTER_KEY, the deployment's")
		}
	}
	started := time.Now()
	s, err := seed(ctx, a, o)
	if err != nil {
		return nil, err
	}
	rep := &report{Toys: o.toys, Talking: int(float64(o.toys) * o.talk), DTUs: o.dtus, Meters: o.meters,
		PollS: o.poll.Seconds(), SetupS: math.Round(time.Since(started).Seconds())}
	fmt.Fprintf(progress, "set up in %.0f s\n", rep.SetupS)
	smp, err := newSampler(list(o.ops), list(o.nats), getenv("AIIOT_STORE__DSN"))
	if err != nil {
		return nil, err
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConnsPerHost = 256
	f := &fleet{rec: newRecorder(), server: o.server, speech: tone(), listen: sim.ListenMode(o.listen),
		http: &http.Client{Transport: transport, Timeout: 30 * time.Second}}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup

	var samples []sample
	var steady int // index of the first sample of the measured phase
	var mu sync.Mutex
	take := func() {
		v := smp.take(ctx)
		if ctx.Err() == nil {
			mu.Lock()
			samples = append(samples, v)
			mu.Unlock()
		}
	}
	take()
	wg.Go(func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for n := 1; ; n++ {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			take()
			if n%5 == 0 {
				_, counts := f.rec.snapshot()
				fmt.Fprintf(progress, "connected: %d toys, %d DTUs; %d turns, %d disconnects\n",
					f.toys.Load(), f.dtus.Load(), counts["turns"], counts["disconnects"])
			}
		}
	})

	// The ramp: DTUs and toys in turn, at the rate asked for.
	rampStart := time.Now()
	total := max(o.toys, o.dtus)
	every := time.Duration(float64(time.Second) / o.ramp)
	next, launched := time.Now(), 0
	start := func(fn func()) {
		if d := time.Until(next); d > 0 {
			pause(ctx, d)
		}
		next = next.Add(every)
		launched++
		wg.Go(fn)
	}
	for i := 0; i < total && ctx.Err() == nil; i++ {
		if i < o.dtus {
			g := s.gateways[i]
			start(func() { f.dtu(ctx, o.dtu, s.dtuProduct, masterKey, g) })
		}
		if i < o.toys {
			id, talks := s.toys[i], i < rep.Talking
			if o.transport == sim.TransportMQTT {
				start(func() { f.mqttToy(ctx, s.toyProduct, id, talks, o.pause, o.retry) })
			} else {
				start(func() { f.toy(ctx, s.toyProduct, id, talks, o.pause) })
			}
		}
	}
	for ctx.Err() == nil && f.toys.Load()+f.dtus.Load() < int64(o.toys+o.dtus) &&
		time.Since(rampStart) < time.Duration(launched)*every+time.Minute {
		pause(ctx, 100*time.Millisecond)
	}
	rep.RampS = math.Round(time.Since(rampStart).Seconds()*10) / 10
	rep.ConnectPS = math.Round(float64(f.toys.Load()+f.dtus.Load()) / max(rep.RampS, 0.1))
	fmt.Fprintf(progress, "ramp done in %.1f s; measuring for %s\n", rep.RampS, o.duration)

	wg.Go(func() { f.commands(ctx, a, o.commands) })
	if pause(ctx, o.settle) {
		take()
		mu.Lock()
		steady = len(samples) - 1
		mu.Unlock()
		pause(ctx, o.duration)
		take()
	}
	rep.Connected = map[string]int64{"toys": f.toys.Load(), "dtus": f.dtus.Load()}
	rep.Latency, rep.Counts = f.rec.snapshot()
	mu.Lock()
	rep.Steady, rep.WholeRun = summarize(samples[steady:]), summarize(samples)
	mu.Unlock()
	f.mu.Lock()
	rep.RecoveryS = math.Round(f.storm.recovered.Seconds()*10) / 10
	f.mu.Unlock()
	cancel()
	wg.Wait()
	return rep, nil
}

func (r *report) table(w io.Writer) {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	defer t.Flush()
	fmt.Fprintf(t, "\nconnected\t%d of %d toys (%d talking), %d of %d DTUs x %d meters\n",
		r.Connected["toys"], r.Toys, r.Talking, r.Connected["dtus"], r.DTUs, r.Meters)
	fmt.Fprintf(t, "ramp\t%.1f s, %.0f connections/s\n", r.RampS, r.ConnectPS)
	if r.RecoveryS > 0 {
		fmt.Fprintf(t, "longest recovery\t%.1f s\n", r.RecoveryS)
	}
	fmt.Fprintf(t, "\nlatency\tn\tp50 ms\tp95 ms\tp99 ms\tmax ms\n")
	for _, name := range keys(r.Latency) {
		l := r.Latency[name]
		fmt.Fprintf(t, "%s\t%d\t%.1f\t%.1f\t%.1f\t%.1f\n", name, l.Count, l.P50, l.P95, l.P99, l.Max)
	}
	fmt.Fprintf(t, "\nnode\tcores\tpeak RSS MB\theap MB\tgoroutines\tconnections\n")
	for _, n := range r.Steady.Nodes {
		fmt.Fprintf(t, "%s\t%.2f\t%.0f\t%.0f\t%.0f\t%.0f\n", n.Node, n.Cores, n.PeakRSSMB, n.PeakHeapMB, n.Goroutines, n.Connections)
	}
	fmt.Fprintf(t, "\nover %.0f s\tbus %.0f msg/s\tdatabase %.0f rows/s, %.0f commits/s\n",
		r.Steady.Seconds, r.Steady.BusPerSecond, r.Steady.RowsPerSecond, r.Steady.TxPerSecond)
	for _, name := range keys(r.Steady.Tables) {
		fmt.Fprintf(t, "table %s\t%.1f rows/s\n", name, r.Steady.Tables[name])
	}
	fmt.Fprintln(t)
	for _, name := range keys(r.Counts) {
		fmt.Fprintf(t, "%s\t%d\n", name, r.Counts[name])
	}
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	o, err := parse(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "aiiot-load:", err)
		os.Exit(2)
	}
	rep, err := run(ctx, o, os.Getenv, os.Stderr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "aiiot-load:", err)
		os.Exit(1)
	}
	rep.table(os.Stdout)
	if o.out == "" {
		return
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err == nil {
		if o.out == "-" {
			_, err = fmt.Println(string(data))
		} else {
			err = os.WriteFile(o.out, data, 0o600)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "aiiot-load:", err)
		os.Exit(1)
	}
}
