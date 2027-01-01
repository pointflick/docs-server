# Ring firmware — hardware tests (EFR32BG27 + SI-DBG1015A)

{% status design %}

Purpose: bring-up firmware for the ring flex PCBA (`pcba/ring`, master
`ring.kicad_pcb` / `ring.kicad_sch` — if this file and the board disagree,
the board wins). One image per hardware feature, selected at build time by
`RING_TEST_ID` (1–7). Target SoC is `U7` = **EFR32BG27C140F768IM40-B**
(QFN40, B.Cu). Design facts are canonical in `pcba/ring/pcb-v2.md`;
this file only maps them to pins, wiring and test procedures.

## Wiring — read this first (DBG1015A → ring J2)

The ring has **no Mini Simplicity connector and no RESET on J2**. `J2` is
four bare B.Cu tag pads (`SWD_TagPads_4P_1.27mm`, 1.27 mm pitch). Connect
the DBG1015A (BRD1015A) **breakout pads** (or cut one end off the supplied
10-pin Mini Simplicity ribbon — prefer the breakout pads) with short
flying leads / a tag-connect style fixture:

| DBG1015A breakout (Mini pin) | → ring pad | net | U7 pin |
|---|---|---|---|
| `GND` (2) | `J2.4` | `GND` | — |
| `SWDIO/C2D` (7) | `J2.3` | `/SWDIO` | PA02 (U7.23) |
| `SWCLK/C2CK` (8) | `J2.2` | `/SWDCLK` | PA01 (U7.22) |
| `VTARGET` (1) | `J2.1` | `3V` rail (sense only, see Power) | U4.1 / U7.32,36 |
| `RST` (3), `SWO` (6), `VCOM_RX` (4), `VCOM_TX` (5), `PTI_FRAME` (9), `PTI_DATA` (10) | — | **leave unconnected** | — |

![J2 SWD tag pads reference — horizontally mirrored](doc/j2-pads-ref.png)

*Reference (`doc/j2-pads-ref.png`, horizontally mirrored): the `J2` strip
reads left→right **`TP2` (`RESET`) → 1‑3V → 2‑SWCLK → 3‑SWDIO → 4‑GND**;
the board labels in this flipped image read mirrored — go by the pad order,
not the mirrored text. U7 (BG27, QFN40) is shown for orientation.*

- In the reference view below the table (horizontally mirrored) the `J2`
  strip reads left→right **`TP2` (`RESET`), 1‑3V, 2‑SWCLK, 3‑SWDIO, 4‑GND**;
  on the unmirrored board that is **4‑GND, 3‑SWDIO, 2‑SWCLK, 1‑3V** (pads
  at x offsets −1.905 / −0.635 / +0.635 / +1.905 from the J2 centre;
  verify pad 1 with a meter against `TP2`/`U4.1` continuity before first
  power — there is no silkscreen).
- **RESET is not on J2.** `U7.11 RESETn` only reaches the Ø1.0 B.Cu test
  pad `TP2.1`. Do not wire DBG `RST` anywhere for normal flashing; use it
  only as a light-pressure probe on TP2 (TP2 sits over U5 pads 5/6 —
  pcb-v2 §10). SWD connect/halt works without it.
- **Logs are RTT, not VCOM.** The ring breaks out no UART, so DBG
  `VCOM_RX/TX` go nowhere. All tests log via SEGGER RTT over the same
  SWD connection (J-Link RTT Viewer / Studio RTT console). That is the
  "serial" output for every test below.

## Power — 5 V at J1, 3 V is made on-board (never 5 V at J2)

| source | where | set DBG1015A power switch | notes |
|---|---|---|---|
| **Cell fitted** (normal) | — (BAT1) | **OFF (sensing, LED off)** | Board makes its own 3.0 V (`U4` TPS7A0230 from the cell node). `VTARGET` only senses J2.1. |
| **No cell (bench flash)** | **5.0 V at J1.1** (`/5V_IN`, regulated, current-limit ≈100 mA) | **OFF (sensing, LED off)** | 5 V → `Q3` reverse FET → `U1` BQ25101 charger → 3.8 V node → `U4` → 3 V. Cell-less the board runs from the charger's CV output until its ~10 h safety timer (pcb-v2 §6) — a bench session is fine. J1.2 = GND. |
| DBG sourcing (fallback only) | DBG switch ON → fixed **3.3 V** on `VTARGET` | ON (green LED) | Only with J1 unpowered **and** no cell influence expected. This back-feeds the `3V` rail / `U4` output — last resort, not the bench default. Expect `VBAT_SENSE` and charge readings to be meaningless in this mode. |
| **GND — bench 5 V supply** | **J1.2** (pogo GND pad) ↔ external 5 V supply **GND** | — | Return for the J1.1 5 V feed. J1 has two pads: pad 1 = `+5V` (`/5V_IN`), pad 2 = `GND`. |
| **GND — DBG1015A** | **J2.4** (tag pad 4) ↔ DBG1015A breakout **GND** (Mini pin 2) | — | The only ground the J-Link sees; without it SWD cannot work. |
| **GND — common tie** | J1.2 GND + J2.4 GND + DBG1015A GND + bench supply GND **all tied together** | — | Single-point common ground for bench flashing. |
| **Cell return** | `BAT1.2` = `/BAT-` (cell negative) | — | Goes through `U8` + `Q2` low-side protection to `GND` — **do not tie `/BAT-` to `GND`** and do not connect the cell while on J1 5 V / DBG sourcing. |

