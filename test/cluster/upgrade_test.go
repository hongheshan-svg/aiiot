//go:build cluster

package cluster

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The roles on nodes of their own: two gateways, one api, one worker, behind a
// balancer that tells device paths from the rest.
//
// Pass: everything a user and a device do works, and the worker's jobs run.
func TestSplitRoles(t *testing.T) {
	healthy(t)
	overlays = []string{"compose.split.yaml"}
	defer func() {
		overlays = nil
		compose(t, "up", "-d", "--wait", "--no-build", "--remove-orphans")
		healthy(t)
	}()
	compose(t, "up", "-d", "--wait", "--no-build")
	require.Eventually(t, func() bool {
		_, err := (&console{}).signIn()
		return err == nil
	}, time.Minute, time.Second)
	p := newPlant(t, "split", 10)
	probeToy(t)
	for what, works := range probe(t, p) {
		require.True(t, works, "with split roles: %s", what)
	}
	p.allOnline(t, 30*time.Second)
	n := samples(t)
	require.Greater(t, samplesAfter(t, 3*time.Second), n)
	commands := p.commands(200 * time.Millisecond)
	time.Sleep(5 * time.Second)
	o := commands.check(t)
	require.Equal(t, o.total, o.byEnd["succeeded"])

	// Only the worker ends a command whose device is away.
	g := p.gateways[0]
	g.dtu.Drop()
	p.waitOnline(t, len(p.gateways)-1, 15*time.Second)
	id := admin.call(t, "POST", "/devices/"+g.meterID+"/properties",
		map[string]any{"values": map[string]any{"setpoint": 1}, "ttl_seconds": 2, "wait_seconds": 0})["id"].(string)
	require.Eventually(t, func() bool {
		return psql(t, "SELECT status FROM pending_commands WHERE id = '"+id+"'")[0] == "expired"
	}, 90*time.Second, time.Second)
	g.dtu.Resume()
}

// A release with a migration is rolled out node by node while devices are
// commanded. It runs last: the database stays ahead of the old image.
//
// Pass: the first new node migrates while the old ones go on serving; devices
// stay served throughout and no command is lost or run twice; an old node that
// restarts after the migration refuses to start, so there is no way back.
func TestRollingUpdateWithMigration(t *testing.T) {
	healthy(t)
	next := environment("AIIOTD_IMAGE=aiiotd:cluster-new", "TEST_MIGRATION=1")
	out, err := composeEnv(next, "build", "aiiotd-1")
	require.NoError(t, err, tail(out, 30))
	t.Cleanup(func() {
		_, err := composeEnv(environment(), "down", "-v")
		require.NoError(t, err)
		_, _ = command("docker", "image", "rm", "aiiotd:cluster-new")
	})
	p := newPlant(t, "update", 30)
	marker := func() string { return psql(t, "SELECT to_regclass('cluster_drill_marker') IS NOT NULL")[0] }
	require.Equal(t, "f", marker())
	commands := p.commands(100 * time.Millisecond)
	replace := func(n int) {
		start := time.Now()
		out, err := composeEnv(next, "up", "-d", "--wait", "--no-build", "--no-deps", node(n))
		require.NoError(t, err, tail(out, 30))
		took := p.allOnline(t, 30*time.Second)
		t.Logf("%s replaced in %s, all devices online %s later", node(n), time.Since(start).Round(time.Second), took.Round(time.Millisecond))
	}
	ready := func(n int) int {
		res, err := client.Get(fmt.Sprintf("http://127.0.0.1:1909%d/readyz", n))
		if err != nil {
			return 0
		}
		defer res.Body.Close()
		return res.StatusCode
	}

	replace(1)
	require.Equal(t, "t", marker(), "the new node has not migrated")
	// Old and new side by side.
	time.Sleep(10 * time.Second)
	require.Equal(t, http.StatusOK, ready(2))
	require.Equal(t, http.StatusOK, ready(3))
	n := samples(t)
	require.Greater(t, samplesAfter(t, 2*time.Second), n)

	// An old node cannot come back.
	compose(t, "restart", "-t", "30", node(2))
	time.Sleep(10 * time.Second)
	require.NotEqual(t, http.StatusOK, ready(2))
	logs := compose(t, "logs", "--since", "20s", node(2))
	require.Contains(t, logs, "newer than this binary")
	t.Logf("the old image refuses to start: %s", strings.TrimSpace(tail(logs, 1)))

	replace(2)
	replace(3)
	commands.check(t)
}
