/* The Superior SteMPC plugin: only a screen. The work happens in stemmerd (../service), a process of its own, so nothing it does
 * can disturb MPC's audio. A thread here reads the service's state file and starts the service when it isn't running;
 * taps become short messages to its socket. Silent. */
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <fcntl.h>
#include <pthread.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#include "engine.h"
#include "plugin_dir.h"

#define RUN_DIR "/run/superior-stempc"
#define ROWS 8
#define TXT 128

typedef struct {
    char status[TXT], detail[TXT], path[TXT], page[TXT], sample[TXT], about[TXT], row[ROWS][TXT];
    int on[ROWS], phase;
    float progress;
} view_t;

typedef struct {
    pthread_mutex_t mu;
    pthread_t th;
    int started, quit, split;
    unsigned rev;
    view_t v;
    int sock;
} st_t;

static const char *PHASES[] = {"model", "download", "ready", "work", "done", "error"};

static void send_cmd(st_t *s, const char *c) {
    struct sockaddr_un a = {.sun_family = AF_UNIX};
    strcpy(a.sun_path, RUN_DIR "/cmd.sock");
    if (s->sock >= 0) (void)!sendto(s->sock, c, strlen(c), MSG_DONTWAIT | MSG_NOSIGNAL, (struct sockaddr *)&a, sizeof a);
}

static int service_up(st_t *s) { /* a hello that arrives means it is running, and keeps it from going idle */
    struct sockaddr_un a = {.sun_family = AF_UNIX};
    strcpy(a.sun_path, RUN_DIR "/cmd.sock");
    return s->sock >= 0 && sendto(s->sock, "hello", 5, MSG_DONTWAIT | MSG_NOSIGNAL, (struct sockaddr *)&a, sizeof a) == 5;
}

static void start_service(void) {
    char dir[512], exe[600];
    if (!mpc_plugin_dir(dir, sizeof dir)) return;
    snprintf(exe, sizeof exe, "%s/stemmerd", dir);
    if (access(exe, X_OK)) return;
    /* its own systemd unit, without MPC's LD_PRELOAD; it outlives MPC restarts and leaves by itself when idle */
    char *argv[] = {"systemd-run", "--collect", "--quiet", "--unit=superior-stempc", exe, NULL};
    char *envp[] = {"PATH=/usr/sbin:/usr/bin:/sbin:/bin", NULL};
    posix_spawn_file_actions_t fa;
    posix_spawn_file_actions_init(&fa);
    for (int fd = 0; fd < 3; fd++) posix_spawn_file_actions_addopen(&fa, fd, "/dev/null", O_RDWR, 0);
    pid_t pid;
    if (!posix_spawn(&pid, "/usr/bin/systemd-run", &fa, NULL, argv, envp)) waitpid(pid, NULL, 0);
    posix_spawn_file_actions_destroy(&fa);
}

static void put(char *d, const char *v) {
    size_t n = strnlen(v, TXT - 1);
    if (n == TXT - 1) while (n && ((unsigned char)v[n] & 0xC0) == 0x80) n--; /* no half UTF-8 character */
    memcpy(d, v, n);
    d[n] = 0;
}

static void parse(char *b, view_t *v) {
    char *save = NULL;
    for (char *l = strtok_r(b, "\n", &save); l; l = strtok_r(NULL, "\n", &save)) {
        char *e = strchr(l, '=');
        if (!e) continue;
        *e++ = 0;
        if (!strcmp(l, "status")) put(v->status, e);
        else if (!strcmp(l, "detail")) put(v->detail, e);
        else if (!strcmp(l, "path")) put(v->path, e);
        else if (!strcmp(l, "page")) put(v->page, e);
        else if (!strcmp(l, "sample")) put(v->sample, e);
        else if (!strcmp(l, "about")) put(v->about, e);
        else if (!strcmp(l, "progress")) v->progress = strtof(e, NULL);
        else if (!strcmp(l, "phase")) {
            for (int i = 0; i < 6; i++) if (!strcmp(e, PHASES[i])) v->phase = i;
        } else if (!strncmp(l, "row", 3) && l[3] >= '1' && l[3] < '1' + ROWS) {
            int i = l[3] - '1';
            if (!l[4]) put(v->row[i], e);
            else if (!strcmp(l + 4, "_on")) v->on[i] = *e == '1';
        }
    }
}

static void *worker(void *p) {
    st_t *s = p;
    int since = 1000, tries = 0;
    for (;;) {
        pthread_mutex_lock(&s->mu);
        int quit = s->quit;
        pthread_mutex_unlock(&s->mu);
        if (quit) return NULL;
        if (++since >= 20) { /* every 3 s */
            since = 0;
            if (service_up(s)) tries = 0;
            else if (tries++ < 3) start_service();
        }
        view_t v;
        memset(&v, 0, sizeof v);
        char b[4096];
        int fd = open(RUN_DIR "/state", O_RDONLY | O_CLOEXEC);
        ssize_t n = fd >= 0 ? read(fd, b, sizeof b - 1) : -1;
        if (fd >= 0) close(fd);
        if (n > 0) {
            b[n] = 0;
            parse(b, &v);
        } else {
            v.phase = 5;
            strcpy(v.status, tries > 3 ? "The stemmer service didn't start" : "Starting");
        }
        pthread_mutex_lock(&s->mu);
        if (memcmp(&v, &s->v, sizeof v)) { s->v = v; s->rev++; }
        pthread_mutex_unlock(&s->mu);
        struct timespec t = {0, 150000000};
        nanosleep(&t, NULL);
    }
}

