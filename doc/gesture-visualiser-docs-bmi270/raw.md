# BMI270 capabilities + data rates

Source: Bosch Sensortec **BMI270 Datasheet**, document **BST-BMI270-DS000-08**,
retrieved 2026-12-11. Relevant printed pages: 2, 4–5, 8, 28–29, 41–47,
100–101. (PDF pages can differ by header/footer; page numbers below are the
datasheet printed page numbers.)

## Six degrees of freedom — what BMI270 itself does / does not prove

**Core sensing**

- 16-bit triaxial **accelerometer** + 16-bit triaxial **gyroscope**.
- Accelerometer ranges ±2 / ±4 / ±8 / ±16 g.
- Gyroscope ranges ±125 / ±250 / ±500 / ±1000 / ±2000 dps.
- Accelerometer ODR range **0.78 Hz … 1.6 kHz**; normal/performance valid ODRs
  **12.5, 25, 50, 100, 200, 400, 800, 1600 Hz**; **low-power** valid ODRs
  **0.78, 1.56, 3.125, 6.25, 12.5, 25, 50, 100, 200, 400 Hz**.
- Gyroscope ODR **25 Hz … 6.4 kHz**; normal/performance register ODR has
  **eight valid configurations** **25, 50, 100, 200, 400, 800, 1600, 3200 Hz**;
  **6.4 kHz uses FIFO data readout** (§4.6.11); low-power **25 … 100 Hz** per
  datasheet table; always verify selected firmware mode + register configuration.
- Programmable accelerometer + gyroscope low-pass filters.
- **2 KB FIFO** for acceleration, gyroscope, timestamps, optional AUX.
- Sensor timestamps + **<40 µs** timestamp accuracy; hardware synchronization
  between accelerometer, gyroscope, optional AUX; two interrupt/sync pins.
- Fast accelerometer + gyroscope offset compensation; gyroscope sensitivity
  error compensation (CRT); configurable axis remapping for interrupt features.
- SPI + I²C; secondary I²C master for optional external sensor; optional
  OIS/Dual OIS SPI; separate auxiliary interfaces.

**What six DOF means**

Accelerometer + gyroscope provide six *inertial inputs*: three linear
acceleration components + three angular-rate components. They **do not inherently
provide measured world-frame translation XYZ or absolute orientation**. Full
six-DOF pose requires filtering + integration + calibration + drift control;
translation especially requires orientation, gravity removal, bias correction,
and external references as needed. **Orientation + position rendering in this
app is ready.** Synthetic `six_dof` is verification data. A separate
**`test BMI270` ESP32 + BMI270 `six-dof` BLE image** now implements accel +
gyro + Madgwick gravity + orientation + temperature at 50 Hz in low-power
mode; **firmware + backend source are implemented but not hardware-verified;
position XYZ remains absent; no claim of calibrated accuracy.** Real measured
**translation** producer remains unimplemented.

**Static tilt / pitch / roll**

- **Roll + pitch (tilt): yes, in principle, from gravity at rest.** When linear
  acceleration is negligible, `|a|≈1 g`, gravity direction in sensor frame can
  infer sensor orientation relative to gravity. Bosch datasheet confirms that at
  rest, an axis with gravity acting contrary to its indicated direction reads
  **positive acceleration**. Exact roll/pitch formulas + output signs require
  your mounting convention + axis remapping.
- **Roll and pitch can be distinguished; total tilt can be distinguished.**
  **No gravity-only yaw.** Rotation around gravity leaves accelerometer reading
  unchanged. Yaw needs gyroscope + drift handling + an absolute heading /
  reference (e.g. calibrated magnetometer, visual/odometry, known initial
  heading); BMI270 accelerometer + gyroscope alone doesn’t remove drift.
- **Only quasi-static.** Vibration, shaking, clench/open transients, swipes,
  throwing/catching, door knob, walking, or other linear acceleration corrupt
  gravity-based tilt estimates; filter + reject dynamic samples or fuse gyro.
- Gyro can improve dynamic roll/pitch/yaw **relative** orientation; no magnetic
  reference means no absolute heading/yaw. `test BMI270` `six-dof` emits an
  **uncalibrated Madgwick `spatial.orientation` estimate + gravity vector**;
  it is not a claim of calibrated `spatial.orientation`, absolute yaw, or
  hardware verification. No sensor in this repo emits calibrated pose.
- **Renderer scrollers** added: **Roll X** + **Pitch Y**, **manual rendered
  orientation override**, **Yaw Z disabled** with “not from gravity”. They alter
  rendering only; they don’t reorient hardware, correct mounting, or inject
  `spatial.orientation`. **Auto/X/Y/Z camera** is separate from ring
  orientation.

## Low-power mode data rate

Not a single fixed Hz. There are separate accelerometer + gyroscope low-power
configurations, and separate **accelerometer-only** vs accelerometer+gyroscope
power configurations. Also confirm BLE isn’t throttling / resampling.

### Accelerometer low-power mode

On BMI270 accelerometer low-power mode:

```text
PWR_CONF.adv_power_save       = 1
ACC_CONF.acc_filter_perf      = 0   (power-optimised / low-power filter)
ACC_CONF.acc_odr              = selected ODR code
ACC_CONF.acc_bwp              = selected averaging factor (0..7)
```

