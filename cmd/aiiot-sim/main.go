// Command aiiot-sim plays devices against a server: xiaozhi-esp32 toys, and
// with "aiiot-sim dtu" a DTU with meters behind it.
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/hongheshan-svg/aiiot/internal/audio"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

// hmacKeyEnv keeps the key out of the process list.
const hmacKeyEnv = "AIIOT_SIM_HMAC_KEY"

// languageTag is the shape of a BCP 47 tag such as zh-CN or zh-Hant-TW.
var languageTag = regexp.MustCompile(`^[A-Za-z]{2,8}(-[A-Za-z0-9]{1,8})*$`)

const (
	exitOK = iota
	exitFailed
	exitUsage
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

type options struct {
	cfg             sim.Config
	wav, out        string
	mac, clientID   string
	mqttCA          string
	board, version  string
	language        string
	serial          string
	hmacKey         string
	mode, expect    string
	upgrade         string
	devices         int
	jsonOut, quiet  bool
	noAbortReason   bool
	protocolVersion int
	extraTools      int
}

func parse(args []string, getenv func(string) string, stderr io.Writer) (*options, error) {
	o := &options{}
	c := &o.cfg
	sc := &c.Scenario
	t := &c.Timeouts
	fs := flag.NewFlagSet("aiiot-sim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.OTAURL, "ota-url", "http://127.0.0.1:8080/xiaozhi/ota/", "OTA check-in URL")
	fs.StringVar(&c.WebSocketURL, "ws-url", "", "connect to this websocket URL and skip the OTA check-in")
	fs.StringVar(&c.Token, "token", "", "access token, overriding the OTA response")
	fs.StringVar(&c.Transport, "transport", sim.TransportWebSocket, "ws, mqtt (MQTT with UDP) or webrtc (not implemented yet)")
	fs.StringVar(&o.mqttCA, "mqtt-ca", "", "with -transport mqtt, connect with TLS and verify the broker against this PEM file")
	fs.Float64Var(&c.UDP.Loss, "udp-loss", 0, "with -transport mqtt, the share of datagrams lost, each way")
	fs.Float64Var(&c.UDP.Duplicate, "udp-duplicate", 0, "the share of datagrams delivered twice")
	fs.Float64Var(&c.UDP.Reorder, "udp-reorder", 0, "the share of datagrams overtaken by the next")
	fs.IntVar(&c.UDP.RebindAfter, "udp-rebind-after", 0, "change the local UDP port after this many audio packets")
	fs.DurationVar(&sc.Idle, "idle", 0, "with -transport mqtt, stay connected after the conversation, "+
		"serving tool calls; negative until interrupted")
	fs.IntVar(&o.protocolVersion, "protocol-version", 0, "binary framing 1, 2 or 3; 0 takes the OTA response, else 1")
	fs.BoolVar(&c.IgnoreMQTT, "ignore-mqtt", false, "use websocket although the OTA response has an mqtt section")
	fs.BoolVar(&c.ServerAEC, "server-aec", false, "advertise the aec feature")
	fs.IntVar(&c.OTAAttempts, "ota-attempts", 1, "consecutive OTA attempts (the firmware makes 10)")

	fs.StringVar(&o.upgrade, "upgrade", "", "what to do with an offered firmware: install, broken-download, "+
		"no-boot, old-version or vanish; empty leaves it aside")
	fs.StringVar(&o.mac, "mac", sim.DefaultBaseMAC, "MAC address of the first device")
	fs.StringVar(&o.clientID, "client-id", "", "Client-Id UUID (single device; default derived from the MAC)")
	fs.StringVar(&o.board, "board", sim.DefaultBoard, "board name")
	fs.StringVar(&o.version, "firmware-version", sim.DefaultVersion, "running firmware version")
	fs.StringVar(&o.language, "lang", sim.DefaultLanguage, "device language, a BCP 47 tag (Accept-Language)")
	fs.StringVar(&o.serial, "serial-number", "", "serial number; selects activation version 2")
	fs.StringVar(&o.hmacKey, "hmac-key", "", "hex HMAC key of the serial number (or "+hmacKeyEnv+")")

	fs.StringVar(&o.wav, "wav", "", "16-bit PCM WAV to speak (default: a generated 1s tone)")
	fs.StringVar(&o.out, "out", "", "write the reply audio to this WAV file")
	fs.StringVar(&o.mode, "mode", string(sim.ModeManual), "listening mode: manual, auto or realtime")
	fs.IntVar(&sc.Turns, "turns", 1, "conversation turns; 0 only connects")
	fs.DurationVar(&sc.AbortAfter, "abort-after", 0, "abort each reply this long after tts start")
	fs.BoolVar(&o.noAbortReason, "abort-button", false, "abort as a button press: no reason, no new listen/start")
	fs.StringVar(&sc.WakeWord, "wake-word", "", "wake with this text before the first turn: listen/detect, "+
		"then in the modes auto and realtime listen/start")
	fs.BoolVar(&sc.AwaitAck, "await-ack", false, "wait for the answer to the wake word before the first turn (auto or realtime)")
	fs.DurationVar(&sc.Linger, "linger", 0, "stay connected afterwards, serving MCP calls")
	fs.IntVar(&o.extraTools, "extra-tools", 0, "additional MCP tools without effect; about eight fill a page of tools/list")
	fs.StringVar(&o.expect, "expect", "tts,audio", "what each turn must receive: any of stt,llm,tts,audio")

	fs.DurationVar(&t.Activation, "activation-timeout", 2*time.Minute, "time allowed for binding the device")
	fs.DurationVar(&t.Hello, "hello-timeout", 10*time.Second, "connect and server hello")
	fs.DurationVar(&t.Reply, "reply-timeout", 20*time.Second, "end of speech to tts start")
	fs.DurationVar(&t.ReplyTotal, "reply-max", time.Minute, "tts start to tts stop")
	fs.DurationVar(&t.AbortGrace, "abort-grace", 500*time.Millisecond, "audio tolerated after abort")

	fs.IntVar(&o.devices, "devices", 1, "number of concurrent devices")
	fs.BoolVar(&o.jsonOut, "json", false, "write one JSON object per protocol event to stdout")
	fs.BoolVar(&o.quiet, "quiet", false, "no progress on stderr")
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	fail := func(format string, a ...any) (*options, error) {
		err := fmt.Errorf(format, a...)
		fmt.Fprintln(stderr, "aiiot-sim:", err)
		return nil, err
	}
	switch {
	case fs.NArg() > 0:
		return fail("unexpected argument %q", fs.Arg(0))
	case o.devices < 1:
		return fail("-devices must be at least 1")
	case !languageTag.MatchString(o.language):
		return fail("-lang %q is not a BCP 47 tag", o.language)
	case sc.Turns < 0:
		return fail("-turns must not be negative")
	case o.clientID != "" && o.devices > 1:
		return fail("-client-id needs -devices 1")
	case o.extraTools < 0:
		return fail("-extra-tools must not be negative")
	case o.protocolVersion < 0 || o.protocolVersion > 3:
		return fail("-protocol-version must be 0 to 3")
	}
	upgrade, err := sim.ParseUpgradeBehavior(o.upgrade)
	if err != nil {
		return fail("-upgrade %q is not one of its values", o.upgrade)
	}
	c.Upgrade = upgrade
	for _, p := range []float64{c.UDP.Loss, c.UDP.Duplicate, c.UDP.Reorder} {
		if p < 0 || p > 1 {
			return fail("the -udp- shares are from 0 to 1")
		}
	}
	if o.mqttCA != "" {
		if c.MQTTTLS, err = sim.TLSConfig(o.mqttCA); err != nil {
			return fail("%v", err)
		}
	}
	if sc.Idle != 0 && c.Transport != sim.TransportMQTT {
		return fail("-idle needs -transport mqtt")
	}
	c.ProtocolVersion = o.protocolVersion
	c.Tools = sim.FillerTools(o.extraTools)
	sc.Mode = sim.ListenMode(o.mode)
	sc.NoAbortReason = o.noAbortReason
	sc.Expect = []string{}
	for e := range strings.SplitSeq(o.expect, ",") {
		if e = strings.TrimSpace(e); e != "" {
			sc.Expect = append(sc.Expect, e)
		}
	}
	if o.hmacKey == "" {
		o.hmacKey = getenv(hmacKeyEnv)
	}
	return o, nil
}

// tone is the default utterance: one second of 440 Hz at 16 kHz.
func tone() []int16 {
	pcm := make([]int16, 16000)
	for i := range pcm {
		pcm[i] = int16(8000 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	return pcm
}

func loadSpeech(path string) ([]int16, error) {
	if path == "" {
		return tone(), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	w, err := audio.ReadWAV(f)
	if err != nil {
		return nil, err
	}
	return audio.Resample(w.Mono(), w.SampleRate, 16000)
}

func writeWAV(path string, rate int, pcm []int16) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return audio.WriteWAV(f, &audio.WAV{SampleRate: rate, Channels: 1, Samples: pcm})
}

// outPath numbers the output files of a fleet: reply.wav becomes reply-2.wav.
func outPath(path string, i, n int) string {
	if n == 1 {
		return path
	}
	ext := filepath.Ext(path)
	return fmt.Sprintf("%s-%d%s", strings.TrimSuffix(path, ext), i+1, ext)
}

func devices(o *options, emit func(sim.Event), logf func(string, ...any)) ([]*sim.Device, error) {
	var key []byte
	if o.hmacKey != "" {
		var err error
		if key, err = hex.DecodeString(o.hmacKey); err != nil {
			return nil, errors.New("the HMAC key is not hexadecimal")
		}
	}
	list := make([]*sim.Device, o.devices)
	for i := range list {
		id, err := sim.NewIdentity(o.mac, i)
		if err != nil {
			return nil, err
		}
		if o.clientID != "" {
			id.ClientID = o.clientID
		}
		id.Board, id.Version, id.Language = o.board, o.version, o.language
		id.SerialNumber, id.HMACKey = o.serial, key
		if o.serial != "" && o.devices > 1 {
			id.SerialNumber = fmt.Sprintf("%s-%d", o.serial, i+1)
		}
		cfg := o.cfg
		cfg.Identity, cfg.OnEvent, cfg.Logf = id, emit, logf
		if list[i], err = sim.NewDevice(cfg); err != nil {
			return nil, err
		}
	}
	return list, nil
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "dtu" {
		return runDTU(ctx, args[1:], getenv, stderr)
	}
	o, err := parse(args, getenv, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}
	if o.cfg.Scenario.Speech, err = loadSpeech(o.wav); err != nil {
		fmt.Fprintln(stderr, "aiiot-sim:", err)
		return exitUsage
	}
	if o.cfg.Scenario.WakeWord != "" {
		// Stands for the wake word: half a second of the speech.
		o.cfg.Scenario.WakeAudio = o.cfg.Scenario.Speech[:min(len(o.cfg.Scenario.Speech), 8000)]
	}

	var mu sync.Mutex // serializes both outputs across devices
	encoder := json.NewEncoder(stdout)
	var emit func(sim.Event)
	if o.jsonOut {
		emit = func(e sim.Event) {
			mu.Lock()
			defer mu.Unlock()
			if err := encoder.Encode(e); err != nil {
				// A protocol message that is not JSON cannot be embedded.
				e.Detail, e.Message = map[string]any{"raw": string(e.Message)}, nil
				_ = encoder.Encode(e)
			}
		}
	}
	var logf func(string, ...any)
	if !o.quiet {
		logf = func(format string, a ...any) {
			mu.Lock()
			defer mu.Unlock()
			fmt.Fprintf(stderr, format+"\n", a...)
		}
	}
	list, err := devices(o, emit, logf)
	if err != nil {
		fmt.Fprintln(stderr, "aiiot-sim:", err)
		return exitUsage
	}

	results := sim.RunFleet(ctx, list)
	code := exitOK
	for i, r := range results {
		if r.Err != nil {
			code = exitFailed
			fmt.Fprintf(stderr, "aiiot-sim: %s: %v\n", r.Device, r.Err)
		}
		if o.out != "" && r.SampleRate != 0 {
			path := outPath(o.out, i, len(results))
			if err := writeWAV(path, r.SampleRate, r.Audio()); err != nil {
				fmt.Fprintln(stderr, "aiiot-sim:", err)
				code = exitFailed
			}
		}
	}
	if len(results) > 1 {
		s := sim.Summarize(results)
		fmt.Fprintf(stderr, "devices %d, succeeded %d, failed %d\n", s.Devices, s.Succeeded, s.Failed)
		for msg, n := range s.Errors {
			fmt.Fprintf(stderr, "  %d x %s\n", n, msg)
		}
		for _, k := range []string{"hello", "stt", "tts_start", "first_audio"} {
			if p, ok := s.Latency[k]; ok {
				fmt.Fprintf(stderr, "  %-11s ms: n=%d p50=%.0f p90=%.0f p99=%.0f max=%.0f\n",
					k, p.Count, p.P50, p.P90, p.P99, p.Max)
			}
		}
		if o.jsonOut {
			_ = encoder.Encode(map[string]any{"type": "summary", "summary": s})
		}
	}
	return code
}
