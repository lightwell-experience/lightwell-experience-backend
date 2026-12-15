package instrumentation

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	NameSpace           = "lightwell_experience"
	HTTPStatusHistogram = "http_status_histogram"
	MessageLatency      = "message_latency"
	MessageResultTotal  = "message_result_total"
)

type Metrics struct {
	HTTPStatusHistogram prometheus.HistogramVec
	MessageLatency      prometheus.Histogram
	MessageResultTotal  prometheus.CounterVec
	reg                 *prometheus.Registry
}

// https://prometheus.io/docs/tutorials/understanding_metric_types/#types-of-metrics
func NewMetrics(reg *prometheus.Registry) *Metrics {
	if reg == nil {
		panic("reg cannot be nil")
	}

	metrics := &Metrics{
		reg: reg,
		HTTPStatusHistogram: *promauto.With(reg).NewHistogramVec(prometheus.HistogramOpts{
			Namespace: NameSpace,
			Name:      HTTPStatusHistogram,
			Help:      "Duration of HTTP requests",
			Buckets:   prometheus.DefBuckets,
		}, []string{"status", "method", "path"}),
		MessageLatency: promauto.With(reg).NewHistogram(prometheus.HistogramOpts{
			Namespace: NameSpace,
			Name:      MessageLatency,
			Help:      "Time to pickup task messages",
			//                        1m  5m   30m   1h    2h    3h     5h     10h
			Buckets: []float64{.5, 1, 60, 300, 1800, 3600, 7200, 10800, 18000, 36000},
		}),
		MessageResultTotal: *promauto.With(reg).NewCounterVec(prometheus.CounterOpts{
			Namespace: NameSpace,
			Name:      MessageResultTotal,
			Help:      "Result of task messages",
		}, []string{"state"}),
	}

	reg.MustRegister(collectors.NewBuildInfoCollector())

	return metrics
}

func (m *Metrics) Registry() *prometheus.Registry {
	return m.reg
}

func (m *Metrics) RecordMessageResult(success bool) {
	if m == nil {
		return
	}
	status := "failed"
	if success {
		status = "success"
	}
	m.MessageResultTotal.With(prometheus.Labels{"state": status}).Inc()
}

func (m *Metrics) RecordMessageLatency(msgTime time.Time) {
	if m == nil {
		return
	}
	m.MessageLatency.Observe(time.Since(msgTime).Seconds())
}
