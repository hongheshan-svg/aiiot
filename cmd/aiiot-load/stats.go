package main

// What is measured: latencies and errors seen by the devices, and, sampled from
// the platform, processor, memory, goroutines, bus messages and database
// writes.

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // to read PostgreSQL's statistics, nothing else
)

// maxSamples bounds what one series keeps.
const maxSamples = 1 << 20

type recorder struct {
	mu     sync.Mutex
	series map[string][]float64 // milliseconds
	counts map[string]int
}

func newRecorder() *recorder {
	return &recorder{series: map[string][]float64{}, counts: map[string]int{}}
}

func (r *recorder) took(name string, d time.Duration) {
	r.ms(name, float64(d)/float64(time.Millisecond))
}

func (r *recorder) ms(name string, v float64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.series[name]) < maxSamples {
		r.series[name] = append(r.series[name], v)
	}
}

func (r *recorder) count(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counts[name]++
}

// failed counts an error by its kind: addresses, ports and ids are taken out,
// so that the same failure of many devices is one line.
func (r *recorder) failed(what string, err error) {
	r.count("error " + what + ": " + generalize(err.Error()))
}

func generalize(s string) string {
	fields := strings.Fields(s)
	for i, f := range fields {
		if strings.ContainsAny(f, "0123456789") && strings.ContainsAny(f, ".:-") {
			fields[i] = "…"
		}
	}
	s = strings.Join(fields, " ")
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}

type latency struct {
	Count int     `json:"count"`
	P50   float64 `json:"p50_ms"`
	P95   float64 `json:"p95_ms"`
	P99   float64 `json:"p99_ms"`
	Max   float64 `json:"max_ms"`
}

func percentiles(v []float64) latency {
	if len(v) == 0 {
		return latency{}
	}
	v = slices.Clone(v)
	slices.Sort(v)
	at := func(p float64) float64 { return math.Round(v[max(0, int(math.Ceil(p*float64(len(v))))-1)]*10) / 10 }
	return latency{len(v), at(0.5), at(0.95), at(0.99), at(1)}
}

func (r *recorder) snapshot() (map[string]latency, map[string]int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	lat := map[string]latency{}
	for name, v := range r.series {
		lat[name] = percentiles(v)
	}
	counts := map[string]int{}
	for k, v := range r.counts {
		counts[k] = v
	}
	return lat, counts
}

// parseMetrics reads the Prometheus text format, adding up the series of one
// name over their labels.
func parseMetrics(r io.Reader) (map[string]float64, error) {
	out := map[string]float64{}
	lines := bufio.NewScanner(r)
	lines.Buffer(make([]byte, 64<<10), 1<<20)
	for lines.Scan() {
		line := lines.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		name, rest, _ := strings.Cut(line, " ")
		if i := strings.IndexByte(line, '{'); i >= 0 && i < len(name) {
			j := strings.LastIndexByte(line, '}')
			if j < i {
				continue
			}
			name, rest = line[:i], strings.TrimSpace(line[j+1:])
		}
		value, _, _ := strings.Cut(rest, " ")
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			out[name] += v
		}
	}
	return out, lines.Err()
}

// nodeSample is one reading of a node.
type nodeSample struct {
	cpu, rss, heap, goroutines, connections float64
}

type dbSample struct {
	writes, commits float64
	tables          map[string]float64 // rows written, by table
}

type sample struct {
	at    time.Time
	nodes map[string]nodeSample
	bus   float64 // messages received by the NATS servers
	db    *dbSample
}

type sampler struct {
	ops, nats []string
	db        *sql.DB // nil without a PostgreSQL to read
	http      *http.Client
}

func newSampler(ops, nats []string, dsn string) (*sampler, error) {
	s := &sampler{ops: ops, nats: nats, http: &http.Client{Timeout: 5 * time.Second}}
	if strings.HasPrefix(dsn, "postgres") {
		// pool_max_conns belongs to the platform's pool; database/sql does not
		// take it.
		base, query, _ := strings.Cut(dsn, "?")
		keep := slices.DeleteFunc(strings.Split(query, "&"), func(p string) bool { return strings.HasPrefix(p, "pool_") })
		db, err := sql.Open("pgx", base+"?"+strings.Join(keep, "&"))
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		s.db = db
	}
	return s, nil
}

func (s *sampler) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

