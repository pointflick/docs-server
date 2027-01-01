#pragma once
#include <stdbool.h>
#include <stdint.h>
#include "ring_board.h"
#include "sl_bt_api.h"

// Shared BLE plumbing for tests 4 / 5 / 7 / 8. All flash separately, so they
// may all use the same GATT layout: service FFE0, characteristic FFE1
// (Studio GATT configurator, attributes named exactly "ffe1" so the generated
// gatt_db.h provides gattdb_ffe1 — see README Setup step 4).
void ring_ble_advertise_start(const char *device_name);  // flags + name + 0xFFE0 in adv data
bool ring_ble_notify(uint8_t conn, const uint8_t *data, uint16_t len); // false = not connected/busy
void ring_ble_on_boot(void);  // call on sl_bt_evt_system_boot: bondable on, then advertise

extern uint8_t ring_ble_conn;       // invalid (>0xFF sentinel handled by caller checks below)
extern bool    ring_ble_connected;

// ---- BLE OTA (firmware over Bluetooth) --------------------------------------
// Layout: stager at 0x08000000, meta page at RING_OTA_META_ADDR, active app
// at RING_OTA_APP_ADDR, staging slot at RING_OTA_STAGE_ADDR; NVM3 untouched
// at the top of flash by the linker (see ring_logic.h for the constants and
// stager/stager.c for the installer). Protocol over FFE1 (write + notify):
//   text: OTA HELLO | OTA BEGIN <size> <crc32-8hex> | OTA END | OTA ABORT | OTA STATUS
//   bin : 'D' <offset u32le> <len u8> <payload...>
// Replies are UTF-8 text notifications ("OK ..."/"ERR ..."). Callers answer
// the ATT write first (send_user_write_response), then hand the payload to
// ring_ota_on_write(); ring_ota_process() must run each main-loop iteration.
void    ring_ota_init(void);
bool    ring_ota_on_write(uint8_t conn, const uint8_t *data, uint16_t len); // true = consumed
void    ring_ota_process(void);
bool    ring_ota_busy(void);
