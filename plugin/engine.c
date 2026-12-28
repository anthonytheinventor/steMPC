/* The steMPC plugin: a screen and a preview player on a track's insert. The work happens in stemmerd (../service), a process
 * of its own, so nothing it does can disturb MPC's audio. A thread here reads the service's state file and starts the
 * service when it isn't running; taps become short messages to its socket. */
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include <fcntl.h>
#include <pthread.h>
#include <spawn.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <sys/un.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>
#include "engine.h"
#include "plugin_dir.h"

#define RUN_DIR "/run/stempc"
#define ROWS 8
#define PAGES 3 /* pictures in qr.png after the empty one */
#define TXT 128
#define FADE 256 /* frames, so a stopped preview doesn't click */

enum { T_STATUS, T_DETAIL, T_PATH, T_PAGE, T_SAMPLE, T_ABOUT, T_DLTEXT, T_MNAME, T_MABOUT, T_MBY, T_MLICENCE, T_MLINK, T_MDISK, T_MPAGE, T_UMODEL, T_COUNT };
static const char *TEXTS[T_COUNT] = {"status", "detail", "path", "page", "sample", "about", "dltext", "mname", "mabout", "mby", "mlicence", "mlink", "mdisk", "mpage", "umodel"};

/* the lists: the pool, the models, and the ways to split. The service has "row1", MPC "row_1". */
enum { L_ROW, L_MROW, L_OPT, L_COUNT };
static const char *LISTS[L_COUNT] = {"row", "mrow", "opt"}, *TAPS[L_COUNT] = {"row", "model", "opt"};

typedef struct {
    char text[T_COUNT][TXT], row[L_COUNT][ROWS][TXT], playto[24];
    int on[L_COUNT][ROWS], phase, dl, view, qr, preview;
    float progress, dlprogress;
} view_t;

/* a preview: 16-bit stereo at 44.1 kHz. The worker loads it, the audio thread plays it and hands the old one back. */
typedef struct {
    int frames, pos;
    int16_t pcm[];
} clip_t;

typedef struct {
    pthread_mutex_t mu;
    pthread_t th;
    int started, quit;
    unsigned rev;
    view_t v;
    int sock;
    char id[24]; /* tells this instance's previews from another's */
    clip_t *_Atomic next, *_Atomic dead;
    clip_t *cur; /* the audio thread's */
    atomic_int stop, playing;
} st_t;

static const char *PHASES[] = {"model", "ready", "work", "done", "saved", "error"};
static const char *DLS[] = {"unknown", "none", "part", "busy", "installed", "used", "sure"};
#define COUNT(a) ((int)(sizeof(a) / sizeof *(a)))

/* "row3" or "row3_on" (with sep "_": "row_3"): which list, which row; rest is what follows the number */
static int list_key(const char *k, const char *sep, int *row, const char **rest) {
    for (int l = 0; l < L_COUNT; l++) {
        size_t n = strlen(LISTS[l]), m = strlen(sep);
        if (strncmp(k, LISTS[l], n) || strncmp(k + n, sep, m) || k[n + m] < '1' || k[n + m] >= '1' + ROWS) continue;
        *row = k[n + m] - '1';
        *rest = k + n + m + 1;
        return l;
    }
    return -1;
}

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
    char *argv[] = {"systemd-run", "--collect", "--quiet", "--unit=stempc", exe, NULL};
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
        for (int i = 0; i < T_COUNT; i++) if (!strcmp(l, TEXTS[i])) put(v->text[i], e);
        if (!strcmp(l, "progress")) v->progress = strtof(e, NULL);
        else if (!strcmp(l, "dlprogress")) v->dlprogress = strtof(e, NULL);
        else if (!strcmp(l, "preview")) v->preview = atoi(e);
        else if (!strcmp(l, "view")) v->view = atoi(e);
        else if (!strcmp(l, "qr")) v->qr = atoi(e);
        else if (!strcmp(l, "playto")) snprintf(v->playto, sizeof v->playto, "%s", e);
        else if (!strcmp(l, "dl")) {
            for (int i = 0; i < COUNT(DLS); i++) if (!strcmp(e, DLS[i])) v->dl = i;
        } else if (!strcmp(l, "phase")) {
            for (int i = 0; i < 6; i++) if (!strcmp(e, PHASES[i])) v->phase = i;
        } else {
            int i;
            const char *rest;
            int k = list_key(l, "", &i, &rest);
            if (k >= 0 && !*rest) put(v->row[k][i], e);
            else if (k >= 0 && !strcmp(rest, "_on")) v->on[k][i] = *e == '1';
        }
    }
}