static void *create(const char *d) {
    (void)d;
    st_t *s = calloc(1, sizeof *s);
    if (!s) return NULL;
    pthread_mutex_init(&s->mu, NULL);
    s->v.phase = 5;
    strcpy(s->v.status, "Starting");
    s->sock = socket(AF_UNIX, SOCK_DGRAM | SOCK_CLOEXEC, 0);
    pthread_attr_t a; /* an ordinary thread even when MPC creates us from a real-time one */
    struct sched_param sp = {0};
    pthread_attr_init(&a);
    pthread_attr_setinheritsched(&a, PTHREAD_EXPLICIT_SCHED);
    pthread_attr_setschedpolicy(&a, SCHED_OTHER);
    pthread_attr_setschedparam(&a, &sp);
    s->started = !pthread_create(&s->th, &a, worker, s);
    pthread_attr_destroy(&a);
    return s;
}

static void destroy(void *i) {
    st_t *s = i;
    if (!s) return;
    pthread_mutex_lock(&s->mu);
    s->quit = 1;
    pthread_mutex_unlock(&s->mu);
    if (s->started) pthread_join(s->th, NULL);
    if (s->sock >= 0) close(s->sock);
    pthread_mutex_destroy(&s->mu);
    free(s);
}

static void midi(void *i, const uint8_t *m, int n) { (void)i, (void)m, (void)n; }

static void set_param(void *inst, const char *key, const char *val) {
    st_t *s = inst;
    char c[32];
    if (!strcmp(key, "split")) {
        pthread_mutex_lock(&s->mu);
        s->split = atoi(val);
        s->rev++;
        pthread_mutex_unlock(&s->mu);
        return;
    }
    if (atof(val) < 0.5) return; /* the rest are taps */
    if (!strncmp(key, "row_", 4)) {
        snprintf(c, sizeof c, "row %d", atoi(key + 4));
        send_cmd(s, c);
    } else if (!strcmp(key, "up")) send_cmd(s, "up");
    else if (!strcmp(key, "prev")) send_cmd(s, "page -1");
    else if (!strcmp(key, "next")) send_cmd(s, "page 1");
    else if (!strcmp(key, "download")) send_cmd(s, "download");
    else if (!strcmp(key, "cancel")) send_cmd(s, "cancel");
    else if (!strcmp(key, "start")) {
        snprintf(c, sizeof c, "split %d", s->split);
        send_cmd(s, c);
        send_cmd(s, "start");
    }
}

static int get_param(void *inst, const char *key, char *b, int n) {
    st_t *s = inst;
    int r = 0;
    pthread_mutex_lock(&s->mu);
    const view_t *v = &s->v;
    const char *t = NULL;
    if (!strcmp(key, "display_rev")) r = snprintf(b, n, "%u", s->rev);
    else if (!strcmp(key, "split")) r = snprintf(b, n, "%d", s->split);
    else if (!strcmp(key, "phase")) r = snprintf(b, n, "%d", v->phase);
    else if (!strcmp(key, "progress")) r = snprintf(b, n, "%.4f", v->progress);
    else if (!strcmp(key, "status")) t = v->status;
    else if (!strcmp(key, "detail")) t = v->detail;
    else if (!strcmp(key, "path")) t = v->path;
    else if (!strcmp(key, "page")) t = v->page;
    else if (!strcmp(key, "sample")) t = v->sample;
    else if (!strcmp(key, "about")) t = v->about;
    else if (!strncmp(key, "row_", 4) && key[4] >= '1' && key[4] < '1' + ROWS) {
        int i = key[4] - '1';
        if (!key[5]) t = v->row[i];
        else if (!strcmp(key + 5, "_on")) r = snprintf(b, n, "%d", v->on[i]);
    } else if (!strcmp(key, "up") || !strcmp(key, "prev") || !strcmp(key, "next") || !strcmp(key, "start") || !strcmp(key, "cancel") ||
               !strcmp(key, "download")) r = snprintf(b, n, "0");
    if (t) r = snprintf(b, n, "%s", *t ? t : " ");
    pthread_mutex_unlock(&s->mu);
    return r;
}

static void render(void *inst, int16_t *out, int frames) {
    (void)inst;
    memset(out, 0, sizeof(int16_t) * 2 * frames);
}

static const mpc_engine_t ENGINE = {create, destroy, midi, set_param, get_param, render, NULL, NULL};
const mpc_engine_t *mpc_engine(void) { return &ENGINE; }
