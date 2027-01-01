/*
 * +-----------------------------------------------------------------------+
 * | SparkFun 6DoF IMU Breakout - BMI270 (Qwiic) -> ESP32 DevKit wiring     |
 * +-----------------------------------------------------------------------+
 * | Breakout / Qwiic pin    | Color  | ESP32 DevKit                         |
 * |-------------------------|--------|--------------------------------------|
 * | 3.3V                    | red    | 3V3                                  |
 * | GND                     | black  | GND                                  |
 * | SDA                     | blue   | GPIO21 (I2C SDA)                     |
 * | SCL                     | yellow | GPIO23 (I2C SCL)                     |
 * | INT1 (header, optional) | -      | not connected (this app polls I2C)   |
 * | INT2 (header, optional) | -      | not connected                        |
 * +-----------------------------------------------------------------------+
 * Part: SparkFun 6DoF IMU Breakout - BMI270 (Qwiic), SEN-22397,
 * Digi-Key 1568-22397-ND. Use the Qwiic cable or the 0.1" header pins.
 * The board is 3.3 V only: never feed 5 V into the Qwiic connector or the
 * header pins. On-board I2C pull-ups are fitted (removable via jumper).
 *
 * I2C address: 0x68 with the ADDR_SEL jumper open (default). Closing the
 * ADDR_SEL jumper ties SDO to VDDIO and selects 0x69; change
 * BMI270_I2C_ADDRESS below if you change the jumper. The BMM150 AUX
 * interface is not used here.
 *
 * The BMI270 needs its 8 kB configuration file uploaded after every reset
 * before it produces data. That is handled by the vendored Bosch
 * SensorAPI (components/bmi270), which this app initializes with
 * bmi270_init() - do not try to read accel/gyro data without it.
 *
 * Build, flash, and monitor in VS Code:
 * 1. Open this folder (not the parent "code" folder) as the ESP-IDF
 *    project. "ESP-IDF: Select Port to Use" -> the ESP32 COM port.
 * 2. "ESP-IDF: Build, Flash and Monitor". On this DevKit the auto-reset
 *    into download mode does not always work: hold BOOT while the flash
 *    starts, or BOOT+EN and then "Flash Device".
 * 3. The monitor should print the BMI270 chip ID and then 10 Hz samples.
 *    Expected line:
 *      [  1234 ms] ACC x=+0.012 y=-0.981 z=+0.005 g  GYR ... T=31.4 C
 * 4. Serial commands:
 *      help                     list commands
 *      dump                     identity, init/error/status, power and
 *                               range/ODR registers, temperature
 *      rate 25|50|100|200|400   change accel + gyro output data rate
 *      stream 25|50|100|200|400 compact machine frames "S,seq,t,ax..gz,T"
 *                               paced at that rate (fw=2 protocol for the
 *                               6dof-trainer backend; adds a META "M," line)
 *      idle                     back to legacy verbose console mode
 *      calib                    ~2 s rest capture, prints "C," baseline line
 *
 * Scale factors used below: accel +/-4 g -> 8192 LSB/g,
 * gyro +/-2000 dps -> 16.384 LSB/dps, temperature: 0 LSB = 23 C,
 * 512 LSB/K.
 */

#include <math.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdatomic.h>

#include "bmi2.h"
#include "bmi270.h"
#include "ble_6dof.h"
#include "madgwick.h"
#include "esp_bt_device.h"
#include "driver/gpio.h"
#include "driver/i2c_master.h"
#include "esp_console.h"
#include "esp_err.h"
#include "esp_log.h"
#include "esp_rom_sys.h"
#include "esp_timer.h"
#include "nvs_flash.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

#define I2C_SDA_GPIO GPIO_NUM_21
#define I2C_SCL_GPIO GPIO_NUM_23
#define BMI270_I2C_ADDRESS 0x68
#define I2C_FREQUENCY_HZ 400000
#define BMI270_WRITE_CHUNK 64

#define ACC_LSB_PER_G 8192.0f
#define GYR_LSB_PER_DPS 16.384f
#define TEMP_LSB_PER_K 512.0f
#define TEMP_ZERO_C 23.0f

static const char *TAG = "bmi270";
static i2c_master_dev_handle_t s_sensor;
static struct bmi2_dev s_bmi;
static int8_t s_bmi270_last_error = BMI2_E_COM_FAIL; /* Bosch BMI2 result; BMI2_OK=0 */
static _Atomic uint8_t s_requested_odr = BMI2_ACC_ODR_100HZ;
static _Atomic bool s_dump_requested;
/* stream mode: 0 = legacy verbose 10 Hz console format, else compact "S,"
 * frames paced at that Hz (calibration: C,). fw=2 protocol. */
