// Test 8 — BLE OTA (firmware rewrite over Bluetooth).
// Advertises "pilOt-RING-T8" (FFE0/FFE1). Any other text write echoes back
// "OK <text>" like test 4; OTA protocol frames (see ring_ble.h) are handled
// by the shared ring_ota layer: the PC uploader (scripts\ble_ota.py) sends
// OTA BEGIN/DATA/END, the image lands in the staging slot, and on END the
// stager (stager/stager.c, 0x08000000) installs it into the app slot at the
// next reset. This test is the bring-up vehicle for that path; tests 4/5 run
// the same receiver, so a device on test 4 or 5 accepts updates too.
#include "ring_ble.h"
#include "ring_tests.h"
#include "ring_logic.h"   // ring_text_preview (host-tested)
#include <string.h>

static uint8_t s_last[64];
static uint16_t s_last_len;
static uint32_t s_blink_until_ms;

void test08_init(void)
{
  RING_TEST_BANNER("TEST 8 - BLE OTA (pilOt-RING-T8)");
  RING_LOG("[t8] OTA receiver (OTA HELLO / BEGIN <size> <crc> / DATA / END)\r\n");
}

void test08_process(void)
{
  ring_ota_process();
  if (ring_ota_busy()) {
    board_stage(RING_STAGE_BUSY);          // amber while erase/program runs
    return;
  }
  if ((int32_t)(s_blink_until_ms - board_ms()) <= 0) {
    if (ring_ble_connected) { board_stage(RING_STAGE_CONNECTED); }
    else if (board_stage_current() == RING_STAGE_OFF) { board_rgb_off(); }
  }
}

static void test08_echo(uint8_t conn, const uint8_t *v, uint16_t len)
{
  char txt[128];
  ring_text_preview(v, len, txt, sizeof(txt));
  if (len > sizeof(s_last)) { len = sizeof(s_last); }
  memcpy(s_last, v, len); s_last_len = len;
  uint8_t reply[67];
  memcpy(reply, "OK ", 3);
  uint16_t n = (uint16_t)(len + 3u);
  if (n > sizeof(reply)) { n = sizeof(reply); }
  memcpy(reply + 3, v, (n > 3u) ? n - 3u : 0u);
  bool ok = ring_ble_notify(conn, reply, n);
  RING_LOG("[t8] write text=\"%s\" echo=%s\r\n", txt, ok ? "ok" : "FAIL (CCC?)");
  if (ok) { s_blink_until_ms = board_ms() + 150u; board_rgb_set(0, 255, 0); }
}

void test08_on_bt_event(sl_bt_msg_t *evt)
{
  uint32_t id = SL_BT_MSG_ID(evt->header);  // BGAPI id is 32-bit (0x000100a0 class<<16); uint16_t truncates and makes every branch dead
  if (id == sl_bt_evt_system_boot_id) {
    ring_ble_on_boot();
    ring_ble_advertise_start("pilOt-RING-T8");
  } else if (id == sl_bt_evt_connection_opened_id) {
    ring_ble_conn = evt->data.evt_connection_opened.connection;
    ring_ble_connected = true;
    RING_LOG("[t8] connected conn=%u bonding=0x%02x\r\n", ring_ble_conn,
             evt->data.evt_connection_opened.bonding);
    board_stage(RING_STAGE_CONNECTED);
  } else if (id == sl_bt_evt_connection_closed_id) {
    RING_LOG("[t8] disconnected reason=0x%04x\r\n",
             evt->data.evt_connection_closed.reason);
    ring_ble_connected = false; ring_ble_conn = 0xFF; board_rgb_off();
    ring_ble_advertise_start("pilOt-RING-T8");
  } else if (id == sl_bt_evt_gatt_server_characteristic_status_id) {
    if (evt->data.evt_gatt_server_characteristic_status.status_flags == sl_bt_gatt_server_client_config) {
      uint16_t ccc = evt->data.evt_gatt_server_characteristic_status.client_config_flags;
      RING_LOG("[t8] ccc conn=%u flags=0x%04x (%s)\r\n",
               evt->data.evt_gatt_server_characteristic_status.connection, ccc,
               (ccc == 1) ? "notify ON" : (ccc == 0) ? "notify OFF - replies cannot be delivered" : "other");
    }
  } else if (id == sl_bt_evt_gatt_server_attribute_value_id) {
    if (!ring_ota_on_write(evt->data.evt_gatt_server_attribute_value.connection,
                           evt->data.evt_gatt_server_attribute_value.value.data,
                           evt->data.evt_gatt_server_attribute_value.value.len)) {
      test08_echo(evt->data.evt_gatt_server_attribute_value.connection,
                  evt->data.evt_gatt_server_attribute_value.value.data,
                  evt->data.evt_gatt_server_attribute_value.value.len);
    }
  } else if (id == sl_bt_evt_gatt_server_user_write_request_id) {
    // type="user": answer write requests FIRST (within 30 s), then OTA/echo.
    uint8_t conn = evt->data.evt_gatt_server_user_write_request.connection;
    uint16_t chr  = evt->data.evt_gatt_server_user_write_request.characteristic;
    uint8_t op    = evt->data.evt_gatt_server_user_write_request.att_opcode;
    const uint8_t *v = evt->data.evt_gatt_server_user_write_request.value.data;
    uint16_t len  = evt->data.evt_gatt_server_user_write_request.value.len;
    if (op == sl_bt_gatt_prepare_write_request) {
      sl_bt_gatt_server_send_user_prepare_write_response(
        conn, chr, 0,
        evt->data.evt_gatt_server_user_write_request.offset, len, v);
      return;
    }
    if (op == sl_bt_gatt_write_request) {
      sl_bt_gatt_server_send_user_write_response(conn, chr, 0);
    }
    if (!ring_ota_on_write(conn, v, len)) { test08_echo(conn, v, len); }
  } else if (id == sl_bt_evt_gatt_server_user_read_request_id) {
    uint16_t sent = 0;
    sl_bt_gatt_server_send_user_read_response(
      evt->data.evt_gatt_server_user_read_request.connection,
      evt->data.evt_gatt_server_user_read_request.characteristic,
      0, s_last_len, s_last, &sent);
  }
}
