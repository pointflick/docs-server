// Test 4 — Bluetooth radio + pairing + talkback (echo).
// Advertises "pilOt-RING-T4" (FFE0/FFE1). Any central paired (Just Works,
// bonding on) can write FFE1; the ring notifies the same bytes back
// prefixed "OK " and blinks green. Read of FFE1 returns the last payload.
// Bench tool: nRF Connect (phone/desktop) or gesture-visualiser BLE scan.
// RTT debug lines (what the central actually did):
//   [t4] ccc ...              central enabled/disabled notifications on FFE1
//   [t4] user-write op=...    write attempt (0x12 request, 0x52 cmd, 0x16/0x18 long)
//   [t4] echo #N len=.. hex=  notification sent back
//   [t4] write ... notify failed = written but CCC not subscribed (enable notifications!)
#include "ring_ble.h"
#include "ring_tests.h"
#include "ring_logic.h"   // ring_text_preview (host-tested)
#include <string.h>

static uint8_t s_last[64];
static uint16_t s_last_len;
static uint8_t s_asm[64];          // reassembly buffer for long (prepare+execute) writes
static uint16_t s_asm_len;
static uint32_t s_echo_count;
static uint32_t s_blink_until_ms;

void test04_init(void)
{
  RING_TEST_BANNER("TEST 4 - BLE echo (pilOt-RING-T4)");
  RING_LOG("[t4] BLE echo test\r\n");
}

void test04_process(void)
{
  ring_ota_process();   // BLE OTA receive/erase/flush state machine (no-op when idle)
  // Echo blink (rgb_set) expires back to the CONNECTED stage while linked.
  if ((int32_t)(s_blink_until_ms - board_ms()) <= 0) {
    if (ring_ble_connected) { board_stage(RING_STAGE_CONNECTED); }
    else if (board_stage_current() == RING_STAGE_OFF) { board_rgb_off(); }
  }
}

// Echo a completed write: remember it for reads, notify "OK " + bytes.
// Logs the payload as UTF-8 text (valid UTF-8 bytes pass through; control
// bytes escaped \xNN) plus hex, e.g.:
//   [t4] write len=3 hex=68693f text="hi?"
static void test04_on_write(uint8_t conn, const uint8_t *v, uint16_t len)
{
  char txt[128];
  ring_text_preview(v, len, txt, sizeof(txt));
  char hx[40];  // first 16 bytes shown
  static const char digits[] = "0123456789abcdef";
  uint16_t hn = (len > 16u) ? 16u : len;
  for (uint16_t i = 0; i < hn; i++) {
    hx[i * 2] = digits[v[i] >> 4]; hx[i * 2 + 1] = digits[v[i] & 0x0Fu];
  }
  hx[hn * 2] = 0;
  RING_LOG("[t4] write len=%u hex=%s%s text=\"%s\"\r\n", len, hx, len > 16u ? ".." : "", txt);
  if (len > sizeof(s_last)) { len = sizeof(s_last); }
  memcpy(s_last, v, len); s_last_len = len;
  uint8_t reply[67];
  memcpy(reply, "OK ", 3);
  uint16_t n = (uint16_t)(len + 3u);
  if (n > sizeof(reply)) { n = sizeof(reply); }
  memcpy(reply + 3, v, (n > 3u) ? n - 3u : 0u);
  if (ring_ble_notify(conn, reply, n)) {
    s_echo_count++;
    s_blink_until_ms = board_ms() + 150u; board_rgb_set(0, 255, 0);
    RING_LOG("[t4] echo #%lu len=%u text=\"%s\"\r\n", (unsigned long)s_echo_count, len, txt);
  } else {
    RING_LOG("[t4] write text=\"%s\" but notify failed - enable notifications (CCC) on FFE1\r\n", txt);
  }
}

