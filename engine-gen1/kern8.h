// 8-bit matrix kernels for the Cortex-A17: 4 weight rows x 2 inputs, 32 values of each at a time.
// The weights are packed so that four products always fit one 16-bit lane (see Mat8::reduce), so the costly
// widening add runs once per four multiplies.  o[input * 4 + row].  nx: memory to fetch meanwhile, 64 bytes per 32 values.
// Layout of a panel of 4 rows: 8 values of row 0, 8 of row 1, 32 values long, then rows 2 and 3.
// All kernels give the same numbers. Each loads up to 16 bytes past its last weight and 8 past its last input: Buf has the room.
#pragma once
#include <cstdint>
#include <cstring>
#define INL static inline __attribute__((always_inline))
#if defined(__ARM_NEON) && defined(__arm__)
#define KZERO "vmov.i32 q8, #0\n vmov.i32 q9, #0\n vmov.i32 q10, #0\n vmov.i32 q11, #0\n vmov.i32 q12, #0\n vmov.i32 q13, #0\n vmov.i32 q14, #0\n vmov.i32 q15, #0\n"
// q8..q15 = row 0 input 0, row 0 input 1, row 1 input 0 ... -> input 0's four rows, then input 1's
#define KSUM "vpadd.i32 d0, d16, d17\n vpadd.i32 d1, d20, d21\n vpadd.i32 d2, d24, d25\n vpadd.i32 d3, d28, d29\n vpadd.i32 d4, d18, d19\n vpadd.i32 d5, d22, d23\n vpadd.i32 d6, d26, d27\n vpadd.i32 d7, d30, d31\n" \
             "vpadd.i32 d0, d0, d1\n vpadd.i32 d1, d2, d3\n vpadd.i32 d2, d4, d5\n vpadd.i32 d3, d6, d7\n vst1.32 {d0-d3}, [%[o]]\n"