`PWR_CONF.fifo_self_wakeup` may matter if FIFO + advanced power saving are used;
check datasheet. **Low-power mode has ten valid accelerometer ODRs**, not just
one. Output rate equals configured `ACC_CONF.acc_odr`; actual BLE streaming
rate can be lower + must not exceed/sample accelerometer ODR incorrectly.

| `ACC_CONF.acc_odr` code | output data rate |
|---|---:|
| `0x01` `odr_0p78` | **0.78125 Hz** (25/32) |
| `0x02` `odr_1p5` | **1.5625 Hz** (25/16) |
| `0x03` `odr_3p1` | **3.125 Hz** (25/8) |
| `0x04` `odr_6p25` | **6.25 Hz** (25/4) |
| `0x05` `odr_12p5` | **12.5 Hz** (25/2) |
| `0x06` `odr_25` | **25 Hz** |
| `0x07` `odr_50` | **50 Hz** |
| `0x08` `odr_100` | **100 Hz** |
| `0x09` `odr_200` | **200 Hz** |
| `0x0a` `odr_400` | **400 Hz** |
| `0x00`, `0x0b`, `0x0c`, `0x0d`, `0x0e`, `0x0f` | reserved in low-power mode |
| `0x0b` `odr_800`, `0x0c` `odr_1k6` | valid in **normal/performance**, not low-power |

**Cannot infer actual ODR from “BMI270 low power mode” alone.** It is selected
by register configuration. If nothing is configured explicitly, inspect MCU
firmware; Bosch reset `ACC_CONF=0xA8` corresponds to `odr_100` +
`norm_avg4`, accelerometer **normal** filter mode; this app’s BLE source does
not itself configure BMI270 registers. The sibling `test BMI270` ESP32 project
uses accelerometer `BMI2_ACC_ODR_100HZ`, `BMI2_ACC_NORMAL_AVG4`,
`BMI2_PERF_OPT_MODE`, i.e. **normal/performance 100 Hz**, **not** BMI270
low-power mode; its serial streaming rate is separately selected. This app’s
sample source defaults to synthetic **100 Hz**, independent of BMI270 hardware.

### Gyroscope low-power mode

```text
PWR_CONF.adv_power_save = 1
GYR_CONF.gyr_filter_perf = 0
GYR_CONF.gyr_odr         = selected ODR code
```

**Three valid ODR configurations only:**

| output data rate | what happens |
|---|---|
| **25 Hz** | duty-cycled; active phase acquires **4 samples**, output = average |
| **50 Hz** | duty-cycled; active phase acquires **4 samples**, output = average |
| **100 Hz** | duty-cycled; active phase acquires **4 samples**, output = average |

Other `gyr_odr` values are reserved in gyroscope low-power mode. **Maximum
gyroscope low-power output rate = 100 Hz**, not 400/800/1600/3200/6400 Hz.

### Accelerometer averaging in low-power mode

```text
averaged_samples = 2^(Val(acc_bwp))
skipped_samples  = (1600 / ODR) - averaged_samples
```

More averaged samples lowers noise + uses more active-phase power. Confirm
allowed `acc_bwp` + ODR combinations + current consumption for your firmware;
datasheet table + `ACC_CONF` register map are authoritative.

## Other built-in BMI270 features (wrist-oriented; not these finger scenarios automatically)

Verified advanced features include:

- **Motion:** Significant motion; Any motion; Motion detect; No motion;
  Stationary detect.
- **Wrist wear wakeup.**
- **Wrist wear navigation gesture detector:** **Push arm down**, **Pivot up**,
  **Wrist jiggle**, **Flick in/out**. (These are built-in wrist features, not
  automatic finger-ring clench/open/swipe/door-knob recognition.)
- **Steps:** wrist-worn **step counter** + **step detector**.
- **Activity:** **Activity change recognition** (e.g. walking↔running);
  activity recognition reports **unknown / still / walking / running**; change
  notifications can accompany step-detector interrupts.

**Finger-ring gesture samples in this app are synthetic scenario rendering +
templates for the included DTW matcher.** Clench fist, open hand, swipes,
shake, wave, push+open, pull+catch, door knob, etc. are **not** claims that
BMI270 has same-named on-chip classifier. Build + validate a calibrated
finger-ring dataset + classifier. Candidate simple recognition in this app is
**acceleration-only DTW 1-NN**, not full 6DOF; real gestures may need orientation
+ translation channels + per-user calibration + rate matching.

## Accelerometer / gyroscope data format notes

- BMI270 acceleration + gyroscope outputs are **16-bit two’s complement**;
  read LSB then MSB (accelerometer shadowing); output in sensor body frame.
- Accelerometer sensitivity depends on range: **16384 LSB/g at ±2g**, halving
  at ±4g / ±8g / ±16g → **8192 / 4096 / 2048 LSB/g**. Backend
  `bmi270-int16`, `accel-gyro-int16`, range/scaling flags implement accel
  scaling; **gyro scaling + orientation fusion are not currently implemented**.
- `accel-gyro-int16` accepts accel XYZ + gyro XYZ int16 LE but currently
  **ignores gyroscope**. It cannot provide translation + 6DOF orientation by
  itself.
- Other accepted acceleration payloads + acceleration rendering remain; real
  `spatial` requires a calibrated producer.