static _Atomic uint8_t s_stream_hz;
static _Atomic bool s_calib_requested;
static uint32_t s_seq;

static uint64_t timestamp_ms(void)
{
    return (uint64_t)esp_timer_get_time() / 1000U;
}

static int8_t bmi270_i2c_read(uint8_t reg, uint8_t *data, uint32_t len, void *intf)
{
    (void)intf;
    const esp_err_t err = i2c_master_transmit_receive(
        s_sensor, &reg, sizeof(reg), data, len, pdMS_TO_TICKS(200));
    return err == ESP_OK ? 0 : -1;
}

static int8_t bmi270_i2c_write(uint8_t reg, const uint8_t *data, uint32_t len, void *intf)
{
    (void)intf;
    if (len > BMI270_WRITE_CHUNK) {
        return -1;
    }
    uint8_t buffer[1 + BMI270_WRITE_CHUNK];
    buffer[0] = reg;
    memcpy(&buffer[1], data, len);
    const esp_err_t err = i2c_master_transmit(
        s_sensor, buffer, len + 1, pdMS_TO_TICKS(200));
    return err == ESP_OK ? 0 : -1;
}

static void bmi270_delay_us(uint32_t period_us, void *intf)
{
    (void)intf;
    esp_rom_delay_us(period_us);
}

static void initialize_i2c(void)
{
    const i2c_master_bus_config_t bus_config = {
        .i2c_port = I2C_NUM_0,
        .sda_io_num = I2C_SDA_GPIO,
        .scl_io_num = I2C_SCL_GPIO,
        .clk_source = I2C_CLK_SRC_DEFAULT,
        .glitch_ignore_cnt = 7,
        .flags.enable_internal_pullup = true,
    };
    i2c_master_bus_handle_t bus = NULL;
    ESP_ERROR_CHECK(i2c_new_master_bus(&bus_config, &bus));

    const i2c_device_config_t device_config = {
        .dev_addr_length = I2C_ADDR_BIT_LEN_7,
        .device_address = BMI270_I2C_ADDRESS,
        .scl_speed_hz = I2C_FREQUENCY_HZ,
    };
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &device_config, &s_sensor));
}

static esp_err_t sensor_init(void)
{
    memset(&s_bmi, 0, sizeof(s_bmi));
    s_bmi.intf = BMI2_I2C_INTF;
    s_bmi.intf_ptr = NULL;
    s_bmi.read = bmi270_i2c_read;
    s_bmi.write = bmi270_i2c_write;
    s_bmi.delay_us = bmi270_delay_us;
    s_bmi.read_write_len = BMI270_WRITE_CHUNK;

    const int8_t rslt = bmi270_init(&s_bmi);
    s_bmi270_last_error = rslt;
    if (rslt != BMI2_OK) {
        ESP_LOGE(TAG, "bmi270_init failed (%d)", rslt);
        return ESP_FAIL;
    }
    ESP_LOGI(TAG, "BMI270 initialized (config blob loaded, chip ID 0x%02X)",
             (unsigned)s_bmi.chip_id);
    return ESP_OK;
}

static int odr_hz(uint8_t odr)
{
    switch (odr) {
    case BMI2_ACC_ODR_25HZ:
        return 25;
    case BMI2_ACC_ODR_50HZ:
        return 50;
    case BMI2_ACC_ODR_100HZ:
        return 100;
    case BMI2_ACC_ODR_200HZ:
        return 200;
    case BMI2_ACC_ODR_400HZ:
        return 400;
    default:
        return 0;
    }
}

/* The accel and gyro ODR codes are numerically identical (0x06..0x0A). */
static bool odr_code_for_hz(uint16_t hz, uint8_t *odr)
{
    switch (hz) {
    case 25:
        *odr = BMI2_ACC_ODR_25HZ;
        return true;
    case 50:
        *odr = BMI2_ACC_ODR_50HZ;
        return true;
    case 100:
        *odr = BMI2_ACC_ODR_100HZ;
        return true;
    case 200:
        *odr = BMI2_ACC_ODR_200HZ;
        return true;
    case 400:
        *odr = BMI2_ACC_ODR_400HZ;
        return true;
    default:
        return false;
    }
}

