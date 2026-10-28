package observability

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	investigationsTotal   *prometheus.CounterVec
	investigationDuration *prometheus.HistogramVec
	sourceQueryTotal      *prometheus.CounterVec
	sourceQueryDuration   *prometheus.HistogramVec
	sourceErrorsTotal     *prometheus.CounterVec
}

func NewMetrics() *Metrics {
	return &Metrics{
		investigationsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "investigations_total",
			Help: "Total number of investigations by diagnosis code",
		}, []string{"diagnosis"}),

		investigationDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "investigation_duration_seconds",
			Help:    "Investigation duration in seconds",
			Buckets: prometheus.DefBuckets,
		}, []string{}),

		sourceQueryTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "source_query_total",
			Help: "Total number of source queries by source and status",
		}, []string{"source", "status"}),

		sourceQueryDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "source_query_duration_seconds",
			Help:    "Source query duration in seconds",
			Buckets: prometheus.DefBuckets,
		}, []string{"source"}),

		sourceErrorsTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "source_errors_total",
			Help: "Total number of source errors by source and error code",
		}, []string{"source", "code"}),
	}
}

func (m *Metrics) IncInvestigationsTotal(diagnosis string) {
	m.investigationsTotal.WithLabelValues(diagnosis).Inc()
}

func (m *Metrics) ObserveInvestigationDuration(seconds float64) {
	m.investigationDuration.WithLabelValues().Observe(seconds)
}

func (m *Metrics) IncSourceQueryTotal(source, status string) {
	m.sourceQueryTotal.WithLabelValues(source, status).Inc()
}

func (m *Metrics) ObserveSourceQueryDuration(source string, seconds float64) {
	m.sourceQueryDuration.WithLabelValues(source).Observe(seconds)
}

func (m *Metrics) IncSourceErrorsTotal(source, code string) {
	m.sourceErrorsTotal.WithLabelValues(source, code).Inc()
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.Handler()
}
