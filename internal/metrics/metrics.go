// Package metrics expone métricas Prometheus de la API y del worker.
package metrics

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics agrupa el registro y los colectores propios de MusicApp.
type Metrics struct {
	Registry *prometheus.Registry

	HTTPRequests     *prometheus.CounterVec
	HTTPDuration     *prometheus.HistogramVec
	HTTPInFlight     prometheus.Gauge
	RateLimitRedis   *prometheus.CounterVec
	JobRuns          *prometheus.CounterVec
	JobDuration      *prometheus.HistogramVec
	Argon2Concurrent prometheus.Gauge
}

// New construye un registro aislado. Si pool no es nil registra el estado del
// pool de PostgreSQL.
func New(pool *pgxpool.Pool) *Metrics {
	reg := prometheus.NewRegistry()
	m := &Metrics{
		Registry: reg,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "musicapp",
			Name:      "http_requests_total",
			Help:      "Peticiones HTTP por método, ruta y estado.",
		}, []string{"method", "route", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "musicapp",
			Name:      "http_request_duration_seconds",
			Help:      "Duración de peticiones HTTP en segundos.",
			Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.15, 0.2, 0.3, 0.5, 1, 2, 5},
		}, []string{"method", "route"}),
		HTTPInFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "musicapp",
			Name:      "http_in_flight_requests",
			Help:      "Peticiones HTTP actualmente en curso.",
		}),
		RateLimitRedis: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "musicapp",
			Name:      "rate_limit_fallbacks_total",
			Help:      "Veces que el rate limit cayó a memoria local por error de Redis.",
		}, []string{"reason"}),
		JobRuns: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "musicapp",
			Name:      "job_runs_total",
			Help:      "Ejecuciones de trabajos internos por nombre y resultado.",
		}, []string{"job", "result"}),
		JobDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "musicapp",
			Name:      "job_duration_seconds",
			Help:      "Duración de trabajos internos en segundos.",
			Buckets:   []float64{0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30, 60, 120, 300, 900},
		}, []string{"job"}),
		Argon2Concurrent: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "musicapp",
			Name:      "argon2_in_flight",
			Help:      "Hashes Argon2id en ejecución.",
		}),
	}
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.HTTPRequests,
		m.HTTPDuration,
		m.HTTPInFlight,
		m.RateLimitRedis,
		m.JobRuns,
		m.JobDuration,
		m.Argon2Concurrent,
	)
	if pool != nil {
		reg.MustRegister(newDBCollector(pool))
	}
	return m
}

// Handler devuelve el handler de /metrics.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
}