static esp_err_t sensor_start(uint8_t odr)
{
    uint8_t sensors[] = {BMI2_ACCEL, BMI2_GYRO, BMI2_TEMP};
    (void)bmi2_sensor_disable(sensors, 3, &s_bmi);

    struct bmi2_sens_config config[2];
    memset(config, 0, sizeof(config));

    config[0].type = BMI2_ACCEL;
    config[0].cfg.acc.odr = odr;
    config[0].cfg.acc.bwp = BMI2_ACC_NORMAL_AVG4;
    config[0].cfg.acc.filter_perf = BMI2_PERF_OPT_MODE;
    config[0].cfg.acc.range = BMI2_ACC_RANGE_4G;

    config[1].type = BMI2_GYRO;
    config[1].cfg.gyr.odr = odr;
    config[1].cfg.gyr.bwp = BMI2_GYR_NORMAL_MODE;
    config[1].cfg.gyr.filter_perf = BMI2_PERF_OPT_MODE;
    config[1].cfg.gyr.noise_perf = BMI2_POWER_OPT_MODE;
    config[1].cfg.gyr.range = BMI2_GYR_RANGE_2000;

    int8_t rslt = bmi2_set_sensor_config(config, 2, &s_bmi);
    if (rslt != BMI2_OK) {
        ESP_LOGE(TAG, "Configuring accel/gyro failed (%d)", rslt);
        return ESP_FAIL;
    }

    rslt = bmi2_sensor_enable(sensors, 3, &s_bmi);
    if (rslt != BMI2_OK) {
        ESP_LOGE(TAG, "Enabling accel/gyro failed (%d)", rslt);
        return ESP_FAIL;
    }
    return ESP_OK;
}

static void print_sample(void)
{
    struct bmi2_sens_data data;
    memset(&data, 0, sizeof(data));

    const int8_t rslt = bmi2_get_sensor_data(&data, &s_bmi);
    if (rslt != BMI2_OK) {
        ESP_LOGE(TAG, "Reading sensor data failed (%d)", rslt);
        return;
    }

    int16_t temp_raw = 0;
    (void)bmi2_get_temperature_data(&temp_raw, &s_bmi);
    const float temperature = TEMP_ZERO_C + ((float)temp_raw / TEMP_LSB_PER_K);

    printf("[%llu ms] ACC x=%+7.3f y=%+7.3f z=%+7.3f g"
           "  GYR x=%+8.2f y=%+8.2f z=%+8.2f dps"
           "  T=%5.1f C\n",
           (unsigned long long)timestamp_ms(),
           (double)((float)data.acc.x / ACC_LSB_PER_G),
           (double)((float)data.acc.y / ACC_LSB_PER_G),
           (double)((float)data.acc.z / ACC_LSB_PER_G),
           (double)((float)data.gyr.x / GYR_LSB_PER_DPS),
           (double)((float)data.gyr.y / GYR_LSB_PER_DPS),
           (double)((float)data.gyr.z / GYR_LSB_PER_DPS),
           (double)temperature);
}

/* One shared read of the sensor, then either the legacy verbose line or the
 * compact fw=2 frame consumed by the trainer backend:
 *   S,<seq>,<t_ms>,<ax>,<ay>,<az>,<gx>,<gy>,<gz>,<temp_c>
 * <seq> increments per sample so the host can detect drops exactly. */
static void print_sample_stream(void)
{
    struct bmi2_sens_data data;
    memset(&data, 0, sizeof(data));

    const int8_t rslt = bmi2_get_sensor_data(&data, &s_bmi);
    if (rslt != BMI2_OK) {
        printf("E,read,%d\n", rslt);
        return;
    }

    int16_t temp_raw = 0;
    (void)bmi2_get_temperature_data(&temp_raw, &s_bmi);
    const float temperature = TEMP_ZERO_C + ((float)temp_raw / TEMP_LSB_PER_K);

    printf("S,%lu,%llu,%.3f,%.3f,%.3f,%.2f,%.2f,%.2f,%.1f\n",
           (unsigned long)s_seq++,
           (unsigned long long)timestamp_ms(),
           (double)((float)data.acc.x / ACC_LSB_PER_G),
           (double)((float)data.acc.y / ACC_LSB_PER_G),
           (double)((float)data.acc.z / ACC_LSB_PER_G),
           (double)((float)data.gyr.x / GYR_LSB_PER_DPS),
           (double)((float)data.gyr.y / GYR_LSB_PER_DPS),
           (double)((float)data.gyr.z / GYR_LSB_PER_DPS),
           (double)temperature);
}

