package middleware

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"method", "path", "status"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5},
		},
		[]string{"method", "path"},
	)
)

func init() {
	prometheus.MustRegister(httpRequestsTotal)
	prometheus.MustRegister(httpRequestDuration)
}

var (
	registerVRRPGaugeOnce sync.Once
)

// RegisterVRRPGauge registers a gauge that reports whether the current node
// holds the keepalived VIP (1 = MASTER, 0 = BACKUP). Safe to call multiple
// times — registration happens exactly once. Returns the gauge so callers
// can update it.
func RegisterVRRPGauge(holdsVIP func() bool) prometheus.GaugeFunc {
	var gauge prometheus.GaugeFunc
	registerVRRPGaugeOnce.Do(func() {
		gauge = prometheus.NewGaugeFunc(
			prometheus.GaugeOpts{
				Name: "keepalived_vrrp_state",
				Help: "Keepalived VRRP state: 1 = MASTER (holds VIP), 0 = BACKUP",
			},
			func() float64 {
				if holdsVIP() {
					return 1
				}
				return 0
			},
		)
		prometheus.MustRegister(gauge)
	})
	return gauge
}

// sanitizePath collapses paths with unbounded dynamic segments (e.g.
// /delay/5, /delay/30) into a single label value (e.g. /delay/{seconds}), so
// Prometheus label cardinality doesn't grow with every distinct value a
// caller happens to pass. Every other route is a fixed, finite path and
// passes through unchanged.
func sanitizePath(path string) string {
	switch {
	case strings.HasPrefix(path, "/delay/"):
		return "/delay/{seconds}"
	case strings.HasPrefix(path, "/status/"):
		return "/status/{code}"
	default:
		return path
	}
}

// Metrics records request count and latency for every request, labeled by
// method and path (and, for the counter, status code). Reuses statusRecorder
// from logging.go rather than defining a second wrapper type — that type's
// Flush() delegation is what makes /crash's http.Flusher assertion work
// through a wrapped ResponseWriter; duplicating the wrapper here without it
// would silently reintroduce that bug for requests that pass through Metrics.
func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}

		next.ServeHTTP(wrapped, r)

		path := sanitizePath(r.URL.Path)
		duration := time.Since(start).Seconds()
		httpRequestsTotal.WithLabelValues(r.Method, path, strconv.Itoa(wrapped.statusCode)).Inc()
		httpRequestDuration.WithLabelValues(r.Method, path).Observe(duration)
	})
}
