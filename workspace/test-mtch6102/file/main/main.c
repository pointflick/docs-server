/*
 * +-----------------------------------------------------------------------+
 * | MIKROE-1995 Touchpad Click (MTCH6102) -> ESP32 DevKit wiring          |
 * +-----------------------------------------------------------------------+
 * | Touchpad Click / mikroBUS | ESP32 DevKit (classic ESP32 defaults)      |
 * |---------------------------|--------------------------------------------|
 * | 3.3V                      | 3V3                                        |
 * | GND                       | GND                                        |
 * | SDA                       | GPIO21 (I2C SDA)                           |
 * | SCL                       | GPIO22 (I2C SCL)                           |
 * | RST (optional)            | GPIO4 (active-low; used by this app)      |
 * | INT (optional)            | Leave unconnected (this app polls I2C)    |
 * +-----------------------------------------------------------------------+
 * Use the board's 3.3V supply, never 5V. Connect common ground. The Click has
 * onboard 1.8 kOhm SDA/SCL pull-ups to 3.3V; no external I2C pull-up resistors
 * are needed. The Click's I2C address is 0x25. Defaults above are for a
 * classic ESP32 DevKit; change the GPIO defines below to match your ESP32
 * board and avoid pins already in use. The reset wire is optional; if omitted,
 * the GPIO4 pulse has no effect.
 *
 * Build, flash, detect, and monitor in VS Code:
 * 1. Open this ESP-IDF project folder and connect the ESP32 to the PC with a
 *    USB data cable. Install the USB-UART bridge driver if Windows requests
 *    one. Do not connect/disconnect the Click while the boards are powered.
 * 2. Find the ESP32 USB serial port in Windows Device Manager under
 *    "Ports (COM & LPT)". Unplug/replug the ESP32 to identify which COM port
 *    disappears and returns. If no port appears, try a data-capable cable,
 *    another USB socket, or the board's USB-UART driver.
 * 3. In VS Code press Ctrl+Shift+P and run "ESP-IDF: Select Port to Use";
 *    select the ESP32 COM port.
 * 4. Run "ESP-IDF: Build, Flash and Monitor". If prompted, select the
 *    classic ESP32 target and the same COM port. If automatic flashing cannot
 *    connect, hold BOOT while the flash connection starts, then release it.
 *    You can alternatively run "ESP-IDF: Build Project", "ESP-IDF: Flash
 *    Device", and "ESP-IDF: Monitor Device" separately from the palette.
 * 5. In the serial monitor, expect "Controller firmware ..." and "Ready in
 *    full mode". Those messages confirm the sensor answered I2C at 0x25.
 *    Touch and gesture events are printed with uptime timestamps. If startup
 *    reports it cannot communicate, check 3.3V, GND, SDA/SCL, GPIO choices,
 *    and the optional reset wire. Check TX/RX in the monitor at 115200 baud.
 * 6. Type "help" in the monitor for serial commands: "mode full" enables
 *    touch plus gestures, "mode raw" prints sensor/raw ADC data, and "dump"
 *    prints controller configuration and readings.
 *
 * MTCH6102 reports one X/Y touch point and its built-in tap/swipe gestures.
 * It does not provide independent coordinates for multiple simultaneous
 * fingers. "Raw" mode exposes sensor and raw ADC register values.
 */

#include <stdbool.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>
#include <stdatomic.h>

#include "driver/gpio.h"
#include "driver/i2c_master.h"
#include "esp_console.h"
#include "esp_err.h"
#include "esp_log.h"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

#define I2C_SDA_GPIO GPIO_NUM_21
#define I2C_SCL_GPIO GPIO_NUM_22
#define MTCH_RESET_GPIO GPIO_NUM_4
#define MTCH_I2C_ADDRESS 0x25
#define I2C_FREQUENCY_HZ 100000

#define REG_FW_MAJOR 0x00
#define REG_FW_MINOR 0x01
#define REG_APP_ID_H 0x02
#define REG_APP_ID_L 0x03
#define REG_MODE 0x05
#define REG_TOUCH_STATE 0x10
#define REG_TOUCH_X 0x11
#define REG_TOUCH_Y 0x12
#define REG_TOUCH_LSB 0x13
#define REG_GESTURE_STATE 0x14
#define REG_GESTURE_DIAGNOSTIC 0x15
#define REG_NUMBER_OF_X_CHANNELS 0x20
#define REG_SENSOR_VALUE_RX0 0x80
#define REG_RAW_ADC_00 0xD0

/* TOUCHSTATE (0x10): FRAME<3:0> in bits 7..4, LRG/GES/TCH in bits 2..0. */
#define TOUCH_FLAG_PRESENT (1U << 0)
#define TOUCH_FLAG_GESTURE (1U << 1)
#define TOUCH_FLAG_LARGE (1U << 2)
#define TOUCH_FRAME(state) (((state) >> 4) & 0x0F)

