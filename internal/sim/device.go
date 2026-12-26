package sim

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Expectations of a turn; see Config.Scenario.Expect.
const (
	ExpectSTT   = "stt"
	ExpectLLM   = "llm"
	ExpectTTS   = "tts"   // tts start and, unless aborted, tts stop
	ExpectAudio = "audio" // at least one reply audio frame
)

// Timeouts holds every limit and delay; zero fields take the default.
type Timeouts struct {
	HTTP              time.Duration // one HTTP request (10s)
	OTARetry          time.Duration // first delay between OTA attempts, doubling (10s)
	Activation        time.Duration // whole activation (2m)
	ActivationPending time.Duration // after status 202 (3s)
	ActivationFailed  time.Duration // after another status (10s)
	Hello             time.Duration // connect and server hello (10s)
	Reply             time.Duration // end of speech to tts start (20s)
	ReplyTotal        time.Duration // tts start to tts stop (60s)
	AbortGrace        time.Duration // audio still in flight after abort (500ms)
	AbortQuiet        time.Duration // silence then required (1s)
}

func (t *Timeouts) defaults() {
	for _, f := range []struct {
		p *time.Duration
		v time.Duration
	}{
		{&t.HTTP, 10 * time.Second}, {&t.OTARetry, 10 * time.Second},
		{&t.Activation, 2 * time.Minute}, {&t.ActivationPending, 3 * time.Second},
		{&t.ActivationFailed, 10 * time.Second}, {&t.Hello, 10 * time.Second},
		{&t.Reply, 20 * time.Second}, {&t.ReplyTotal, time.Minute},
		{&t.AbortGrace, 500 * time.Millisecond}, {&t.AbortQuiet, time.Second},
	} {
		if *f.p == 0 {
			*f.p = f.v
		}
	}
}

// Scenario is what Device.Run does after booting.
type Scenario struct {
	// Speech is 16 kHz mono PCM sent in every turn.
	Speech []int16
	Turns  int
	Mode   ListenMode // default manual
	// AbortAfter interrupts each reply that long after its tts start.
	AbortAfter time.Duration
	// NoAbortReason aborts as a button press does: no reason and no
	// listen/start afterwards. The default is the wake word behaviour.
	NoAbortReason bool
	// WakeWord, if set, wakes the device before the first turn, as the firmware
	// does: the audio of the wake word, listen/detect with this text, and in the
	// modes auto and realtime listen/start at once.
	WakeWord string
	// WakeAudio is what is sent of the wake word, 16 kHz mono.
	WakeAudio []int16
	// AwaitAck waits for the server to answer the wake word and for that reply
	// to end before the first turn. It needs the mode auto or realtime.
	AwaitAck bool
	// SpeakOverAck starts the first turn as soon as the answer to the wake word
	// begins to play, without abort. Only realtime devices hear then.
	SpeakOverAck bool
	// Linger keeps the channel open after the last turn, serving MCP.
	Linger time.Duration
	// Idle stays connected that long after the conversation has been closed,
	// which only an mqtt device can; negative means until the context ends.
	Idle time.Duration
	// Expect lists what every turn must receive; nil means tts and audio.
	Expect []string
}

// Config configures a Device.
type Config struct {
	Identity Identity
	// OTAURL is the check-in address, for example
	// http://127.0.0.1:8080/xiaozhi/ota/.
	OTAURL string
	// WebSocketURL, when set, skips the OTA check-in and connects directly.
	WebSocketURL string
	Token        string // overrides the OTA token
	// ProtocolVersion overrides the framing version of the OTA response.
	ProtocolVersion int
	Transport       string // "ws" (default), "mqtt" or "webrtc"
	// MQTTTLS, if set, makes the MQTT connection one over TLS with these
	// settings. Without it, TLS is used on port 8883.
	MQTTTLS *tls.Config
	// UDP is what happens to the datagrams of the mqtt transport.
	UDP Impairment
	// IgnoreMQTT uses the websocket section although the response also has an
	// mqtt section, which the stock firmware would prefer.
	IgnoreMQTT  bool
	OTAAttempts int // consecutive OTA attempts; default 1 (the firmware makes 10)
	// Upgrade is what the device does with an offered firmware, and after being
	// told to restart. The zero value leaves both aside.
	Upgrade    UpgradeBehavior
	ServerAEC  bool
	Scenario   Scenario
	Timeouts   Timeouts
	Tools      []Tool // added after the built-in ones
	HTTPClient *http.Client
	OnEvent    func(Event)
	Logf       func(format string, args ...any)
}

// Device is one simulated device. Its methods must not be called concurrently,
// except Status.
type Device struct {
	cfg       Config
	transport Transport
	websocket Settings // persisted websocket settings
	mqtt      *mqttLink
	// persisted mqtt settings
	mqttSettings Settings
	status       statusStore
	mcp          mcpServer
	created      time.Time
}

// NewDevice validates cfg and returns a device.
func NewDevice(cfg Config) (*Device, error) {
	var transport Transport
	var err error
	if cfg.Transport != TransportMQTT {
		if transport, err = NewTransport(cfg.Transport); err != nil {
			return nil, err
		}
	} else if cfg.OTAURL == "" {
		return nil, errors.New("sim: the mqtt transport takes its settings from the OTA check-in")
	}
	if cfg.Identity.MAC == "" {
		if cfg.Identity, err = NewIdentity("", 0); err != nil {
			return nil, err
		}
	}
	if cfg.OTAURL == "" && cfg.WebSocketURL == "" {
		return nil, errors.New("sim: an OTA URL or a websocket URL is required")
	}
	switch cfg.Scenario.Mode {
	case "":
		cfg.Scenario.Mode = ModeManual
	case ModeAuto, ModeManual, ModeRealtime:
	default:
		return nil, fmt.Errorf("sim: unknown listening mode %q", cfg.Scenario.Mode)
	}
	if cfg.Scenario.Expect == nil {
		cfg.Scenario.Expect = []string{ExpectTTS, ExpectAudio}
	}
	for _, e := range cfg.Scenario.Expect {
		if !slices.Contains([]string{ExpectSTT, ExpectLLM, ExpectTTS, ExpectAudio}, e) {
			return nil, fmt.Errorf("sim: unknown expectation %q", e)
		}
	}
	cfg.Timeouts.defaults()
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	d := &Device{cfg: cfg, transport: transport, websocket: Settings{}, created: time.Now()}
	if cfg.Transport == TransportMQTT {
		d.mqtt = newMQTTLink(d)
		d.transport, d.mqttSettings = d.mqtt, Settings{}
	}
	d.status.s = DeviceStatus{Volume: 70, Brightness: 75, Theme: "light"}
	d.mcp = mcpServer{
		name:    cfg.Identity.Board,
		version: cfg.Identity.Version,
		tools:   append(builtinTools(&d.status), cfg.Tools...),
	}
	return d, nil
}

// Status returns the state the MCP tools act on.
func (d *Device) Status() DeviceStatus { return d.status.get() }

func (d *Device) features() Features {
	return Features{MCP: true, MCP20260728: true, UDPProbe: true, AEC: d.cfg.ServerAEC}
}
