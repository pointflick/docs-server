#pragma once
#include <stdbool.h>
#include <stdint.h>
#include "em_gpio.h"      // emlib GPIO (sl_gpio HAL signatures changed in SiSDK 2026.x; emlib is stable here)
#include "SEGGER_RTT.h"   // RTT component: Studio > Software Components > SEGGER RTT

#ifdef __cplusplus
extern "C" {
#endif

// ---- wiring (single source; canonical nets in ../README.md pin map) ----
// RGB indicator D3 (common cathode, active high), resistors on-board.
#define RING_PIN_LED_R_PORT gpioPortA
#define RING_PIN_LED_R_PIN  3u   // PA03 U7.24 via R14 270R
#define RING_PIN_LED_G_PORT gpioPortA
#define RING_PIN_LED_G_PIN  4u   // PA04 U7.25 via R15 470R
#define RING_PIN_LED_B_PORT gpioPortA
#define RING_PIN_LED_B_PIN  5u   // PA05 U7.26 via R16 430R
// IR emitter D1 via Q1 gate (R6 10k). Timer0 CC0, 40 kHz / 20% duty (see .c).
#define RING_PIN_IR_PORT gpioPortC
#define RING_PIN_IR_PIN  3u      // PC03 U7.4
// Tactile switch SW1 B3U-1100P to GND: pressed = low.
#define RING_PIN_TOUCH_PORT gpioPortC
#define RING_PIN_TOUCH_PIN  2u   // PC02 U7.3 /TOUCH_INT
// Charger open-drain status, R4 10k to 3V on-board: low = charging.
#define RING_PIN_CHG_PORT gpioPortB
#define RING_PIN_CHG_PIN  1u     // PB01 U7.19 /CHG_STAT
// Analog inputs (IADC, see ring_board.c): PB00 divider, PD00 NTC node.
#define RING_PIN_VBAT_PORT gpioPortB
#define RING_PIN_VBAT_PIN  0u    // PB00 U7.20: R1 1.5M / R2 1M => pin = Vcell * 0.4
#define RING_PIN_TS_PORT gpioPortD
#define RING_PIN_TS_PIN  0u      // PD00 U7.40: U1.TS node, input ONLY (never drive)

// ---- logging: RTT over SWD via the DBG1015A; there is no UART on the ring ----
#define RING_LOG(...) SEGGER_RTT_printf(0, __VA_ARGS__)

// ---- board services (implemented in ring_board.c) ----
void     board_init(void);                       // GPIOs, TIMER1 RGB PWM, TIMER0 idle-off
uint32_t board_ms(void);                         // monotonic ms (uint32 wrap is fine)
void     board_rgb_set(uint8_t r, uint8_t g, uint8_t b);  // 0..255 per channel
void     board_rgb_off(void);
void     board_rgb_tick(void);                   // call every loop iteration (SW PWM, ~1 kHz)

// Stage signalling: pattern overrides board_rgb_set until board_rgb_set is
// called again or the stage is set to OFF. Language used by every test:
//   BOOT purple blink (booting) · OK green pulse (healthy/alive)
//   ERROR red blink (fault) · ADVERTISING blue blink (BLE awaiting central)
//   CONNECTED green solid (BLE link up) · BUSY amber blink (working)
typedef enum {
  RING_STAGE_OFF = 0,
  RING_STAGE_BOOT,
  RING_STAGE_OK,
  RING_STAGE_ERROR,
  RING_STAGE_ADVERTISING,
  RING_STAGE_CONNECTED,
  RING_STAGE_BUSY,
} ring_stage_t;
void         board_stage(ring_stage_t stage);
ring_stage_t board_stage_current(void);
bool     board_touch_pressed(void);              // raw debounced-agnostic level (active low)
bool     board_charging(void);                   // true while /CHG_STAT is low
uint32_t board_vbat_mv(void);                    // cell mV reconstructed from divider (x2.5)
uint32_t board_ts_mv(void);                      // raw mV at PD00 (charger bias node)
float    board_ts_celsius(uint32_t ts_mv);       // rough NTC estimate, NAN if implausible
void     board_adc_init(void);                   // IADC single-shot setup (also called by board_init)

// IR: 40 kHz carrier gate. ir_on=carrier runs (20% duty into Q1), ir_on=false=dark.
void     board_ir_carrier(bool on);
// Blocking pulse-distance send used by test 3 (small, test-only blocking is OK).
void     board_ir_send_pulse_distance(uint32_t payload_lsb_first);

#ifdef __cplusplus
}
#endif
