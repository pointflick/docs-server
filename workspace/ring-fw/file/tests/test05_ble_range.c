// Test 5 — BLE range / link stability (pilOt-RING-T5, FFE0/FFE1).
// Two things on FFE1 (both UTF-8 text so nRF Connect shows them readable):
//   1. 1 Hz beacon: once connected the ring notifies every second
//        `t5 up=<uptime_ms>ms seq=<beacon_no> rx=<writes> echoed=<replies>`
//      Walk away with the phone and watch the notifications arrive / stop.
//   2. Ping: central writes any text (Write Request); the ring notifies
//        `pong "<echoed text>" up=<uptime_ms>ms rx=<n> echoed=<n>`
// RTT log lines (one per second, plus per write) give the same view on
// the bench: `[t5] up=...ms beacon seq=.. notify=ok|FAIL(CCC off)`.
// Notifications only arrive when the central enables FFE1 notifications;
// without CCC the beacon logs notify=FAIL and nRF Connect shows nothing.
// NOTE pcb-v2 §RF: never tune/match with J2 attached; range work is on
// cell power (or J1), DBG switch OFF (sensing) so SWD leads don't detune.
#include "ring_ble.h"
#include "ring_tests.h"
#include "ring_logic.h"   // ring_text_preview (host-tested)
#include "sl_sleeptimer.h"  // wall-clock ticks for the beacon (board_ms is DWT cycle time: it crawls while the CPU sleeps between BLE events)
#include <stdio.h>
#include <string.h>

static uint32_t s_rx_count;        // pings received
static uint32_t s_tx_count;        // pongs echoed
static uint32_t s_beacon_seq;      // 1 Hz beacon counter (this connection)
static uint32_t s_last_tick;       // sleeptimer tick of the last beacon
static bool     s_beacon_on;
static bool     s_notify_warned;

// Wall-clock uptime in ms (keeps counting in EM2 sleep, unlike board_ms).
static uint32_t test05_uptime_ms(void)
{
  uint32_t freq = sl_sleeptimer_get_timer_frequency();
  if (freq == 0u) { return 0u; }
  return (uint32_t)(((uint64_t)sl_sleeptimer_get_tick_count64() * 1000ull) / freq);
}

void test05_init(void)
{
  RING_TEST_BANNER("TEST 5 - BLE range (pilOt-RING-T5)");
  RING_LOG("[t5] BLE range: 1 Hz uptime beacon + ping (write text -> pong)\r\n");
}

static void test05_reset_link(void)
{
  s_rx_count = 0; s_tx_count = 0; s_beacon_seq = 0;
  s_last_tick = sl_sleeptimer_get_tick_count(); s_beacon_on = false; s_notify_warned = false;
}

void test05_process(void)
{
  ring_ota_process();   // BLE OTA receive/erase/flush (no-op when idle); beacon below still runs
  if (ring_ble_connected && board_stage_current() == RING_STAGE_OK) {
    board_stage(RING_STAGE_CONNECTED);              // green pulse decays back to solid green
  }
  if (!s_beacon_on || !ring_ble_connected) { return; }
  uint32_t tick = sl_sleeptimer_get_tick_count();
  uint32_t freq = sl_sleeptimer_get_timer_frequency();
  if (freq == 0u || (uint32_t)(tick - s_last_tick) < freq) { return; }   // 1 s in sleeptimer ticks
  s_last_tick = tick;
  uint32_t up = test05_uptime_ms();

  // 1 Hz uptime beacon over FFE1 (ASCII so any BLE terminal shows it).
  s_beacon_seq++;
  char msg[80];
  int n = snprintf(msg, sizeof(msg), "t5 up=%lums seq=%lu rx=%lu echoed=%lu",
                   (unsigned long)up, (unsigned long)s_beacon_seq,
                   (unsigned long)s_rx_count, (unsigned long)s_tx_count);
  bool ok = (n > 0) && ring_ble_notify(ring_ble_conn, (const uint8_t *)msg, (uint16_t)n);
  RING_LOG("[t5] up=%lums beacon seq=%lu notify=%s%s\r\n",
           (unsigned long)up, (unsigned long)s_beacon_seq,
           ok ? "ok" : "FAIL",
           ok ? "" : (s_notify_warned ? "" : " - enable notifications (CCC) on FFE1"));
  s_notify_warned = !ok;
}

// Central wrote text: answer with a readable pong (seq stays the same).
static void test05_on_ping(uint8_t conn, const uint8_t *v, uint16_t len)
{
  char txt[128];
  ring_text_preview(v, len, txt, sizeof(txt));
  char hx[40];
  static const char digits[] = "0123456789abcdef";
  uint16_t hn = (len > 16u) ? 16u : len;
  for (uint16_t i = 0; i < hn; i++) {
    hx[i * 2] = digits[v[i] >> 4]; hx[i * 2 + 1] = digits[v[i] & 0x0Fu];
  }
  hx[hn * 2] = 0;
  RING_LOG("[t5] write len=%u hex=%s text=\"%s\"\r\n", len, hx, txt);
  s_rx_count++;
  char reply[140];
  int n = snprintf(reply, sizeof(reply), "pong \"%s\" up=%lums rx=%lu echoed=%lu",
                   txt, (unsigned long)test05_uptime_ms(),
                   (unsigned long)s_rx_count, (unsigned long)s_tx_count);
  if (n > 0 && ring_ble_notify(conn, (const uint8_t *)reply, (uint16_t)n)) {
    s_tx_count++;
    board_stage(RING_STAGE_OK);                   // green pulse per echoed ping
    RING_LOG("[t5] pong rx=%lu echoed=%lu\r\n",
             (unsigned long)s_rx_count, (unsigned long)s_tx_count);
  } else {
    RING_LOG("[t5] ping received but pong notify failed - enable notifications (CCC) on FFE1\r\n");
  }
}

