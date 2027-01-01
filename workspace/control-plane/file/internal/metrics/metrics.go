// Prometheus metrics (custom registry per ControlPlane instance, so
// tests never collide in the global default registry) plus the
// standard Go runtime/process collectors (go_*, process_* series).
//
// pilot_* series instrumented here:
//
//	pilot_http_requests_total{endpoint,method,status}
//	pilot_http_request_duration_seconds{endpoint,method}
//	pilot_ws_connections_active{kind} / pilot_ws_connections_total{kind,event}
//	pilot_enrollments_total{kind,result}     pilot_leases_total{event}
//	pilot_binds_total{result}                pilot_commands_total{result,reason}
//	pilot_bindings_active
//
// The /metrics and /debug/* endpoints themselves are admin-gated in
// server.go; scrapers send the admin bearer token.
package metrics

import (
	"net/http"

	"github.com/pointflick/control-plane/internal/utils"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds every collector. All methods are nil-safe: a
// ControlPlane built without metrics (zero value) still works.
type Metrics struct {
	Registry *prometheus.Registry

	httpRequests  *prometheus.CounterVec
	httpDuration  *prometheus.HistogramVec
	wsActive      *prometheus.GaugeVec
	wsTotal       *prometheus.CounterVec
	enrollments   *prometheus.CounterVec
	leases        *prometheus.CounterVec
	binds         *prometheus.CounterVec
	commands      *prometheus.CounterVec
	bindingsGauge prometheus.Gauge
}

// New builds a fresh registry with Go/process collectors included.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := &Metrics{
		Registry: reg,
		httpRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_http_requests_total",
			Help: "HTTP requests by endpoint group, method, and status.",
		}, []string{"endpoint", "method", "status"}),
		httpDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "pilot_http_request_duration_seconds",
			Help:    "HTTP request latency by endpoint group and method.",
			Buckets: prometheus.DefBuckets,
		}, []string{"endpoint", "method"}),
		wsActive: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pilot_ws_connections_active",
			Help: "Currently established WS streams by kind.",
		}, []string{"kind"}),
		wsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_ws_connections_total",
			Help: "WS streams by kind and lifecycle event.",
		}, []string{"kind", "event"}),
		enrollments: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_enrollments_total",
			Help: "model.Workload enrollments by kind and outcome.",
		}, []string{"kind", "result"}),
		leases: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_leases_total",
			Help: "model.Lease lifecycle events (minted, activated, rejected).",
		}, []string{"event"}),
		binds: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_binds_total",
			Help: "Stream bind attempts by outcome.",
		}, []string{"result"}),
		commands: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pilot_commands_total",
			Help: "Bound-session commands by outcome and denial reason.",
		}, []string{"result", "reason"}),
		bindingsGauge: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "pilot_bindings_active",
			Help: "Currently bound session count.",
		}),
	}
	reg.MustRegister(m.httpRequests, m.httpDuration, m.wsActive, m.wsTotal,
		m.enrollments, m.leases, m.binds, m.commands, m.bindingsGauge)
	return m
}

// Handler serves the registry in Prometheus text format.
func (m *Metrics) Handler() http.Handler {
	if m == nil || m.Registry == nil {
		return http.NotFoundHandler()
	}
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(endpoint, method string, status int, seconds float64) {
	if m == nil {
		return
	}
	st := utils.Itoa(status)
	m.httpRequests.WithLabelValues(endpoint, method, st).Inc()
	m.httpDuration.WithLabelValues(endpoint, method).Observe(seconds)
}

func (m *Metrics) WsEstablished(kind string) {
	if m == nil {
		return
	}
	m.wsActive.WithLabelValues(kind).Inc()
	m.wsTotal.WithLabelValues(kind, "established").Inc()
}

func (m *Metrics) WsClosed(kind string) {
	if m == nil {
		return
	}
	m.wsActive.WithLabelValues(kind).Dec()
	m.wsTotal.WithLabelValues(kind, "closed").Inc()
}

func (m *Metrics) Enrollment(kind, result string) {
	if m == nil {
		return
	}
	m.enrollments.WithLabelValues(kind, result).Inc()
}

func (m *Metrics) Lease(event string) {
	if m == nil {
		return
	}
	m.leases.WithLabelValues(event).Inc()
}

func (m *Metrics) Bind(result string) {
	if m == nil {
		return
	}
	m.binds.WithLabelValues(result).Inc()
}

func (m *Metrics) Command(result, reason string) {
	if m == nil {
		return
	}
	m.commands.WithLabelValues(result, reason).Inc()
}

func (m *Metrics) SetBindings(n int) {
	if m == nil {
		return
	}
	m.bindingsGauge.Set(float64(n))
}