/* Collect ~2 s of quiet samples and print the resting baseline. The host uses
 * this to subtract gravity and the gyro zero-rate:  C,<gx>,<gy>,<gz>,<ax>,<ay>,<az>
 */
static void run_calibration(void)
{
    const float hz = (float)odr_hz((uint8_t)atomic_load(&s_requested_odr));
    if (hz <= 0.0f) {
        printf("E,calib,odr\n");
        return;
    }

    const int32_t want = (int32_t)(2.0f * hz);
    double sx = 0.0, sy = 0.0, sz = 0.0, ga = 0.0, gb = 0.0, gc = 0.0;
    int32_t got = 0;

    printf("M,event=calib-start\n");
    for (int32_t i = 0; i < want; i++) {
        struct bmi2_sens_data data;
        memset(&data, 0, sizeof(data));
        if (bmi2_get_sensor_data(&data, &s_bmi) == BMI2_OK) {
            sx += (double)((float)data.acc.x / ACC_LSB_PER_G);
            sy += (double)((float)data.acc.y / ACC_LSB_PER_G);
            sz += (double)((float)data.acc.z / ACC_LSB_PER_G);
            ga += (double)((float)data.gyr.x / GYR_LSB_PER_DPS);
            gb += (double)((float)data.gyr.y / GYR_LSB_PER_DPS);
            gc += (double)((float)data.gyr.z / GYR_LSB_PER_DPS);
            got++;
        }
        vTaskDelay(pdMS_TO_TICKS((unsigned)1000.0f / hz));
    }

    if (got == 0) {
        printf("E,calib,samples\n");
        return;
    }
    printf("M,event=calib-end n=%ld\n", (long)got);
    printf("C,%.3f,%.3f,%.3f,%.3f,%.3f,%.3f,%ld\n",
           ga / got, gb / got, gc / got,
           sx / got, sy / got, sz / got, (long)got);
}

static void dump_device(void)
{
    uint8_t chip_id = 0;
    uint8_t err_reg = 0;
    uint8_t status = 0;
    uint8_t internal_status = 0;
    uint8_t pwr_conf = 0;
    uint8_t pwr_ctrl = 0;
    uint8_t acc_conf = 0;
    uint8_t acc_range = 0;
    uint8_t gyr_conf = 0;
    uint8_t gyr_range = 0;
    int16_t temp_raw = 0;

    (void)bmi2_get_regs(BMI2_CHIP_ID_ADDR, &chip_id, 1, &s_bmi);
    (void)bmi2_get_regs(0x02, &err_reg, 1, &s_bmi); /* ERR_REG */
    (void)bmi2_get_regs(BMI2_STATUS_ADDR, &status, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_INTERNAL_STATUS_ADDR, &internal_status, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_PWR_CONF_ADDR, &pwr_conf, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_PWR_CTRL_ADDR, &pwr_ctrl, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_ACC_CONF_ADDR, &acc_conf, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_ACC_CONF_ADDR + 1, &acc_range, 1, &s_bmi); /* 0x41 */
    (void)bmi2_get_regs(BMI2_GYR_CONF_ADDR, &gyr_conf, 1, &s_bmi);
    (void)bmi2_get_regs(BMI2_GYR_CONF_ADDR + 1, &gyr_range, 1, &s_bmi); /* 0x43 */
    (void)bmi2_get_temperature_data(&temp_raw, &s_bmi);

    printf("[%llu ms] BMI270 registers\n",
           (unsigned long long)timestamp_ms());
    printf("  chip_id       0x%02X (expect 0x24)\n", (unsigned)chip_id);
    printf("  init_status   0x%02X (bit0=%s)\n",
           (unsigned)internal_status,
           (internal_status & 0x01) ? "ok" : "FAILED");
    printf("  err_reg       0x%02X   status 0x%02X\n",
           (unsigned)err_reg, (unsigned)status);
    printf("  pwr_conf      0x%02X   pwr_ctrl 0x%02X\n",
           (unsigned)pwr_conf, (unsigned)pwr_ctrl);
    printf("  acc_conf      0x%02X   acc_range 0x%02X\n",
           (unsigned)acc_conf, (unsigned)acc_range);
    printf("  gyr_conf      0x%02X   gyr_range 0x%02X\n",
           (unsigned)gyr_conf, (unsigned)gyr_range);
    printf("  temperature   %.1f C\n",
           (double)(TEMP_ZERO_C + ((float)temp_raw / TEMP_LSB_PER_K)));
}

