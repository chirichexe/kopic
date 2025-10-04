// http_parallel_test.c
// Compilare con: gcc -std=c11 -pthread -O2 -o http_parallel_test http_parallel_test.c

#define _POSIX_C_SOURCE 200809L
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>
#include <unistd.h>
#include <pthread.h>
#include <stdatomic.h>
#include <sys/types.h>
#include <sys/socket.h>
#include <netdb.h>
#include <fcntl.h>
#include <sys/time.h>
#include <arpa/inet.h>

#define PARALLEL_REQUESTS 100
#define REPEATS 10
#define TIMEOUT_MS 500
#define REQ_BUF_SIZE 1024
#define RESP_BUF_SIZE 4096

typedef struct {
    const char *ip;
    const char *port;
    atomic_int *success_count;
} thread_arg_t;

static int set_socket_nonblocking(int fd, int nonblock) {
    int flags = fcntl(fd, F_GETFL, 0);
    if (flags == -1) return -1;
    if (nonblock) flags |= O_NONBLOCK;
    else flags &= ~O_NONBLOCK;
    return fcntl(fd, F_SETFL, flags);
}

static int connect_with_timeout(int sockfd, const struct sockaddr *addr, socklen_t addrlen, int timeout_ms) {
    // set non-blocking
    if (set_socket_nonblocking(sockfd, 1) < 0) return -1;

    int res = connect(sockfd, addr, addrlen);
    if (res == 0) {
        // connected immediately
        set_socket_nonblocking(sockfd, 0);
        return 0;
    }
    if (errno != EINPROGRESS) {
        // error
        set_socket_nonblocking(sockfd, 0);
        return -1;
    }

    fd_set wfds;
    FD_ZERO(&wfds);
    FD_SET(sockfd, &wfds);
    struct timeval tv;
    tv.tv_sec = timeout_ms / 1000;
    tv.tv_usec = (timeout_ms % 1000) * 1000;

    res = select(sockfd + 1, NULL, &wfds, NULL, &tv);
    if (res <= 0) {
        // timeout or select error
        set_socket_nonblocking(sockfd, 0);
        return -1;
    }

    // check for socket errors
    int so_error = 0;
    socklen_t len = sizeof(so_error);
    if (getsockopt(sockfd, SOL_SOCKET, SO_ERROR, &so_error, &len) < 0) {
        set_socket_nonblocking(sockfd, 0);
        return -1;
    }
    if (so_error != 0) {
        set_socket_nonblocking(sockfd, 0);
        errno = so_error;
        return -1;
    }

    // restore blocking
    set_socket_nonblocking(sockfd, 0);
    return 0;
}

