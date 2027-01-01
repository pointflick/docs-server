/* BLE GATT notify service for BMI270 six-dof + gravity + orientation JSON.
 *
 * Service 0xFFE0, characteristic 0xFFE1 (notify), device name BMI270-6DOF.
 * Payload = one JSON object per notification; see docs in gesture-visualiser
 * docs/PROTOCOL.md `six-dof`. Acceleration g; gyroscope deg/s; gravity unit;
 * quaternion [w,x,y,z]; temp C. BLE + accelerometer + gyroscope are NOT
 * absolute world translation. Low-power operation configured in main.c.
 */

#include "ble_6dof.h"

#include <string.h>

#include "esp_bt.h"
#include "esp_bt_defs.h"
#include "esp_bt_main.h"
#include "esp_bt_device.h"
#include "esp_err.h"
#include "esp_gap_ble_api.h"
#include "esp_gatt_common_api.h"
#include "esp_gatts_api.h"
#include "esp_log.h"
#include "esp_system.h"

#define BLE_TAG "bmi270_ble"
#define BLE_DEVICE_NAME "BMI270-6DOF"
#define BLE_SERVICE_UUID16 0xFFE0
#define BLE_CHAR_UUID16    0xFFE1
#define BLE_APP_ID 0
#define BLE_NUM_HANDLES 4
#define BLE_MAX_JSON 512

static bool s_connected = false;
static bool s_notifications_enabled = false;
static uint16_t s_conn_id = 0;
static uint16_t s_service_handle = 0;
static uint16_t s_char_handle = 0;
static uint16_t s_cccd_handle = 0;
static esp_gatt_if_t s_gatts_if = ESP_GATT_IF_NONE;
/* Bluetooth 16-bit UUID FFE0 expanded to full 128-bit UUID, little-endian. */
static uint8_t s_service_uuid[16] = {
    0xfb, 0x34, 0x9b, 0x5f, 0x80, 0x00, 0x00, 0x80,
    0x00, 0x10, 0x00, 0x00, 0xe0, 0xff, 0x00, 0x00,
};

static esp_ble_adv_data_t s_adv_data = {
    .set_scan_rsp = false,
    .include_name = true,
    .include_txpower = false,
    .min_interval = 0,
    .max_interval = 0,
    .appearance = 0x00,
    .manufacturer_len = 0,
    .p_manufacturer_data = NULL,
    .service_data_len = 0,
    .p_service_data = NULL,
    .service_uuid_len = sizeof(s_service_uuid),
    .p_service_uuid = s_service_uuid,
    .flag = (ESP_BLE_ADV_FLAG_GEN_DISC | ESP_BLE_ADV_FLAG_BREDR_NOT_SPT),
};

static esp_ble_adv_params_t s_adv_params = {
    .adv_int_min = 0x20,
    .adv_int_max = 0x40,
    .adv_type = ADV_TYPE_IND,
    .own_addr_type = BLE_ADDR_TYPE_PUBLIC,
    .channel_map = ADV_CHNL_ALL,
    .adv_filter_policy = ADV_FILTER_ALLOW_SCAN_ANY_CON_ANY,
};

static void start_advertising(void) {
    esp_err_t err = esp_ble_gap_start_advertising(&s_adv_params);
    if (err != ESP_OK) {
        ESP_LOGW(BLE_TAG, "advertising start failed: %s", esp_err_to_name(err));
    }
}

static void gap_event_handler(esp_gap_ble_cb_event_t event, esp_ble_gap_cb_param_t *param) {
    (void)param;
    switch (event) {
    case ESP_GAP_BLE_ADV_DATA_SET_COMPLETE_EVT:
        start_advertising();
        break;
    case ESP_GAP_BLE_ADV_START_COMPLETE_EVT:
        if (param->adv_start_cmpl.status != ESP_BT_STATUS_SUCCESS) {
            ESP_LOGW(BLE_TAG, "advertising failed status=%d", param->adv_start_cmpl.status);
        } else {
            ESP_LOGI(BLE_TAG, "advertising as %s service=0xFFE0 char=0xFFE1", BLE_DEVICE_NAME);
        }
        break;
    default:
        break;
    }
}