static int command_dump(int argc, char **argv)
{
    (void)argv;
    if (argc != 1) {
        printf("Usage: dump\n");
        return 1;
    }
    atomic_store(&s_dump_requested, true);
    printf("Register dump queued\n");
    return 0;
}

static int command_rate(int argc, char **argv)
{
    if (argc != 2) {
        printf("Usage: rate 25|50|100|200|400\n");
        return 1;
    }

    uint8_t odr = 0;
    switch (atoi(argv[1])) {
    case 25:
        odr = BMI2_ACC_ODR_25HZ;
        break;
    case 50:
        odr = BMI2_ACC_ODR_50HZ;
        break;
    case 100:
        odr = BMI2_ACC_ODR_100HZ;
        break;
    case 200:
        odr = BMI2_ACC_ODR_200HZ;
        break;
    case 400:
        odr = BMI2_ACC_ODR_400HZ;
        break;
    default:
        printf("Unsupported rate '%s'. Use 25, 50, 100, 200, or 400 Hz.\n",
               argv[1]);
        return 1;
    }

    atomic_store(&s_requested_odr, odr);
    printf("Requested %d Hz\n", odr_hz(odr));
    return 0;
}

static int command_stream(int argc, char **argv)
{
    if (argc != 2) {
        printf("Usage: stream 25|50|100|200|400\n");
        return 1;
    }

    const int hz = atoi(argv[1]);
    uint8_t odr = 0;
    if (!odr_code_for_hz((uint8_t)hz, &odr)) {
        printf("Unsupported stream rate '%s'. Use 25, 50, 100, 200, or 400 Hz.\n",
               argv[1]);
        return 1;
    }

    atomic_store(&s_requested_odr, odr);
    atomic_store(&s_stream_hz, (uint8_t)hz);
    printf("stream %d Hz\n", hz);
    return 0;
}

static int command_idle(int argc, char **argv)
{
    (void)argc;
    (void)argv;
    atomic_store(&s_stream_hz, 0);
    printf("stream off (legacy console mode)\n");
    return 0;
}

static int command_calib(int argc, char **argv)
{
    (void)argc;
    (void)argv;
    atomic_store(&s_calib_requested, true);
    printf("Calibration queued (hold the sensor still for ~2 s)\n");
    return 0;
}

static void register_console_command(const char *name, const char *help,
                                     esp_console_cmd_func_t function)
{
    const esp_console_cmd_t command = {
        .command = name,
        .help = help,
        .hint = NULL,
        .func = function,
        .argtable = NULL,
    };
    ESP_ERROR_CHECK(esp_console_cmd_register(&command));
}

static void start_console(void)
{
    esp_console_repl_t *repl = NULL;
    esp_console_repl_config_t repl_config = ESP_CONSOLE_REPL_CONFIG_DEFAULT();
    esp_console_dev_uart_config_t uart_config = ESP_CONSOLE_DEV_UART_CONFIG_DEFAULT();
    repl_config.prompt = "bmi270>";

    /* Installs the UART0 driver, routes stdio through it, and initializes the
     * console. esp_console_init() must not be called separately: a second
     * console initialization returns ESP_ERR_INVALID_STATE and aborts here. */
    esp_err_t err = esp_console_new_repl_uart(&uart_config, &repl_config, &repl);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Console REPL unavailable: %s; continuing without a shell",
                 esp_err_to_name(err));
        return;
    }

    register_console_command("dump", "Print identity, status and config registers",
                             command_dump);
    register_console_command("rate", "Set ODR: rate 25|50|100|200|400", command_rate);
    register_console_command("stream", "Compact frames at N Hz: stream 25|50|100|200|400",
                             command_stream);
    register_console_command("idle", "Back to legacy verbose console mode", command_idle);
    register_console_command("calib", "Capture ~2 s resting baseline (C, line)",
                             command_calib);

    err = esp_console_start_repl(repl);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Starting the console REPL failed: %s", esp_err_to_name(err));
    }
}

/* BLE six-DOF + gravity + orientation image. Low-power BMI270 accel+gyro. */
#define BLE_6DOF_RATE_HZ 50.0f
#define BLE_6DOF_PERIOD_MS 20

static void bmi270_check(int8_t rslt, const char *what) {
    if (rslt != BMI2_OK) {
        s_bmi270_last_error = rslt;
        ESP_LOGE(TAG, "%s failed (%d)", what, (int)rslt);
    }
}

