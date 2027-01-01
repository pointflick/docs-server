// Test 7 — BMI270 (U5) over BLE, same wire contract as code/test BMI270.
// Advertises "pilOt-BMI270-ring" (name contains BMI270 -> gesture-visualiser
// -ble-bmi270 finds it with no flag changes), service FFE0 / char FFE1,
// one six-dof JSON notification per sample at 50 Hz:
//   {"seq":N,"t":ms,"acc":[g],"gyro":[dps],"gravity":[..],"quat":[w,x,y,z],"temp":C}
// Sensor: I2C0 SDA=PC06 SCL=PC07 (R8/R9 4.7k pull-ups on-board), addr 0x68
// (SDO=GND, CSB tied to 3V). Accel +/-4g @50Hz LP, gyro +/-2000dps @50Hz LP:
// mirrors the ESP32 sibling (8192 LSB/g, 16.384 LSB/dps, temp 23+raw/512).
// Bosch driver: staged by scripts/stage-bmi270.ps1 from
// ../test BMI270/components/bmi270 (bmi2.c/bmi270.c + headers, BSD-3).
// bmi270_init() uploads the Bosch config blob — required after every reset.
#include "ring_ble.h"
#include "ring_tests.h"
#include "bmi270.h"
#include "bmi2.h"
#include "madgwick.h"
#include "sl_i2cspm.h"
#include "sl_i2cspm_instances.h"   // generated: sl_i2cspm_init_instances()
#include <string.h>
#include <stdio.h>

#define BMI270_I2C_ADDR 0x68u

// ---- Bosch bmi2 bus callbacks over I2CSPM (I2C0 on PC06/PC07) ----
static int8_t bmi_read(uint8_t reg, uint8_t *data, uint32_t len, void *dev_ptr)
{
  (void)dev_ptr;
  uint8_t cmd = reg;
  I2C_TransferSeq_TypeDef seq = {
    .addr  = (uint16_t)(BMI270_I2C_ADDR << 1),
    .flags = I2C_FLAG_WRITE_READ,
  };
  seq.buf[0].data = &cmd;  seq.buf[0].len  = 1;
  seq.buf[1].data = data;  seq.buf[1].len  = (uint32_t)len;
  return (I2CSPM_Transfer(I2C0, &seq) == i2cTransferDone) ? BMI2_OK : BMI2_E_COM_FAIL;
}
static int8_t bmi_write(uint8_t reg, const uint8_t *data, uint32_t len, void *dev_ptr)
{
  (void)dev_ptr;
  uint8_t buf[40];                       // bmi270_init writes config in chunks <= this staged size
  if (len + 1u > sizeof(buf)) { return BMI2_E_COM_FAIL; }
  buf[0] = reg; memcpy(buf + 1, data, len);
  I2C_TransferSeq_TypeDef seq = {
    .addr  = (uint16_t)(BMI270_I2C_ADDR << 1),
    .flags = I2C_FLAG_WRITE,
  };
  seq.buf[0].data = buf; seq.buf[0].len = len + 1u;
  return (I2CSPM_Transfer(I2C0, &seq) == i2cTransferDone) ? BMI2_OK : BMI2_E_COM_FAIL;
}
static void bmi_delay_us(uint32_t us, void *dev_ptr)
{
  (void)dev_ptr;
  // Busy-wait on DWT via board_ms granularity is too coarse for us delays;
  // spin on the cycle counter through a short board-visible delay:
  // (board layer exposes no cycle delay, so chunk to 1 ms steps + spin)
  uint32_t cycles_per_us = 39u;          // ~38.4 MHz core class; conservative
  volatile uint32_t n = us * cycles_per_us;
  while (n--) { }
}

static struct bmi2_dev s_bmi;
static bool     s_bmi_ok;
static uint32_t s_seq;
static uint32_t s_last_sample_ms;
static uint32_t s_last_log_ms;