void test05_on_bt_event(sl_bt_msg_t *evt)
{
  uint32_t id = SL_BT_MSG_ID(evt->header);  // BGAPI id is 32-bit (0x000100a0 class<<16); uint16_t truncates and makes every branch dead
  if (id == sl_bt_evt_system_boot_id) {
    ring_ble_on_boot();
    ring_ble_advertise_start("pilOt-RING-T5");
  } else if (id == sl_bt_evt_connection_opened_id) {
    ring_ble_conn = evt->data.evt_connection_opened.connection;
    ring_ble_connected = true;
    test05_reset_link();
    s_beacon_on = true;                             // beacon starts now, 1 Hz
    RING_LOG("[t5] connected conn=%u bonding=0x%02x role=%u (1 Hz uptime beacon ON)\r\n",
             ring_ble_conn, evt->data.evt_connection_opened.bonding,
             evt->data.evt_connection_opened.role);
    board_stage(RING_STAGE_CONNECTED);              // green solid: link up
  } else if (id == sl_bt_evt_connection_closed_id) {
    RING_LOG("[t5] disconnected reason=0x%04x beacons=%lu rx=%lu echoed=%lu\r\n",
             evt->data.evt_connection_closed.reason,
             (unsigned long)s_beacon_seq, (unsigned long)s_rx_count,
             (unsigned long)s_tx_count);
    ring_ble_connected = false; ring_ble_conn = 0xFF; board_rgb_off();
    ring_ble_advertise_start("pilOt-RING-T5");
  } else if (id == sl_bt_evt_sm_bonded_id) {
    RING_LOG("[t5] bonded conn=%u bonding=0x%02x sec_mode=%u\r\n",
             evt->data.evt_sm_bonded.connection, evt->data.evt_sm_bonded.bonding,
             evt->data.evt_sm_bonded.security_mode);
  } else if (id == sl_bt_evt_gatt_server_characteristic_status_id) {
    if (evt->data.evt_gatt_server_characteristic_status.status_flags == sl_bt_gatt_server_client_config) {
      uint16_t ccc = evt->data.evt_gatt_server_characteristic_status.client_config_flags;
      RING_LOG("[t5] ccc conn=%u flags=0x%04x (%s)\r\n",
               evt->data.evt_gatt_server_characteristic_status.connection, ccc,
               (ccc == 1) ? "notify ON" : (ccc == 0) ? "notify OFF - beacon/pong cannot be delivered" : "other");
    }
  } else if (id == sl_bt_evt_gatt_server_attribute_value_id) {
    if (!ring_ota_on_write(evt->data.evt_gatt_server_attribute_value.connection,
                           evt->data.evt_gatt_server_attribute_value.value.data,
                           evt->data.evt_gatt_server_attribute_value.value.len)) {
      test05_on_ping(evt->data.evt_gatt_server_attribute_value.connection,
                     evt->data.evt_gatt_server_attribute_value.value.data,
                     evt->data.evt_gatt_server_attribute_value.value.len);
    }
  } else if (id == sl_bt_evt_gatt_server_user_write_request_id) {
    // FFE1 is type="user": write request (0x12) needs send_user_write_response
    // within 30 s or the central stalls/disconnects; write command (0x52) is
    // dropped by the stack (no Write-Without-Response property); long writes
    // arrive as prepare (acked) + execute.
    uint8_t conn = evt->data.evt_gatt_server_user_write_request.connection;
    uint16_t chr  = evt->data.evt_gatt_server_user_write_request.characteristic;
    uint8_t op    = evt->data.evt_gatt_server_user_write_request.att_opcode;
    const uint8_t *v = evt->data.evt_gatt_server_user_write_request.value.data;
    uint16_t len  = evt->data.evt_gatt_server_user_write_request.value.len;
    if (op == sl_bt_gatt_prepare_write_request) {
      sl_bt_gatt_server_send_user_prepare_write_response(
        conn, chr, 0,
        evt->data.evt_gatt_server_user_write_request.offset, len, v);
    } else if (op == sl_bt_gatt_write_command) {
      if (!ring_ota_on_write(conn, v, len)) { test05_on_ping(conn, v, len); }
    } else {
      sl_bt_gatt_server_send_user_write_response(conn, chr, 0);
      if (op == sl_bt_gatt_write_request
          && !ring_ota_on_write(conn, v, len)) { test05_on_ping(conn, v, len); }
    }
  }
}
