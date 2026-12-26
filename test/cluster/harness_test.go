//go:build cluster

package cluster

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/hongheshan-svg/aiiot/internal/device"
	"github.com/hongheshan-svg/aiiot/internal/sim"
)

const (
	project = "aiiot-cluster-test"
	baseURL = "http://127.0.0.1:18080"
	dtuAddr = "127.0.0.1:18500"
)

var deployDir string

// overlays are compose files a drill adds.
var overlays []string

// settings are the secrets of deploy/cluster/.env.
var settings = map[string]string{}

// environment is what compose runs with; a drill adds to it to change a node.
func environment(more ...string) []string {
	env := os.Environ()
	for _, kv := range []string{"CPUSET=0-6", "AIIOTD_IMAGE=aiiotd:cluster-test", "BUILD_TAGS=demo", "TEST_SKEW=1"} {
		name, _, _ := strings.Cut(kv, "=")
		if os.Getenv(name) == "" {
			env = append(env, kv)
		}
	}
	return append(env, more...)
}

func composeEnv(env []string, args ...string) (string, error) {
	files := []string{"compose", "-p", project, "--env-file", ".env", "-f", "compose.yaml", "-f", "test/compose.test.yaml"}
	for _, f := range overlays {
		files = append(files, "-f", f)
	}
	cmd := exec.Command("docker", append(files, args...)...)
	cmd.Dir, cmd.Env = deployDir, env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("docker compose %s: %w: %s", strings.Join(args, " "), err, tail(string(out), 20))
	}
	return string(out), nil
}

func compose(t *testing.T, args ...string) string {
	t.Helper()
	out, err := composeEnv(environment(), args...)
	require.NoError(t, err)
	return out
}

func tail(s string, lines int) string {
	all := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(all[max(0, len(all)-lines):], "\n")
}

