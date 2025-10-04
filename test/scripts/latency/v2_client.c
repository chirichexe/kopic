#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <arpa/inet.h>
#include <sys/socket.h>
#include <time.h>

#define BUFFER_SIZE 2048
#define SERVER_PORT 8085

int connect_to_server(char *server_ip) {
    int sockfd;
    struct sockaddr_in server_addr;

    sockfd = socket(AF_INET, SOCK_STREAM, 0);
    if (sockfd < 0) {
        perror("Socket creation failed");
        return -1;
    }

    memset(&server_addr, 0, sizeof(server_addr));
    server_addr.sin_family = AF_INET;
    server_addr.sin_port = htons(SERVER_PORT);

    if (inet_pton(AF_INET, server_ip, &server_addr.sin_addr) <= 0) {
        perror("Invalid address/ Address not supported");
        close(sockfd);
        return -1;
    }

    if (connect(sockfd, (struct sockaddr*)&server_addr, sizeof(server_addr)) < 0) {
        perror("Connection failed");
        close(sockfd);
        return -1;
    }

    return sockfd;
}

long long get_timestamp_ns() {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return ts.tv_sec * 1000000000LL + ts.tv_nsec;
}

// invia una richiesta HTTP POST su connessione aperta e ritorna la latenza in ns
long long send_http_request_keepalive(int sockfd, char *server_ip, int msg_id, int frequency, int batch_number) {
    char request[BUFFER_SIZE];
    char response[BUFFER_SIZE];
    long long start, end;

    char body[512];
    snprintf(body, sizeof(body),
            "{\"id\":%d,\"timestamp\":%lld,\"frequency\":%d,\"batch_number\":%d}",
             msg_id, get_timestamp_ns(), frequency, batch_number);

    snprintf(request, sizeof(request),
             "POST / HTTP/1.1\r\n"
             "Host: %s\r\n"
             "Content-Type: application/json\r\n"
             "Content-Length: %zu\r\n"
             "Connection: keep-alive\r\n\r\n"
             "%s",
             server_ip, strlen(body), body);

    start = get_timestamp_ns();

    size_t total_sent = 0;
    size_t to_send = strlen(request);
    while (total_sent < to_send) {
        ssize_t sent = send(sockfd, request + total_sent, to_send - total_sent, 0);
        if (sent < 0) {
            perror("Send failed");
            return -1;
        }
        total_sent += sent;
    }

    ssize_t received;
    do {
        received = recv(sockfd, response, sizeof(response) - 1, 0);
    } while (received > 0);

    end = get_timestamp_ns();
    return end - start;
}

// invio normale, una connessione per richiesta
long long send_http_request(char *server_ip, int msg_id, int frequency, int batch_number) {
    int sockfd = connect_to_server(server_ip);
    if (sockfd < 0) return -1;

    char request[BUFFER_SIZE];
    char response[BUFFER_SIZE];
    long long start, end;

    char body[512];
    snprintf(body, sizeof(body),
            "{\"id\":%d,\"timestamp\":%lld,\"frequency\":%d,\"batch_number\":%d}",
             msg_id, get_timestamp_ns(), frequency, batch_number);

    snprintf(request, sizeof(request),
             "POST / HTTP/1.1\r\n"
             "Host: %s\r\n"
             "Content-Type: application/json\r\n"
             "Content-Length: %zu\r\n"
             "Connection: close\r\n\r\n"
             "%s",
             server_ip, strlen(body), body);

    start = get_timestamp_ns();

    size_t total_sent = 0;
    size_t to_send = strlen(request);
    while (total_sent < to_send) {
        ssize_t sent = send(sockfd, request + total_sent, to_send - total_sent, 0);
        if (sent < 0) {
            perror("Send failed");
            close(sockfd);
            return -1;
        }
        total_sent += sent;
    }

    ssize_t received;
    do {
        received = recv(sockfd, response, sizeof(response) - 1, 0);
    } while (received > 0);

    end = get_timestamp_ns();
    close(sockfd);

    return end - start;
}

