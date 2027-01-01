// Ring board layer for pcba/ring (EFR32BG27C140F768IM40-B, U7).
// Pin facts: ../README.md "Board pin map" (canonical nets from ring.kicad_sch).
// Deliberately test-grade: blocking IR, software-PWM RGB, polled IADC.
// Production firmware replaces these with TIMER/PRs-driven versions.
#include "ring_board.h"
#include "ring_logic.h"   // ring_vbat_mv_from_pin / ring_ts_celsius (host-tested)
#include <math.h>
#include "em_core.h"      // CORE_DECLARE_IRQ_STATE / ENTER_CRITICAL
#include "em_cmu.h"
#include "em_iadc.h"
#include "core_cm33.h"    // DWT / CoreDebug (CMSIS)

// ---------- timebase: DWT cycle counter (core clock) ----------
static uint32_t s_core_hz;
static inline uint32_t dwt_cycles(void) { return DWT->CYCCNT; }
static inline void delay_cycles(uint32_t n)
{
  uint32_t start = dwt_cycles();
  while ((uint32_t)(dwt_cycles() - start) < n) { }
}
static inline void delay_us(uint32_t us) { delay_cycles(us * (s_core_hz / 1000000u)); }
static inline void delay_500us(void)   { delay_cycles(500u * (s_core_hz / 1000000u)); }

uint32_t board_ms(void)
{
  return dwt_cycles() / (s_core_hz / 1000u);
}

// ---------- RGB: software PWM at ~1 kHz, driven by board_rgb_tick() ----------
static uint8_t s_rgb[3];
static ring_stage_t s_stage = RING_STAGE_OFF;
void board_stage(ring_stage_t stage)      { s_stage = stage; }
ring_stage_t board_stage_current(void)    { return s_stage; }
static void rgb_pin(GPIO_Port_TypeDef p, uint8_t pin, bool on)
{
  if (on) { GPIO_PinOutSet(p, pin); } else { GPIO_PinOutClear(p, pin); }
}
void board_rgb_set(uint8_t r, uint8_t g, uint8_t b)
{
  s_stage = RING_STAGE_OFF;               // explicit colour wins over stage pattern
  s_rgb[0] = r; s_rgb[1] = g; s_rgb[2] = b;
}
void board_rgb_off(void) { board_rgb_set(0, 0, 0); rgb_pin(RING_PIN_LED_R_PORT, RING_PIN_LED_R_PIN, false);
                           rgb_pin(RING_PIN_LED_G_PORT, RING_PIN_LED_G_PIN, false);
                           rgb_pin(RING_PIN_LED_B_PORT, RING_PIN_LED_B_PIN, false); }
void board_rgb_tick(void)
{
  // 1 ms window from the cycle counter; duty = phase < value.
  static uint32_t s_period;
  if (s_period == 0) { s_period = s_core_hz / 1000u; }
  uint32_t phase = dwt_cycles() % s_period;                 // 0..period-1

  uint8_t er = s_rgb[0], eg = s_rgb[1], eb = s_rgb[2];
  if (s_stage != RING_STAGE_OFF) {                          // stage pattern overrides colour
    uint32_t t = board_ms();
    er = eg = eb = 0;
    switch (s_stage) {
      case RING_STAGE_BOOT:        if ((t % 500u) < 250u) { er = 128; eb = 255; } break;  // purple 2 Hz
      case RING_STAGE_OK:          if ((t % 1000u) < 120u) { eg = 255; } break;           // green pulse 1 Hz
      case RING_STAGE_ERROR:       if ((t % 250u) < 125u) { er = 255; } break;          // red blink 4 Hz
      case RING_STAGE_ADVERTISING: if ((t % 1000u) < 250u) { eb = 255; } break;         // blue blink 1 Hz
      case RING_STAGE_CONNECTED:   eg = 180; break;                                      // green solid
      case RING_STAGE_BUSY:        if ((t % 500u) < 250u) { er = 255; eg = 140; } break;  // amber 2 Hz
      default: break;
    }
  }
  // Scale 0..255 onto the same window (values are small; ~1 kHz avoids visible flicker).
  rgb_pin(RING_PIN_LED_R_PORT, RING_PIN_LED_R_PIN, (phase * 255u / s_period) < er);
  rgb_pin(RING_PIN_LED_G_PORT, RING_PIN_LED_G_PIN, (phase * 255u / s_period) < eg);
  rgb_pin(RING_PIN_LED_B_PORT, RING_PIN_LED_B_PIN, (phase * 255u / s_period) < eb);
}