Rules that prevent damage:

- **GND connections:** tie together **J1.2** (pogo GND), **J2.4** (SWD GND),
  the DBG1015A breakout **GND**, and the external 5 V supply **GND** at one
  common point. `BAT1.2` is `/BAT-` (cell negative, switched by U8/Q2) — never
  short `/BAT-` to `GND`.
- **Never put 5 V on J2 or `VTARGET`.** DBG sensing range is 1.8–3.6 V
  (absolute max 5 V); the ring's `3V` rail is 3.0 V nominal.
- **Never switch DBG sourcing ON while the cell or J1 5 V powers the ring**
  (UG548: two sources fight; red LED = refused/failed).
- Board rails (pcb-v2 §6): `5V` (J1 via Q3) → charger `U1` → cell node
  `3.8V` → `U4` 3.0 V → `3V` (MCU IOVDD/VREGVDD, BMI270, RGB, IR anode,
  J2.1) → U7 internal buck → `1.8V` (RF rails). 4.2 V cell max exceeds
  both the BG27 (3.8 V) and BMI270 (3.6 V) limits — that is why nothing
  external may feed the SoC directly.
- First power: current-limit the J1 supply (≈100 mA), DBG switch OFF,
  meter J2.1 = ≈3.0 V before running J-Link.

## Board pin map (canonical nets, from `ring.kicad_sch` netlist)

| function | net | U7 pin | firmware |
|---|---|---|---|
| RGB LED D3 red (R14 270 Ω) | `/LED_R` | PA03 · U7.24 | push-pull / TIMER1 CC0, active high |
| RGB green (R15 470 Ω) | `/LED_G` | PA04 · U7.25 | TIMER1 CC1 |
| RGB blue (R16 430 Ω) | `/LED_B` | PA05 · U7.26 | TIMER1 CC2 |
| IR LED D1 (SFH4646, anode = 3V, via R7 24 Ω to Q1 drain) | `/IR_PWM_DRIVE` | PC03 · U7.4 | TIMER0 40 kHz, 20 % duty, gated |
| Tactile switch SW1 B3U-1100P (SW1.1 → pin, SW1.2/3 → GND) | `/TOUCH_INT` | PC02 · U7.3 | input + internal pull-up, **active low** |
| BMI270 U5 SDA (R9 4.7 kΩ to 3V) | `/I2C_SDA` | PC06 · U7.7 | I2C0 SDA |
| BMI270 SCL (R8 4.7 kΩ to 3V) | `/I2C_SCL` | PC07 · U7.8 | I2C0 SCL; addr 0x68 (SDO=GND, CSB=3V) |
| BMI270 INT1 / INT2 | `/IMU_INT1`, `/IMU_INT2` | PC00 · U7.1 / PC01 · U7.2 | input (test 7 polls; INT unused) |
| Battery divider R1 1.5 MΩ / R2 1 MΩ → cell ×0.4 | `/VBAT_SENSE` | PB00 · U7.20 | IADC input only (max pin 1.8 V) |
| Charger status (R4 10 kΩ to 3V fitted — **no internal pull-up**) | `/CHG_STAT` | PB01 · U7.19 | input, **low = charging** |
| Cell NTC TH1 10 kΩ B3380 (charger TS bias) | `/TS_NTC` | PD00 · U7.40 | IADC input only — **never drive** (TTDM, pcb-v2 §6) |
| HFXO 38.4 MHz Y1 (no load caps) | `/XC1`, `/XC2` | U7.9, U7.10 | CTUNE ≈6.7 pF bank; trim per pcb-v2 §Clock |
| RF2G4_IO → π-match C12/L1/L3 → ANT1 | `/ANT` | U7.14 | **No series DC block on this board** (pcb-v2 open item 14) — keep default (+8 dBm) PA for tests 4/5/7; do not select the 0 dBm PA stage until the block exists |
| SWD | `J2.2`/`J2.3` | PA01/PA02 · U7.22/23 | DBG1015A, see Wiring |

Unused spares (leave as inputs): PA00, PA06–PA08, PB02–PB04, PC04, PC05,
PD01 (no-connect — floating input only), PD02, PD03.

## Tests (one flash each: `RING_TEST_ID` = n)

Every test: RTT log banner at boot, RGB/error signalling as noted, errors
logged (never silent). Stage colours (`board_stage`, ring_board): purple
blink = booting, green pulse = healthy/alive, red blink = fault,
blue blink = BLE advertising (awaiting central), green solid = BLE
connected, amber blink = busy. Tests that own the LED (1 rainbow, 2, 6)
override stages with explicit colours. Pure logic (HSV, epoch/+8 h IR
payload, battery divider, NTC estimate, touch classifier) lives in
`app/ring_logic.h` and is covered by host unit tests
(`scripts\host-test.ps1`, 49 checks).

