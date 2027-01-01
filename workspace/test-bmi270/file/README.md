# BMI270 BLE low-power six-DOF + gravity

ESP32 + Bosch BMI270 firmware image. Streams **acceleration + gyroscope +
estimated gravity + orientation + temperature** over BLE notifications as one
JSON `six-dof` frame per sample. **No world-frame translation** is inferred.

## Hardware

Existing sibling wiring (SparkFun BMI270 Qwiic → ESP32):

```text
BMI270 VCC → 3V3       GND → GND
SDA → GPIO21           SCL → GPIO23
BMI270 I2C address 0x68 (ADDR_SEL open; 0x69 if closed + firmware changed)
```

3.3 V only. BMI270 uploads its configuration blob on reset (`bmi270_init`).
Current `main.c` reads accel + gyro + temp; accelerometer **±4g**, gyroscope
**±2000 dps**; accelerometer scale **8192 LSB/g**, gyroscope **16.384 LSB/dps**;
temperature `23 + raw/512`, zero LSB = 23 °C.

## Configuration

- **Rate:** 50 Hz accelerometer + gyroscope + BLE output.
- **BMI270 low-power:** `PWR_CONF.adv_power_save=1`.
- **Accelerometer low-power:** `ACC_CONF.acc_filter_perf=0`, `acc_odr=odr_50`,
  `acc_bwp` averaging, `ACC_RANGE=4g`. BMI270 accelerometer low-power valid
  ODRs include 0.78 / 1.56 / 3.125 / 6.25 / 12.5 / 25 / 50 / 100 / 200 /
  400 Hz; 50 Hz selected. Bosch low-power `acc_bwp` averaging formula applies.
- **Gyroscope low-power:** `GYR_CONF.gyr_filter_perf=0`, `gyr_odr=odr_50`,
  `gyr_bwp`, `GYR_RANGE=2000`. BMI270 gyroscope low-power valid ODRs are
  **25 / 50 / 100 Hz**; 50 Hz selected; four samples acquired + averaged per
  output. Verify actual ODR + current consumption against datasheet + firmware.
- **BLE-only** classic Bluetooth disabled in `sdkconfig` when supported.

## BLE contract

```text
Device name:   BMI270-6DOF
Service UUID:  FFE0
Characteristic FFE1
Properties:    notify
Payload:       one UTF-8 JSON object per notification, <= 512 bytes
```

```json
{
  "seq": 42,
  "t": 123456,
  "acc": [0.01, -0.02, 0.99],
  "gyro": [1.5, -2.5, 3.5],
  "gravity": [0.01, -0.02, 0.99],
  "quat": [1.0, 0.0, 0.0, 0.0],
  "temp": 27.8
}
```

Units: `acc` g; `gyro` degrees/second body X/Y/Z; `gravity` unit vector in
sensor body frame (resting specific-force direction); `quat` `[w,x,y,z]` unit
sensor→world; `temp` Celsius; `t` sensor milliseconds. `gravity` + `quat` come
from **Madgwick accel+gyro filter**, not a separate BMI270 gravity register.
**No absolute gravity-only yaw**; gyro yaw can drift; absolute yaw needs a
heading reference. **No measured XYZ translation** from BMI270 accel+gyro
alone; `spatial.position` isn't emitted. Orientation accuracy depends on
calibration + filtering + mounting + sensor model + rest conditions; this isn't
medical/fall/impact reliability.

## Build + flash (ESP-IDF v6.1 / ESP32)

Requires `C:\esp\v6.1\esp-idf`, ESP-IDF tools, `C:\Espressif`, ESP32 on
**COM3** (or change port), BOOT hold / BOOT+EN if auto-reset into download
mode fails. Source `code/.opencode/skills/esp32-idf/scripts/idf-env.ps1`.

```powershell
. 'C:\Users\t11zw\OneDrive\Documents\projects\pilOt\code\.opencode\skills\esp32-idf\scripts\idf-env.ps1'
& $IdfPython $IdfPy build
& $IdfPython $IdfPy -p COM3 -b 115200 flash
& $IdfPython 'C:\Users\t11zw\OneDrive\Documents\projects\pilOt\code\.opencode\skills\esp32-idf\scripts\serial_diag.py' COM3 10
```

Only one process may own serial. Close `idf.py monitor` / VS Code monitor.
Flashing + monitoring + accuracy verification **not run in this checkout**:
ESP-IDF isn't installed + no serial device was detected; see git commits for
implementation.

**Syntax/algorithm check:** `madgwick.c` was compiled + run standalone (rest
orientation + unit gravity + unit quaternion test) with a portable C compiler;
this does not verify ESP-IDF BLE + BMI270 hardware.

## Connect actual Go backend

```powershell
cd ..\gesture-visualiser
go run ./cmd/gesture-server `
  -source ble `
  -ble-name BMI270 `
  -ble-service FFE0 `
  -ble-characteristic FFE1 `
  -ble-format six-dof `
  -ble-range 4 `
  -ble-units g `
  -addr :8080
```

Open `http://localhost:8080`. `-ble-address` can replace `-ble-name`.
`-ble-name` matching is case-insensitive substring. **No sample source
required.** The renderer uses real `spatial.orientation`; acceleration readouts,
gyro + gravity + temperature appear when emitted. `spatial.position` absent.
BLE scan/connect reconnect/backoff isn't implemented in `BLESource`; inspect
`ParseErrors` / `LastError` when integrating.

## Code

- `main/main.c`: BMI270 config + reads + JSON + BLE app
- `main/madgwick.c/.h`: accel+gyro orientation + gravity filter
- `main/ble_6dof.c/.h`: ESP32 Bluedroid BLE GATT notify
- `sdkconfig`, `sdkconfig.defaults`, `main/CMakeLists.txt`: BLE + source setup
- Backend contract: `gesture-visualiser/docs/PROTOCOL.md` `six-dof`
- Parser + rendering: `gesture-visualiser/internal/imu/sixdof.go`, `internal/source/ble.go`, `web/app.js`
