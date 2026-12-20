package metrics

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
)

var (
	dbConnsDesc = prometheus.NewDesc(
		"musicapp_db_pool_connections",
		"Conexiones del pool por estado.",
		[]string{"state"}, nil,
	)
	dbAcquireDesc = prometheus.NewDesc(
		"musicapp_db_pool_acquire_total",
		"Adquisiciones de conexión del pool.",
		[]string{"result"}, nil,
	)
	dbAcquireDurationDesc = prometheus.NewDesc(
		"musicapp_db_pool_acquire_duration_seconds_total",
		"Tiempo total esperando una conexión del pool.",
		nil, nil,
	)
)

type dbCollector struct {
	pool *pgxpool.Pool
}

func newDBCollector(pool *pgxpool.Pool) prometheus.Collector {
	return &dbCollector{pool: pool}
}

func (c *dbCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- dbConnsDesc
	ch <- dbAcquireDesc
	ch <- dbAcquireDurationDesc
}

func (c *dbCollector) Collect(ch chan<- prometheus.Metric) {
	st := c.pool.Stat()
	conns := map[string]float64{
		"max":          float64(st.MaxConns()),
		"total":        float64(st.TotalConns()),
		"idle":         float64(st.IdleConns()),
		"acquired":     float64(st.AcquiredConns()),
		"constructing": float64(st.ConstructingConns()),
	}
	for state, v := range conns {
		ch <- prometheus.MustNewConstMetric(dbConnsDesc, prometheus.GaugeValue, v, state)
	}
	ch <- prometheus.MustNewConstMetric(dbAcquireDesc, prometheus.CounterValue, float64(st.AcquireCount()), "ok")
	ch <- prometheus.MustNewConstMetric(dbAcquireDesc, prometheus.CounterValue, float64(st.CanceledAcquireCount()), "canceled")
	ch <- prometheus.MustNewConstMetric(dbAcquireDesc, prometheus.CounterValue, float64(st.EmptyAcquireCount()), "empty")
	ch <- prometheus.MustNewConstMetric(dbAcquireDurationDesc, prometheus.CounterValue, st.AcquireDuration().Seconds())
}
