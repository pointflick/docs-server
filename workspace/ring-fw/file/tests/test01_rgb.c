// Test 1 — RGB indicator D3 (PA03/04/05): slow rainbow.
// Pass: hue sweeps the full colour wheel slowly (~7 s/rev), all three
// channels visibly turn on/off in turn. Blue is the weak channel on this
// part (pcb-v2 §14) so it gets a duty boost curve, not over-current.
#include "ring_board.h"
#include "ring_tests.h"
#include "ring_logic.h"   // ring_hsv_to_rgb (host-tested)

static uint16_t s_hue;
static uint32_t s_last_ms;

void test01_init(void)
{
  s_hue = 0; s_last_ms = board_ms();
  RING_TEST_BANNER("TEST 1 - RGB rainbow");
  RING_LOG("[t1] rainbow start\r\n");
}

void test01_process(void)
{
  uint32_t now = board_ms();
  if ((now - s_last_ms) < 20u) { return; }        // 20 ms/step -> 360*20ms = 7.2 s/rev
  s_last_ms = now;
  s_hue = (uint16_t)((s_hue + 1u) % 360u);
  uint8_t r, g, b;
  ring_hsv_to_rgb(s_hue, &r, &g, &b);
  // Blue Vf max 3.1V barely conducts at 3V rail: scale blue up, red down a touch.
  b = (uint8_t)(b ? 255u : 0u);                  // blue on/off-shaped (never over-drive: R16 fitted)
  board_rgb_set(r, g, b);
  if ((s_hue % 60u) == 0u) { RING_LOG("[t1] hue=%u rgb=(%u,%u,%u)\r\n", s_hue, r, g, b); }
}

void test01_on_bt_event(sl_bt_msg_t *evt) { (void)evt; }
