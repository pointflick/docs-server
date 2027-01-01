#pragma once
// Pure, board-free logic shared by the hardware tests and the host unit
// tests (tests/host/). No SDK/board includes here — keep it that way so
// `scripts/host-test.ps1` can compile and run it with a host C compiler.
#include <stdbool.h>
#include <stdint.h>
#include <math.h>

#ifdef __cplusplus
extern "C" {
#endif

// ---- RGB rainbow: HSV (hue 0..359, full saturation/value) -> RGB 0..255 ----
static inline void ring_hsv_to_rgb(uint16_t h, uint8_t *r, uint8_t *g, uint8_t *b)
{
  uint8_t sector = (uint8_t)(h / 60u); uint16_t f = h % 60u;
  uint8_t up = (uint8_t)(f * 255u / 60u), dn = (uint8_t)(255u - up);
  switch (sector) {
    case 0:  *r=255; *g=up;  *b=0;   break;
    case 1:  *r=dn;  *g=255; *b=0;   break;
    case 2:  *r=0;   *g=255; *b=up;  break;
    case 3:  *r=0;   *g=dn;  *b=255; break;
    case 4:  *r=up;  *g=0;   *b=255; break;
    default: *r=255; *g=0;   *b=dn;  break;
  }
}

// ---- IR payload (test 3): UTC epoch shifted +8h, truncated to uint32 ----
static inline uint32_t ring_ir_payload(uint32_t epoch_utc_s)
{
  return epoch_utc_s + 8u * 3600u;
}

// Days since 1970-01-01 for a proleptic Gregorian date (Hinnant algorithm).
static inline uint32_t ring_days_from_civil(int y, unsigned m, unsigned d)
{
  y -= (m <= 2);
  int era = (y >= 0 ? y : y - 399) / 400;
  unsigned yoe = (unsigned)(y - era * 400);
  unsigned doy = (153u * (m + (m > 2 ? -3 : 9)) + 2u) / 5u + d - 1u;
  unsigned doe = yoe * 365u + yoe / 4u - yoe / 100u + doy;
  return (uint32_t)((int64_t)era * 146097 + (int64_t)doe - 719468);
}

// ---- battery divider (test 2): R1 1.5M / R2 1M, Vcell = Vpin * 2.5 ----
static inline uint32_t ring_vbat_mv_from_pin(uint32_t pin_mv)
{
  return pin_mv * 5u / 2u;
}

// TH1 10k NTC (B=3380) estimate from the /TS_NTC node voltage.
// Charger bias is 30uA (idle) .. 50.5uA (charging); 40uA mid is used, so
// this is indicative only (raw mV is the authoritative log value).
static inline float ring_ts_celsius(uint32_t ts_mv)
{
  if (ts_mv == 0 || ts_mv >= 3000u) { return NAN; }
  const float ibias_ma = 0.040f;
  float r_kohm = (float)ts_mv / 1000.0f / ibias_ma;
  if (r_kohm <= 0.0f) { return NAN; }
  float inv_t = 1.0f / 298.15f + logf(r_kohm / 10.0f) / 3380.0f;
  return (1.0f / inv_t) - 273.15f;
}

// ---- BLE write preview: bytes -> readable text for RTT logs -------------
// Valid UTF-8 / printable bytes pass through unchanged (so logs stay UTF-8),
// control bytes are escaped as \xNN; at most 48 input bytes, NUL-terminated.
static inline void ring_text_preview(const uint8_t *v, uint16_t len,
                                     char *out, unsigned out_sz)
{
  static const char hexd[] = "0123456789abcdef";
  unsigned o = 0;
  if (out_sz == 0u) { return; }
  for (uint16_t i = 0; i < len && i < 48u; i++) {
    uint8_t c = v[i];
    if (c >= 0x20u && c < 0x7fu) {                 // printable ASCII
      if (o + 1u >= out_sz) { break; }
      out[o++] = (char)c;
      continue;
    }
    if (c >= 0x80u) {                              // valid UTF-8 sequence passes through
      unsigned n = 0u;
      if (c >= 0xc2u && c <= 0xdfu) { n = 2u; }
      else if (c >= 0xe0u && c <= 0xefu) { n = 3u; }
      else if (c >= 0xf0u && c <= 0xf4u) { n = 4u; }
      bool ok = (n > 0u) && ((uint32_t)i + n <= len) && (i + n <= 48u);
      for (unsigned k = 1u; ok && k < n; k++) {
        if ((v[i + k] & 0xc0u) != 0x80u) { ok = false; }
      }
      if (ok && o + n < out_sz) {
        for (unsigned k = 0; k < n; k++) { out[o++] = (char)v[i + k]; }
        i = (uint16_t)(i + n - 1u);
        continue;
      }
    }
    // control byte or invalid UTF-8 byte: escape so the RTT log stays valid UTF-8
    if (o + 4u >= out_sz) { break; }
    out[o++] = '\\'; out[o++] = 'x';
    out[o++] = hexd[c >> 4]; out[o++] = hexd[c & 0x0Fu];
  }
  out[o] = '\0';
}

// ---- CRC-32 (IEEE, reflected) for BLE OTA image verification -------------
// Streaming form: crc = ring_crc32_begin(); update per chunk; finish once.
static inline uint32_t ring_crc32_begin(void) { return 0xFFFFFFFFu; }
static inline uint32_t ring_crc32_update(uint32_t crc, const uint8_t *data, uint32_t len)
{
  for (uint32_t i = 0; i < len; i++) {
    crc ^= data[i];
    for (int b = 0; b < 8; b++) {
      crc = (crc >> 1) ^ (0xEDB88320u & (uint32_t)-(int32_t)(crc & 1u));
    }
  }
  return crc;
}
static inline uint32_t ring_crc32_finish(uint32_t crc) { return crc ^ 0xFFFFFFFFu; }
static inline uint32_t ring_crc32(const uint8_t *data, uint32_t len)
{
  return ring_crc32_finish(ring_crc32_update(ring_crc32_begin(), data, len));
}

// BLE OTA flash layout (single source; stager/stager.c carries the same
// values — keep them in sync). NVM3 (40 KB) stays at the top via the linker.
#define RING_OTA_META_ADDR   0x08004000u   // one 8 KB page: pending-install record
#define RING_OTA_APP_ADDR    0x08006000u   // active slot (linker ORIGIN for OTA tests)
#define RING_OTA_STAGE_ADDR  0x0805C000u   // staging slot (received image)
#define RING_OTA_SLOT_SIZE   0x00056000u   // 344 KB per slot
#define RING_OTA_PAGE_SIZE   0x00002000u   // BG27 flash page

// ---- touch switch classifier (test 6): SW1, active low, 20 ms debounce ----
// single: press <400 ms, resolved after the double-click window;
// hold:   fires once at >=800 ms still pressed;
// double: second press <350 ms after a single's release.
typedef enum {
  RING_TOUCH_NONE = 0,
  RING_TOUCH_SINGLE,
  RING_TOUCH_HOLD_START,
  RING_TOUCH_DOUBLE,
} ring_touch_event_t;

typedef struct {
  bool     raw_last;
  bool     debounced;
  bool     hold_fired;
  uint8_t  clicks;
  uint32_t change_ms;
  uint32_t press_ms;
  uint32_t release_ms;
} ring_touch_classifier_t;

static inline void ring_touch_init(ring_touch_classifier_t *c, bool pressed, uint32_t now_ms)
{
  c->raw_last = pressed; c->debounced = pressed; c->hold_fired = false;
  c->clicks = 0; c->change_ms = now_ms; c->press_ms = now_ms; c->release_ms = now_ms;
}

static inline ring_touch_event_t ring_touch_step(ring_touch_classifier_t *c,
                                                   bool raw_pressed, uint32_t now_ms)
{
  ring_touch_event_t ev = RING_TOUCH_NONE;
  if (raw_pressed != c->raw_last) {
    c->raw_last = raw_pressed; c->change_ms = now_ms;
  } else if (raw_pressed != c->debounced && (now_ms - c->change_ms) >= 20u) {
    c->debounced = raw_pressed;
    if (raw_pressed) {                                   // press edge
      c->press_ms = now_ms; c->hold_fired = false;
      if (c->clicks == 1u && (now_ms - c->release_ms) < 350u) {
        ev = RING_TOUCH_DOUBLE; c->clicks = 0;
      }
    } else {                                             // release edge
      c->release_ms = now_ms;
      if (!c->hold_fired) {
        c->clicks = ((now_ms - c->press_ms) < 400u) ? 1u : 0u;
      }
      if (c->hold_fired) { c->hold_fired = false; }
    }
  }
  if (c->debounced && !c->hold_fired && (now_ms - c->press_ms) >= 800u) {
    c->hold_fired = true; c->clicks = 0;
    ev = RING_TOUCH_HOLD_START;
  }
  if (c->clicks == 1u && !c->debounced && (now_ms - c->release_ms) >= 350u) {
    c->clicks = 0;
    ev = RING_TOUCH_SINGLE;
  }
  return ev;
}

#ifdef __cplusplus
}
#endif