// ---------- GPIO inputs ----------
bool board_touch_pressed(void)   // SW1 to GND: pressed reads low
{
  return GPIO_PinInGet(RING_PIN_TOUCH_PORT, RING_PIN_TOUCH_PIN) == 0;
}
bool board_charging(void)        // /CHG_STAT open-drain, R4 pull-up: low = charging
{
  return GPIO_PinInGet(RING_PIN_CHG_PORT, RING_PIN_CHG_PIN) == 0;
}

// ---------- IADC: single-shot reads of PB00 (vbat) and PD00 (NTC node) ----------
#define RING_IADC_REF_MV 1800u   // Vddx (AVDD/1.8V domain) is the 1.8V-limited reference
static uint32_t iadc_read_mv(GPIO_Port_TypeDef port, uint8_t pin)
{
  // SiSDK 2026.x IADC single-input mux is a combined port+pin enum (em_iadc.h).
  IADC_SingleInput_t input = IADC_SINGLEINPUT_DEFAULT;
  input.negInput = iadcNegInputGnd;
  input.configId = 0;
  input.compare  = false;
  if (port == gpioPortB && pin == 0)      { input.posInput = iadcPosInputPortBPin0; }  // PB00 /VBAT_SENSE
  else if (port == gpioPortD && pin == 0) { input.posInput = iadcPosInputPortDPin0; }  // PD00 /TS_NTC
  else { input.posInput = iadcPosInputGnd; }
  IADC_InitSingle_t single = IADC_INITSINGLE_DEFAULT;
  single.triggerSelect = iadcTriggerSelImmediate;
  single.triggerAction = iadcTriggerActionOnce;
  single.start = false;
  IADC_initSingle(IADC0, &single, &input);
  IADC_command(IADC0, iadcCmdStartSingle);
  while ((IADC0->STATUS & IADC_STATUS_SINGLEFIFODV) == 0) { }
  uint32_t raw = (uint32_t)IADC_readSingleData(IADC0) & 0xFFFu;
  return raw * RING_IADC_REF_MV / 0xFFFu;
}
void board_adc_init(void)
{
  CMU_ClockEnable(cmuClock_IADC0, true);
  IADC_Init_t init = IADC_INIT_DEFAULT;
  init.warmup = iadcWarmupNormal;
  IADC_AllConfigs_t cfg = IADC_ALLCONFIGS_DEFAULT;
  cfg.configs[0].reference = iadcCfgReferenceVddx;  // 1.8V domain; pin max is 1.8V here
  cfg.configs[0].vRef = RING_IADC_REF_MV;           // nominal; calibrate vs DMM in test 2
  cfg.configs[0].analogGain = iadcCfgAnalogGain1x;
  IADC_init(IADC0, &init, &cfg);   // SiSDK 2026.x: init leaves IADC enabled (no IADC_enable)
}
uint32_t board_vbat_mv(void)
{
  // Divider R1 1.5M / R2 1M: Vcell = Vpin * (1.5+1.0)/1.0 = 2.5x (4.2V -> 1.68V at pin).
  return ring_vbat_mv_from_pin(iadc_read_mv(RING_PIN_VBAT_PORT, RING_PIN_VBAT_PIN));
}
uint32_t board_ts_mv(void)
{
  return iadc_read_mv(RING_PIN_TS_PORT, RING_PIN_TS_PIN);
}
float board_ts_celsius(uint32_t ts_mv)
{
  return ring_ts_celsius(ts_mv);   // TH1 model + bias caveat documented in ring_logic.h
}