static void add_characteristic(uint16_t service_handle) {
    esp_bt_uuid_t char_uuid = {0};
    char_uuid.len = ESP_UUID_LEN_16;
    char_uuid.uuid.uuid16 = BLE_CHAR_UUID16;

    esp_attr_value_t attr_val = {0};
    attr_val.attr_max_len = BLE_MAX_JSON;
    attr_val.attr_len = 0;
    attr_val.attr_value = NULL;

    esp_err_t err = esp_ble_gatts_add_char(
        service_handle,
        &char_uuid,
        0, /* reads not needed; notifications only */
        ESP_GATT_CHAR_PROP_BIT_NOTIFY,
        &attr_val,
        NULL);
    if (err != ESP_OK) {
        ESP_LOGE(BLE_TAG, "add characteristic failed: %s", esp_err_to_name(err));
    }
}

static void add_cccd(uint16_t service_handle) {
    esp_bt_uuid_t descr_uuid = {0};
    descr_uuid.len = ESP_UUID_LEN_16;
    descr_uuid.uuid.uuid16 = ESP_GATT_UUID_CHAR_CLIENT_CONFIG;

    esp_attr_value_t cccd_val = {0};
    uint8_t cccd_init[2] = {0, 0};
    cccd_val.attr_max_len = 2;
    cccd_val.attr_len = 2;
    cccd_val.attr_value = cccd_init;

    esp_err_t err = esp_ble_gatts_add_char_descr(service_handle, &descr_uuid, ESP_GATT_PERM_READ | ESP_GATT_PERM_WRITE, &cccd_val, NULL);
    if (err != ESP_OK) {
        ESP_LOGW(BLE_TAG, "add CCCD failed: %s", esp_err_to_name(err));
    }
}

static void gatts_event_handler(esp_gatts_cb_event_t event, esp_gatt_if_t gatts_if, esp_ble_gatts_cb_param_t *param) {
    switch (event) {
    case ESP_GATTS_REG_EVT: {
        if (param->reg.status != ESP_GATT_OK) {
            ESP_LOGE(BLE_TAG, "GATT app register failed status=%d", param->reg.status);
            break;
        }
        s_gatts_if = gatts_if;
        esp_err_t err = esp_ble_gap_set_device_name(BLE_DEVICE_NAME);
        if (err != ESP_OK) ESP_LOGW(BLE_TAG, "set name failed: %s", esp_err_to_name(err));
        {
            const uint8_t *ble_mac = esp_bt_dev_get_address();
            if (ble_mac) {
                ESP_LOGI(BLE_TAG,
                    "ESP32 BLE address %02X:%02X:%02X:%02X:%02X:%02X name=%s service=FFE0 char=FFE1",
                    ble_mac[0], ble_mac[1], ble_mac[2], ble_mac[3], ble_mac[4], ble_mac[5], BLE_DEVICE_NAME);
            }
        }

        esp_gatt_srvc_id_t service_id = {0};
        service_id.is_primary = true;
        service_id.id.inst_id = 0;
        service_id.id.uuid.len = ESP_UUID_LEN_16;
        service_id.id.uuid.uuid.uuid16 = BLE_SERVICE_UUID16;
        err = esp_ble_gatts_create_service(gatts_if, &service_id, BLE_NUM_HANDLES);
        if (err != ESP_OK) ESP_LOGE(BLE_TAG, "create service failed: %s", esp_err_to_name(err));
        break;
    }
    case ESP_GATTS_CREATE_EVT:
        if (param->create.status == ESP_GATT_OK) {
            s_service_handle = param->create.service_handle;
            add_characteristic(s_service_handle);
            /* CCCD added in ADD_CHAR_EVT; service starts after CCCD. */
        } else {
            ESP_LOGE(BLE_TAG, "service create failed status=%d", param->create.status);
        }
        break;
    case ESP_GATTS_ADD_CHAR_EVT:
        if (param->add_char.status == ESP_GATT_OK) {
            s_char_handle = param->add_char.attr_handle;
            add_cccd(s_service_handle);
        } else {
            ESP_LOGE(BLE_TAG, "add characteristic status=%d", param->add_char.status);
        }
        break;
    case ESP_GATTS_ADD_CHAR_DESCR_EVT:
        if (param->add_char_descr.status == ESP_GATT_OK) {
            s_cccd_handle = param->add_char_descr.attr_handle;
            esp_err_t err = esp_ble_gatts_start_service(s_service_handle);
            if (err != ESP_OK) ESP_LOGW(BLE_TAG, "start service failed: %s", esp_err_to_name(err));
        }
        break;
    case ESP_GATTS_CONNECT_EVT:
        s_connected = true;
        s_conn_id = param->connect.conn_id;
        s_gatts_if = gatts_if;
        s_notifications_enabled = false;
        ESP_LOGI(BLE_TAG, "central connected conn_id=%u", s_conn_id);
        /* Keep advertising off while one central is connected. */
        break;
    case ESP_GATTS_DISCONNECT_EVT:
        s_connected = false;
        s_notifications_enabled = false;
        ESP_LOGI(BLE_TAG, "central disconnected; advertising again");
        start_advertising();
        break;
    case ESP_GATTS_WRITE_EVT:
        if (param->write.handle == s_cccd_handle && param->write.len >= 2) {
            s_notifications_enabled = (param->write.value[0] & 0x01u) != 0; /* CCCD notify bit */
            ESP_LOGI(BLE_TAG, "notifications %s", s_notifications_enabled ? "enabled" : "disabled");
        }
        if (param->write.need_rsp) {
            esp_ble_gatts_send_response(
                gatts_if,
                param->write.conn_id,
                param->write.trans_id,
                ESP_GATT_OK,
                NULL);
        }
        break;
    case ESP_GATTS_MTU_EVT:
        ESP_LOGI(BLE_TAG, "MTU=%u", param->mtu.mtu);
        break;
    default:
        break;
    }
}

