docker run -d --name otel-agent \
-v $(pwd)/otel-collector-config.yaml:/etc/otel-collector-config.yaml \
-p 4317:4317   -p 9090:9090   otel/opentelemetry-collector-contrib:latest \
--config /etc/otel-collector-config.yaml