void test04_on_bt_event(sl_bt_msg_t *evt)
{
  uint32_t id = SL_BT_MSG_ID(evt->header);  // BGAPI id is 32-bit (0x000100a0 class<<16); uint16_t truncates and makes every branch dead
  if (id == sl_bt_evt_system_boot_id) {
    ring_ble_on_boot();
    ring_ble_advertise_start("pilOt-RING-T4");
  } else if (id == sl_bt_evt_connection_opened_id) {
    ring_ble_conn = evt->data.evt_connection_opened.connection;
    ring_ble_connected = true;
    s_asm_len = 0;
    RING_LOG("[t4] connected conn=%u bonding=0x%02x role=%u\r\n", ring_ble_conn,
             evt->data.evt_connection_opened.bonding,
             evt->data.evt_connection_opened.role);
    board_stage(RING_STAGE_CONNECTED);   // green solid: link up
  } else if (id == sl_bt_evt_connection_closed_id) {
    RING_LOG("[t4] disconnected reason=0x%04x echoes=%lu\r\n",
             evt->data.evt_connection_closed.reason, (unsigned long)s_echo_count);
    ring_ble_connected = false; ring_ble_conn = 0xFF; s_asm_len = 0; board_rgb_off();
    ring_ble_advertise_start("pilOt-RING-T4");      // re-advertise for the next pairing
  } else if (id == sl_bt_evt_sm_bonded_id) {
    RING_LOG("[t4] bonded conn=%u bonding=0x%02x sec_mode=%u\r\n", evt->data.evt_sm_bonded.connection,
             evt->data.evt_sm_bonded.bonding, evt->data.evt_sm_bonded.security_mode);
  } else if (id == sl_bt_evt_gatt_server_characteristic_status_id) {
    // CCC descriptor change: client_config 1 = notifications on, 2 = indications, 0 = off.
    if (evt->data.evt_gatt_server_characteristic_status.status_flags == sl_bt_gatt_server_client_config) {
      uint16_t ccc = evt->data.evt_gatt_server_characteristic_status.client_config_flags;
      RING_LOG("[t4] ccc conn=%u chr=%u flags=0x%04x (%s)\r\n",
               evt->data.evt_gatt_server_characteristic_status.connection,
               evt->data.evt_gatt_server_characteristic_status.characteristic,
               ccc,
               (ccc == 1) ? "notify ON" : (ccc == 0) ? "notify OFF - echo cannot be delivered"
                                                      : "other");
    }
  } else if (id == sl_bt_evt_gatt_server_attribute_value_id) {
    // Non-"user" write path (only if btconf changes FFE1 away from type="user").
    if (!ring_ota_on_write(evt->data.evt_gatt_server_attribute_value.connection,
                           evt->data.evt_gatt_server_attribute_value.value.data,
                           evt->data.evt_gatt_server_attribute_value.value.len)) {
      test04_on_write(evt->data.evt_gatt_server_attribute_value.connection,
                      evt->data.evt_gatt_server_attribute_value.value.data,
                      evt->data.evt_gatt_server_attribute_value.value.len);
    }
  } else if (id == sl_bt_evt_gatt_server_user_write_request_id) {
    // FFE1 is type="user": writes arrive here.
    //   write request  (0x12): must send_user_write_response, then echo
    //   write command  (0x52): no response needed - echo directly
    //   prepare/execute      : long write; accumulate prepare rounds, ack each,
    //                          respond+echo on execute. Unanswered -> central
    //                          stalls and disconnects (previously: write then
    //                          immediate disconnect).
    uint8_t conn = evt->data.evt_gatt_server_user_write_request.connection;
    uint16_t chr  = evt->data.evt_gatt_server_user_write_request.characteristic;
    uint8_t op    = evt->data.evt_gatt_server_user_write_request.att_opcode;
    uint16_t off  = evt->data.evt_gatt_server_user_write_request.offset;
    const uint8_t *v = evt->data.evt_gatt_server_user_write_request.value.data;
    uint16_t len  = evt->data.evt_gatt_server_user_write_request.value.len;
    RING_LOG("[t4] user-write op=0x%02x off=%u len=%u\r\n", op, off, len);
    if (op == sl_bt_gatt_prepare_write_request) {
      if ((uint32_t)off + len <= sizeof(s_asm)) {
        memcpy(s_asm + off, v, len);
        s_asm_len = (uint16_t)(off + len);
      }
      sl_status_t sc = sl_bt_gatt_server_send_user_prepare_write_response(
                         conn, chr, 0, off, len, v);
      RING_LOG("[t4] prepare ack sc=0x%lx\r\n", (unsigned long)sc);
    } else if (op == sl_bt_gatt_execute_write_request) {
      sl_status_t sc = sl_bt_gatt_server_send_user_write_response(conn, chr, 0);
      RING_LOG("[t4] execute ack sc=0x%lx\r\n", (unsigned long)sc);
      uint16_t n = s_asm_len; s_asm_len = 0;
      if (!ring_ota_on_write(conn, s_asm, n)) { test04_on_write(conn, s_asm, n); }
    } else if (op == sl_bt_gatt_write_command) {
      if (!ring_ota_on_write(conn, v, len)) { test04_on_write(conn, v, len); }
    } else if (op == sl_bt_gatt_write_request) {
      sl_status_t sc = sl_bt_gatt_server_send_user_write_response(conn, chr, 0);
      if (sc != SL_STATUS_OK) { RING_LOG("[t4] write resp sc=0x%lx\r\n", (unsigned long)sc); }
      if (!ring_ota_on_write(conn, v, len)) { test04_on_write(conn, v, len); }
    } else {
      RING_LOG("[t4] unhandled write op=0x%02x (acked)\r\n", op);
      sl_bt_gatt_server_send_user_write_response(conn, chr, 0);
    }
  } else if (id == sl_bt_evt_gatt_server_user_read_request_id) {
    uint16_t sent = 0;
    sl_bt_gatt_server_send_user_read_response(
      evt->data.evt_gatt_server_user_read_request.connection,
      evt->data.evt_gatt_server_user_read_request.characteristic,
      0 /* att_errorcode: success */, s_last_len, s_last, &sent);
    RING_LOG("[t4] read len=%u\r\n", s_last_len);
  }
}
