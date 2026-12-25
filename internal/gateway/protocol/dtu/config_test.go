package dtu

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProductConfig(t *testing.T) {
	a := &adapter{}
	valid := func(c string) { require.NoError(t, a.ValidateProductConfig(json.RawMessage(c)), c) }
	valid(`{}`)
	valid(`{"link":{"response_timeout":"3s","retries":0}}`)
	valid(`{"points":[{"id":"a","function":3,"address":0,"type":"float64","word_order":"little","access":"rw","write_function":16}],
		"poll_groups":[{"name":"g","interval":"1s","points":["a"]}],"max_gap":8,"max_registers":20}`)

	point := func(body string) string { return `{"points":[{"id":"volts",` + body + `}]}` }
	for config, want := range map[string]string{
		`{"nope":1}`:                                                                       "unknown field",
		`{"link":{"retries":9}}`:                                                           "link.retries",
		`{"link":{"quiet_time":"1ms"}}`:                                                    "link.quiet_time",
		`{"link":{"quiet_time":5}}`:                                                        "duration",
		`{"link":{},"points":[]}`:                                                          "not both",
		`{"max_gap":1000}`:                                                                 "max_gap",
		point(`"function":6,"address":0`):                                                  `points[0] "volts": function`,
		point(`"function":3,"address":0,"type":"int8"`):                                    `points[0] "volts": type`,
		point(`"function":3,"type":"uint16"`):                                              "address",
		point(`"function":3,"address":65535,"type":"uint32"`):                              "address",
		point(`"function":3,"address":0,"type":"uint16","byte_order":"x"`):                 "byte_order",
		point(`"function":3,"address":0,"type":"uint16","scale":0`):                        "scale",
		point(`"function":3,"address":0,"type":"bool"`):                                    "bit",
		point(`"function":3,"address":0,"type":"uint16","bit":1`):                          "bit",
		point(`"function":1,"address":0,"type":"uint16"`):                                  "single bits",
		point(`"function":4,"address":0,"type":"uint16","access":"rw"`):                    "read-only",
		point(`"function":2,"address":0,"type":"bool","access":"rw"`):                      "read-only",
		point(`"function":3,"address":0,"type":"uint32","access":"rw","write_function":6`): "write_function",
		point(`"function":1,"address":0,"type":"bool","access":"rw","write_function":6`):   "write_function",
		point(`"function":3,"address":0,"type":"uint16","min":1`):                          `need access "rw"`,
		point(`"function":3,"address":0,"type":"uint16","access":"rw","min":2,"max":1`):    "min",
		`{"points":[{"id":"a","function":3,"address":0,"type":"uint16"},{"id":"a","function":3,"address":1,"type":"uint16"}]}`:           `points[1] "a": the id is used twice`,
		`{"poll_groups":[{"name":"g","interval":"1s","points":["x"]}]}`:                                                                  `there is no point "x"`,
		`{"points":[{"id":"a","function":3,"address":0,"type":"uint16"}],"poll_groups":[{"name":"g","interval":"10ms","points":["a"]}]}`: "interval",
		`{"points":[{"id":"a","function":3,"address":0,"type":"uint64"}],"max_registers":2}`:                                             "max_registers",
	} {
		require.ErrorContains(t, a.ValidateProductConfig(json.RawMessage(config)), want, config)
	}
}

func TestDeviceConfig(t *testing.T) {
	a := &adapter{}
	gateway := json.RawMessage(`{"link":{"retries":2}}`)
	meter := json.RawMessage(`{"points":[{"id":"a","function":3,"address":0,"type":"uint16"}]}`)
	check := func(p json.RawMessage, c string) error { return a.ValidateDeviceConfig(p, json.RawMessage(c)) }
	require.NoError(t, check(gateway, `{}`))
	require.NoError(t, check(gateway, `{"link":{"quiet_time":"2s"}}`))
	require.NoError(t, check(meter, `{}`))
	require.ErrorContains(t, check(gateway, `{"points":[]}`), "override link")
	require.ErrorContains(t, check(meter, `{"link":{}}`), "not of a meter")
	require.ErrorContains(t, check(gateway, `{"link":{"retries":-1}}`), "retries")
}

func TestInterjection(t *testing.T) {
	for in, want := range map[string]struct {
		n    int
		more bool
	}{
		"\xffHB\n":     {4, false},
		"\xffHB\n\x01": {4, false},
		"\xff":         {0, true},
		"\xffHB":       {0, true},
		"\xff\x01":     {1, false},
		"\xffHx\n":     {1, false},
		"\x00\x01":     {1, false},
		"\x01\x03":     {0, false},
		"H":            {0, false},
	} {
		n, more := interjection([]byte(in))
		require.Equal(t, want.n, n, "%q", in)
		require.Equal(t, want.more, more, "%q", in)
	}
}
