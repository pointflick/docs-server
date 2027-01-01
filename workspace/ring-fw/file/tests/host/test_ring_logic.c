// Host unit tests for app/ring_logic.h (pure logic, no board/SDK deps).
// Build+run: scripts\host-test.ps1  (any host gcc/clang/cl on PATH).
// Exit code = number of failed checks (0 = pass).
#include <stdio.h>
#include <string.h>
#include <math.h>
#include "ring_logic.h"

static int s_failures;
static int s_checks;

#define CHECK(cond, ...) do { \
    s_checks++; \
    if (!(cond)) { s_failures++; printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); } \
  } while (0)

static void test_hsv(void)
{
  uint8_t r, g, b;
  ring_hsv_to_rgb(0, &r, &g, &b);   CHECK(r==255&&g==0&&b==0,   "hue0 red (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(60, &r, &g, &b);  CHECK(r==255&&g==255&&b==0, "hue60 yellow (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(120, &r, &g, &b); CHECK(r==0&&g==255&&b==0,   "hue120 green (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(180, &r, &g, &b); CHECK(r==0&&g==255&&b==255, "hue180 cyan (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(240, &r, &g, &b); CHECK(r==0&&g==0&&b==255,   "hue240 blue (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(300, &r, &g, &b); CHECK(r==255&&g==0&&b==255, "hue300 magenta (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(359, &r, &g, &b); CHECK(r==255&&g==0&&b<10,   "hue359 near-red (%u,%u,%u)", r,g,b);
  ring_hsv_to_rgb(30, &r, &g, &b);  CHECK(r==255&&g>120&&g<135&&b==0, "hue30 orange (%u,%u,%u)", r,g,b);
}

static void test_epoch_and_ir(void)
{
  CHECK(ring_days_from_civil(1970,1,1) == 0u, "epoch day0");
  CHECK(ring_days_from_civil(1970,1,2) == 1u, "epoch day1");
  CHECK(ring_days_from_civil(2000,2,29) == 951782400u/86400u, "2000 leap day");
  CHECK(ring_days_from_civil(2026,12,25) == 1798156800u/86400u, "2026-12-25");
  CHECK(ring_days_from_civil(2024,3,1) - ring_days_from_civil(2024,2,28) == 2u, "2024 leap Feb");
  CHECK(ring_days_from_civil(2100,3,1) - ring_days_from_civil(2100,2,28) == 1u, "2100 not leap");
  // +8h payload: 2026-12-25 00:00 UTC -> payload is 08:00 SGT same day.
  uint32_t epoch = ring_days_from_civil(2026,12,25) * 86400u;
  uint32_t p = ring_ir_payload(epoch);
  CHECK(p == epoch + 28800u, "payload +8h (%lu)", (unsigned long)p);
  CHECK(p % 86400u == 28800u, "payload SGT 08:00");
  // uint32 wrap is defined behaviour (2106) — must not trap.
  CHECK(ring_ir_payload(0xFFFFF000u) == 0xFFFFF000u + 28800u, "payload wrap");
}

static void test_battery(void)
{
  CHECK(ring_vbat_mv_from_pin(1680) == 4200u, "4.2V cell -> pin 1680mV");
  CHECK(ring_vbat_mv_from_pin(1200) == 3000u, "3.0V cell -> pin 1200mV");
  CHECK(ring_vbat_mv_from_pin(0) == 0u, "0V pin");
  // NTC: at 25C, R=10k, 40uA bias => ~400mV; celsius must come back ~25.
  float t25 = ring_ts_celsius(400);
  CHECK(!isnan(t25) && fabsf(t25 - 25.0f) < 3.0f, "NTC 400mV ~25C got %.1f", (double)t25);
  // Hotter cell = lower NTC resistance = lower voltage at fixed bias.
  float t_hot = ring_ts_celsius(200);
  CHECK(!isnan(t_hot) && t_hot > t25 + 5.0f, "NTC 200mV hotter got %.1f", (double)t_hot);
  CHECK(isnan(ring_ts_celsius(0)), "NTC 0mV -> NaN (open/short guard)");
  CHECK(isnan(ring_ts_celsius(3000)), "NTC 3000mV -> NaN (guard)");
}

// Drive the classifier with a scripted raw-level timeline (1 ms steps are
// simulated by calling step() at event times — debounce needs >=20 ms stable).
static ring_touch_event_t step_at(ring_touch_classifier_t *c, bool pressed, uint32_t t)
{
  return ring_touch_step(c, pressed, t);
}

static void test_touch(void)
{
  ring_touch_classifier_t c;
  ring_touch_init(&c, false, 0);
  // Bounce: 5ms blips must not register.
  CHECK(step_at(&c, true, 100) == RING_TOUCH_NONE, "bounce press");
  CHECK(step_at(&c, false, 105) == RING_TOUCH_NONE, "bounce release");
  CHECK(step_at(&c, false, 200) == RING_TOUCH_NONE, "bounce settled");
  // Clean single click: press at 1000 (debounced at 1020), release 1200 (debounced 1220).
  CHECK(step_at(&c, true, 1000) == RING_TOUCH_NONE, "press raw");
  CHECK(step_at(&c, true, 1019) == RING_TOUCH_NONE, "press <20ms");
  CHECK(step_at(&c, true, 1020) == RING_TOUCH_NONE, "press debounced (no event yet)");
  CHECK(step_at(&c, false, 1200) == RING_TOUCH_NONE, "release raw");
  CHECK(step_at(&c, false, 1220) == RING_TOUCH_NONE, "release debounced (window open)");
  CHECK(step_at(&c, false, 1569) == RING_TOUCH_NONE, "single not yet resolved");
  CHECK(step_at(&c, false, 1570) == RING_TOUCH_SINGLE, "single resolves at +350ms");
  // (release debounced at 1220; 1220+350=1570)
  // Double click: press-release-press within window.
  ring_touch_init(&c, false, 0);
  (void)step_at(&c, true, 100);  (void)step_at(&c, true, 120);    // debounced press 120
  (void)step_at(&c, false, 200); (void)step_at(&c, false, 220);   // release 220
  (void)step_at(&c, true, 400);                                   // 2nd press raw
  CHECK(step_at(&c, true, 420) == RING_TOUCH_DOUBLE, "double on 2nd debounced press");
  // Hold: fires once at >=800 ms held, then not again.
  ring_touch_init(&c, false, 0);
  (void)step_at(&c, true, 1000); (void)step_at(&c, true, 1020);   // held from 1020
  CHECK(step_at(&c, true, 1819) == RING_TOUCH_NONE, "hold not yet");
  CHECK(step_at(&c, true, 1820) == RING_TOUCH_HOLD_START, "hold fires at +800ms");
  CHECK(step_at(&c, true, 3000) == RING_TOUCH_NONE, "hold fires once only");
  (void)step_at(&c, false, 3100); (void)step_at(&c, false, 3120);
  CHECK(step_at(&c, false, 4000) == RING_TOUCH_NONE, "no single after hold release");
}

static void test_text_preview(void)
{
  char out[64];
  ring_text_preview((const uint8_t *)"hi?", 3, out, sizeof(out));
  CHECK(strcmp(out, "hi?") == 0, "ascii passthrough got '%s'", out);
  ring_text_preview((const uint8_t *)"Hi\r\n", 4, out, sizeof(out));
  CHECK(strcmp(out, "Hi\\x0d\\x0a") == 0, "CRLF escaped got '%s'", out);
  ring_text_preview((const uint8_t *)"\x00\xff", 2, out, sizeof(out));
  CHECK(strcmp(out, "\\x00\\xff") == 0, "binary escaped got '%s'", out);
  // UTF-8 multibyte bytes (>= 0x80) pass through unchanged.
  ring_text_preview((const uint8_t *)"\xc3\xa9", 2, out, sizeof(out));
  CHECK(strcmp(out, "\xc3\xa9") == 0, "utf-8 passthrough");
  ring_text_preview((const uint8_t *)"abc", 3, out, 3);   // truncates cleanly
  CHECK(strcmp(out, "ab") == 0, "truncation got '%s'", out);
}

int main(void)
{
  test_hsv();
  test_epoch_and_ir();
  test_battery();
  test_touch();
  test_text_preview();
  CHECK(ring_crc32((const uint8_t *)"123456789", 9) == 0xCBF43926u, "crc32 check value");
  CHECK(ring_crc32((const uint8_t *)"", 0) == 0u, "crc32 empty");
  {
    uint32_t c = ring_crc32_begin();
    c = ring_crc32_update(c, (const uint8_t *)"1234", 4);
    c = ring_crc32_update(c, (const uint8_t *)"56789", 5);
    CHECK(ring_crc32_finish(c) == 0xCBF43926u, "crc32 streaming");
  }
  CHECK(RING_OTA_APP_ADDR + RING_OTA_SLOT_SIZE == RING_OTA_STAGE_ADDR, "ota app slot ends at stage slot");
  CHECK(RING_OTA_STAGE_ADDR + RING_OTA_SLOT_SIZE <= 0x080B4000u, "ota stage slot ends before NVM3");
  printf("ring_logic host tests: %d checks, %d failures\n", s_checks, s_failures);
  return s_failures;
}
