package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/core"
	"github.com/hongheshan-svg/aiiot/internal/gateway/protocol"
	"github.com/hongheshan-svg/aiiot/internal/gateway/transport"
)

const (
	meterProtocol = "test-meter" // interprets its configuration
	plainProtocol = "test-plain" // has none of the optional interfaces
)

func init() {
	protocol.Register(meterProtocol, func(protocol.Env) (protocol.Adapter, error) {
		return meterAdapter{plainAdapter{meterProtocol}}, nil
	})
	protocol.Register(plainProtocol, func(protocol.Env) (protocol.Adapter, error) { return plainAdapter{plainProtocol}, nil })
}

type plainAdapter struct{ name string }

func (a plainAdapter) Name() string                       { return a.name }
func (plainAdapter) Mount(chi.Router, protocol.Endpoints) {}
func (plainAdapter) Authenticate(context.Context, transport.Handshake) (core.DeviceRef, error) {
	return core.DeviceRef{}, transport.ErrUnauthenticated
}

func (plainAdapter) Open(context.Context, *transport.Conn, protocol.Peer) (protocol.Session, error) {
	return nil, errors.New("not a real adapter")
}

type meterAdapter struct{ plainAdapter }

func (meterAdapter) ValidateProductConfig(raw json.RawMessage) error {
	var c struct{ Registers []int }
	if json.Unmarshal(raw, &c) != nil || len(c.Registers) == 0 {
		return errors.New("needs registers")
	}
	return nil
}

func (meterAdapter) ValidateDeviceConfig(product, raw json.RawMessage) error {
	var p struct{ MaxSlave int }
	var c struct{ Slave int }
	if json.Unmarshal(product, &p) != nil || json.Unmarshal(raw, &c) != nil || (p.MaxSlave > 0 && c.Slave > p.MaxSlave) {
		return errors.New("bad slave number")
	}
	return nil
}

func TestAdaptersInCommands(t *testing.T) {
	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	t.Setenv("AIIOT_HTTP__PUBLIC_URL", "https://iot.example.com/")
	must := func(args ...string) map[string]any {
		t.Helper()
		out, err := run(append(args, "--json")...)
		require.NoError(t, err, "%s", out)
		m := map[string]any{}
		require.NoError(t, json.Unmarshal([]byte(out[slices.Index([]byte(out), '{'):]), &m), "%s", out)
		return m
	}
	fails := func(want string, args ...string) {
		t.Helper()
		out, err := run(args...)
		require.ErrorContains(t, err, want, "%s", out)
	}

	// How a device connects is what its adapter says, or nothing.
	setup := must("setup")
	require.Equal(t, "https://iot.example.com/d/"+setup["product_key"].(string)+"/xiaozhi/ota/", setup["check_in_url"])
	toy := must("product", "create", "--name", "Toy", "--key", "toy", "--provisioning", "preregistered")
	require.Equal(t, "https://iot.example.com/d/toy/xiaozhi/ota/", toy["check_in_url"])
	out, err := run("product", "set", "toy")
	require.NoError(t, err)
	require.Contains(t, out, "check_in_url: https://iot.example.com/d/toy/xiaozhi/ota/\ntoy\n")
	for _, name := range []string{meterProtocol, plainProtocol} {
		p := must("product", "create", "--name", name, "--key", name, "--category", "generic", "--protocol", name,
			"--provisioning", "preregistered")
		require.NotContains(t, p, "check_in_url")
		out, err := run("product", "set", name)
		require.NoError(t, err)
		require.Equal(t, name+"\n", out)
	}

	// The key takes the form the adapter looks for.
	d := must("device", "add", "--product", "toy", "--key", "AA:BB:CC:00:00:01")
	require.Equal(t, "aa:bb:cc:00:00:01", d["device_key"])
	fails("not a MAC address", "device", "add", "--product", "toy", "--key", "gw-1")
	require.Equal(t, "Gw-1", must("device", "add", "--product", plainProtocol, "--key", "Gw-1")["device_key"])

	// A configuration is checked before it is stored.
	fails("needs registers", "product", "set", meterProtocol, "--protocol-config", `{}`)
	must("product", "set", meterProtocol, "--protocol-config", `{"registers":[1],"maxSlave":5}`)
	must("product", "set", plainProtocol, "--protocol-config", `{"anything":true}`)
	add := []string{"device", "add", "--product", meterProtocol, "--key", "m", "--protocol-config"}
	fails("bad slave number", append(add, `{"slave":6}`)...)
	must(append(add, `{"slave":5}`)...)
	fails("bad slave number", "device", "set", "m", "--protocol-config", `{"slave":6}`)
	must("device", "set", "m", "--protocol-config", `{"slave":4}`)
}
