package httpserver

import (
	"net/http"
	"net/http/pprof"
	"runtime"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/hongheshan-svg/aiiot/internal/infra"
	"github.com/hongheshan-svg/aiiot/internal/version"
)

// Ops is the private listener for operators: /metrics, /healthz, /readyz and
// /info. It has no authentication and relies on its bind address.
type Ops struct {
	*listener
	router *chi.Mux
}

// NewOps builds the operations server, which exposes metrics. Call it only
// when ops.listen is set.
func NewOps(inf *infra.Infra, metrics *prometheus.Registry) *Ops {
	log := inf.Log.With("component", "ops")
	o := &Ops{router: chi.NewRouter()}
	o.listener = newListener("ops", inf.Config.Ops.Listen, o.router, log)
	o.router.Use(requestID, logRequests(log), recoverPanics(log))
	o.router.Get("/healthz", healthz)
	o.router.Get("/readyz", readyz(inf, log, true))
	o.router.Get("/info", info(inf))
	o.router.Method(http.MethodGet, "/metrics", promhttp.HandlerFor(metrics, promhttp.HandlerOpts{Registry: metrics}))
	if inf.Config.Ops.Pprof {
		o.router.HandleFunc("/debug/pprof/*", pprof.Index)
		o.router.HandleFunc("/debug/pprof/profile", pprof.Profile)
		o.router.HandleFunc("/debug/pprof/trace", pprof.Trace)
		o.router.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		o.router.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	}
	return o
}

// NewMetrics returns the process's metrics registry with the Go, process and
// build info collectors.
func NewMetrics() *prometheus.Registry {
	buildInfo := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "aiiot_build_info",
		Help: "Always 1; the labels describe the running build.",
		ConstLabels: prometheus.Labels{
			"version":   version.Version,
			"commit":    version.Commit,
			"date":      version.Date,
			"goversion": runtime.Version(),
		},
	})
	buildInfo.Set(1)
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		buildInfo,
	)
	return reg
}

type infoBody struct {
	Version string   `json:"version"`
	Commit  string   `json:"commit"`
	Mode    string   `json:"mode"`
	Roles   []string `json:"roles"`
	NodeID  string   `json:"node_id"`
	Region  string   `json:"region"`
}

func info(inf *infra.Infra) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		c := inf.Config
		writeJSON(w, http.StatusOK, infoBody{
			Version: version.Version,
			Commit:  version.Commit,
			Mode:    c.Mode,
			Roles:   c.Roles,
			NodeID:  c.Node.ID,
			Region:  c.Node.Region,
		})
	}
}
