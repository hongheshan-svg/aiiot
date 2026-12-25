package natsbus

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/infra/bus"
	"github.com/hongheshan-svg/aiiot/internal/infra/config"
)

func TestEmbeddedOpensNoPort(t *testing.T) {
	dir := t.TempDir()
	b, err := openEmbedded(context.Background(), config.Bus{}, bus.Env{DataDir: dir})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, b.Close()) })
	require.DirExists(t, dir+"/nats", "the default store directory")

	s := b.(*Bus).server
	require.Nil(t, s.Addr())
	require.Nil(t, s.MonitorAddr())
	require.Nil(t, s.ClusterAddr())
	require.Nil(t, s.ProfilerAddr())

	// Ask the operating system too, where it can be asked.
	if _, err := exec.LookPath("lsof"); err == nil {
		out, _ := exec.Command("lsof", "-nP", "-a", "-p", strconv.Itoa(os.Getpid()), "-iTCP", "-sTCP:LISTEN").Output()
		require.Empty(t, string(out))
	}
}

func TestEmbeddedOpenFails(t *testing.T) {
	file := t.TempDir() + "/file"
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	_, err := openEmbedded(context.Background(), config.Bus{Embedded: config.BusEmbedCfg{StoreDir: file}}, bus.Env{})
	require.ErrorContains(t, err, file)
}

func TestSubjects(t *testing.T) {
	for _, s := range []string{"a", "a.b", "$x.y", "a*.b>"} {
		require.NoError(t, checkSubject(s, false), s)
	}
	for _, s := range []string{"a.*", "a.>", ">"} {
		require.NoError(t, checkSubject(s, true), s)
		require.Error(t, checkSubject(s, false), s)
	}
	for _, s := range []string{"", ".", "a.", ".a", "a..b", "a b", "a\r\nPUB x"} {
		require.Error(t, checkSubject(s, true), s)
	}
}
