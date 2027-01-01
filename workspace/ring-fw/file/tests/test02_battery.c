// Test 2 — battery + charger + cell NTC.
// 1 Hz RTT line: cell mV from /VBAT_SENSE (PB00, R1/R2 divider x2.5),
// /CHG_STAT (PB01, low = charging), /TS_NTC raw mV + rough degC (PD00).
// RGB: green blink = discharging, amber = charging, red = < 3.0 V (alert).
// Cell-less on J1 5 V the divider reads the charger's CV node (~4.2 V),
// and CHG_STAT behaviour differs — compare against a DMM on BAT1 to
// calibrate RING_IADC_REF_MV on the first article.
// Firmware must NEVER drive PD00 or enable a pull-up on PB01 (pcb-v2 §6).
#include "ring_board.h"
#include "ring_tests.h"
#include <math.h>

static uint32_t s_last_ms;

void test02_init(void)
{
  s_last_ms = board_ms();
  RING_TEST_BANNER("TEST 2 - Battery / charger / NTC");
  RING_LOG("[t2] battery sample @1Hz (compare vs DMM at BAT1)\r\n");
}

void test02_process(void)
{
  uint32_t now = board_ms();
  if ((now - s_last_ms) < 1000u) { return; }
  s_last_ms = now;

  uint32_t vbat = board_vbat_mv();
  uint32_t ts   = board_ts_mv();
  bool chg      = board_charging();
  float tc      = board_ts_celsius(ts);

  RING_LOG("[t2] vbat=%lumV pin=%lumV chg=%s ts=%lumV t~=%.1fC\r\n",
           (unsigned long)vbat, (unsigned long)(vbat * 2u / 5u),
           chg ? "CHARGING" : "not-charging", (unsigned long)ts, (double)tc);

  // LED feedback, one blink per sample for green so the ring stays dark-ish.
  if (vbat < 3000u)      { board_rgb_set(255, 0, 0); }        // red: low cell
  else if (chg)          { board_rgb_set(255, 140, 0); }      // amber: charging
  else                   { board_rgb_set(0, 255, 0); }        // green: discharging ok
  if (!isnan(tc) && tc > 45.0f) {
    RING_LOG("[t2] WARN cell hot t~=%.1fC (charger JEITA / pcb-v2 cut rules apply)\r\n", (double)tc);
    board_rgb_set(255, 0, 0);
  }
}

void test02_on_bt_event(sl_bt_msg_t *evt) { (void)evt; }