#define KARGS : [a] "+r"(a), [x0] "+r"(x0), [x1] "+r"(x1), [k] "+r"(k32), [n] "+r"(nx) : [o] "r"(o) : "cc", "memory", "q0", "q1", "q2", "q3", "q4", "q5", "q6", "q7", "q8", "q9", "q10", "q11", "q12", "q13", "q14", "q15"
#define LX(at, r) "vldr " r ", [%[x0], #" #at "]\n"
#define LY(at, r) "vldr " r ", [%[x1], #" #at "]\n"
#define LA(at, r) "vldr " r ", [%[a], #" #at "]\n"
#define ST(M, X, Y, A, B, l0, l1, l2, l3) M " q4, " A ", " X "\n" l0 M " q5, " A ", " Y "\n" l1 M " q6, " B ", " X "\n" l2 M " q7, " B ", " Y "\n" l3
#define E0(M, l0, l1, l2, l3) ST(M, "d0", "d1", "d2", "d3", l0, l1, l2, l3)
#define E1(M, l0, l1, l2, l3) ST(M, "d4", "d5", "d6", "d7", l0, l1, l2, l3)
#define PADAL(a, b, c, d) "vpadal.s16 " a ", q4\n vpadal.s16 " b ", q5\n vpadal.s16 " c ", q6\n vpadal.s16 " d ", q7\n"
#define NEXT "pld [%[n]]\n add %[n], %[n], #64\n"
#define BUMP "add %[a], %[a], #128\n add %[x0], %[x0], #32\n add %[x1], %[x1], #32\n"
// each group of four products by itself
INL void kern_plain(int k32, const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *o, const int8_t *nx) {
#define G(q0, q1, q2, q3, b) LA(b, "d2") LA(b+8, "d3") LX(0, "d0") LY(0, "d1") E0("vmull.s8", LA(b+16, "d6"), LX(8, "d4"), LY(8, "d5"), LA(b+24, "d7")) \
    E1("vmlal.s8", LA(b+32, "d2"), LX(16, "d0"), LY(16, "d1"), LA(b+40, "d3")) E0("vmlal.s8", LA(b+48, "d6"), LX(24, "d4"), LY(24, "d5"), LA(b+56, "d7")) E1("vmlal.s8", "", "", "", "") PADAL(q0, q1, q2, q3)
    asm volatile(KZERO "1:\n" NEXT G("q8", "q9", "q10", "q11", 0) "subs %[k], %[k], #1\n" G("q12", "q13", "q14", "q15", 64) BUMP "bne 1b\n" KSUM KARGS);
#undef G
}
// the next group's first loads run beside this group's last multiplies
#define G3(b, e, x) E1("vmlal.s8", LA(b+32, "d2"), LX(16, "d0"), LY(16, "d1"), LA(b+40, "d3")) E0("vmlal.s8", LA(b+48, "d6"), LX(24, "d4"), LY(24, "d5"), LA(b+56, "d7")) E1("vmlal.s8", LA(e, "d2"), LX(x, "d0"), LY(x, "d1"), LA(e+8, "d3"))
INL void kern_ahead(int k32, const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *o, const int8_t *nx) {
#define G(q0, q1, q2, q3, b, e, x) E0("vmull.s8", LA(b+16, "d6"), LX(8, "d4"), LY(8, "d5"), LA(b+24, "d7")) G3(b, e, x) PADAL(q0, q1, q2, q3)
    asm volatile(KZERO LA(0, "d2") LX(0, "d0") LY(0, "d1") LA(8, "d3") "1:\n" NEXT G("q8", "q9", "q10", "q11", 0, 64, 0) "subs %[k], %[k], #1\n" G("q12", "q13", "q14", "q15", 64, 128, 32) BUMP "bne 1b\n" KSUM KARGS);
#undef G
}
// and each wide add stands beside a load, in front of the multiply that starts the next group
INL void kern_woven(int k32, const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *o, const int8_t *nx) {
#define G(q0, q1, q2, q3, b, e, x) "vpadal.s16 " q0 ", q4\n" LA(b+16, "d6") "vmull.s8 q4, d2, d0\n vpadal.s16 " q1 ", q5\n" LX(8, "d4") "vmull.s8 q5, d2, d1\n vpadal.s16 " q2 ", q6\n" LY(8, "d5") "vmull.s8 q6, d3, d0\n vpadal.s16 " q3 ", q7\n" LA(b+24, "d7") "vmull.s8 q7, d3, d1\n" G3(b, e, x)
    asm volatile(KZERO "vmov.i32 q4, #0\n vmov.i32 q5, #0\n vmov.i32 q6, #0\n vmov.i32 q7, #0\n" LA(0, "d2") LX(0, "d0") LY(0, "d1") LA(8, "d3") "1:\n" NEXT G("q12", "q13", "q14", "q15", 0, 64, 0) "subs %[k], %[k], #1\n" G("q8", "q9", "q10", "q11", 64, 128, 32) BUMP "bne 1b\n" PADAL("q12", "q13", "q14", "q15") KSUM KARGS);
#undef G
}
// Scores: 8 keys x 2 queries of 64 values. The keys lie across the registers, two values of each key side by side, and a query's pairs are
// repeated four times, so that nothing has to be added up across a register at the end. x, y: 8 scores each.
INL void score8(const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *x, int32_t *y, const int8_t *nx) {
    int k = 8;
#define SM(M, K0, K1, A, B, l0, l1, l2, l3) M " q12, " K0 ", " A "\n" l0 M " q13, " K1 ", " A "\n" l1 M " q14, " K0 ", " B "\n" l2 M " q15, " K1 ", " B "\n" l3
    asm volatile("vmov.i32 q8, #0\n vmov.i32 q9, #0\n vmov.i32 q10, #0\n vmov.i32 q11, #0\n" LA(0, "d0") LX(0, "d2") LY(0, "d3") LA(8, "d1") "1:\n" NEXT
        SM("vmull.s8", "d0", "d1", "d2", "d3", LA(16, "d4"), LX(8, "d6"), LY(8, "d7"), LA(24, "d5")) SM("vmlal.s8", "d4", "d5", "d6", "d7", LA(32, "d0"), LX(16, "d2"), LY(16, "d3"), LA(40, "d1"))
        SM("vmlal.s8", "d0", "d1", "d2", "d3", LA(48, "d4"), LX(24, "d6"), LY(24, "d7"), LA(56, "d5")) "subs %[k], %[k], #1\n" SM("vmlal.s8", "d4", "d5", "d6", "d7", LA(64, "d0"), LX(32, "d2"), LY(32, "d3"), LA(72, "d1"))
        "vpadal.s16 q8, q12\n add %[a], %[a], #64\n vpadal.s16 q9, q13\n add %[x0], %[x0], #32\n vpadal.s16 q10, q14\n add %[x1], %[x1], #32\n vpadal.s16 q11, q15\n bne 1b\n vst1.32 {d16-d19}, [%[o]]\n vst1.32 {d20-d23}, [%[p]]\n"
        : [a] "+r"(a), [x0] "+r"(x0), [x1] "+r"(x1), [k] "+r"(k), [n] "+r"(nx) : [o] "r"(x), [p] "r"(y) : "cc", "memory", "q0", "q1", "q2", "q3", "q8", "q9", "q10", "q11", "q12", "q13", "q14", "q15");
#undef SM
}
#else
#include <immintrin.h>
static inline size_t slot(int r, int k);
INL __m256i wide(const int8_t *p) { return _mm256_cvtepi8_epi16(_mm_loadu_si128((const __m128i *)p)); }
INL void kern_plain(int k32, const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *o, const int8_t *) {
    __m256i c[4][2]; for (auto &j : c) for (auto &v : j) v = _mm256_setzero_si256();
    for (int k = 0; k < k32 * 4; k++) { const int8_t *b = a + (k / 4) * 128 + (k % 4) * 16; auto two = [](const int8_t *p) { return _mm256_broadcastsi128_si256(_mm_cvtepi8_epi16(_mm_loadl_epi64((const __m128i *)p))); }; const __m256i u = two(x0 + k * 8), v = two(x1 + k * 8);
        for (int h = 0; h < 2; h++) { const __m256i q = wide(b + h * 64); c[h][0] = _mm256_add_epi32(c[h][0], _mm256_madd_epi16(q, u)); c[h][1] = _mm256_add_epi32(c[h][1], _mm256_madd_epi16(q, v)); } }
    for (int h = 0; h < 2; h++) for (int i = 0; i < 2; i++) { alignas(32) int32_t t[8]; _mm256_store_si256((__m256i *)t, c[h][i]); for (int r = 0; r < 2; r++) o[i * 4 + h * 2 + r] = t[r * 4] + t[r * 4 + 1] + t[r * 4 + 2] + t[r * 4 + 3]; }
}
INL void score8(const int8_t *a, const int8_t *x0, const int8_t *x1, int32_t *x, int32_t *y, const int8_t *) {
    __m256i s = _mm256_setzero_si256(), t = s; for (int p = 0; p < 32; p++) { const __m256i k = wide(a + p * 16); s = _mm256_add_epi32(s, _mm256_madd_epi16(k, _mm256_set1_epi32((uint16_t)(int16_t)x0[p * 8] | (int32_t)x0[p * 8 + 1] * 65536))); t = _mm256_add_epi32(t, _mm256_madd_epi16(k, _mm256_set1_epi32((uint16_t)(int16_t)x1[p * 8] | (int32_t)x1[p * 8 + 1] * 65536))); }
    _mm256_storeu_si256((__m256i *)x, s); _mm256_storeu_si256((__m256i *)y, t);
}
#endif
typedef void (*Kern)(int, const int8_t *, const int8_t *, const int8_t *, int32_t *, const int8_t *);
// where value k of row r (0..3) goes in a packed panel of 4 rows
static inline size_t slot(int r, int k) { return (size_t)(k / 32) * 128 + (r / 2) * 64 + (k % 32 / 8) * 16 + (r & 1) * 8 + k % 8; }
// 8 keys of 64 bytes each -> their pairs side by side, 32 rows of 16 bytes
static void turn_keys(const int8_t *k, int8_t *o) {
#if defined(__ARM_NEON)
    for (int j = 0; j < 64; j += 16) { int16x8_t r[8]; for (int i = 0; i < 8; i++) r[i] = vreinterpretq_s16_s8(vld1q_s8(k + i * 64 + j)); const int16x8x2_t a = vzipq_s16(r[0], r[4]), b = vzipq_s16(r[1], r[5]), c = vzipq_s16(r[2], r[6]), d = vzipq_s16(r[3], r[7]);
        for (int h = 0; h < 2; h++) { const int16x8x4_t z = {{a.val[h], b.val[h], c.val[h], d.val[h]}}; vst4q_s16((int16_t *)(o + j * 8 + h * 64), z); } }
#else
    for (int p = 0; p < 32; p++) for (int i = 0; i < 8; i++) memcpy(o + p * 16 + i * 2, k + i * 64 + p * 2, 2);
#endif
}
static void repeat_pairs(const int8_t *q, int8_t *o) { // 64 bytes -> 256
#if defined(__ARM_NEON)
    for (int p = 0; p < 32; p += 4) { const int16x4_t v = vreinterpret_s16_s8(vld1_s8(q + p * 2)); int16_t *d = (int16_t *)(o + p * 8); vst1q_s16(d, vcombine_s16(vdup_lane_s16(v, 0), vdup_lane_s16(v, 1))); vst1q_s16(d + 8, vcombine_s16(vdup_lane_s16(v, 2), vdup_lane_s16(v, 3))); }
#else
    for (int p = 0; p < 32; p++) for (int i = 0; i < 4; i++) memcpy(o + p * 8 + i * 2, q + p * 2, 2);
#endif
}
