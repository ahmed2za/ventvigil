// Package metrics defines VentVigil's Prometheus metrics on a private registry.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type Metrics struct {
	Registry     *prometheus.Registry
	Readings     *prometheus.CounterVec   // result: stored, duplicate, invalid, rejected, error
	Alerts       *prometheus.CounterVec   // event: opened, cleared
	HTTPDuration *prometheus.HistogramVec // route, code
	LiveClients  prometheus.Gauge
}

func New() *Metrics {
	m := &Metrics{
		Registry: prometheus.NewRegistry(),
		Readings: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ventvigil_readings_total", Help: "Readings received over MQTT, by outcome.",
		}, []string{"result"}),
		Alerts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "ventvigil_alerts_total", Help: "Alert state changes.",
		}, []string{"event"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "ventvigil_http_request_duration_seconds", Help: "HTTP request latency.",
			Buckets: prometheus.DefBuckets,
		}, []string{"route", "code"}),
		LiveClients: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "ventvigil_live_clients", Help: "Connected WebSocket clients.",
		}),
	}
	m.Registry.MustRegister(m.Readings, m.Alerts, m.HTTPDuration, m.LiveClients,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return m
}
