# Usa l'immagine Alpine come base
FROM ubuntu:22.04

# Installa GCC e le dipendenze necessarie
RUN apt-get update && apt-get install -y \
    gcc \
    libc6-dev \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app
COPY client.c /app/

# Compila il programma
RUN gcc client.c -o client -lrt

RUN mkdir /output
VOLUME /output

# Comando di esecuzione predefinito
CMD ["./client", "192.168.17.140", "1"]