static int perform_request(const char *ip, const char *port) {
    struct addrinfo hints, *res = NULL, *rp;
    int sfd = -1;
    int ret = 0;

    memset(&hints, 0, sizeof(hints));
    hints.ai_family = AF_UNSPEC; // support IPv4/IPv6
    hints.ai_socktype = SOCK_STREAM;

    if (getaddrinfo(ip, port, &hints, &res) != 0) {
        return 0; // failure
    }

    // try address list
    for (rp = res; rp != NULL; rp = rp->ai_next) {
        sfd = socket(rp->ai_family, rp->ai_socktype, rp->ai_protocol);
        if (sfd < 0) continue;

        // attempt connect with timeout
        if (connect_with_timeout(sfd, rp->ai_addr, rp->ai_addrlen, TIMEOUT_MS) == 0) {
            // connected
            break;
        }
        close(sfd);
        sfd = -1;
    }

    if (sfd < 0) {
        freeaddrinfo(res);
        return 0; // failed to connect
    }

    // set receive timeout to TIMEOUT_MS (so read won't block too long)
    struct timeval to;
    to.tv_sec = TIMEOUT_MS / 1000;
    to.tv_usec = (TIMEOUT_MS % 1000) * 1000;
    setsockopt(sfd, SOL_SOCKET, SO_RCVTIMEO, (const char*)&to, sizeof(to));
    setsockopt(sfd, SOL_SOCKET, SO_SNDTIMEO, (const char*)&to, sizeof(to));

    // prepare simple HTTP GET request
    char req[REQ_BUF_SIZE];
    int n = snprintf(req, sizeof(req),
                     "GET / HTTP/1.1\r\nHost: %s:%s\r\nConnection: close\r\nUser-Agent: http_parallel_test/1.0\r\n\r\n",
                     ip, port);
    if (n < 0 || n >= (int)sizeof(req)) {
        close(sfd);
        freeaddrinfo(res);
        return 0;
    }

    ssize_t sent = send(sfd, req, n, 0);
    if (sent != n) {
        close(sfd);
        freeaddrinfo(res);
        return 0;
    }

    // read response (only first chunk needed to parse status code)
    char resp[RESP_BUF_SIZE + 1];
    ssize_t r = recv(sfd, resp, RESP_BUF_SIZE, 0);
    if (r <= 0) {
        close(sfd);
        freeaddrinfo(res);
        return 0;
    }
    resp[r] = '\0';

    // parse status code from first line: HTTP/1.x <code> ...
    int status = 0;
    if (sscanf(resp, "HTTP/%*d.%*d %d", &status) == 1) {
        if (status < 400) ret = 1;
        else ret = 0;
    } else {
        // couldn't parse status line -> treat as failure
        ret = 0;
    }

    close(sfd);
    freeaddrinfo(res);
    return ret;
}

static void *thread_func(void *arg) {
    thread_arg_t *t = (thread_arg_t *)arg;
    int ok = perform_request(t->ip, t->port);
    if (ok) atomic_fetch_add(t->success_count, 1);
    return NULL;
}

int main(int argc, char **argv) {
    if (argc != 4) {
        fprintf(stderr, "Uso: %s <IP> <PORT> <OUTPUT_CSV>\n", argv[0]);
        fprintf(stderr, "Esempio: %s 192.168.1.10 8080 results.csv\n", argv[0]);
        return 1;
    }

    const char *ip = argv[1];
    const char *port = argv[2];
    const char *csv_path = argv[3];

    // open CSV (overwrite) and write header
    FILE *csv = fopen(csv_path, "w");
    if (!csv) {
        perror("fopen");
        return 1;
    }
    fprintf(csv, "run,success_percent\n");
    fflush(csv);

    for (int run = 1; run <= REPEATS; ++run) {
        pthread_t threads[PARALLEL_REQUESTS];
        thread_arg_t args[PARALLEL_REQUESTS];
        atomic_int success_count = 0;
        atomic_init(&success_count, 0);

        // spawn threads
        for (int i = 0; i < PARALLEL_REQUESTS; ++i) {
            args[i].ip = ip;
            args[i].port = port;
            args[i].success_count = &success_count;
            if (pthread_create(&threads[i], NULL, thread_func, &args[i]) != 0) {
                // if thread creation fails, mark as failure and continue
                fprintf(stderr, "Attenzione: pthread_create fallita per thread %d\n", i);
                // still attempt to join already created threads later
                threads[i] = 0;
            }
        }

        // join threads
        for (int i = 0; i < PARALLEL_REQUESTS; ++i) {
            if (threads[i]) pthread_join(threads[i], NULL);
        }

        int succ = atomic_load(&success_count);
        double percent = ((double)succ / (double)PARALLEL_REQUESTS) * 100.0;
        printf("Run %2d: %d/%d successi -> %.2f%%\n", run, succ, PARALLEL_REQUESTS, percent);

        // append to CSV
        fprintf(csv, "%d,%.2f\n", run, percent);
        fflush(csv);

        // small pause between runs to avoid hammering too hard (optional)
        usleep(100 * 1000); // 100 ms
    }

    fclose(csv);
    printf("Risultati scritti in: %s\n", csv_path);
    return 0;
}

