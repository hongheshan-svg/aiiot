package main

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
	"github.com/hongheshan-svg/aiiot/internal/infra/crypto"
	"github.com/hongheshan-svg/aiiot/internal/infra/infratest"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/storetest"
)

func run(args ...string) (string, error) {
	var out bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func TestVersion(t *testing.T) {
	out, err := run("version")
	require.NoError(t, err)
	require.Contains(t, out, "aiiotd dev")
}

func TestConfigCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	data := filepath.Join(dir, "data")
	require.NoError(t, os.WriteFile(path, []byte("data_dir: "+data+"\nkv: { redis: { password: hunter2 } }\n"), 0o600))
	out, err := run("config", "check", "--config", path)
	require.NoError(t, err)
	require.Contains(t, out, "driver: sqlite")
	require.Contains(t, out, "[REDACTED]")
	require.NotContains(t, out, "hunter2")
	require.NoDirExists(t, data)

	require.NoError(t, os.WriteFile(path, []byte("mode: swarm\n"), 0o600))
	_, err = run("config", "check", "--config", path)
	require.ErrorContains(t, err, "mode:")
}

func TestServeRolesFlag(t *testing.T) {
	_, err := run("serve", "--roles", "gateway,api")
	require.ErrorContains(t, err, "with roles [gateway, api]")
}

func TestRunNode(t *testing.T) {
	freeAddr := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer func() { require.NoError(t, l.Close()) }()
		return l.Addr().String()
	}
	addr, ops := freeAddr(), freeAddr()
	cfg, err := config.Load("", config.WithEnviron([]string{
		"AIIOT_HTTP__LISTEN=" + addr, "AIIOT_OPS__LISTEN=" + ops, "AIIOT_DATA_DIR=" + t.TempDir(),
	}))
	require.NoError(t, err)
	require.NoError(t, cfg.Prepare()) // the adapter and the device tokens need the secrets
	master, err := cfg.Security.MasterKeyBytes()
	require.NoError(t, err)
	sealer, err := crypto.NewSealer(master)
	require.NoError(t, err)
	inf := &infra.Infra{
		Config: cfg,
		Log:    slog.New(slog.DiscardHandler),
		Store:  storetest.New(t), // the api role reads it
		Sealer: sealer,
		Bus:    infratest.NewBus(),
		KV:     infratest.NewKV(),
		Blob:   infratest.NewBlob("http://" + addr),
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runNode(ctx, inf) }()
	for _, url := range []string{"http://" + addr + "/readyz", "http://" + ops + "/metrics"} {
		require.Eventually(t, func() bool {
			resp, err := http.Get(url)
			if err != nil {
				return false
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			return resp.StatusCode == http.StatusOK
		}, 5*time.Second, 10*time.Millisecond)
	}
	cancel()
	require.NoError(t, <-done)
	require.NoError(t, inf.Close())
}

// The production binary must not contain a fake vendor, whose answers would
// look real.
func TestNoFakesInProduction(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	require.NoError(t, err)
	for dep := range strings.FieldsSeq(string(out)) {
		ours := strings.HasPrefix(dep, "github.com/hongheshan-svg/aiiot/")
		require.False(t, ours && (strings.HasSuffix(dep, "/fake") || strings.HasSuffix(dep, "test")), "%s is linked in", dep)
	}
}