typedef enum {
    MTCH_MODE_STANDBY = 0,
    MTCH_MODE_GESTURE = 1,
    MTCH_MODE_TOUCH = 2,
    MTCH_MODE_FULL = 3,
    MTCH_MODE_RAW_ADC = 4,
} mtch_mode_t;

static const char *TAG = "mtch6102";
static i2c_master_dev_handle_t s_sensor;
static _Atomic int s_requested_mode = MTCH_MODE_FULL;
static _Atomic bool s_dump_requested;
static mtch_mode_t s_active_mode = MTCH_MODE_FULL;

static uint64_t timestamp_ms(void)
{
    return (uint64_t)esp_timer_get_time() / 1000U;
}

static esp_err_t read_registers(uint8_t start_register, uint8_t *data, size_t length)
{
    return i2c_master_transmit_receive(
        s_sensor,
        &start_register,
        sizeof(start_register),
        data,
        length,
        pdMS_TO_TICKS(100));
}

static esp_err_t write_register(uint8_t register_address, uint8_t value)
{
    const uint8_t data[] = {register_address, value};
    return i2c_master_transmit(s_sensor, data, sizeof(data), pdMS_TO_TICKS(100));
}

static const char *mode_name(mtch_mode_t mode)
{
    switch (mode) {
    case MTCH_MODE_STANDBY:
        return "standby";
    case MTCH_MODE_GESTURE:
        return "gesture";
    case MTCH_MODE_TOUCH:
        return "touch";
    case MTCH_MODE_FULL:
        return "full";
    case MTCH_MODE_RAW_ADC:
        return "raw";
    default:
        return "unknown";
    }
}

static const char *gesture_name(uint8_t gesture)
{
    switch (gesture) {
    case 0x10:
        return "single-click";
    case 0x11:
        return "click-and-hold";
    case 0x20:
        return "double-click";
    case 0x31:
        return "swipe-down";
    case 0x32:
        return "swipe-down-and-hold";
    case 0x41:
        return "swipe-right";
    case 0x42:
        return "swipe-right-and-hold";
    case 0x51:
        return "swipe-up";
    case 0x52:
        return "swipe-up-and-hold";
    case 0x61:
        return "swipe-left";
    case 0x62:
        return "swipe-left-and-hold";
    default:
        return "unknown";
    }
}

static const char *gesture_diagnostic_name(uint8_t diagnostic)
{
    static const char *const names[] = {
        "click-timeout",
        "swipe-timeout",
        "general-timeout",
        "click-threshold-exceeded",
        "swipe-threshold-exceeded",
        "swipe-hold-threshold-exceeded",
        "opposite-swipe-direction",
        "reserved",
        "swipe-hold-value-exceeded",
        "outside-swipe-angle",
    };
    return diagnostic < (sizeof(names) / sizeof(names[0])) ? names[diagnostic] : "unknown";
}

static void print_sensor_values(void)
{
    uint8_t values[15];
    esp_err_t err = read_registers(REG_SENSOR_VALUE_RX0, values, sizeof(values));
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Reading sensor values failed: %s", esp_err_to_name(err));
        return;
    }

    printf("[%llu ms] SENSOR_VALUES", (unsigned long long)timestamp_ms());
    for (size_t i = 0; i < sizeof(values); ++i) {
        printf(" RX%u=%u", (unsigned)i, (unsigned)values[i]);
    }
    putchar('\n');
}

static void print_raw_adc_values(void)
{
    uint8_t values[32];
    esp_err_t err = read_registers(REG_RAW_ADC_00, values, sizeof(values));
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Reading raw ADC values failed: %s", esp_err_to_name(err));
        return;
    }

    printf("[%llu ms] RAW_ADC", (unsigned long long)timestamp_ms());
    for (size_t i = 0; i < sizeof(values); ++i) {
        printf(" ADC%02u=0x%02X", (unsigned)i, (unsigned)values[i]);
    }
    putchar('\n');
}

