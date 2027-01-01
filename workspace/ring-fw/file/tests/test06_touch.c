// Test 6 — tactile switch SW1 (B3U-1100P on PC02, active low to GND).
// Note: this board has no capacitive touch IC (U6/MTCH is not in the
// current design, pcb-v2 §10/§11) — "touch" here is the physical press
// pad on the shell over SW1. Classification (ring_touch_step, host-tested):
//   single click  (press < 400 ms)      -> green flash
//   hold          (>= 800 ms held)      -> blue solid while held
//   double-click  (2nd press < 350 ms after a single's release) -> red x2
// Press SW1 on the flex (tweezers/press pad on the switch top).
#include "ring_board.h"
#include "ring_tests.h"
#include "ring_logic.h"

static ring_touch_classifier_t s_clf;
static bool     s_hold_active;
static uint32_t s_led_until_ms;
static uint8_t  s_double_flash;   // red double-flash pattern active

void test06_init(void)
{
  ring_touch_init(&s_clf, board_touch_pressed(), board_ms());
  board_stage(RING_STAGE_OK);
  RING_TEST_BANNER("TEST 6 - Touch switch SW1");
  RING_LOG("[t6] switch test: click / hold / double-click SW1\r\n");
}

void test06_process(void)
{
  uint32_t now = board_ms();
  ring_touch_event_t ev = ring_touch_step(&s_clf, board_touch_pressed(), now);

  switch (ev) {
    case RING_TOUCH_SINGLE:
      RING_LOG("[t6] event=single at=%lums\r\n", (unsigned long)now);
      board_rgb_set(0, 255, 0); s_led_until_ms = now + 300u; s_double_flash = 0;
      break;
    case RING_TOUCH_HOLD_START:
      RING_LOG("[t6] event=hold at=%lums\r\n", (unsigned long)now);
      board_rgb_set(0, 0, 255); s_hold_active = true; s_double_flash = 0;
      break;
    case RING_TOUCH_DOUBLE:
      RING_LOG("[t6] event=double at=%lums\r\n", (unsigned long)now);
      board_rgb_set(255, 0, 0); s_led_until_ms = now + 600u; s_double_flash = 1;
      break;
    default: break;
  }

  if (s_hold_active && !s_clf.debounced) {          // hold colour ends on release
    s_hold_active = false;
    board_stage(RING_STAGE_OK);
  }

  // Red double-flash: on-off-on-off over 600 ms.
  if (s_double_flash) {
    uint32_t left = (int32_t)(s_led_until_ms - now) > 0 ? (s_led_until_ms - now) : 0;
    uint8_t ph = (uint8_t)((600u - left) / 150u);
    if (ph == 1u || ph == 3u) { board_rgb_off(); } else { board_rgb_set(255, 0, 0); }
    if (left == 0u) { s_double_flash = 0; board_stage(RING_STAGE_OK); }
  } else if (!s_hold_active && s_led_until_ms != 0
             && (int32_t)(s_led_until_ms - now) <= 0) {
    s_led_until_ms = 0;
    board_stage(RING_STAGE_OK);
  }
}

void test06_on_bt_event(sl_bt_msg_t *evt) { (void)evt; }
