package observability

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"hotpotato/api/internal/store"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type Metrics struct {
	registry *prometheus.Registry

	HTTPRequests   *prometheus.CounterVec
	HTTPDuration   *prometheus.HistogramVec
	HTTP5xx        *prometheus.CounterVec
	SSEConnections prometheus.Gauge
	RunsQueued     prometheus.Gauge
	RunsRunning    prometheus.Gauge
	RunsStarted    prometheus.Counter
	RunsSucceeded  prometheus.Counter
	RunsFailed     prometheus.Counter
	RuntimesOnline prometheus.Gauge
	RuntimesTotal  prometheus.Gauge
	BuildInfo      *prometheus.GaugeVec

	lastStarted   int
	lastSucceeded int
	lastFailed    int
}

func NewMetrics(release, instance string) *Metrics {
	registry := prometheus.NewRegistry()
	metrics := &Metrics{
		registry: registry,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hotpotato_http_requests_total",
			Help: "HTTP requests by method, route template and status.",
		}, []string{"method", "route", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "hotpotato_http_request_duration_seconds",
			Help:    "HTTP request duration by method and route template.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "route"}),
		HTTP5xx: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "hotpotato_http_5xx_total",
			Help: "HTTP 5xx responses by route template.",
		}, []string{"route"}),
		SSEConnections: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "hotpotato_sse_connections",
			Help: "Current open SSE connections.",
		}),
		RunsQueued: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "hotpotato_runs_queued",
			Help: "Runs waiting in the queue.",
		}),
		RunsRunning: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "hotpotato_runs_running",
			Help: "Runs currently running.",
		}),
		RunsStarted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "hotpotato_runs_started_total",
			Help: "Runs created across all attempts.",
		}),
		RunsSucceeded: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "hotpotato_runs_succeeded_total",
			Help: "Runs that completed successfully.",
		}),
		RunsFailed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "hotpotato_runs_failed_total",
			Help: "Runs that failed.",
		}),
		RuntimesOnline: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "hotpotato_runtimes_online",
			Help: "Runtimes with a recent heartbeat.",
		}),
		RuntimesTotal: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "hotpotato_runtimes_total",
			Help: "Non-revoked runtimes.",
		}),
		BuildInfo: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "hotpotato_build_info",
			Help: "Build and release information.",
		}, []string{"release", "instance"}),
	}
	registry.MustRegister(
		metrics.HTTPRequests, metrics.HTTPDuration, metrics.HTTP5xx,
		metrics.SSEConnections, metrics.RunsQueued, metrics.RunsRunning,
		metrics.RunsStarted, metrics.RunsSucceeded, metrics.RunsFailed,
		metrics.RuntimesOnline, metrics.RuntimesTotal, metrics.BuildInfo,
	)
	metrics.BuildInfo.WithLabelValues(release, instance).Set(1)
	return metrics
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(method, route string, status int, duration time.Duration) {
	m.HTTPRequests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.HTTPDuration.WithLabelValues(method, route).Observe(duration.Seconds())
	if status >= 500 {
		m.HTTP5xx.WithLabelValues(route).Inc()
	}
}

func (m *Metrics) ApplyStats(stats store.SystemStats, counts map[string]int) {
	m.RunsQueued.Set(float64(stats.QueuedRuns))
	m.RunsRunning.Set(float64(stats.RunningRuns))
	m.RuntimesOnline.Set(float64(stats.OnlineRuntimes))
	m.RuntimesTotal.Set(float64(stats.TotalRuntimes))

	total := 0
	for _, count := range counts {
		total += count
	}
	addCounterDelta(m.RunsStarted, &m.lastStarted, total)
	addCounterDelta(m.RunsSucceeded, &m.lastSucceeded, counts["succeeded"])
	addCounterDelta(m.RunsFailed, &m.lastFailed, counts["failed"])
}

func addCounterDelta(counter prometheus.Counter, last *int, current int) {
	if current > *last {
		counter.Add(float64(current - *last))
	}
	*last = current
}

// NormalizeRoute collapses workspace slugs and UUIDs so metric labels stay bounded.
func NormalizeRoute(path string) string {
	switch path {
	case "/healthz", "/readyz", "/statusz":
		return path
	}
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return "other"
	}
	parts := strings.Split(trimmed, "/")
	if len(parts) < 2 || parts[0] != "api" {
		return "other"
	}
	switch parts[1] {
	case "auth", "me", "workspaces", "daemon", "account", "invitations":
	default:
		return "other"
	}
	for index, part := range parts {
		if index == 2 && len(parts) > 2 && parts[1] == "workspaces" {
			parts[index] = "{ws}"
			continue
		}
		if uuidPattern.MatchString(part) {
			parts[index] = "{id}"
		}
	}
	return "/" + strings.Join(parts, "/")
}