static bool sensor_start_low_power_6dof(void) {
    uint8_t sensors[] = {BMI2_ACCEL, BMI2_GYRO, BMI2_TEMP};
    (void)bmi2_sensor_disable(sensors, 3, &s_bmi);

    struct bmi2_sens_config config[2];
    memset(config, 0, sizeof(config));

    /* Accelerometer: ±4g, 50 Hz, low-power filter + averaging.
     * Sensitivity ACC_LSB_PER_G=8192. */
    config[0].type = BMI2_ACCEL;
    config[0].cfg.acc.odr = BMI2_ACC_ODR_50HZ;
    config[0].cfg.acc.bwp = BMI2_ACC_NORMAL_AVG4;
    config[0].cfg.acc.filter_perf = BMI2_POWER_OPT_MODE; /* low-power */
    config[0].cfg.acc.range = BMI2_ACC_RANGE_4G;

    /* Gyroscope: ±2000 dps, 50 Hz, low-power + OSR4 averaging.
     * BMI270 low-power valid ODRs 25/50/100 Hz. Sensitivity 16.384 LSB/dps. */
    config[1].type = BMI2_GYRO;
    config[1].cfg.gyr.odr = BMI2_GYR_ODR_50HZ;
    config[1].cfg.gyr.bwp = BMI2_GYR_OSR4_MODE; /* four samples averaged */
    config[1].cfg.gyr.filter_perf = BMI2_POWER_OPT_MODE; /* low-power */
    config[1].cfg.gyr.noise_perf = BMI2_POWER_OPT_MODE;
    config[1].cfg.gyr.range = BMI2_GYR_RANGE_2000;
    config[1].cfg.gyr.ois_range = 0;

    int8_t rslt = bmi2_set_sensor_config(config, 2, &s_bmi);
    bmi270_check(rslt, "set low-power accel/gyro config");
    if (rslt != BMI2_OK) return false;

    rslt = bmi2_sensor_enable(sensors, 3, &s_bmi);
    bmi270_check(rslt, "enable accel/gyro/temp");
    if (rslt != BMI2_OK) return false;

    /* Enable advanced low-power mode AFTER sensor/filter configuration.
     * PWR_CONF.adv_power_save=1; retain other PWR_CONF bits. */
    uint8_t pwr_conf = 0;
    rslt = bmi2_get_regs(BMI2_PWR_CONF_ADDR, &pwr_conf, 1, &s_bmi);
    bmi270_check(rslt, "read PWR_CONF");
    pwr_conf |= 0x01u; /* adv_power_save */
    rslt = bmi2_set_regs(BMI2_PWR_CONF_ADDR, &pwr_conf, 1, &s_bmi);
    bmi270_check(rslt, "write PWR_CONF.adv_power_save");
    return rslt == BMI2_OK;
}

static const char *bmi270_error_name(int8_t rslt) {
    switch (rslt) {
    case BMI2_OK: return "BMI2_OK";
    case BMI2_E_NULL_PTR: return "BMI2_E_NULL_PTR";
    case BMI2_E_COM_FAIL: return "BMI2_E_COM_FAIL";
    case BMI2_E_DEV_NOT_FOUND: return "BMI2_E_DEV_NOT_FOUND";
    case BMI2_E_OUT_OF_RANGE: return "BMI2_E_OUT_OF_RANGE";
    case BMI2_E_ACC_INVALID_CFG: return "BMI2_E_ACC_INVALID_CFG";
    case BMI2_E_GYRO_INVALID_CFG: return "BMI2_E_GYRO_INVALID_CFG";
    case BMI2_E_ACC_GYR_INVALID_CFG: return "BMI2_E_ACC_GYR_INVALID_CFG";
    case BMI2_E_INVALID_SENSOR: return "BMI2_E_INVALID_SENSOR";
    case BMI2_E_CONFIG_LOAD: return "BMI2_E_CONFIG_LOAD";
    case BMI2_E_INVALID_PAGE: return "BMI2_E_INVALID_PAGE";
    case BMI2_E_INVALID_FEAT_BIT: return "BMI2_E_INVALID_FEAT_BIT";
    case BMI2_E_INVALID_INT_PIN: return "BMI2_E_INVALID_INT_PIN";
    case BMI2_E_SET_APS_FAIL: return "BMI2_E_SET_APS_FAIL";
    case BMI2_E_AUX_INVALID_CFG: return "BMI2_E_AUX_INVALID_CFG";
    case BMI2_E_AUX_BUSY: return "BMI2_E_AUX_BUSY";
    case BMI2_E_SELF_TEST_FAIL: return "BMI2_E_SELF_TEST_FAIL";
    case BMI2_E_ABORT_ERROR: return "BMI2_E_ABORT_ERROR";
    case BMI2_E_INVALID_INPUT: return "BMI2_E_INVALID_INPUT";
    case BMI2_E_INVALID_STATUS: return "BMI2_E_INVALID_STATUS";
    case BMI2_E_CRT_ERROR: return "BMI2_E_CRT_ERROR";
    case BMI2_E_ST_NOT_RUNING: return "BMI2_E_ST_NOT_RUNING";
    default: return "BMI2_E_UNKNOWN";
    }
}