void ble_6dof_init(void) {
    esp_err_t err;

    /* BLE only; release classic BT memory on ESP32 where supported. */
#ifdef CONFIG_BT_CLASSIC_ENABLED
    (void)esp_bt_controller_mem_release(ESP_BT_MODE_CLASSIC_BT);
#endif

    esp_bt_controller_config_t bt_cfg = BT_CONTROLLER_INIT_CONFIG_DEFAULT();
    err = esp_bt_controller_init(&bt_cfg);
    if (err != ESP_OK && err != ESP_ERR_INVALID_STATE) {
        ESP_LOGE(BLE_TAG, "controller init: %s", esp_err_to_name(err));
        return;
    }
    err = esp_bt_controller_enable(ESP_BT_MODE_BLE);
    if (err != ESP_OK && err != ESP_ERR_INVALID_STATE) {
        ESP_LOGE(BLE_TAG, "controller enable: %s", esp_err_to_name(err));
        return;
    }
    err = esp_bluedroid_init();
    if (err != ESP_OK && err != ESP_ERR_INVALID_STATE) {
        ESP_LOGE(BLE_TAG, "bluedroid init: %s", esp_err_to_name(err));
        return;
    }
    err = esp_bluedroid_enable();
    if (err != ESP_OK && err != ESP_ERR_INVALID_STATE) {
        ESP_LOGE(BLE_TAG, "bluedroid enable: %s", esp_err_to_name(err));
        return;
    }

    err = esp_ble_gap_register_callback(gap_event_handler);
    if (err != ESP_OK) ESP_LOGW(BLE_TAG, "gap register: %s", esp_err_to_name(err));
    err = esp_ble_gatts_register_callback(gatts_event_handler);
    if (err != ESP_OK) ESP_LOGW(BLE_TAG, "gatts register: %s", esp_err_to_name(err));
    err = esp_ble_gatts_app_register(BLE_APP_ID);
    if (err != ESP_OK) ESP_LOGW(BLE_TAG, "app register: %s", esp_err_to_name(err));
    err = esp_ble_gatt_set_local_mtu(517);
    if (err != ESP_OK) ESP_LOGW(BLE_TAG, "set MTU: %s", esp_err_to_name(err));

    err = esp_ble_gap_config_adv_data(&s_adv_data);
    if (err != ESP_OK) ESP_LOGW(BLE_TAG, "adv config: %s", esp_err_to_name(err));
}

void ble_6dof_send_json(const char *json) {
    if (!json || !s_connected || !s_notifications_enabled || !s_char_handle) return;

    const size_t len = strlen(json);
    if (len == 0) return;
    if (len > BLE_MAX_JSON - 1) {
        ESP_LOGW(BLE_TAG, "JSON frame too long (%u); dropping", (unsigned)len);
        return;
    }

    /* send_indicate() with need_confirm=false sends a notification. */
    esp_err_t err = esp_ble_gatts_send_indicate(
        s_gatts_if,
        s_conn_id,
        s_char_handle,
        (uint16_t)len,
        (uint8_t *)json,
        false);
    if (err != ESP_OK) {
        ESP_LOGW(BLE_TAG, "notify failed: %s", esp_err_to_name(err));
    }
}

bool ble_6dof_connected(void) { return s_connected; }
bool ble_6dof_notifications_enabled(void) { return s_notifications_enabled; }