static void dump_controller_data(void)
{
    static const char *const register_names[] = {
        "x_channels", "y_channels", "scan_count", "touch_threshold_x",
        "touch_threshold_y", "active_period_l", "active_period_h",
        "idle_period_l", "idle_period_h", "idle_timeout", "hysteresis",
        "debounce_up", "debounce_down", "base_interval_l", "base_interval_h",
        "base_positive_filter", "base_negative_filter", "filter_type",
        "filter_strength", "base_filter_type", "base_filter_strength",
        "large_activation_threshold_l", "large_activation_threshold_h",
        "horizontal_swipe_distance", "vertical_swipe_distance",
        "swipe_hold_boundary", "tap_distance", "distance_between_taps",
        "tap_hold_time_l", "tap_hold_time_h", "gesture_click_time",
        "swipe_hold_threshold", "minimum_swipe_velocity",
        "horizontal_gesture_angle", "vertical_gesture_angle", "i2c_address",
    };
    uint8_t config[sizeof(register_names) / sizeof(register_names[0])];
    uint8_t previous_mode = (uint8_t)s_active_mode;
    esp_err_t err = write_register(REG_MODE, MTCH_MODE_RAW_ADC);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Could not enter raw ADC mode for dump: %s", esp_err_to_name(err));
        return;
    }
    vTaskDelay(pdMS_TO_TICKS(20));

    printf("[%llu ms] CONTROLLER_CONFIG\n", (unsigned long long)timestamp_ms());
    err = read_registers(REG_NUMBER_OF_X_CHANNELS, config, sizeof(config));
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Reading controller configuration failed: %s", esp_err_to_name(err));
    } else {
        for (size_t i = 0; i < sizeof(config); ++i) {
            printf("  0x%02X %-30s %u (0x%02X)\n",
                   (unsigned)(REG_NUMBER_OF_X_CHANNELS + i),
                   register_names[i],
                   (unsigned)config[i],
                   (unsigned)config[i]);
        }
    }

    print_sensor_values();
    print_raw_adc_values();
    err = write_register(REG_MODE, previous_mode);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Could not restore %s mode after dump: %s",
                 mode_name(s_active_mode), esp_err_to_name(err));
        s_active_mode = MTCH_MODE_RAW_ADC;
        return;
    }
    printf("[%llu ms] Restored %s mode\n",
           (unsigned long long)timestamp_ms(), mode_name(s_active_mode));
}

static int command_mode(int argc, char **argv)
{
    if (argc != 2) {
        printf("Usage: mode standby|gesture|touch|full|raw\n");
        return 1;
    }

    static const struct {
        const char *name;
        mtch_mode_t mode;
    } modes[] = {
        {"standby", MTCH_MODE_STANDBY},
        {"gesture", MTCH_MODE_GESTURE},
        {"touch", MTCH_MODE_TOUCH},
        {"full", MTCH_MODE_FULL},
        {"raw", MTCH_MODE_RAW_ADC},
    };

    for (size_t i = 0; i < sizeof(modes) / sizeof(modes[0]); ++i) {
        if (strcmp(argv[1], modes[i].name) == 0) {
            atomic_store(&s_requested_mode, modes[i].mode);
            printf("Requested %s mode\n", modes[i].name);
            return 0;
        }
    }

    printf("Unknown mode '%s'. Use standby, gesture, touch, full, or raw.\n", argv[1]);
    return 1;
}

static int command_dump(int argc, char **argv)
{
    (void)argv;
    if (argc != 1) {
        printf("Usage: dump\n");
        return 1;
    }
    atomic_store(&s_dump_requested, true);
    printf("Controller dump queued\n");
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
    repl_config.prompt = "mtch6102>";

    /* Installs the UART0 driver, routes stdio through it, and initializes the
     * console. esp_console_init() must not be called separately: a second
     * console initialization returns ESP_ERR_INVALID_STATE and aborts here. */
    esp_err_t err = esp_console_new_repl_uart(&uart_config, &repl_config, &repl);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Console REPL unavailable: %s; continuing without a shell",
                 esp_err_to_name(err));
        return;
    }

    register_console_command("mode", "Select standby, gesture, touch, full, or raw mode",
                             command_mode);
    register_console_command("dump", "Print configuration, sensor, and raw ADC data",
                             command_dump);

    err = esp_console_start_repl(repl);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Starting the console REPL failed: %s", esp_err_to_name(err));
        return;
    }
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
        .device_address = MTCH_I2C_ADDRESS,
        .scl_speed_hz = I2C_FREQUENCY_HZ,
    };
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &device_config, &s_sensor));
}

static void reset_controller(void)
{
    const gpio_config_t reset_config = {
        .pin_bit_mask = 1ULL << MTCH_RESET_GPIO,
        .mode = GPIO_MODE_OUTPUT,
        .pull_up_en = GPIO_PULLUP_DISABLE,
        .pull_down_en = GPIO_PULLDOWN_DISABLE,
        .intr_type = GPIO_INTR_DISABLE,
    };
    ESP_ERROR_CHECK(gpio_config(&reset_config));
    ESP_ERROR_CHECK(gpio_set_level(MTCH_RESET_GPIO, 0));
    vTaskDelay(pdMS_TO_TICKS(10));
    ESP_ERROR_CHECK(gpio_set_level(MTCH_RESET_GPIO, 1));
    vTaskDelay(pdMS_TO_TICKS(120));
}

