import time
import random
import os

from opentelemetry import metrics
from opentelemetry.sdk.resources import Resource
from opentelemetry.sdk.metrics import MeterProvider
from opentelemetry.sdk.metrics.export import PeriodicExportingMetricReader
from opentelemetry.exporter.otlp.proto.grpc.metric_exporter import OTLPMetricExporter
from opentelemetry.semconv.resource import ResourceAttributes

from opentelemetry.instrumentation.system_metrics import SystemMetricsInstrumentor

# OpenTelemetry Configuration --------------------------------------------------------
resource = Resource.create({
    ResourceAttributes.SERVICE_NAME: os.getenv("OTEL_SERVICE_NAME", "iot-sensor-app"),
})

exporter = OTLPMetricExporter(
    endpoint=os.getenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4317"),
    insecure=True,
)

reader = PeriodicExportingMetricReader(exporter, export_interval_millis=2000)

provider = MeterProvider(resource=resource, metric_readers=[reader])
metrics.set_meter_provider(provider)

# Default system metrics 
SystemMetricsInstrumentor().instrument()

# Custom metric creation ----------------------------------------------------
meter = metrics.get_meter("iot-meter")

sensor_readings_counter = meter.create_counter(
    name="sensor.readings.count",
    description="Conteggio letture sensore",
    unit="1",
)

# Sensor simulation -----------------------------------------------------------------
print("Avvio simulazione sensore IoT...")

while True:
    temp = round(random.uniform(20.0, 30.0), 2)
    humidity = round(random.uniform(40.0, 60.0), 2)

    print(f"[lettura] Temp: {temp} °C | Humidity: {humidity}%")

    # Aggiunta metrica custom
    sensor_readings_counter.add(1, {
        "sensor": "sensor-1",
        "location": "lab"
    })