static void bmi_setup(void)
{
  // I2C instance "bmi270" (slcp i2cspm instance): I2C0, SDA PC06 / SCL PC07.
  // Pins/peripheral come from config/sl_i2cspm_bmi270_config.h (pin-tool
  // section patched at build time — scripts/build-flash.ps1 re-applies it
  // after each slc generate). Transfers below use the legacy I2CSPM_Transfer
  // on I2C0, which the SiSDK 2026.12 driver still provides.
  sl_i2cspm_init_instances();

  // Mirror the ESP32 sibling's dev setup (code/test BMI270/main/main.c):
  // address is baked into our callbacks, intf_ptr unused.
  memset(&s_bmi, 0, sizeof(s_bmi));
  s_bmi.intf       = BMI2_I2C_INTF;
  s_bmi.intf_ptr   = NULL;
  s_bmi.read       = bmi_read;
  s_bmi.write      = bmi_write;
  s_bmi.delay_us   = bmi_delay_us;
  s_bmi.read_write_len = 32;

  uint8_t chip_id = 0;
  int8_t rslt = bmi2_get_regs(BMI2_CHIP_ID_ADDR, &chip_id, 1, &s_bmi);
  RING_LOG("[t7] bmi270 probe chip_id=0x%02x rslt=%d (expect 0x24)\r\n", chip_id, rslt);
  if (rslt != BMI2_OK) { RING_LOG("[t7] ERR no I2C ack at 0x68 — check U5 solder (unbacked LGA)\r\n"); return; }

  rslt = bmi270_init(&s_bmi);               // uploads Bosch config blob
  if (rslt != BMI2_OK) { RING_LOG("[t7] ERR bmi270_init rslt=%d\r\n", rslt); return; }

  struct bmi2_sens_config cfg[2];
  memset(cfg, 0, sizeof(cfg));
  cfg[0].type = BMI2_ACCEL;
  cfg[0].cfg.acc.odr          = BMI2_ACC_ODR_50HZ;
  cfg[0].cfg.acc.range        = BMI2_ACC_RANGE_4G;
  cfg[0].cfg.acc.bwp          = BMI2_ACC_NORMAL_AVG4;
  cfg[0].cfg.acc.filter_perf  = BMI2_PERF_OPT_MODE;
  cfg[1].type = BMI2_GYRO;
  cfg[1].cfg.gyr.odr          = BMI2_GYR_ODR_50HZ;
  cfg[1].cfg.gyr.range        = BMI2_GYR_RANGE_2000;
  cfg[1].cfg.gyr.bwp          = BMI2_GYR_NORMAL_MODE;
  cfg[1].cfg.gyr.filter_perf  = BMI2_PERF_OPT_MODE;
  cfg[1].cfg.gyr.noise_perf   = BMI2_POWER_OPT_MODE;
  rslt = bmi2_set_sensor_config(cfg, 2, &s_bmi);
  if (rslt != BMI2_OK) { RING_LOG("[t7] ERR sensor_config rslt=%d\r\n", rslt); return; }

  uint8_t sensors[] = { BMI2_ACCEL, BMI2_GYRO, BMI2_TEMP };
  rslt = bmi2_sensor_enable(sensors, 3, &s_bmi);
  if (rslt != BMI2_OK) { RING_LOG("[t7] ERR sensor_enable rslt=%d\r\n", rslt); return; }

  madgwick_reset();
  madgwick_set_rate_hz(50.0f);
  s_bmi_ok = true;
  RING_LOG("[t7] bmi270 ok: acc +-4g gyro +-2000dps @50Hz\r\n");
  board_stage(RING_STAGE_OK);
}

void test07_init(void)
{
  RING_TEST_BANNER("TEST 7 - BMI270 BLE stream (pilOt-BMI270-ring)");
  bmi_setup();
  s_last_sample_ms = board_ms();
  s_last_log_ms = s_last_sample_ms;
  RING_LOG("[t7] BMI BLE stream (gesture-visualiser -ble-bmi270)\r\n");
}