static void print_touch_and_gesture_events(void)
{
    uint8_t data[6];
    esp_err_t err = read_registers(REG_TOUCH_STATE, data, sizeof(data));
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Reading touch/gesture registers failed: %s", esp_err_to_name(err));
        return;
    }

    const uint8_t state = data[0];
    const bool touched = (state & TOUCH_FLAG_PRESENT) != 0;
    const uint16_t x = (uint16_t)(((uint16_t)data[1] << 4) | (data[3] & 0x0F));
    const uint16_t y = (uint16_t)(((uint16_t)data[2] << 4) | ((data[3] >> 4) & 0x0F));
    const uint8_t gesture = data[4];
    static bool was_touched;
    static bool gesture_was_active;
    static bool have_position;
    static uint16_t previous_x;
    static uint16_t previous_y;
    static uint8_t previous_gesture;

    if (touched) {
        const char *event = was_touched ? "TOUCH_MOVE" : "TOUCH_START";
        if (!have_position || x != previous_x || y != previous_y || !was_touched) {
            printf("[%llu ms]    %-11s x=%u y=%u frame=%u large_activation=%s\n",
                   (unsigned long long)timestamp_ms(),
                   event,
                   (unsigned)x,
                   (unsigned)y,
                   (unsigned)TOUCH_FRAME(state),
                   (state & TOUCH_FLAG_LARGE) ? "yes" : "no");
        }
        previous_x = x;
        previous_y = y;
        have_position = true;
    } else if (was_touched) {
        printf("[%llu ms]    %-11s x=%u y=%u frame=%u\n",
               (unsigned long long)timestamp_ms(),
               "TOUCH_END",
               (unsigned)previous_x,
               (unsigned)previous_y,
               (unsigned)TOUCH_FRAME(state));
        have_position = false;
    }

    if ((state & TOUCH_FLAG_GESTURE) && gesture != 0) {
        if (!gesture_was_active || gesture != previous_gesture) {
            printf("[%llu ms] GESTURE %s code=0x%02X diagnostic=%s(%u)\n",
                   (unsigned long long)timestamp_ms(),
                   gesture_name(gesture),
                   (unsigned)gesture,
                   gesture_diagnostic_name(data[5]),
                   (unsigned)data[5]);
        }
        gesture_was_active = true;
        previous_gesture = gesture;
    } else {
        gesture_was_active = false;
    }
    was_touched = touched;
}

void app_main(void)
{
    ESP_LOGI(TAG, "MikroE-1995 Touchpad Click / MTCH6102 starting");
    initialize_i2c();
    reset_controller();

    uint8_t identity[4];
    esp_err_t err = read_registers(REG_FW_MAJOR, identity, sizeof(identity));
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Cannot communicate with MTCH6102 at 7-bit address 0x%02X: %s",
                 (unsigned)MTCH_I2C_ADDRESS, esp_err_to_name(err));
        ESP_LOGE(TAG, "Check the 3.3V, GND, SDA/SCL wiring, reset line, and I2C address.");
        return;
    }
    ESP_LOGI(TAG, "Controller firmware %u.%u, application ID 0x%02X%02X",
             (unsigned)identity[0], (unsigned)identity[1],
             (unsigned)identity[2], (unsigned)identity[3]);

    err = write_register(REG_MODE, MTCH_MODE_FULL);
    if (err != ESP_OK) {
        ESP_LOGE(TAG, "Could not enable touch + gesture mode: %s", esp_err_to_name(err));
        return;
    }
    start_console();
    printf("[%llu ms] Ready in full mode. Type 'help' for serial commands.\n",
           (unsigned long long)timestamp_ms());

    while (true) {
        if (atomic_exchange(&s_dump_requested, false)) {
            dump_controller_data();
        }

        const int requested_mode = atomic_load(&s_requested_mode);
        if (requested_mode != s_active_mode) {
            err = write_register(REG_MODE, (uint8_t)requested_mode);
            if (err != ESP_OK) {
                ESP_LOGE(TAG, "Changing to %s mode failed: %s",
                         mode_name((mtch_mode_t)requested_mode), esp_err_to_name(err));
                atomic_store(&s_requested_mode, s_active_mode);
            } else {
                s_active_mode = (mtch_mode_t)requested_mode;
                printf("[%llu ms] Mode changed to %s\n",
                       (unsigned long long)timestamp_ms(), mode_name(s_active_mode));
            }
        }

        if (s_active_mode == MTCH_MODE_RAW_ADC) {
            print_sensor_values();
            print_raw_adc_values();
            vTaskDelay(pdMS_TO_TICKS(200));
        } else {
            if (s_active_mode == MTCH_MODE_TOUCH ||
                s_active_mode == MTCH_MODE_GESTURE ||
                s_active_mode == MTCH_MODE_FULL) {
                print_touch_and_gesture_events();
            }
            vTaskDelay(pdMS_TO_TICKS(20));
        }
    }
}
