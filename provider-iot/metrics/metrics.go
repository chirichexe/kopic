package metrics

import (
	"log"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

var (

	// exposes the metrics to Prometheus
	Exporter *prometheus.Exporter

	Meter        metric.Meter
	RequestCount metric.Int64Counter
)

func InitMetrics() {
	var err error

	// creates the Prometheus OTEL exsporter
	Exporter, err = prometheus.New(prometheus.WithoutUnits())
	if err != nil {
		log.Fatalf("failed to initialize prometheus exporter: %v", err)
	}

	// provider initialization
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(Exporter))
	otel.SetMeterProvider(provider)
	Meter = provider.Meter("iot-operator")

	// request counter initialized
	RequestCount, err = Meter.Int64Counter(
		"iotprovider_reconcile_requests_total",
		metric.WithDescription("Total number of reconcile requests processed"),
	)
	if err != nil {
		log.Fatalf("failed to create request counter: %v", err)
	}
}