Bluetooth TX power: never lowered in firmware — stack range is
−3…+8 dBm (`SL_BT_CONFIG_MIN/MAX_TX_POWER`) and boot logs the selected
setting via `sl_bt_system_get_tx_power_setting`. The 0 dBm PA stage must
not be selected on this board until the series DC block exists
(pcb-v2 open item 14): `RF2G4_IO` is DC-shorted to GND through L1+L3,
which the 0 dBm PA (AN930.2 mandatory 18 pF) is not designed for —
expect PA stress/damage and severe harmonics, not a clean low-power mode.

Build/flash per test, e.g.:

```powershell
.\scripts\build-flash.ps1 -Test 1 -Action BuildFlash
.\scripts\build-flash.ps1 -Test 7 -Action Flash   # after a build
```

| # | file | pass behaviour | RTT log |
|---|---|---|---|
| 1 | `tests/test01_rgb.c` | Slow rainbow cycle on D3 (hue sweep ~7 s/rev, software-balanced for the weak blue) | hue + duty each step |
| 2 | `tests/test02_battery.c` | 1 Hz sample: cell mV (divider ×2.5), `CHG_STAT`, TS mV + estimated °C. RGB: green blink = discharging ok, amber = charging, red = <3.0 V | `vbat=…mV chg=… ts=…mV t≈…C` |
| 3 | `tests/test03_ir40k.c` | 40 kHz pulse-distance frame (pcb-v2 §IR): start 500 µs + 2 ms, 32 bits LSB-first (500 µs mark, 500 µs=0 / 1 ms=1), end mark. Payload = `(uint32)(epoch_utc + 8*3600)` — the UTC epoch shifted to UTC+8 wall time, every 2 s | payload hex/dec + SGT clock reading |
| 4 | `tests/test04_ble_echo.c` | BLE advertises `pilOt-RING-T4`; pairable (Just Works + bonding). Write to FFE1 → notified back verbatim prefixed `OK `. Green blink per echo | connect/pair/write events |
| 5 | `tests/test05_ble_range.c` | Once connected, ring notifies a UTF-8 beacon every second: `t5 up=<uptime_ms>ms seq=<n> rx=<n> echoed=<n>`; a central write (any text) gets `pong "<text>" up=<ms>ms rx=<n> echoed=<n>` | one `[t5] up=… beacon seq=… notify=ok` line per second + write/pong lines |
| 6 | `tests/test06_touch.c` | SW1 press classification with 20 ms debounce: single click → green flash; hold ≥800 ms → blue while held; double-click (<350 ms gap) → red double-flash | `event=single\|hold\|double` |
| 7 | `tests/test07_bmi_ble.c` | BMI270 ±4 g / ±2000 dps @ 50 Hz → Madgwick gravity/quat → `six-dof` JSON notifications, service FFE0 / char FFE1, name `pilOt-BMI270-ring` (contains `BMI270`, so gesture-visualiser `-ble-bmi270` finds it unchanged) | I2C probe result, per-100-sample acc/gyro line |
| 8 | `tests/test08_ota.c` | BLE OTA receiver bring-up: advertises `pilOt-RING-T8`, answers `OTA HELLO`, accepts `OTA BEGIN`/DATA/`OTA END` from `scripts\ble_ota.py` (see BLE OTA), non-OTA text is echoed as `OK <text>` | OTA state transitions, echo lines |

### Verify each test

Flash the test, watch RTT (the dev-board IDE log for the run, or J-Link
RTT Viewer), and confirm the boot banner first: every test logs
`[board] init ok` then `[ring] boot test=<n>`. Then follow the test's
steps; the pass line is the RTT/LED/phone evidence named in the last step.

#### Test 1 — RGB rainbow

1. Confirm RTT `[t1] rainbow start`, then `[t1] hue=… rgb=(r,g,b)` every
   ~1.2 s (every 60 hue steps).
2. Watch D3 for one full revolution (~7.2 s: 360 steps × 20 ms):
   red → yellow → green → cyan → blue → magenta → red. Each channel in
   turn is the dominant colour; the logged `rgb` triple matches the seen
   colour family.
3. Blue appears as on/off segments (duty-boosted because blue Vf barely
   conducts at 3 V), never a dim mid-tone, and no segment is dark.
4. Fail signs: a channel never lights (that LED leg/R), or a frozen
   colour with hue lines stopped (main loop stalled).

#### Test 2 — Battery / charger / NTC

1. Confirm one RTT line per second:
   `[t2] vbat=…mV pin=…mV chg=… ts=…mV t~=…C`.
2. Measure the cell with a DMM at BAT1: `vbat` matches within a few %
   (a constant offset on the first article is the IADC reference
   calibration), and `pin` reads ≈ 0.4 × `vbat` (R1/R2 divider).