// invio messaggi con connessione per richiesta (test 1,2,3)
void send_messages(FILE *csv, char *server_ip, int frequency, int duration, int msg_id_start) {
    int msg_id = msg_id_start;
    long long interval_ns = 1000000000LL / frequency;
    struct timespec sleep_time;
    sleep_time.tv_sec = interval_ns / 1000000000LL;
    sleep_time.tv_nsec = interval_ns % 1000000000LL;

    int batch_number = 1;
    time_t start_time = time(NULL);
    printf("Sending %d HTTP requests per second for %d seconds\n", frequency, duration);

    while (time(NULL) - start_time < duration) {
        long long latency = send_http_request(server_ip, msg_id, frequency, batch_number);
        if (latency < 0) {
            printf("Request %d failed\n", msg_id);
        } else {
            double latency_ms = latency / 1e6;
            fprintf(csv, "%d,%lld,%d,%d,%.3f\n",
                    msg_id, get_timestamp_ns(), frequency, batch_number, latency_ms);
        }

        msg_id++;
        nanosleep(&sleep_time, NULL);

        if (msg_id % frequency == 0) {
            batch_number++;
        }
    }
}

// invio messaggi con connessione persistente (burst realistico, test 4)
void send_messages_keepalive(FILE *csv, char *server_ip, int frequency, int duration, int msg_id_start) {
    int msg_id = msg_id_start;
    long long interval_ns = 1000000000LL / frequency;
    struct timespec sleep_time;
    sleep_time.tv_sec = interval_ns / 1000000000LL;
    sleep_time.tv_nsec = interval_ns % 1000000000LL;

    int batch_number = 1;
    time_t start_time = time(NULL);
    printf("Sending %d HTTP requests per second (keep-alive) for %d seconds\n", frequency, duration);

    int sockfd = connect_to_server(server_ip);
    if (sockfd < 0) {
        printf("Failed to connect to server\n");
        return;
    }

    while (time(NULL) - start_time < duration) {
        long long latency = send_http_request_keepalive(sockfd, server_ip, msg_id, frequency, batch_number);
        if (latency < 0) {
            printf("Request %d failed\n", msg_id);
        } else {
            double latency_ms = latency / 1e6;
            fprintf(csv, "%d,%lld,%d,%d,%.3f\n",
                    msg_id, get_timestamp_ns(), frequency, batch_number, latency_ms);
        }

        msg_id++;
        nanosleep(&sleep_time, NULL);

        if (msg_id % frequency == 0) {
            batch_number++;
        }
    }

    close(sockfd);
}

int main(int argc, char *argv[]) {
    sleep(3); // piccolo delay per sincronizzazione

    if (argc != 3) {
        printf("Usage: %s <server_ip> <test_type>\n", argv[0]);
        printf("test_type: 1=burst, 2=incremental, 3=constant, 4=burst_keepalive\n");
        return 1;
    }

    char *server_ip = argv[1];
    int test_type = atoi(argv[2]);

    char filename[64];
    snprintf(filename, sizeof(filename), "%d_test.csv", test_type);
    FILE *csv = fopen(filename, "w");
    if (!csv) {
        perror("Error opening csv file");
        return 1;
    }
    fprintf(csv, "msg_id,timestamp_ns,frequency,batch_number,latency_ms\n");

    int msg_id = 1;
    if (test_type == 1) {
        send_messages(csv, server_ip, 100, 60, msg_id);
        msg_id += 100 * 60;
        printf("Burst happened!\n");
        send_messages(csv, server_ip, 1000, 10, msg_id);
        msg_id += 1000 * 10;
        printf("Burst finished!\n");
        send_messages(csv, server_ip, 100, 60, msg_id);
    } else if (test_type == 2) {
        printf("Inizio test Incremental\n");
        for (int freq = 1; freq <= 1000; freq++) {
            send_messages(csv, server_ip, freq, 1, msg_id);
            msg_id += freq;
        }
    } else if (test_type == 3) {
        send_messages(csv, server_ip, 100, 60, msg_id);
    } else if (test_type == 4) {
        printf("Inizio test Burst Keep-Alive\n");
        send_messages_keepalive(csv, server_ip, 100, 60, msg_id);
        msg_id += 100 * 60;
        send_messages_keepalive(csv, server_ip, 1000, 10, msg_id);
        msg_id += 1000 * 10;
        send_messages_keepalive(csv, server_ip, 100, 60, msg_id);
        printf("Burst Keep-Alive finished!\n");
    }

    fclose(csv);
    printf("Test completed. Results saved in %s\n", filename);
    return 0;
}