static clip_t *load_clip(void) {
    clip_t *c = NULL;
    struct stat st;
    int fd = open(RUN_DIR "/preview.raw", O_RDONLY | O_CLOEXEC);
    if (fd < 0) return NULL;
    if (!fstat(fd, &st) && st.st_size >= 4 && st.st_size < 64 << 20 && (c = malloc(sizeof *c + st.st_size))) {
        size_t n = 0;
        ssize_t r;
        while (n < (size_t)st.st_size && (r = read(fd, (char *)c->pcm + n, st.st_size - n)) > 0) n += r;
        c->frames = (int)(n / 4);
        c->pos = 0;
    }
    close(fd);
    return c;
}

/* follow the service's preview number: a new one for this instance starts, any change stops what plays */
static void follow_preview(st_t *s, const view_t *v, int *was) {
    free(atomic_exchange(&s->dead, NULL));
    if (v->preview == *was) return;
    *was = v->preview;
    if (v->preview && !strcmp(v->playto, s->id)) {
        clip_t *c = load_clip();
        if (!c) return;
        atomic_store(&s->stop, 0);
        atomic_store(&s->playing, 1);
        free(atomic_exchange(&s->next, c));
    } else atomic_store(&s->stop, 1);
}

static void *worker(void *p) {
    st_t *s = p;
    int since = 1000, tries = 0, preview = -1, played = 0;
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
        char b[16384];
        int fd = open(RUN_DIR "/state", O_RDONLY | O_CLOEXEC);
        ssize_t n = fd >= 0 ? read(fd, b, sizeof b - 1) : -1;
        if (fd >= 0) close(fd);
        if (n > 0) {
            b[n] = 0;
            parse(b, &v);
        } else {
            v.phase = 5;
            strcpy(v.text[T_STATUS], tries > 3 ? "The stemmer service didn't start" : "Starting");
        }
        if (preview < 0) preview = v.preview; /* one that was playing before this instance existed */
        follow_preview(s, &v, &preview);
        int playing = atomic_load(&s->playing);
        pthread_mutex_lock(&s->mu);
        if (memcmp(&v, &s->v, sizeof v) || playing != played) { s->v = v; s->rev++; }
        played = playing;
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
    strcpy(s->v.text[T_STATUS], "Starting");
    static atomic_int count;
    snprintf(s->id, sizeof s->id, "%d-%d", (int)getpid(), atomic_fetch_add(&count, 1));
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
    free(atomic_load(&s->next));
    free(atomic_load(&s->dead));
    free(s->cur);
    pthread_mutex_destroy(&s->mu);
    free(s);
}

static void midi(void *i, const uint8_t *m, int n) { (void)i, (void)m, (void)n; }

/* buttons that send their own name */
static const char *PLAIN[] = {"start", "cancel", "download", "use", "remove", "keep", "delete"};
static const char *TAPPED[] = {"prev", "next", "mprev", "mnext", "play", "halt", "addpool"};

