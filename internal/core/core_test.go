package core

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMessagesRoundTrip(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	msgs := []Message{
		PropertyReport{Values: map[string]json.RawMessage{"n": json.RawMessage(`12345678901234567890`)}},
		Event{ID: "low_battery", Params: json.RawMessage(`{"level":5}`), At: at},
		ServiceCall{ID: "1", Service: "set_volume", Arguments: json.RawMessage(`{"volume":3}`)},
		PropertySet{ID: "3", Sub: "3", Values: map[string]json.RawMessage{"limit": json.RawMessage(`12345678901234567890`)}},
		Event{Sub: "3", ID: "alarm", At: at, Backfill: true},
		Presence{Sub: "3", Online: true, At: at},
		ServiceReply{ID: "1", Error: &ServiceError{Code: "x", Message: "no"}},
		MediaOpen{Direction: Up, Mode: ListenManual},
		MediaClose{Direction: Down},
		MediaAbort{Reason: "wake_word_detected"},
		WakeWord{Text: "hi"},
		Transcript{Role: RoleUser, Text: "hello"},
		Emotion{Name: "happy"},
		MCP{Payload: json.RawMessage(`{"jsonrpc":"2.0"}`)},
		Native{Name: "system", Payload: json.RawMessage(`{"command":"reboot"}`)},
		Presence{Online: true, ConnectionID: "c", At: at},
		OTAStatus{Version: "1.2", State: OTADownloading, Percent: 40},
		FirmwareUpgrade{Version: "1.3", URL: "https://example.test/f", Size: 9, SHA256: "ab"},
		FirmwareCheck{},
		Attachment{ID: "a1", Kind: AttachmentImage, MIMEType: "image/jpeg", BlobKey: "t/d/a1", Size: 5 << 32,
			Meta: json.RawMessage(`{"question":"what is this"}`)},
		PropertyReport{Sub: "3", Values: map[string]json.RawMessage{"kwh": json.RawMessage(`1.5`)}, At: at, Backfill: true,
			Quality: map[string]Quality{"kwh": QualityUncertain, "volt": QualityBad}},
		PropertyReport{Sub: "3", Quality: map[string]Quality{"kwh": QualityBad}}, // nothing could be read
		Event{Sub: "3", ID: "alarm"},
		ServiceCall{ID: "2", Sub: "3", Service: "write"},
		ServiceReply{ID: "2", Sub: "3", Result: json.RawMessage(`true`)},
		MediaOpen{Direction: Up, Track: TrackVideo},
		MediaClose{Direction: Up, Track: TrackVideo},
	}
	types := map[string]bool{}
	for _, m := range msgs {
		types[m.MessageType()] = true
	}
	require.Len(t, types, len(decoders), "every message that travels is covered")
	for _, m := range msgs {
		b, err := Marshal(m)
		require.NoError(t, err)
		got, err := Unmarshal(b)
		require.NoError(t, err)
		require.Equal(t, m, got)
	}
}

// A message about the connected device and its audio reads as it did before
// sub-devices and tracks existed.
func TestZeroFieldsStayOffTheWire(t *testing.T) {
	for _, m := range []Message{PropertyReport{}, ServiceCall{Service: "s"}, MediaOpen{Direction: Up}, MediaClose{Direction: Up}} {
		b, err := Marshal(m)
		require.NoError(t, err)
		for _, field := range []string{`"sub"`, `"track"`, `"at"`, `"quality"`, `"backfill"`} {
			require.NotContains(t, string(b), field)
		}
	}
}

func TestKeyframe(t *testing.T) {
	require.True(t, MediaFrame{}.Keyframe(), "audio")
	require.False(t, MediaFrame{Track: TrackVideo}.Keyframe())
	require.True(t, MediaFrame{Track: TrackVideo, Key: true}.Keyframe())
	require.Equal(t, "audio", TrackAudio.String())
	require.Equal(t, "video", TrackVideo.String())
}

func TestMarshalRefuses(t *testing.T) {
	_, err := Marshal(MediaFrame{Payload: []byte{1}})
	require.ErrorContains(t, err, "media.frame")
	_, err = Marshal(nil)
	require.Error(t, err)
	_, err = Unmarshal([]byte(`{"type":"from.the.future","data":{}}`))
	require.ErrorIs(t, err, ErrUnsupported)
	_, err = Unmarshal([]byte(`{"type":"service.call","data":[]}`))
	require.ErrorContains(t, err, "service.call")
	_, err = Unmarshal([]byte(`nope`))
	require.Error(t, err)
}