3. State checks: cell only → `chg=not-charging`, green blink per sample;
   J1 5.0 V feeding a charging cell → `chg=CHARGING`, amber; force
   `vbat < 3000` → red. `t~` sits near ambient at room temperature, and
   `[t2] WARN cell hot` + red appears above 45 °C estimated.
4. Fail signs: `vbat` ≈ 0 or ≈ 2.5× the DMM reading (divider/IADC mux),
   or `chg` stuck in one state regardless of J1 (PB01 / R4).

#### Test 3 — IR 40 kHz beam

1. Confirm the boot anchor `[t3] IR anchor epoch_utc=… (+8h payload
   base=…)`, then every 2 s `[t3] sent payload=… sgt=HH:MM:SS` with a
   green pulse per frame; payload increases by 2 between frames (1 s
   per bit-time of wall clock, frame every 2 s).
2. Aim D1 (SFH4646) at an external TSOP38240 receiver (Vcc 3.3 V, GND
   common, OUT to a scope/MCU) from ≤ 1 m in a darkish room.
3. Pass: the receiver decodes the 32-bit LSB-first integer equal to the
   RTT payload, and seconds-since-midnight in the payload reads as the
   UTC+8 wall time (offset from the phone clock equals the delay since
   the build-time anchor — rebuild to re-anchor).
4. Sweep distance/angle until decoding stops (range limit); between
   frames D1 is dark (no idle carrier).
5. Fail signs: nothing decodes (check the 40 kHz gate at Q1 with a
   scope, and that the receiver is a 40 kHz TSOP38240, not 38 kHz).

#### Test 4 — BLE echo (nRF Connect)

1. Confirm RTT `[ble] system_boot`, then
   `[ble] advertising as 'pilOt-RING-T4'`, and the blue advertising
   blink. The device is connectable from this point; no pairing step is
   needed before connecting (bonding happens on request, Just Works).
2. In **nRF Connect** (phone app): open the **Scanner** tab, tap
   **Scan**, and tap **Connect** on `pilOt-RING-T4`. If it is absent,
   re-check the advertising RTT line/blue blink and scan again within
   ~2 m. (Serial Bluetooth Terminal targets the Nordic UART profile and
   cannot pick FFE1 — use nRF Connect for this test.)
3. Wait for service discovery, then expand service **`FFE0`**
   (`0000FFE0-…` "Unknown Service") and find characteristic **`FFE1`**
   (properties include Read / Write / Notify).
