package main

import (
	"context"
	"net"
	"strconv"
	"testing"
	"time"

	natsserver "github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/require"
)

// On a bus that another process can reach, the command tells the session to end.
func TestDeviceResetDisconnectsOverNATS(t *testing.T) {
	ns, err := natsserver.NewServer(&natsserver.Options{Host: "127.0.0.1", Port: -1, NoSigs: true, NoLog: true,
		JetStream: true, StoreDir: t.TempDir()})
	require.NoError(t, err)
	ns.Start()
	t.Cleanup(ns.Shutdown)
	require.True(t, ns.ReadyForConnections(10*time.Second))
	url := "nats://127.0.0.1:" + strconv.Itoa(ns.Addr().(*net.TCPAddr).Port)
	nc, err := nats.Connect(url)
	require.NoError(t, err)
	t.Cleanup(nc.Close)

	t.Setenv("AIIOT_DATA_DIR", t.TempDir())
	_, err = run("setup")
	require.NoError(t, err)
	_, err = run("product", "create", "--name", "Meter", "--key", "meter", "--category", "generic",
		"--protocol", "xiaozhi", "--provisioning", "preregistered")
	require.NoError(t, err)
	_, err = run("device", "add", "--product", "meter", "--key", "aa:bb:cc:00:00:02")
	require.NoError(t, err)

	// Every subject: the prefix of the deployment is the bus's business.
	told, err := nc.SubscribeSync(">")
	require.NoError(t, err)
	require.NoError(t, nc.Flush())
	t.Setenv("AIIOT_BUS__DRIVER", "nats")
	t.Setenv("AIIOT_BUS__URLS", url)
	out, err := run("device", "reset", "aa:bb:cc:00:00:02")
	require.NoError(t, err, "%s", out)
	require.NotContains(t, out, "presence renewal")
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for {
		m, err := told.NextMsgWithContext(ctx)
		require.NoError(t, err, "no request to end the session arrived")
		if m.Subject[0] != '$' && m.Subject[0] != '_' {
			require.Contains(t, string(m.Data), "replaced")
			break
		}
	}
}