// ---------- IR: bit-banged 40 kHz carrier into Q1 (test-grade, blocking) ----------
// Carrier: 25 us period, 20% on (5 us). Marks are 500 us = 20 carrier cycles.
// A production build must use TIMER0 PWM on PC03; the envelope timing here is
// identical, only the carrier generation differs (pcb-v2 S"IR transmitter").
static void ir_mark_500us(void)
{
  uint32_t period = s_core_hz / 40000u;
  uint32_t on     = period / 5u;                  // 20% duty
  for (uint32_t i = 0; i < 20u; i++) {
    GPIO_PinOutSet(RING_PIN_IR_PORT, RING_PIN_IR_PIN);
    delay_cycles(on);
    GPIO_PinOutClear(RING_PIN_IR_PORT, RING_PIN_IR_PIN);
    delay_cycles(period - on);
  }
}
static void ir_space_us(uint32_t us)
{
  GPIO_PinOutClear(RING_PIN_IR_PORT, RING_PIN_IR_PIN);
  delay_us(us);
}
void board_ir_carrier(bool on)
{
  // Kept for symmetry with a future TIMER implementation; bit-bang send
  // below gates per-mark instead. Idle must always be dark between frames.
  if (!on) { GPIO_PinOutClear(RING_PIN_IR_PORT, RING_PIN_IR_PIN); }
}
void board_ir_send_pulse_distance(uint32_t payload_lsb_first)
{
  CORE_DECLARE_IRQ_STATE; CORE_ENTER_CRITICAL();
  ir_mark_500us(); ir_space_us(2000);             // start: 0.5 ms mark + 2 ms space
  for (int bit = 0; bit < 32; bit++) {            // LSB first, fixed convention both ends
    ir_mark_500us();
    ir_space_us((payload_lsb_first >> bit) & 1u ? 1000u : 500u);
  }
  ir_mark_500us();                                // end mark
  GPIO_PinOutClear(RING_PIN_IR_PORT, RING_PIN_IR_PIN);
  CORE_EXIT_CRITICAL();
}

// ---------- init ----------
void board_init(void)
{
  s_core_hz = CMU_ClockFreqGet(cmuClock_CORE);
  if (s_core_hz == 0) { s_core_hz = 39000000u; }  // HFXO 38.4MHz class fallback
  CORE_DECLARE_IRQ_STATE; CORE_ENTER_CRITICAL();
  DWT->CTRL |= CoreDebug_DEMCR_TRCENA_Msk;
  DWT->CYCCNT = 0;
  DWT->CTRL |= DWT_CTRL_CYCCNTENA_Msk;
  CORE_EXIT_CRITICAL();

  // RGB channels: push-pull out, dark at reset (input before this kept LED off).
  GPIO_PinModeSet(RING_PIN_LED_R_PORT, RING_PIN_LED_R_PIN, gpioModePushPull, 0);
  GPIO_PinModeSet(RING_PIN_LED_G_PORT, RING_PIN_LED_G_PIN, gpioModePushPull, 0);
  GPIO_PinModeSet(RING_PIN_LED_B_PORT, RING_PIN_LED_B_PIN, gpioModePushPull, 0);
  board_rgb_off();

  // IR gate: push-pull out, idle low (Q1 off, D1 dark).
  GPIO_PinModeSet(RING_PIN_IR_PORT, RING_PIN_IR_PIN, gpioModePushPull, 0);

  // Touch: input with internal pull-up (SW1 pulls to GND when pressed).
  GPIO_PinModeSet(RING_PIN_TOUCH_PORT, RING_PIN_TOUCH_PIN, gpioModeInputPull, 0);
  // CHG_STAT: input, NO pull (R4 10k to 3V is fitted on-board, pcb-v2 S6).
  GPIO_PinModeSet(RING_PIN_CHG_PORT, RING_PIN_CHG_PIN, gpioModeInput, 0);
  // PB00 / PD00 stay analog inputs: IADC_initSingle owns the mux; never drive PD00.
  board_adc_init();

  RING_LOG("[board] init ok core=%lu Hz\r\n", (unsigned long)s_core_hz);
}
