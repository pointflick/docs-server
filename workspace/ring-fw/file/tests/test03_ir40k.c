// Test 3 — 40 kHz IR beam (D1 SFH4646 via Q1 on PC03), pulse-distance frame
// exactly as documented in pcb-v2.md §"IR transmitter":
//   start 500us mark + 2000us space; per bit 500us mark, space 500us=0 /
//   1000us=1 (LSB first); end 500us mark. No CRC in this test.
// Payload: (uint32)(epoch_utc + 8*3600) — the UTC epoch shifted by +8h, so a
// receiver reading the integer as seconds gets UTC+8 (SGT) wall time.
// Receiver: external TSOP38240 (AGC2). Keep marks >=250us, gaps >=250us:
// this frame keeps >=500us throughout (pcb-v2 budget: 35-51 ms/frame).
// Epoch source: build-time __DATE__/__TIME__ (assumed UTC) + uptime.
// Rebuild to re-anchor; RTT logs the anchor so the bench can sync the RX.
#include "ring_board.h"
#include "ring_tests.h"
#include "ring_logic.h"   // ring_days_from_civil + ring_ir_payload (host-tested)
#include <stdlib.h>
#include <string.h>

static uint32_t s_epoch_utc_at_boot;
static uint32_t s_last_ms;
static uint32_t parse_build_epoch_utc(void)
{
  // __DATE__ = "Dec 25 2026", __TIME__ = "hh:mm:ss"; months by 3-letter key.
  static const char months[] = "JanFebMarAprMayJunJulAugSepOctNovDec";
  char mon[4] = { __DATE__[0], __DATE__[1], __DATE__[2], 0 };
  const char *p = strstr(months, mon);
  unsigned m = p ? (unsigned)((p - months) / 3 + 1) : 1;
  unsigned d = (unsigned)atoi(&__DATE__[4]);
  int      y = atoi(&__DATE__[7]);
  unsigned hh = (unsigned)atoi(&__TIME__[0]);
  unsigned mm = (unsigned)atoi(&__TIME__[3]);
  unsigned ss = (unsigned)atoi(&__TIME__[6]);
  return ring_days_from_civil(y, m, d) * 86400u + hh * 3600u + mm * 60u + ss;
}

void test03_init(void)
{
  s_epoch_utc_at_boot = parse_build_epoch_utc();
  s_last_ms = board_ms();
  RING_TEST_BANNER("TEST 3 - IR 40 kHz pulse-distance");
  RING_LOG("[t3] IR anchor epoch_utc=%lu (+8h payload base=%lu) build=%s %s\r\n",
           (unsigned long)s_epoch_utc_at_boot,
           (unsigned long)(s_epoch_utc_at_boot + 8u * 3600u),
           __DATE__, __TIME__);
}

void test03_process(void)
{
  uint32_t now = board_ms();
  if ((now - s_last_ms) < 2000u) { return; }       // one frame every 2 s
  s_last_ms = now;

  uint32_t epoch_utc = s_epoch_utc_at_boot + now / 1000u;
  uint32_t payload   = ring_ir_payload(epoch_utc); // UTC+8 wall time as epoch-int
  board_ir_send_pulse_distance(payload);
  board_stage(RING_STAGE_OK);                      // green pulse per transmitted frame
  // Decompose for the bench log (SGT clock reading of the payload).
  uint32_t sgt = payload % 86400u;
  RING_LOG("[t3] sent payload=%lu (0x%08lx) sgt=%02lu:%02lu:%02lu\r\n",
           (unsigned long)payload, (unsigned long)payload,
           (unsigned long)(sgt / 3600u), (unsigned long)((sgt % 3600u) / 60u),
           (unsigned long)(sgt % 60u));
}

void test03_on_bt_event(sl_bt_msg_t *evt) { (void)evt; }