// take reads everything. A node that does not answer is left out.
func (s *sampler) take(ctx context.Context) sample {
	out := sample{at: time.Now(), nodes: map[string]nodeSample{}}
	for _, url := range s.ops {
		body, err := s.get(ctx, url+"/metrics")
		if err != nil {
			continue
		}
		m, err := parseMetrics(body)
		_ = body.Close()
		if err != nil {
			continue
		}
		out.nodes[url] = nodeSample{
			cpu: m["process_cpu_seconds_total"], rss: m["process_resident_memory_bytes"],
			heap: m["go_memstats_heap_inuse_bytes"], goroutines: m["go_goroutines"],
			connections: m["aiiot_gateway_connections"],
		}
	}
	for _, url := range s.nats {
		body, err := s.get(ctx, url+"/varz")
		if err != nil {
			continue
		}
		var v struct {
			In float64 `json:"in_msgs"`
		}
		if json.NewDecoder(body).Decode(&v) == nil {
			out.bus += v.In
		}
		_ = body.Close()
	}
	if s.db != nil {
		if d, err := s.database(ctx); err == nil {
			out.db = d
		}
	}
	return out
}

func (s *sampler) database(ctx context.Context) (*dbSample, error) {
	d := &dbSample{tables: map[string]float64{}}
	err := s.db.QueryRowContext(ctx, `SELECT tup_inserted + tup_updated + tup_deleted, xact_commit
		FROM pg_stat_database WHERE datname = current_database()`).Scan(&d.writes, &d.commits)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT relname, n_tup_ins + n_tup_upd + n_tup_del FROM pg_stat_user_tables`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var n float64
		if err := rows.Scan(&name, &n); err != nil {
			return nil, err
		}
		d.tables[name] = n
	}
	return d, rows.Err()
}

type nodeUsage struct {
	Node        string  `json:"node"`
	Cores       float64 `json:"cpu_cores"`
	PeakRSSMB   float64 `json:"peak_rss_mb"`
	PeakHeapMB  float64 `json:"peak_heap_mb"`
	Goroutines  float64 `json:"peak_goroutines"`
	Connections float64 `json:"peak_connections"`
}

type usage struct {
	Seconds       float64            `json:"seconds"`
	Nodes         []nodeUsage        `json:"nodes"`
	BusPerSecond  float64            `json:"bus_messages_per_s"`
	RowsPerSecond float64            `json:"db_rows_written_per_s"`
	TxPerSecond   float64            `json:"db_commits_per_s"`
	Tables        map[string]float64 `json:"db_rows_per_s_by_table,omitempty"`
}

// summarize turns the samples of the steady phase into rates and peaks.
func summarize(samples []sample) usage {
	u := usage{Nodes: []nodeUsage{}}
	if len(samples) < 2 {
		return u
	}
	first, last := samples[0], samples[len(samples)-1]
	u.Seconds = math.Round(last.at.Sub(first.at).Seconds()*10) / 10
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	var names []string
	for name := range last.nodes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		n := nodeUsage{Node: name}
		var from, to *sample
		for i := range samples {
			v, ok := samples[i].nodes[name]
			if !ok {
				continue
			}
			if from == nil || v.cpu < from.nodes[name].cpu { // it has started again
				from = &samples[i]
			}
			to = &samples[i]
			n.PeakRSSMB = max(n.PeakRSSMB, math.Round(v.rss/(1<<20)))
			n.PeakHeapMB = max(n.PeakHeapMB, math.Round(v.heap/(1<<20)))
			n.Goroutines = max(n.Goroutines, v.goroutines)
			n.Connections = max(n.Connections, v.connections)
		}
		if from != nil && to.at.After(from.at) {
			n.Cores = round((to.nodes[name].cpu - from.nodes[name].cpu) / to.at.Sub(from.at).Seconds())
		}
		u.Nodes = append(u.Nodes, n)
	}
	if u.Seconds <= 0 {
		return u
	}
	u.BusPerSecond = round((last.bus - first.bus) / u.Seconds)
	if first.db != nil && last.db != nil {
		u.RowsPerSecond = round((last.db.writes - first.db.writes) / u.Seconds)
		u.TxPerSecond = round((last.db.commits - first.db.commits) / u.Seconds)
		u.Tables = map[string]float64{}
		for name, n := range last.db.tables {
			if rate := round((n - first.db.tables[name]) / u.Seconds); rate >= 0.1 {
				u.Tables[name] = rate
			}
		}
	}
	return u
}