void test07_process(void)
{
  uint32_t now = board_ms();
  if ((now - s_last_log_ms) >= 2000u) {   // 0.5 Hz heartbeat (also = error beacon)
    s_last_log_ms = now;
    RING_LOG("[t7] seq=%lu bmi_ok=%d conn=%d vbat=%lumV\r\n",
             (unsigned long)s_seq, (int)s_bmi_ok, (int)ring_ble_connected,
             (unsigned long)board_vbat_mv());
    if (!s_bmi_ok) { board_stage(RING_STAGE_ERROR); }   // red blink = BMI failed, see boot log
  }
  if (!s_bmi_ok || !ring_ble_connected) { return; }
  if ((now - s_last_sample_ms) < 20u) { return; }  // 50 Hz
  s_last_sample_ms = now;

  struct bmi2_sens_data data;
  if (bmi2_get_sensor_data(&data, &s_bmi) != BMI2_OK) {
    RING_LOG("[t7] ERR bmi2_get_sensor_data\r\n");
    return;
  }
  int16_t traw = 0;
  (void)bmi2_get_temperature_data(&traw, &s_bmi);

  float ax = data.acc.x / 8192.0f, ay = data.acc.y / 8192.0f, az = data.acc.z / 8192.0f;
  float gx = data.gyr.x / 16.384f, gy = data.gyr.y / 16.384f, gz = data.gyr.z / 16.384f;
  float temp = 23.0f + (float)traw / 512.0f;
  madgwick_update_dps(gx, gy, gz, ax, ay, az, 0.02f);
  float quat[4], grav[3];
  madgwick_get_quaternion(quat);
  madgwick_get_gravity_up_body(grav);

  char json[256];
  int n = snprintf(json, sizeof(json),
    "{\"seq\":%lu,\"t\":%lu,\"acc\":[%.3f,%.3f,%.3f],\"gyro\":[%.2f,%.2f,%.2f],"
    "\"gravity\":[%.3f,%.3f,%.3f],\"quat\":[%.4f,%.4f,%.4f,%.4f],\"temp\":%.1f}",
    (unsigned long)s_seq, (unsigned long)now,
    (double)ax, (double)ay, (double)az, (double)gx, (double)gy, (double)gz,
    (double)grav[0], (double)grav[1], (double)grav[2],
    (double)quat[0], (double)quat[1], (double)quat[2], (double)quat[3],
    (double)temp);
  s_seq++;
  if (n > 0) {
    // ~180 B JSON needs BLE 4.2+ data-length extension (Studio default on);
    // a dropped notify just looks like a missed sample to the visualiser.
    (void)ring_ble_notify(ring_ble_conn, (const uint8_t*)json, (uint16_t)n);
  }
}

void test07_on_bt_event(sl_bt_msg_t *evt)
{
  uint32_t id = SL_BT_MSG_ID(evt->header);  // BGAPI id is 32-bit (0x000100a0 class<<16); uint16_t truncates and makes every branch dead
  if (id == sl_bt_evt_system_boot_id) {
    ring_ble_on_boot();
    ring_ble_advertise_start("pilOt-BMI270-ring");
  } else if (id == sl_bt_evt_connection_opened_id) {
    ring_ble_conn = evt->data.evt_connection_opened.connection;
    ring_ble_connected = true;
    board_stage(s_bmi_ok ? RING_STAGE_CONNECTED : RING_STAGE_ERROR);
    RING_LOG("[t7] connected conn=%u bonding=0x%02x\r\n", ring_ble_conn,
             evt->data.evt_connection_opened.bonding);
  } else if (id == sl_bt_evt_connection_closed_id) {
    RING_LOG("[t7] disconnected reason=0x%04x\r\n", evt->data.evt_connection_closed.reason);
    ring_ble_connected = false; ring_ble_conn = 0xFF;
    ring_ble_advertise_start("pilOt-BMI270-ring");
  }
}