4. **Enable notifications first:** on the FFE1 row open the
   notification toggle (the subscribe / radiating-waves icon, or the
   row's three-dot menu → **Enable notifications**). Objective check:
   RTT prints `[t4] ccc conn=… chr=27 flags=0x0001 (notify ON)`.
   Without this the ring answers the write but cannot push the echo
   (RTT: `[ble] notify sc=0x2 (CCC not enabled …)` and
   `[t4] write … notify failed`).
5. **Send data with a Write Request (write with response):** tap the
   FFE1 up-arrow (Write), keep **Text/UTF-8**, type e.g. `Hi`, and
   **Send**. Do **not** pick "Write Command / Write without response":
   FFE1 has Read / Write / Notify only (no Write Without Response
   property, which the GATT configurator cannot express), so the stack
   silently drops write commands — RTT shows the connection but no
   `[t4] user-write` line. (Hex mode equivalent: `4869`.)
6. Pass: a value notification `OK Hi` appears timestamped under FFE1,
   the ring LED blinks green, and RTT shows
   `[t4] user-write op=0x12 off=0 len=2` →
   `[t4] write len=2 hex=4869 text="Hi"` → `[t4] echo #1 len=2 text="Hi"`.
   Repeat with other text: the notification is the written bytes
   verbatim, prefixed `OK `; the `text="…"` field is UTF-8 text (valid
   UTF-8 passes through, control/invalid bytes show as `\xNN`).
7. Tap the FFE1 read action: the read value is the last payload as
   written (`Hi`, without the `OK ` prefix); RTT `[t4] read len=2`.
8. Disconnect in the app: RTT logs `[t4] disconnected reason=… echoes=N`
   and the blue blink resumes (re-advertising).
   Troubleshooting from the RTT stream (dev-board log or
   `scripts\rtt_read.py`):
   - only `connected` appears, no `ccc`/`user-write` line → the app sent
     a Write Command (no response) or wrote another characteristic;
     repeat with Write Request (step 5), and enable notifications first.
   - `ccc … flags=0x0000 (notify OFF)` or `notify sc=0x2` → step 4 not
     done in the app.
   - `user-write` then `echo #N` but the phone shows nothing → the app
     is not subscribed to FFE1 notifications (or the wrong FFE1 entry
     is open after re-scanning).
   - `disconnected reason=0x1013` right after a write with no
     `user-write` line → the central gave up waiting for a write
     response (old firmware or a stalled stack); reflash test 4.
   - garbled reply → Text/Hex mode mismatch (step 5).

#### Test 5 — BLE range ping (1 Hz uptime beacon + text pong)

1. Confirm RTT `[ble] advertising as 'pilOt-RING-T5'` and blue blink
   (ring on cell or J1 5 V, DBG switch OFF — SWD leads detune range
   work; never tune/match with J2 attached).
2. In nRF Connect: **Connect** to `pilOt-RING-T5`, expand `FFE0`, and
   **enable FFE1 notifications** (toggle / three-dot menu → Enable
   notifications), as in test 4 — RTT confirms
   `[t5] ccc conn=… flags=0x0001 (notify ON)`.
3. **Beacon (ring → phone, every second once connected):** the FFE1
   notification carries UTF-8 text, e.g.
   `t5 up=41250ms seq=41 rx=0 echoed=0` — `up` is the ring uptime in
   ms and increases by ~1000 each second, `seq` counts beacons of this
   connection. RTT logs one matching line per second:
   `[t5] up=41250ms beacon seq=41 notify=ok` (until CCC is enabled:
   `notify=FAIL - enable notifications (CCC) on FFE1`, logged once).
4. **Ping (phone → ring):** tap the FFE1 up-arrow (Write), keep
   **Text/UTF-8**, type e.g. `ping`, and Send with a **Write Request**
   (with response; Write Command is dropped — FFE1 has no Write
   Without Response property). RTT logs
   `[t5] write len=4 hex=70696e67 text="ping"`, then
   `[t5] pong rx=1 echoed=1`.
5. Pass: the notification `pong "ping" up=<ms>ms rx=1 echoed=0` arrives
   (then `echoed=1` on the following ping), the ring LED pulses green
   per ping, and the 1 Hz beacon keeps arriving. Non-UTF-8 bytes in a
   write are shown escaped (`\xNN`) in the RTT `text="…"` field.
6. Walk away with the phone: the beacons arrive slower, stop, or return
   with gaps — that point is the usable link margin; taking the phone
   further shows nothing more. Returning immediately resumes beacons
   (the ring re-advertises after a disconnect; reconnect and re-enable
   notifications). The RTT `notify=FAIL` / `disconnected reason=…` lines
   record the drop on the bench side.

#### Test 6 — Touch switch SW1

1. Confirm RTT `[t6] switch test: click / hold / double-click SW1` and
   the idle green pulse.
2. Press SW1 (tweezers or the shell press pad on the switch top) for
   < 400 ms: green flash (~0.3 s) and RTT `event=single`.
3. Hold ≥ 800 ms: blue solid **while held** and RTT `event=hold` at the
   threshold; release returns to the idle green pulse.
4. Double-click: two short presses with the second < 350 ms after the
   first release: red double-flash and RTT `event=double`.
5. Leave SW1 untouched for 10 s: no events (bounce/leak check); far
   apart presses each register `single`, never `double`.
6. Fail signs: no events at all (SW1 continuity / PC02 pull-up), or
   every press reading `double` (release bounce — press firmly once).

#### Test 7 — BMI270 stream over BLE

1. Confirm the boot probe in RTT: `[t7] bmi270 probe chip_id=0x24
   rslt=0` then `[t7] bmi270 ok: acc +-4g gyro +-2000dps @50Hz`.
   A different chip id or an `ERR` line (plus red blink and
   `bmi_ok=0` heartbeats) fails the test here — check U5 solder and the
   I2C pull-ups before any BLE step.
2. Quick phone check: in nRF Connect, connect to `pilOt-BMI270-ring`,
   enable FFE1 notifications — one `six-dof` JSON notification every
   20 ms (`seq,t,acc,gyro,gravity,quat,temp`). A still ring shows
   |acc| ≈ 1 g on one axis; rotating the ring moves gravity/quat;
   `temp` sits near ambient.
3. Full host check: run the gesture-visualiser command below and open
   `http://localhost:8080` — the 3D model follows the ring in real
   time, and RTT shows `[t7] seq=… bmi_ok=1 conn=1` every 2 s.
4. Disconnect: the stream stops, RTT logs the disconnect, and the ring
   re-advertises; reconnecting resumes the stream. A single dropped
   notify appears as one missed `seq`, not a failure.

Test 3 payload notes: exactly 32 bits, no CRC (production rolling-IR adds
CRC-8 per pcb-v2 §IR — not this test). The receiver is an external
TSOP38240 at 40 kHz; decoded integer = UTC epoch + 28800 at send time, so
the receiver reads UTC+8 wall time directly in the low 32 bits (wraps
2106). Epoch source on-chip: build-time `__DATE__/__TIME__` (UTC) plus
uptime — set the real clock over RTT/BLE in production firmware; for this
test, rebuild or accept the offset (logged at boot).

Test 7 host side (unchanged gesture-visualiser):

```powershell
cd ..\gesture-visualiser
.\bin\gesture-server.exe -ble-bmi270 -addr :8080   # → http://localhost:8080
```

Contract matches `code/test BMI270/README.md` (`six-dof`, seq/t/acc[g]/
gyro[dps]/gravity/quat/temp). The Bosch BMI270 driver is reused from
`../test BMI270/components/bmi270/` — `scripts\stage-bmi270.ps1` copies it
into the generated Studio project (BSD-3, keep its LICENSE).

## Setup (SLT headless toolchain — project already generated)

Toolchain installed via **SLT-CLI 1.2.3** (not the Studio GUI): Simplicity
SDK **2026.12.0**, slc-cli 6.0.26, gcc-arm-none-eabi 14.2.rel1, Commander
1.26.1, cmake/ninja under `%USERPROFILE%\.silabs\slt\installs`. The BG27 is
Series 2, so Simplicity SDK is the only SDK needed (Gecko SDK 4.5 is
Series 0/1 only). `studio/ring_hw_tests/` is generated (gitignored) from
the SDK's `bt_soc_empty` example for device `efr32bg27c140f768im40`:

```powershell
# one-time: download slt-cli zip in a browser (silabs.com blocks scripted
# downloads), extract to ~/.silabs/slt-cli, then from %USERPROFILE%:
.\.silabs\slt-cli\slt.exe install -f pkg.slt   # recipe: simplicity-sdk, slc-cli, gcc-arm-none-eabi, commander, cmake, ninja, exx32, sdm
# one-time project create (slc needs java21 + slc_cli on PATH):
slc.bat example create --name bt_soc_empty --device efr32bg27c140f768im40 `
  --destination code/firmware/studio/ring_hw_tests --rename ring_hw_tests
.\scripts\stage-bmi270.ps1    # Bosch BMI270 driver into the project (test 7)
```

Per test: each of the 7 tests is one **build + flash** action
(`-Action BuildFlash`). The script copies `app/`+`tests/`, writes the
selector to a generated `ring_test_cfg.h` (test switching never touches
the `.slcp`), runs `slc generate` only when the `.slcp`/`.btconf` hash
changed (cached in `.slc_gen_hash`; `-Regen` forces it), patches the I2C
config, builds with CMake/Ninja, then Commander-checks the J-Link target
and flashes:

```powershell
.\scripts\build-flash.ps1 -Test <1..8> -Action BuildFlash   # or Build / Flash / Erase [-Regen]
```

Contact only while flashing: the build needs no probe. When the build
finishes (or immediately for `Flash`/`Erase`) the script prints a
`FLASHING NOW: TEST n - …` banner with the J2 wiring; touch the 4-wire
probe on J2 then. The target check, `FLASHING NOW … ... ..... done`
progress dots and `resetting target ...` tick while the J-Link works,
then a `FLASH DONE: TEST n` banner marks the point where the probe can
be removed. The firmware's RTT stream opens with the same test label
(`RING_TEST_BANNER` in each `tests/testNN_*.c`), e.g.
`==================== pilOt RING TEST START ===================` /
`[ring] TEST 4 - BLE echo (pilOt-RING-T4)`.

When the target check fails, `build-flash.ps1` also runs
`scripts\jlink_check.py`, which separates the three layers the Commander
message conflates: probe USB open, the probe's **VTARGET sense** in mV
(expect ≈3000 mV on the ring 3V rail with DBG sensing; ≈0 V = ring not
powered or VTARGET wire off J2.1; ≥3.2 V = DBG1015A 3.3 V sourcing ON),
and whether a generic `CORTEX-M33` SWD connect answers (no device script).
Run it any time: `python scripts\jlink_check.py`.

After a successful flash+reset, `build-flash.ps1` streams the MCU's RTT
logs by default (the dev-board IDE log shows them live; in a terminal,
Ctrl+C stops). A disconnect during streaming (probe pulled, target
gone) logs an `[rtt] ERROR disconnected` line and the script still
exits 0 — the build/flash result stands. `-NoRtt` skips streaming,
`-RttSeconds N` bounds it to N seconds. The reader is also standalone
(reads a connected BG27/J-Link at any time, e.g. after the fact):

```powershell
python scripts\rtt_read.py                    # until Ctrl+C (needs: pip install pylink-square)
python scripts\rtt_read.py --duration 20      # read 20 s, then exit 0
python scripts\rtt_read.py --serialno 440310138   # a specific probe (DK2602A onboard J-Link here)
python scripts\rtt_read.py --elf studio\ring_hw_tests\cmake_gcc\build\base\ring_hw_tests.out
```

Components beyond `bt_soc_empty`: `segger_rtt`, `segger_rtt_printf`,
`emlib_iadc`, `i2cspm` instance `bmi270` (passed via `slc generate --with …`
in the script — plain `.slcp` entries alone didn't resolve into the CMake
build). GATT: service `FFE0`, characteristic `FFE1` (read/write/notify,
attribute id exactly `ffe1` → `gattdb_ffe1`) added in
`config/btconf/gatt_configuration.btconf` — tests 4/5/7 use it (separate
flashes). The script patches `config/sl_i2cspm_bmi270_config.h` after
generate (I2C0, SCL=PC07, SDA=PC06, 400 kHz) because with no board the
pin tool leaves the instance unconfigured; `slc generate` preserves the
patched values on regeneration.

Known generation warnings (non-fatal, build completes): pin tool reports
`SL_CLOCK_MANAGER_CLKIN0` and `SL_RAIL_UTIL_PTI` peripherals unspecified
(no board). Clock: HFXO is AUTO-enabled with the radio stack; verify the
38.4 MHz crystal actually runs on hardware, then trim CTUNE to ≈6.7 pF
bank and record it here (pcb-v2 §Clock) — untrimmed is ≈33 ppm off.

Status: all eight test files compile/link in every build (app text ≈204 KB,
inside the 344 KB OTA slot and the BG27C140 flash). Tests 4/5/8 are verified
on a DK2602A (same SoC, onboard J-Link): SWD flash boots through the stager,
advertises `pilOt-RING-T4/5/8` (FFE0) over USB-C, and the BLE OTA cycle
T5 -> T4 -> T5 passes (echo, beacon/pong; see BLE OTA). The ring run with the
DBG1015A is the open verification (HFXO CTUNE trim, IADC calibration vs DMM).
FFE1 is a `type="user"`
characteristic: writes arrive as `user_write_request` and tests 4/5
answer them (`send_user_write_response`, prepare rounds acked
separately) before echoing. Verified on the DK with a PC central:
write-with-response `Hi` → notification `OK Hi`, link stays up;
without the response the central stalls and disconnects with no echo.

## BLE OTA - firmware over Bluetooth (tests 4 / 5 / 8)

Tests 4, 5 and 8 link into the **app slot** behind a tiny custom stager
(`stager/stager.c`, built by `scripts\build-stager.ps1`) and accept new
images over FFE1. Flash layout (8 KB pages, NVM3 40 KB untouched at top):

| region | address | size | role |
|---|---|---|---|
| stager | `0x08000000` | 16 KB | boot installer, jumps to app slot |
| meta page | `0x08004000` | 8 KB | pending-install record (magic/state/size/CRC) |
| app slot | `0x08006000` | 344 KB | running image (linker ORIGIN for tests 4/5/8) |
| staging slot | `0x0805C000` | 344 KB | received image, installed by the stager |

Bootstrap is SWD only: `build-flash.ps1` flashes **stager + app together**
for these tests (after a chip erase, always reflash that pair — an
app-only hex leaves no boot path at `0x08000000`). Afterwards, updates flow
over BLE from this PC — no probes, no cables to hold:

```powershell
.\scripts\build-flash.ps1 -Test 5 -Action Build          # produces ring_hw_tests_app.bin
python scripts\ble_ota.py --name pilOt-RING-T5            # uploads it (default file), device resets into the new image
python scripts\ble_ota.py --name pilOt-RING-T4 --file <image.bin|.hex>
.\scripts\ble_ota.py --name pilOt-RING-T5 --wait-free 180   # same, but wait for the device to stop being phone-held
```

Test-specific build+BLE-flash launchers (build then upload, no SWD):
`scripts\ble-flash-t4.ps1`, `scripts\ble-flash-t5.ps1`, `scripts\ble-flash-t8.ps1`,
each taking optional `-Address <BLE address>` and `-File <image>` overrides.
`scripts\ble-flash-wait-free.ps1 -Test <4|5|8> -WaitSeconds <n>` targets any
device name (or `-Address`) and passes `--wait-free` to the uploader instead
of failing the scan when the device is held by the phone.

**Operate it from the dev-board IDE, one preset per click** (the runner kills
any previous slot for the project, so `▶ BLE flow 1-6 (guided)` is for a
terminal; from the IDE run the step presets in order, doing the manual
hardware/phone step between clicks):

| IDE click (project tab `ring-fw`, preset) | does | manual step before the next click |
|---|---|---|
| `▶ BLE flow step 1 SWD stager` | SWD-flash stager + test 8 (test 8 SWD preset is the same action) | disconnect DBG1015A USB and all J2 wires; power externally (J1 5.0 V, DBG OFF, or cell) |
| `▶ BLE flow step 4 flash test 4` | BLE-flash test 4 (distinct image 1: echo) to the advertising `pilOt-RING-T8` (or `-T4`/`-T5`) | phone: connect `pilOt-RING-T4`, enable FFE1 notifications, Write Request text → `OK <text>`; then disconnect the phone |
| `▶ BLE flow step 6 flash test 5` | BLE-flash test 5 (distinct image 2: 1 Hz `t5` beacon + `pong`), waits up to 300 s for the phone-held device to free | phone (optional): connect `pilOt-RING-T5`, enable FFE1 notifications → beacon; write text → `pong` |

The full terminal version is `scripts\ble-flow.ps1` (gates pause on Enter;
with the dev-board's `DEVNULL` stdin its gates do not pause, so use the
per-click presets above).

Protocol (FFE1, see `app/ring_ble.h`): text commands `OTA HELLO`,
`OTA BEGIN <size> <crc32>`, binary `D<offset u32le><len u8><payload>`
(chunks never cross an 8 KB page; receiver accepts up to 238 B payload, the
uploader sends 115 B), per-chunk `OK <offset>` acks, `OTA END` (CRC verify,
write meta, reset into the stager), `OTA ABORT`, `OTA STATUS`. `OTA BEGIN`
requests a 7.5 ms connection interval (`OTA ABORT` restores 30 ms). Measured
on the DK from this PC: ~29 s data phase (7 KB/s), ~47 s total including the
scan, for a 208 KB image. The uploader streams without waiting for every ack
and only syncs at page boundaries; it polls `mtu_size` (takes ~1 s) and never
reads FFE1 (a read of the `user` characteristic drops the link). The 600 ms
pre-reset delay uses the wall-clock sleeptimer, not `board_ms()` (DWT stops
in sleep). Power loss mid-install is safe: the meta record is erased only
after the copy verifies, so the next boot reinstalls from the staging slot.
A pending meta record also takes precedence over a fresh SWD-flashed app
slot on the next reset (the stager reinstalls the staged image) — run
`OTA ABORT`/clear the meta page (or finish the install) before reflashing
over SWD. Update only docked/powered — never during a low-cell walk. The
stager and meta page are never overwritten by OTA; SWD (test 1) remains the
recovery image. Verified on the DK2602A: SWD-flashed T5 -> BLE upload of
test 4 (echo PASS) -> BLE upload of test 5 (beacon + pong PASS).

**One central at a time (phone vs PC):** tests 4/5/8 run a single
advertising set and a single tracked connection (`ring_ble_connected` /
`ring_ble_conn`): while the phone is connected the device stops advertising
until the link closes, so the PC uploader cannot discover it and will not
flash — disconnect the phone first (it re-advertises on `connection_closed`),
or run with `--wait-free` / `ble-flash-wait-free.ps1` to wait for that.
The stack itself reserves 4 connections (`SL_BT_CONFIG_MAX_CONNECTIONS`),
but the app advertises only while idle and handles one connection at a
time; running the phone and the PC upload concurrently would need a second
advertising set plus per-connection OTA state.

## Files

| path | role |
|---|---|
| `README.md` | this file — wiring, power, pin map, test procedures |
| `BLE_PRESET_FLOW.md` | Dev-Board IDE runbook: click-by-click SWD stager → disconnect → external power → BLE test 4 → phone echo → BLE test 5 |
| `app/app.c` | Studio graft: `app_init`/`app_process_action`/`sl_bt_on_event` dispatch to the selected test |
| `app/ring_board.h/.c` | shared board layer: RGB PWM, IR carrier, button, CHG_STAT, IADC (vbat/TS), RTT log, ms clock |
| `app/ring_tests.h` | the three hooks every test implements |
| `app/ring_logic.h` | pure logic (HSV, IR payload, divider, NTC, touch classifier, CRC-32, OTA layout constants) — host-tested |
| `tests/host/test_ring_logic.c` + `scripts/host-test.ps1` | host unit tests (49 checks, any host gcc/clang/cl) |
| `app/madgwick.h/.c` | accel+gyro orientation filter (from `code/test BMI270/main/`) |
| `tests/test01_rgb.c` … `test08_ota.c` | one hardware feature per file (test 8 = BLE OTA receiver bring-up) |
| `scripts/build-flash.ps1` | sync + `slc generate` + I2C config patch + CMake build + Commander flash + default RTT streaming after reset (disconnect logs an error, still exit 0; `-NoRtt`/`-RttSeconds`); OTA tests patch the linker origin, build/attach the stager and emit `ring_hw_tests_app.bin`; fails loudly if toolchain/target missing |
| `scripts/rtt_read.py` | standalone SEGGER RTT reader over J-Link (pylink): drains RTT channel 0 to stdout; disconnect after connect logs `[rtt] ERROR disconnected` and exits 0 |
| `scripts/stage-bmi270.ps1` | copies the Bosch BMI270 driver from `code/test BMI270/components/` |
| `stager/stager.c` + `stager/stager.ld` + `scripts/build-stager.ps1` | OTA first stage at `0x08000000`: verifies pending image, installs staging -> app slot, clears meta, jumps to app (16 KB) — built direct with gcc, no slc project |
| `scripts/ble_ota.py` | PC uploader (bleak): scans, connects, sends OTA HELLO/BEGIN, streams the image, OTA END; default image = `ring_hw_tests_app.bin`; `--wait-free <s>` waits for the device to re-advertise (phone-held link) |
| `scripts/ble-flash-t4.ps1` / `ble-flash-t5.ps1` / `ble-flash-t8.ps1` | test-specific build + BLE-flash launchers (build with `build-flash.ps1 -Action Build`, then `ble_ota.py --name pilOt-RING-T<n>`); optional `-Address` / `-File` |
| `scripts/ble-flash-wait-free.ps1` | `-Test <4|5|8> -WaitSeconds <n>` build + BLE flash that waits for a phone-held device to disconnect and re-advertise (`--wait-free`) |

Canonical design record: `../../pcba/ring/pcb-v2.md` (IR frame budget,
RGB currents, clock trim, RF/DC-block open item). Cell:
`../../pcba/ring/battery-selector.md` (Mastang CT 150732, 22 mAh).