static void send_mcu_status(bool sensor_initialized, bool sensor_ready) {
    if (!ble_6dof_connected() || !ble_6dof_notifications_enabled()) return;

    const char *bmi_state = sensor_ready ? "ready" : sensor_initialized ? "i2c_detected_config_failed" : "i2c_not_connected";

    char mcu_address[18] = "";
    const uint8_t *mac = esp_bt_dev_get_address();
    if (mac) {
        snprintf(mcu_address, sizeof(mcu_address), "%02X:%02X:%02X:%02X:%02X:%02X",
                 mac[0], mac[1], mac[2], mac[3], mac[4], mac[5]);
    }

    char json[512];
    const int len = snprintf(
        json, sizeof(json),
        "{\"type\":\"mcu_status\","
        "\"mcuConnected\":true,"
        "\"mcuName\":\"BMI270-6DOF\","
        "\"mcuAddress\":\"%s\","
        "\"mcuNotifications\":%s,"
        "\"bmi270Connected\":%s,"
        "\"bmi270Initialized\":%s,"
        "\"bmi270Ready\":%s,"
        "\"bmi270State\":\"%s\","
        "\"bmi270ErrorCode\":%d,"
        "\"bmi270ErrorName\":\"%s\","
        "\"bmi270Address\":%u,"
        "\"i2cAddress\":%u,"
        "\"i2cSdaGpio\":%d,"
        "\"i2cSclGpio\":%d,"
        "\"retryEveryMs\":5000,"
        "\"sampleRateHz\":50}",
        mcu_address,
        ble_6dof_notifications_enabled() ? "true" : "false",
        sensor_ready ? "true" : "false",
        sensor_initialized ? "true" : "false",
        sensor_ready ? "true" : "false",
        bmi_state,
        (int)s_bmi270_last_error,
        bmi270_error_name(s_bmi270_last_error),
        (unsigned)BMI270_I2C_ADDRESS,
        (unsigned)BMI270_I2C_ADDRESS,
        (int)I2C_SDA_GPIO,
        (int)I2C_SCL_GPIO);
    if (len < 0 || (size_t)len >= sizeof(json)) return;
    ble_6dof_send_json(json);
}

static bool send_6dof_sample(uint32_t seq, float dt_s) {
    struct bmi2_sens_data data;
    memset(&data, 0, sizeof(data));

    int8_t rslt = bmi2_get_sensor_data(&data, &s_bmi);
    if (rslt != BMI2_OK) {
        s_bmi270_last_error = rslt;
        ESP_LOGW(TAG, "reading accel/gyro failed (%d)", (int)rslt);
        return false;
    }

    int16_t temp_raw = 0;
    (void)bmi2_get_temperature_data(&temp_raw, &s_bmi);
    const float temperature_c = TEMP_ZERO_C + ((float)temp_raw / TEMP_LSB_PER_K);

    const float ax = (float)data.acc.x / ACC_LSB_PER_G;
    const float ay = (float)data.acc.y / ACC_LSB_PER_G;
    const float az = (float)data.acc.z / ACC_LSB_PER_G;
    const float gx = (float)data.gyr.x / GYR_LSB_PER_DPS;
    const float gy = (float)data.gyr.y / GYR_LSB_PER_DPS;
    const float gz = (float)data.gyr.z / GYR_LSB_PER_DPS;

    madgwick_update_dps(gx, gy, gz, ax, ay, az, dt_s);

    float quat[4];    /* [w,x,y,z], sensor-to-world */
    float gravity[3]; /* unit body vector toward world +Z at rest */
    madgwick_get_quaternion(quat);
    madgwick_get_gravity_up_body(gravity);

    char json[512];
    const int len = snprintf(
        json, sizeof(json),
        "{\"seq\":%lu,\"t\":%llu,"
        "\"acc\":[%.4f,%.4f,%.4f],"
        "\"gyro\":[%.3f,%.3f,%.3f],"
        "\"gravity\":[%.5f,%.5f,%.5f],"
        "\"quat\":[%.6f,%.6f,%.6f,%.6f],"
        "\"temp\":%.2f}",
        (unsigned long)seq,
        (unsigned long long)timestamp_ms(),
        (double)ax, (double)ay, (double)az,
        (double)gx, (double)gy, (double)gz,
        (double)gravity[0], (double)gravity[1], (double)gravity[2],
        (double)quat[0], (double)quat[1], (double)quat[2], (double)quat[3],
        (double)temperature_c);
    if (len < 0 || (size_t)len >= sizeof(json)) {
        ESP_LOGW(TAG, "BLE JSON frame truncated; dropping");
        return false;
    }
    ble_6dof_send_json(json);
    return true;
}

