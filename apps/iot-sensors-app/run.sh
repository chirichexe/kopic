
# buildo l'immagine del container
docker build -t iot-sensor-app .

# elimino versioni precedenti se esistono
docker rm -f iot-sensors-app

# runno il container
# passando i parametri come variabili d'ambiente
docker run -d --name iot-sensors-app \
  --network host \
  -e OTEL_SERVICE_NAME=iot-sensor-app \
  -e OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 \
  iot-sensor-app