static void set_param(void *inst, const char *key, const char *val) {
    st_t *s = inst;
    char c[48];
    int i;
    const char *rest;
    if (!strcmp(key, "view")) {
        snprintf(c, sizeof c, "view %d", atoi(val));
        send_cmd(s, c);
        return;
    }
    if (atof(val) < 0.5) return; /* the rest are taps */
    int l = list_key(key, "_", &i, &rest);
    if (l >= 0) {
        snprintf(c, sizeof c, "%s %d", TAPS[l], i + 1);
        send_cmd(s, c);
    } else if (!strcmp(key, "play")) {
        snprintf(c, sizeof c, "play %s", s->id);
        send_cmd(s, c);
    } else if (!strcmp(key, "halt")) {
        atomic_store(&s->stop, 1);
        send_cmd(s, "stop");
    } else if (!strcmp(key, "addpool")) send_cmd(s, "pool");
    else if (!strcmp(key, "prev")) send_cmd(s, "page -1");
    else if (!strcmp(key, "next")) send_cmd(s, "page 1");
    else if (!strcmp(key, "mprev")) send_cmd(s, "mpage -1");
    else if (!strcmp(key, "mnext")) send_cmd(s, "mpage 1");
    else for (i = 0; i < COUNT(PLAIN); i++) if (!strcmp(key, PLAIN[i])) send_cmd(s, key);
}

static int get_param(void *inst, const char *key, char *b, int n) {
    st_t *s = inst;
    int r = 0;
    pthread_mutex_lock(&s->mu);
    const view_t *v = &s->v;
    const char *t = NULL;
    if (!strcmp(key, "display_rev")) r = snprintf(b, n, "%u", s->rev);
    else if (!strcmp(key, "view")) r = snprintf(b, n, "%d", v->view);
    else if (!strcmp(key, "qr")) r = snprintf(b, n, "%.4f", (float)v->qr / PAGES);
    else if (!strcmp(key, "phase")) r = snprintf(b, n, "%d", v->phase);
    else if (!strcmp(key, "progress")) r = snprintf(b, n, "%.4f", v->progress);
    else if (!strcmp(key, "dlprogress")) r = snprintf(b, n, "%.4f", v->dlprogress);
    else if (!strcmp(key, "dl")) r = snprintf(b, n, "%d", v->dl);
    else if (!strcmp(key, "playing")) r = snprintf(b, n, "%d", atomic_load(&s->playing));
    else {
        int i;
        const char *rest;
        int l = list_key(key, "_", &i, &rest);
        if (l >= 0 && !*rest) t = v->row[l][i];
        else if (l >= 0 && !strcmp(rest, "_on")) r = snprintf(b, n, "%d", v->on[l][i]);
        for (i = 0; i < T_COUNT; i++) if (!strcmp(key, TEXTS[i])) t = v->text[i];
        for (i = 0; i < COUNT(PLAIN); i++) if (!strcmp(key, PLAIN[i])) r = snprintf(b, n, "0");
        for (i = 0; i < COUNT(TAPPED); i++) if (!strcmp(key, TAPPED[i])) r = snprintf(b, n, "0");
    }
    if (t) r = snprintf(b, n, "%s", *t ? t : " ");
    pthread_mutex_unlock(&s->mu);
    return r;
}

/* The track's audio passes through untouched; a preview is added on top. */
static void process(void *inst, const int16_t *in, int16_t *out, int frames) {
    st_t *s = inst;
    memcpy(out, in, sizeof(int16_t) * 2 * frames);
    if (atomic_load(&s->next) && (!s->cur || !atomic_load(&s->dead))) {
        if (s->cur) atomic_store(&s->dead, s->cur);
        s->cur = atomic_exchange(&s->next, NULL);
    }
    clip_t *c = s->cur;
    if (!c || c->pos >= c->frames) return;
    if (atomic_load(&s->stop) && c->frames - c->pos > FADE) c->frames = c->pos + FADE;
    for (int i = 0; i < frames && c->pos < c->frames; i++, c->pos++) {
        int left = c->frames - c->pos;
        for (int k = 0; k < 2; k++) {
            int x = c->pcm[c->pos * 2 + k];
            if (left < FADE) x = x * left / FADE;
            x += out[i * 2 + k];
            out[i * 2 + k] = (int16_t)(x > 32767 ? 32767 : x < -32768 ? -32768 : x);
        }
    }
    if (c->pos >= c->frames && !atomic_load(&s->next)) atomic_store(&s->playing, 0);
}

static const mpc_engine_t ENGINE = {create, destroy, midi, set_param, get_param, NULL, process, NULL};
const mpc_engine_t *mpc_engine(void) { return &ENGINE; }
