package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/opencairn-org/cairn-core/internal/adapter/primary/rest"
	"github.com/opencairn-org/cairn-core/internal/domain"
)

// Observability: a Prometheus /metrics endpoint with HTTP request metrics plus
// the default Go runtime + process collectors. Registered on the default
// registry so go_* / process_* come for free.
var (
	httpRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "cairn_http_requests_total",
		Help: "Total HTTP requests by method, normalized path, and status class.",
	}, []string{"method", "path", "status"})

	httpDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "cairn_http_request_duration_seconds",
		Help:    "HTTP request latency by method and normalized path.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"method", "path"})

	buildInfoGauge = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "cairn_build_info",
		Help: "Build info; constant 1 with version/commit labels.",
	}, []string{"version", "commit"})

	workerMetricsStored = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "cairn_worker_metrics_stored_total",
		Help: "Worker METRIC events stored, by result-subject provider and store (health_series, metrics).",
	}, []string{"provider", "store"})

	workerMetricsRefused = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "cairn_worker_metrics_refused_total",
		Help: "Worker METRIC events not stored, by result-subject provider and reason.",
	}, []string{"provider", "reason"})
)

// setBuildInfoMetric stamps the build_info gauge (called once at startup).
func setBuildInfoMetric(version, commit string) {
	buildInfoGauge.WithLabelValues(version, commit).Set(1)
}

// metricsHandler serves operational metrics to administrators. Scoped OAuth
// access tokens are for rider APIs and cannot be used to scrape this endpoint.
func metricsHandler(auth *rest.Auth) http.Handler {
	scrape := promhttp.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		uid, ok := auth.UserNoOAuth(r)
		if !ok {
			http.Error(w, "unauthenticated", http.StatusUnauthorized)
			return
		}
		if _, ok := auth.Callers.WithRole(r.Context(), uid, func(role domain.UserRole) bool { return role == domain.UserRoleAdmin }); !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		scrape.ServeHTTP(w, r)
	})
}

// metricsMiddleware records request count + latency, using only registered route patterns and
// known methods as labels.
func metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(sw, r)
		method, path := requestMetricLabels(r)
		httpDuration.WithLabelValues(method, path).Observe(time.Since(start).Seconds())
		httpRequests.WithLabelValues(method, path, statusClass(sw.status)).Inc()
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

var _ http.Flusher = (*statusWriter)(nil)

func (s *statusWriter) WriteHeader(code int) {
	if !s.wroteHeader && (code >= 200 || code == http.StatusSwitchingProtocols) {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	s.wroteHeader = true
	return s.ResponseWriter.Write(b)
}

// Flush forwards to the wrapped writer: connect-go refuses a server stream
// whose writer is not an http.Flusher.
func (s *statusWriter) Flush() {
	s.wroteHeader = true
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap lets http.ResponseController reach the wrapped writer (write
// deadlines, hijack).
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func statusClass(code int) string {
	return strconv.Itoa(code/100) + "xx"
}

func requestMetricLabels(r *http.Request) (method, path string) {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		method = r.Method
	default:
		method = "other"
	}
	path = r.Pattern
	if _, suffix, ok := strings.Cut(path, " "); ok {
		path = suffix
	}
	if path == "" {
		path = "unmatched"
	}
	return method, path
}
