package telemetry

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/hongheshan-svg/aiiot/internal/core"
)

const (
	// maxText bounds a string or enum value, and maxJSON a json one, in bytes.
	maxText = 4 << 10
	maxJSON = 16 << 10
)

// value is a property value in the form it is kept.
type value struct {
	// raw is what the latest state holds.
	raw json.RawMessage
	// number or text is what the series holds; both nil for a json property,
	// which has no series.
	number *float64
	text   *string
}

// coerce reads raw as a value of the declared type. Numbers and booleans may
// come as strings, and booleans as 0 and 1, as simple devices send them.
func coerce(t core.PropertyType, raw json.RawMessage) (value, bool) {
	if t == core.TypeJSON {
		var b bytes.Buffer
		// PostgreSQL takes neither invalid UTF-8 nor a NUL in its JSON.
		if len(raw) > maxJSON || !utf8.Valid(raw) || bytes.Contains(raw, []byte(`\u0000`)) ||
			json.Compact(&b, raw) != nil || b.String() == "null" {
			return value{}, false
		}
		return value{raw: b.Bytes()}, true
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if len(raw) > maxJSON || !json.Valid(raw) || d.Decode(&v) != nil {
		return value{}, false
	}
	switch t {
	case core.TypeBool:
		var b bool
		switch v := v.(type) {
		case bool:
			b = v
		case json.Number:
			f, err := v.Float64()
			if err != nil || f != 0 && f != 1 {
				return value{}, false
			}
			b = f == 1
		case string:
			switch v {
			case "true", "1":
				b = true
			case "false", "0":
			default:
				return value{}, false
			}
		default:
			return value{}, false
		}
		n := 0.0
		if b {
			n = 1
		}
		return value{raw: json.RawMessage(strconv.FormatBool(b)), number: &n}, true
	case core.TypeInt, core.TypeFloat:
		var s string
		switch v := v.(type) {
		case json.Number:
			s = v.String()
		case string:
			s = v
		default:
			return value{}, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || t == core.TypeInt && f != math.Trunc(f) {
			return value{}, false
		}
		// The latest state keeps the digits of an integer, however large.
		if t == core.TypeInt && json.Valid([]byte(s)) {
			return value{raw: json.RawMessage(s), number: &f}, true
		}
		out, err := json.Marshal(f)
		if err != nil {
			return value{}, false
		}
		return value{raw: out, number: &f}, true
	case core.TypeString, core.TypeEnum:
		var s string
		switch v := v.(type) {
		case string:
			s = v
		case json.Number:
			s = v.String()
		case bool:
			s = strconv.FormatBool(v)
		default:
			return value{}, false
		}
		if len(s) > maxText || bytes.IndexByte([]byte(s), 0) >= 0 { // PostgreSQL has no NUL in text
			return value{}, false
		}
		out, err := json.Marshal(s)
		if err != nil {
			return value{}, false
		}
		return value{raw: out, text: &s}, true
	}
	return value{}, false
}