void app_main(void) {
    ESP_LOGI(TAG, "BMI270 BLE low-power six-DOF + gravity image starting");
    initialize_i2c();

    esp_err_t nvs_err = nvs_flash_init();
    if (nvs_err == ESP_ERR_NVS_NO_FREE_PAGES || nvs_err == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        ESP_ERROR_CHECK(nvs_flash_erase());
        nvs_err = nvs_flash_init();
    }
    if (nvs_err != ESP_OK) {
        ESP_LOGW(TAG, "NVS init failed: %s", esp_err_to_name(nvs_err));
    }

    /* BLE must advertise even if BMI270 isn't ready at MCU power-up. BLE
       reconnect + BMI270 sensor reconnect are separate; rendered source shows
       scanning/connected_no_samples/receiving. Retry sensor discovery +
       configuration + reads without stopping advertising. Separately powered
       BMI270 needs shared GND + 3.3V + SDA/SCL + correct address + pull-ups. */
    bool sensor_initialized = sensor_init() == ESP_OK;
    bool sensor_ready = false;
    if (!sensor_initialized) {
        ESP_LOGE(TAG, "BMI270 did not answer at 7-bit address 0x%02X; retrying every 5 s", (unsigned)BMI270_I2C_ADDRESS);
        ESP_LOGE(TAG, "Check 3.3V, shared GND, SDA=GPIO21, SCL=GPIO23, address 0x68, pull-ups; separate VCC shared GND.");
    } else if (!sensor_start_low_power_6dof()) {
        ESP_LOGE(TAG, "Could not configure low-power accelerometer + gyroscope; retrying");
        sensor_initialized = false;
    } else {
        sensor_ready = true;
        s_bmi270_last_error = BMI2_OK;
    }

    madgwick_reset();
    madgwick_set_rate_hz(BLE_6DOF_RATE_HZ);
    if (sensor_ready) madgwick_reset();
    ble_6dof_init();

    uint32_t seq = 0;
    const float dt_s = 1.0f / BLE_6DOF_RATE_HZ;
    TickType_t next_wake = xTaskGetTickCount();
    TickType_t last_sensor_retry = xTaskGetTickCount();
    TickType_t last_status_report = xTaskGetTickCount();
    const TickType_t sensor_retry_ticks = pdMS_TO_TICKS(5000);

    while (true) {
        {
            TickType_t status_now = xTaskGetTickCount();
            if (status_now - last_status_report >= pdMS_TO_TICKS(1000)) {
                last_status_report = status_now;
                send_mcu_status(sensor_initialized, sensor_ready);
            }
        }

        if (sensor_ready) {
            if (send_6dof_sample(seq++, dt_s)) {
                /* streaming */
            } else {
                ESP_LOGW(TAG, "BMI270 read/stream failed; rescan + reconfigure sensor");
                sensor_ready = false;
                sensor_initialized = false;
                last_sensor_retry = xTaskGetTickCount();
            }
        } else {
            TickType_t now = xTaskGetTickCount();
            if (now - last_sensor_retry >= sensor_retry_ticks) {
                last_sensor_retry = now;

                if (!sensor_initialized) sensor_initialized = sensor_init() == ESP_OK;
                if (sensor_initialized) sensor_ready = sensor_start_low_power_6dof();
                if (sensor_ready) {
                    s_bmi270_last_error = BMI2_OK;
                    ESP_LOGI(TAG, "BMI270 recovered + low-power six-DOF + gravity streaming");
                    madgwick_reset();
                } else {
                    sensor_initialized = false;
                }
            }
        }

        vTaskDelayUntil(&next_wake, pdMS_TO_TICKS(BLE_6DOF_PERIOD_MS));
    }
}