func TestParseThingModel(t *testing.T) {
	m, err := ParseThingModel(json.RawMessage(`{
		"properties": [{"id":"volume","name":"V","type":"int","min":0,"max":9007199254740993,"step":null,"access":"rw","later":1},
		               {"id":"theme","type":"enum","access":"r","options":[{"value":"dark","name":"D"}]}],
		"events": [{"id":"low_battery","params":[]}],
		"services": [{"id":"self.set","source":"mcp","input_schema":{"type":"object"}}]}`))
	require.NoError(t, err)
	p, ok := m.Property("volume")
	require.True(t, ok)
	require.Equal(t, json.Number("9007199254740993"), p.Max, "exact")
	require.Equal(t, json.Number("0"), p.Min)
	require.Empty(t, p.Step)
	_, ok = m.Property("nope")
	require.False(t, ok)
	_, ok = m.Event("low_battery")
	require.True(t, ok)
	s, ok := m.Service("self.set")
	require.True(t, ok)
	require.JSONEq(t, `{"type":"object"}`, string(s.InputSchema))

	m, err = ParseThingModel(nil)
	require.NoError(t, err)
	require.Empty(t, m.Properties)

	_, err = ParseThingModel(json.RawMessage(`{"properties":[{"type":"int","access":"r"},{"id":"a","type":"color","access":"w"},{"id":"a","type":"int","access":"r"}]}`))
	for _, want := range []string{"properties[0] has no id", `"a" twice`, `type "color"`, `access "w"`} {
		require.ErrorContains(t, err, want)
	}
	_, err = ParseThingModel(json.RawMessage(`[]`))
	require.Error(t, err)
}

func TestParseLanguage(t *testing.T) {
	for in, want := range map[string]string{
		"zh-CN": "zh-CN", "zh-cn": "zh-CN", "en": "en", "sr-Latn-RS": "sr-Latn-RS",
		"en;q=0.5, ja-JP": "ja-JP", "": "", "*": "", "und": "", "not a tag!": "",
	} {
		require.Equal(t, want, ParseLanguage(in), in)
	}
}

func TestDeviceRefLog(t *testing.T) {
	var b bytes.Buffer
	d := DeviceRef{DeviceID: uuid.New(), DeviceKey: "aa:bb:cc"}
	slog.New(slog.NewTextHandler(&b, nil)).Info("x", "device", d)
	require.Contains(t, b.String(), d.DeviceID.String())
	require.NotContains(t, b.String(), "aa:bb:cc")
}

func TestSubOf(t *testing.T) {
	for _, m := range []Message{PropertyReport{Sub: "3"}, PropertySet{Sub: "3"}, Event{Sub: "3"}, ServiceCall{Sub: "3"},
		ServiceReply{Sub: "3"}, Presence{Sub: "3"}} {
		require.Equal(t, "3", SubOf(m), m.MessageType())
	}
	require.Empty(t, SubOf(PropertyReport{}))
	require.Empty(t, SubOf(Attachment{ID: "3"}))
}

func TestParseThingModelStrict(t *testing.T) {
	for _, ok := range []string{``, `{}`, `{"properties":null}`,
		`{"properties":[{"id":"m","type":"enum","access":"rw","options":[{"value":"a","name":"A"}]},
			{"id":"v","type":"float","access":"r","min":0,"max":1,"step":0.5,"unit":"V","name":"Voltage"}],
		  "events":[{"id":"e","params":{"anything":1}}],"services":[{"id":"s","input_schema":{"type":"object"}}]}`} {
		_, err := ParseThingModelStrict(json.RawMessage(ok))
		require.NoError(t, err, ok)
	}
	property := func(extra string) string {
		return `{"properties":[{"id":"volts","type":"float","access":"r",` + extra + `}]}`
	}
	for bad, want := range map[string][]string{
		property(`"mn":1`):                       {`properties[0] (id volts)`, `unknown field "mn"`},
		property(`"options":[{"vale":"a"}]`):     {`(id volts)`, `unknown field "vale"`},
		property(`"min":"low"`):                  {`(id volts)`},
		`{"propertys":[]}`:                       {`unknown field "propertys"`},
		`{"events":[{"id":"e","parms":{}}]}`:     {`events[0] (id e)`, `unknown field "parms"`},
		`{"services":[{"id":"s","schema":{}}]}`:  {`services[0] (id s)`, `unknown field "schema"`},
		`{"properties":[{"id":"v","type":"x"}]}`: {`"v" has unknown type`},
		`{"properties":[]} {}`:                   {`more than one`},
	} {
		_, err := ParseThingModelStrict(json.RawMessage(bad))
		for _, w := range want {
			require.ErrorContains(t, err, w, bad)
		}
	}
	// What is stored stays readable.
	_, err := ParseThingModel(json.RawMessage(property(`"mn":1`)))
	require.NoError(t, err)
}