func TestMain(m *testing.M) {
	code := 1
	defer func() { os.Exit(code) }()
	var err error
	if deployDir, err = filepath.Abs("../../deploy/cluster"); err != nil {
		panic(err)
	}
	run := func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = deployDir, environment(), os.Stderr, os.Stderr
		return cmd.Run()
	}
	if err := run("sh", "gen-env.sh"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	raw, err := os.ReadFile(filepath.Join(deployDir, ".env"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	for line := range strings.Lines(string(raw)) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			settings[name] = value
		}
	}
	defer func() {
		if os.Getenv("AIIOT_CLUSTER_KEEP") != "1" {
			if _, err := composeEnv(environment(), "--profile", "load", "down", "-v", "--remove-orphans"); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}()
	if _, err := composeEnv(environment(), "up", "-d", "--build", "--wait"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if err := run("sh", "test/setup.sh"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	code = m.Run()
}

// ---- the admin API, through the load balancer

type console struct {
	mu    sync.Mutex
	token string
	at    time.Time
}

var admin = &console{}

func (c *console) signIn() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Since(c.at) < 5*time.Minute {
		return c.token, nil
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	status, err := c.send("", "POST", "/auth/login",
		map[string]any{"username": "load.admin", "password": settings["LOAD_ADMIN_PASSWORD"]}, &out)
	if err != nil || status != 200 {
		return "", fmt.Errorf("sign in: %d %w", status, err)
	}
	c.token, c.at = out.AccessToken, time.Now()
	return c.token, nil
}

var client = &http.Client{Timeout: 20 * time.Second}

func (c *console) send(token, method, path string, in, out any) (int, error) {
	_, status, err := c.exchange(token, method, path, "drill-"+uuid.NewString(), in, out)
	return status, err
}

// exchange is one request; key is its Idempotency-Key, none if empty.
func (c *console) exchange(token, method, path, key string, in, out any) (http.Header, int, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, baseURL+"/api/admin/v1"+path, body)
	if err != nil {
		return nil, 0, err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return res.Header, res.StatusCode, err
	}
	if res.StatusCode >= 300 {
		return res.Header, res.StatusCode, fmt.Errorf("%s %s: %d: %s", method, path, res.StatusCode, raw)
	}
	if out != nil && len(raw) > 0 {
		err = json.Unmarshal(raw, out)
	}
	return res.Header, res.StatusCode, err
}

// try is a call whose failure the caller looks at.
func (c *console) try(method, path string, in, out any) (int, error) {
	token, err := c.signIn()
	if err != nil {
		return 0, err
	}
	return c.send(token, method, path, in, out)
}

func (c *console) call(t *testing.T, method, path string, in any) map[string]any {
	t.Helper()
	out := map[string]any{}
	_, err := c.try(method, path, in, &out)
	require.NoError(t, err)
	return out
}

// ---- the plant: DTUs with one meter each

const meterModel = `{"properties":[
 {"id":"voltage","name":"Voltage","type":"float","access":"r","unit":"V"},
 {"id":"setpoint","type":"float","access":"rw","min":0,"max":100}]}`

const meterTable = `{"points":[
 {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
 {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100}],
 "poll_groups":[{"name":"main","interval":"1s","points":["voltage","setpoint"]}]}`

type gatewayDevice struct {
	serial, id, meterID string
	key                 []byte
	meter               *sim.Meter
	dtu                 *sim.DTU
	stop                context.CancelFunc
	done                chan struct{}
}

type plant struct {
	product  string // id of the gateway product
	key      string
	gateways []*gatewayDevice
}

// ensure returns the id of the product with this key, creating it from spec.
func ensure(t *testing.T, key string, spec map[string]any) string {
	t.Helper()
	list := admin.call(t, "GET", "/products?limit=100", nil)
	for _, item := range list["items"].([]any) {
		if p := item.(map[string]any); p["key"] == key {
			return p["id"].(string)
		}
	}
	spec["key"] = key
	return admin.call(t, "POST", "/products", spec)["id"].(string)
}

func enter(t *testing.T, spec map[string]any) string {
	t.Helper()
	var out struct {
		ID string `json:"id"`
	}
	status, err := admin.try("POST", "/devices", spec, &out)
	if status == http.StatusConflict {
		list := admin.call(t, "GET", "/devices?q="+spec["device_key"].(string), nil)
		for _, item := range list["items"].([]any) {
			if d := item.(map[string]any); strings.EqualFold(d["device_key"].(string), spec["device_key"].(string)) {
				return d["id"].(string)
			}
		}
	}
	require.NoError(t, err)
	return out.ID
}

// newPlant enters n gateways, each with a meter, and connects them. name keeps
// the devices of the drills apart.
func newPlant(t *testing.T, name string, n int) *plant {
	t.Helper()
	p := &plant{key: "drill-gateway"}
	p.product = ensure(t, p.key, map[string]any{"name": "Drill gateway", "category": "industrial_gateway",
		"allow_plaintext_control": true,
		"protocol_config":         json.RawMessage(`{"link":{"response_timeout":"2s","retries":0}}`)})
	meters := ensure(t, "drill-meter", map[string]any{"name": "Drill meter", "category": "modbus_meter",
		"thing_model": json.RawMessage(meterModel), "protocol_config": json.RawMessage(meterTable)})
	master, err := base64.StdEncoding.DecodeString(settings["AIIOT_MASTER_KEY"])
	require.NoError(t, err)
	for i := range n {
		g := &gatewayDevice{serial: fmt.Sprintf("%s-%03d", name, i), meter: sim.DefaultMeter(1, uint64(i))}
		g.id = enter(t, map[string]any{"product_id": p.product, "device_key": g.serial})
		g.meterID = enter(t, map[string]any{"product_id": meters, "device_key": g.serial + "-m", "parent_id": g.id, "address": "1"})
		g.key, err = device.SerialKey(master, p.key, g.serial)
		require.NoError(t, err)
		p.gateways = append(p.gateways, g)
		g.connect(t, p.key)
	}
	p.allOnline(t, 30*time.Second)
	t.Cleanup(func() { p.close() })
	return p
}

func (g *gatewayDevice) connect(t *testing.T, productKey string) {
	t.Helper()
	d, err := sim.NewDTU(sim.DTUConfig{Address: dtuAddr, Product: productKey, Serial: g.serial, Key: g.key,
		Meters: []*sim.Meter{g.meter}, Retry: 500 * time.Millisecond})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	g.dtu, g.stop, g.done = d, cancel, make(chan struct{})
	go func() {
		defer close(g.done)
		if err := d.Run(ctx); err != nil {
			fmt.Fprintln(os.Stderr, "dtu refused:", err)
		}
	}()
}

func (p *plant) close() {
	for _, g := range p.gateways {
		g.stop()
	}
	for _, g := range p.gateways {
		<-g.done
	}
}

// states is which gateway devices of the plant the platform calls online.
func (p *plant) states(t *testing.T) (online map[string]bool, err error) {
	t.Helper()
	online = map[string]bool{}
	ids := map[string]bool{}
	for _, g := range p.gateways {
		ids[g.id] = true
	}
	cursor := ""
	for {
		var out struct {
			Items []struct {
				ID     string `json:"id"`
				Online bool   `json:"online"`
			} `json:"items"`
			Next string `json:"next_cursor"`
		}
		if _, err := admin.try("GET", "/devices?limit=100&product_id="+p.product+"&cursor="+cursor, nil, &out); err != nil {
			return nil, err
		}
		for _, d := range out.Items {
			if ids[d.ID] {
				online[d.ID] = d.Online
			}
		}
		if cursor = out.Next; cursor == "" {
			return online, nil
		}
	}
}

func count(m map[string]bool) (n int) {
	for _, v := range m {
		if v {
			n++
		}
	}
	return n
}

// waitOnline waits until n of the plant's gateways are online, and says how long
// it took.
func (p *plant) waitOnline(t *testing.T, n int, within time.Duration) time.Duration {
	t.Helper()
	start := time.Now()
	var last int
	require.Eventuallyf(t, func() bool {
		m, err := p.states(t)
		if err != nil {
			return false
		}
		last = count(m)
		return last == n
	}, within, 500*time.Millisecond, "%d online wanted", n)
	_ = last
	return time.Since(start)
}

func (p *plant) allOnline(t *testing.T, within time.Duration) time.Duration {
	t.Helper()
	return p.waitOnline(t, len(p.gateways), within)
}

func (p *plant) sessions() (n int) {
	for _, g := range p.gateways {
		n += g.dtu.Sessions()
	}
	return n
}

// writes is how often the setpoint of a meter has been written.
func writes(m *sim.Meter) (n int) {
	for _, r := range m.Requests() {
		if (r.Function == 6 || r.Function == 16) && r.Address == 10 {
			n++
		}
	}
	return n
}

// ---- commands

// stream sends setpoint writes to the meters of the plant, one after the other
// at the given pace, until stopped. The first meter is left to the probes, whose
// writes would be counted against the stream's.
type stream struct {
	plant    *plant
	before   map[string]int // writes of each meter before the stream
	mu       sync.Mutex
	ids      []string
	byMeter  map[string]int
	refused  []string // requests that the API did not accept
	stopping chan struct{}
	stopped  chan struct{}
}

func (p *plant) commands(every time.Duration) *stream {
	s := &stream{plant: p, before: map[string]int{}, byMeter: map[string]int{},
		stopping: make(chan struct{}), stopped: make(chan struct{})}
	targets := p.gateways[1:]
	for _, g := range targets {
		s.before[g.meterID] = writes(g.meter)
	}
	go func() {
		defer close(s.stopped)
		var wg sync.WaitGroup
		defer wg.Wait()
		t := time.NewTicker(every)
		defer t.Stop()
		for i := 0; ; i++ {
			select {
			case <-s.stopping:
				return
			case <-t.C:
			}
			meter := targets[i%len(targets)].meterID
			wg.Go(func() { s.send(meter, i%100) })
		}
	}()
	return s
}

func (s *stream) send(meter string, value int) {
	var out struct {
		ID string `json:"id"`
	}
	_, err := admin.try("POST", "/devices/"+meter+"/properties",
		map[string]any{"values": map[string]any{"setpoint": value}, "wait_seconds": 0, "ttl_seconds": 120}, &out)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.refused = append(s.refused, err.Error())
		return
	}
	s.ids = append(s.ids, out.ID)
}

// outcomes are the commands of a stream as the database has them.
type outcomes struct {
	total, refused int
	byEnd          map[string]int // status and error code
}

func psql(t *testing.T, query string) []string {
	t.Helper()
	out := compose(t, "exec", "-T", "postgres", "psql", "-U", "aiiot", "-d", "aiiot", "-At", "-c", query)
	return strings.FieldsFunc(out, func(r rune) bool { return r == '\n' })
}

// check waits until no command of the stream waits for a device that is there,
// and then holds the contract: every command has one end or none yet because a
// dead node holds its claim, and none reached its meter twice.
func (s *stream) check(t *testing.T) outcomes {
	t.Helper()
	close(s.stopping)
	<-s.stopped
	s.mu.Lock()
	ids := slices.Clone(s.ids)
	refused := slices.Clone(s.refused)
	s.mu.Unlock()
	require.NotEmpty(t, ids)
	list := "'" + strings.Join(ids, "','") + "'"
	open := func(where string) int {
		n, err := strconv.Atoi(psql(t, "SELECT count(*) FROM pending_commands WHERE id IN ("+list+") AND "+where)[0])
		require.NoError(t, err)
		return n
	}
	require.Eventually(t, func() bool { return open("status = 'pending'") == 0 }, 90*time.Second, time.Second,
		"commands are left waiting")
	require.Eventually(t, func() bool {
		return open("status = 'delivered' AND delivered_at > now() - interval '45 seconds'") == 0
	}, 90*time.Second, time.Second, "commands are being delivered for too long")
	// A claim of a node that died is ended by the sweep after five minutes; the
	// drill does not wait that long, but moves the claim back in time.
	if abandoned := open("status = 'delivered'"); abandoned > 0 {
		t.Logf("%d commands were claimed by a node that is gone", abandoned)
		psql(t, "UPDATE pending_commands SET delivered_at = now() - interval '10 minutes' WHERE status = 'delivered' AND id IN ("+list+")")
		require.Eventually(t, func() bool { return open("status = 'delivered'") == 0 }, 90*time.Second, time.Second,
			"the sweep has not ended them")
	}
	time.Sleep(2 * time.Second)

	o := outcomes{total: len(ids), refused: len(refused), byEnd: map[string]int{}}
	succeeded, unsure := map[string]int{}, map[string]int{}
	for _, line := range psql(t, "SELECT device_id, status, error_code, count(*) FROM pending_commands WHERE id IN ("+list+
		") GROUP BY 1, 2, 3") {
		f := strings.Split(line, "|")
		n, err := strconv.Atoi(f[3])
		require.NoError(t, err)
		o.byEnd[strings.TrimSuffix(f[1]+" "+f[2], " ")] += n
		switch {
		case f[1] == "succeeded" || f[2] == "mismatch":
			succeeded[f[0]] += n
		case f[1] == "failed" && (f[2] == "connection_lost" || f[2] == "no_reply" || f[2] == "platform_error"):
			unsure[f[0]] += n
		}
	}
	for _, g := range s.plant.gateways[1:] {
		got := writes(g.meter) - s.before[g.meterID]
		require.GreaterOrEqualf(t, got, succeeded[g.meterID], "%s: a command counts as done that never arrived", g.serial)
		require.LessOrEqualf(t, got, succeeded[g.meterID]+unsure[g.meterID], "%s: a command arrived twice", g.serial)
	}
	ends := slices.Sorted(maps.Keys(o.byEnd))
	var parts []string
	for _, end := range ends {
		parts = append(parts, fmt.Sprintf("%s: %d", end, o.byEnd[end]))
	}
	t.Logf("commands: %d stored, %d requests refused by the API; %s", o.total, o.refused, strings.Join(parts, ", "))
	if len(refused) > 0 {
		t.Logf("first refusal: %s", refused[0])
	}
	return o
}

// ---- toys that keep talking

type toys struct {
	turns, failures atomic.Int64
	stop            func()
	mu              sync.Mutex
	errors          map[string]int
}

func newToys(t *testing.T, name string, n int) *toys {
	t.Helper()
	product := ensure(t, "drill-toy", map[string]any{"name": "Drill toy", "category": "ai_toy", "provisioning": "preregistered"})
	ctx, cancel := context.WithCancel(context.Background())
	ts := &toys{errors: map[string]int{}}
	var wg sync.WaitGroup
	ts.stop = func() { cancel(); wg.Wait() }
	t.Cleanup(func() { ts.stop() })
	speech := voice()
	sum := 0
	for _, c := range name {
		sum += int(c)
	}
	for i := range n {
		id, err := sim.NewIdentity("02:20:00:00:00:00", sum*1000+i)
		require.NoError(t, err)
		enter(t, map[string]any{"product_id": product, "device_key": id.MAC})
		wg.Go(func() {
			for ctx.Err() == nil {
				if err := ts.talk(ctx, id, speech); err != nil && ctx.Err() == nil {
					ts.failures.Add(1)
					ts.mu.Lock()
					ts.errors[tail(err.Error(), 1)]++
					ts.mu.Unlock()
				}
				select {
				case <-ctx.Done():
				case <-time.After(time.Second):
				}
			}
		})
	}
	return ts
}

// voice is one second of a tone, which the fake recogniser hears.
func voice() []int16 {
	speech := make([]int16, 16000)
	for i := range speech {
		speech[i] = int16(8000 * ((i/18)%2*2 - 1))
	}
	return speech
}

// talk checks in, connects and talks until something fails.
func (ts *toys) talk(ctx context.Context, id sim.Identity, speech []int16) error {
	d, err := sim.NewDevice(sim.Config{Identity: id, OTAURL: baseURL + "/d/drill-toy/xiaozhi/ota/",
		Scenario: sim.Scenario{Mode: sim.ModeManual}, Timeouts: sim.Timeouts{Reply: 15 * time.Second}})
	if err != nil {
		return err
	}
	if _, err := d.Boot(ctx); err != nil {
		return fmt.Errorf("check-in: %w", err)
	}
	s, err := d.Connect(ctx)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer s.Close()
	for {
		if _, err := s.Turn(ctx, speech); err != nil {
			return fmt.Errorf("turn: %w", err)
		}
		ts.turns.Add(1)
		if err := s.Wait(ctx, 2*time.Second); err != nil {
			return fmt.Errorf("session: %w", err)
		}
	}
}

func (ts *toys) log(t *testing.T) {
	t.Helper()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t.Logf("toys: %d turns, %d failures %v", ts.turns.Load(), ts.failures.Load(), ts.errors)
}

// ---- the nodes

// metric reads one value of a node's /metrics, adding up its series; -1 if the
// node does not answer.
func metric(node int, name string) float64 {
	res, err := client.Get(fmt.Sprintf("http://127.0.0.1:1909%d/metrics", node))
	if err != nil {
		return -1
	}
	defer res.Body.Close()
	total := 0.0
	lines := bufio.NewScanner(res.Body)
	for lines.Scan() {
		f := strings.Fields(lines.Text())
		if len(f) == 2 && (f[0] == name || strings.HasPrefix(f[0], name+"{")) {
			v, _ := strconv.ParseFloat(f[1], 64)
			total += v
		}
	}
	return total
}

func connections(t *testing.T) []float64 {
	t.Helper()
	return []float64{metric(1, "aiiot_gateway_connections"), metric(2, "aiiot_gateway_connections"), metric(3, "aiiot_gateway_connections")}
}

// busiest is the node with the most connections.
func busiest(t *testing.T) int {
	t.Helper()
	c := connections(t)
	return slices.Index(c, slices.Max(c)) + 1
}

func node(n int) string { return fmt.Sprintf("aiiotd-%d", n) }

// healthy brings the whole cluster back, and waits until it answers. Drills
// leave it that way for the next one.
func healthy(t *testing.T) {
	t.Helper()
	compose(t, "up", "-d", "--wait", "--no-build")
	require.Eventually(t, func() bool {
		for n := 1; n <= 3; n++ {
			res, err := client.Get(fmt.Sprintf("http://127.0.0.1:1909%d/readyz", n))
			if err != nil {
				return false
			}
			_ = res.Body.Close()
			if res.StatusCode != 200 {
				return false
			}
		}
		_, err := admin.signIn()
		return err == nil
	}, 90*time.Second, time.Second, "the cluster does not come back")
}
