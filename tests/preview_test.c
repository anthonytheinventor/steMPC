/* The plugin's audio: the track passes through untouched, a preview plays on top once, and stops without a click.
 * Runs as root in a container, with files standing in for the service. */
#include "engine.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

#define N 128
#define CHECK(c) do { if (!(c)) { printf("preview_test.c:%d: %s\n", __LINE__, #c); exit(1); } } while (0)

static const mpc_engine_t *E;
static int16_t in[2 * N], out[2 * N];

static void state(int preview, const char *to) {
    FILE *f = fopen("/run/stempc/state.new", "w");
    fprintf(f, "phase=ready\nstatus=Ready\npreview=%d\nplayto=%s\n", preview, to);
    fclose(f);
    rename("/run/stempc/state.new", "/run/stempc/state");
}

static int playing(void *p) {
    char b[8] = "";
    E->get_param(p, "playing", b, sizeof b);
    return atoi(b);
}

static int wait_playing(void *p, int want) {
    for (int i = 0; i < 300 && playing(p) != want; i++) usleep(10000);
    return playing(p) == want;
}

int main(void) {
    enum { LEN = 4410 };
    char id[24];
    mkdir("/run/stempc", 0755);
    FILE *f = fopen("/run/stempc/preview.raw", "w");
    for (int i = 0; i < LEN * 2; i++) { int16_t v = 1000; fwrite(&v, 2, 1, f); }
    fclose(f);
    for (int i = 0; i < 2 * N; i++) in[i] = (int16_t)(i * 7 - 900);
    state(3, "someone-else");
    E = mpc_engine();
    void *p = E->create(NULL);
    usleep(500000);
    E->process(p, in, out, N);
    CHECK(!memcmp(in, out, sizeof in)); /* passes through; an old preview doesn't start */

    snprintf(id, sizeof id, "%d-0", (int)getpid());
    state(4, id);
    CHECK(wait_playing(p, 1));
    E->process(p, in, out, N);
    for (int i = 0; i < 2 * N; i++) CHECK(out[i] == in[i] + 1000);
    int blocks = 1;
    while (playing(p) && blocks < 1000) { E->process(p, in, out, N); blocks++; }
    CHECK(blocks == (LEN + N - 1) / N);
    E->process(p, in, out, N);
    CHECK(!memcmp(in, out, sizeof in));

    memset(in, 0, sizeof in);
    state(5, id);
    CHECK(wait_playing(p, 1));
    E->process(p, in, out, N);
    CHECK(out[0] == 1000);
    E->set_param(p, "halt", "1");
    int last = 1000;
    for (blocks = 0; playing(p) && blocks < 100; blocks++) {
        E->process(p, in, out, N);
        for (int i = 0; i < N; i++) { CHECK(abs(out[2 * i] - last) < 20); last = out[2 * i]; }
    }
    CHECK(blocks <= 3 && last < 20);

    state(6, "someone-else");
    usleep(500000);
    CHECK(!playing(p));
    E->destroy(p);
    puts("preview test: all passed");
    return 0;
}
