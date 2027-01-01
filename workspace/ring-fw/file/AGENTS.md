# Ring firmware — agent notes (`code/firmware`)

Bring-up firmware for the ring flex PCBA (`pcba/ring/ring.kicad_pcb`). Target:
`U7` = **EFR32BG27C140F768IM40-B** (QFN40, B.Cu). Flashed with the
**SI-DBG1015A** (BRD1015A) over SWD on the `J2` tag pads. Wiring, power,
pin map and test procedures live in **`README.md`**; board facts are
canonical in **`pcba/ring/pcb-v2.md`**. If the board and a doc disagree, the
board wins.

## Flashability — NON-NEGOTIABLE (read before every change)

**The BG27 must always remain flashable over SWD. Never lock it, never
brick the debug path, and never ship a change that could.**

- **Never enable Secure Debug lock / device erase lock / debug lock** in the
  `.slcp` (Secure Debug, `SE_FEATURE_DISABLE_*`/`SE_DEBUG_LOCK`-style
  components), never program a debug-authentication lock, never touch
  `DEVINFO`/`SE` lock words, and never set **CTUNE override / NVM3 tokens**
  that could lock debug. Keep `sdem`/`se_manager` debug access open.
- **Never disable or repurpose SWD**: `PA01` = `SWCLK` (`J2.2`, U7.22) and
  `PA02` = `SWDIO` (`J2.3`, U7.23). Do not allow any component, pin-tool
  config, GPIO init, sleep state or alternate function to take PA01/PA02
  (GPIO, analog, LFXO, LED, etc.). They stay SWD, input at reset.
- **Do not add code readout protection (CRYPTO/DPA/SE lock)**, bootloader
  write-protection of the main flash, or any "production lock" step in the
  test scripts. `build-flash.ps1` must only run `Commander flash`/`erase`/
  `reset` — never `lock`, `lockdebug`, `unlock` with debug disable, or
  `device write-lock`-style commands.
- **Never touch `TP2`/`U7.11 RESETn` in firmware** (no GPIO out, no SWO on
  it); RESET is only a physical probe pad.
- **Any change to `ring_hw_tests.slcp`, `config/btconf/*`, components,
  clocks, power modes or GPIO init must be checked for SWD impact**: grep
  the generated `autogen/` for pin-routing of PA01/PA02 and for
  debug/secure locks; rebuild, then confirm `commander device info` still
  reports the target and `J-Link` can connect (SWD) with the DBG switch
  OFF. Verify **before** and **after** every firmware/flash-script change.
- **Verify before flashing anything new**: the J-Link target check must
  pass (`~3.0 V` on J2.1, DBG switch OFF/sensing) and the fail-fast
  `NO J-LINK TARGET` path stays intact. Never flash with the DBG sourcing
  switch ON while the cell or J1 5 V is connected.
- If a change could plausibly lock or disturb **SWCLK/SWDIO** (pin mux,
  clock/power config, sleep/EM2-EM4 settings, reset-cause config, debug
  freeze bits), **stop and call it out explicitly** in the summary instead
  of shipping silently.
- Recovery reminder: if a lock ever happens, `Commander device erase`
  (chip erase) restores the device only when debug access is not locked —
  which is why debug access must never be disabled.

## Build, flash, test

Toolchain = SLT-CLI install (Simplicity SDK 2026.12, slc-cli 6.0.26,
gcc-arm 14.2, Commander 1.26, cmake/ninja) under
`%USERPROFILE%\.silabs\slt\installs`. Generated project:
`studio/ring_hw_tests/` (gitignored; generated from `bt_soc_empty`, see
README Setup).

```powershell
.\scripts\build-flash.ps1 -Test <1..8> -Action BuildFlash   # build + flash one test
.\scripts\build-flash.ps1 -Test 1 -Action Build             # build only
.\scripts\build-flash.ps1 -Test 1 -Action Erase             # chip erase
.\scripts\build-flash.ps1 -Test 1 -Action Build -Regen      # force slc generate
.\scripts\host-test.ps1                                      # host unit tests (ring_logic)
```

- **One test per flash** (`RING_TEST_ID` 1..8, written to generated
  `ring_test_cfg.h` — never into the `.slcp`). Every test is a build+flash
  pair. Tests are isolated images: never assume another test's state.
- `slc generate` is cached by hash of `.slcp` + `btconf`; test switching
  must not change those inputs. Only edit `.slcp`/`btconf` through an
  intentional, reviewed change (and then re-check the flashability rules).
- After `slc generate`, `build-flash.ps1` patches the `i2cspm:bmi270`
  instance config (I2C0, SCL=PC07, SDA=PC06, 400 kHz) because with no board
  the pin tool leaves it unconfigured — keep that patch idempotent.
- Scripts are Windows PowerShell 5.1 compatible: **ASCII only** in `.ps1`
  (non-ASCII `…`/`—` is decoded as smart quotes and breaks parsing); no
  line breaks after binary operators (`-or`). Use line-flushed `Say`.
- Sources copied into the project by `build-flash.ps1`: `app/ring_board.*`,
  `app/ring_ble.*`, `app/ring_tests.h`, `app/ring_logic.h`,
  `app/madgwick.*`, `app/app.c`, `tests/*.c`; Bosch BMI270 driver in
  `bmi270/` via `scripts/stage-bmi270.ps1`.
- **RTT streaming is default after flash**: `build-flash.ps1` runs
  `scripts/rtt_read.py` (pylink + JLink DLL; needs `pip install
  pylink-square`) after reset for Flash/BuildFlash — `-NoRtt` skips it,
  `-RttSeconds N` bounds it. A disconnect during streaming logs
  `[rtt] ERROR disconnected` and the wrapper still exits 0; never make
  an RTT-reader failure fail a successful build/flash. The reader also
  runs standalone (`--serialno`, `--duration`, `--elf`/`--cb`).
- FFE1 is `type="user"`: writes arrive as `user_write_request` and must
  be answered (`send_user_write_response`; prepare-write opcodes via
  `send_user_prepare_write_response`) or the central stalls/disconnects
  with no echo. Tests 4/5 handle both that and plain attribute-value.
- **BLE OTA (tests 4/5/8)**: stager at `0x08000000` (16 KB), meta page
  `0x08004000`, app slot `0x08006000`, staging `0x0805C000`, slot 344 KB —
  constants live in `app/ring_logic.h` (`RING_OTA_*`) and must match
  `stager/stager.c` and the linker-origin patch in `build-flash.ps1`
  (ORIGIN `0x8006000`/LENGTH `0xb8000` keeps the flash end and NVM3 base
  absolute). OTA tests must be SWD-flashed **stager+app together**
  (app-only hex on a blank chip has no boot path). Receiver: shared
  `ring_ota_*` in `app/ring_ble.c` (BEGIN erases staging incrementally in
  `ring_ota_process`, never in the event handler); uploader:
  `scripts/ble_ota.py` (plus `ble-flash-t4/t5/t8.ps1` build+upload launchers
  and `ble-flash-wait-free.ps1` for phone-held targets; dev-board operation
  is the per-click step presets `ble-flow-swd-stager` / `ble-flow-t4` /
  `ble-flow-t5-wait` — the runner spawns presets with `stdin=DEVNULL`, so
  `ble-flow.ps1`'s Enter gates cannot pause from the IDE, terminal only;
  click-by-click runbook: **`BLE_PRESET_FLOW.md`**).
  Stager jump contract (learned the hard way):
  clear MSPLIM and **re-enable IRQs** before calling the app reset handler
  — the app never re-enables PRIMASK itself, and a stale MSPLIM faults its
  first push. **The initial Bluetooth bootloader/stager is immutable over
  BLE**: no flash-over-Bluetooth image will ever replace, update, erase or
  reinstall the stager at `0x08000000` (or the meta page) — BLE-received
  images land only in the staging slot, and the stager copies them only into
  the app slot. The stager/meta pages are never OTA targets; SWD remains the
  recovery path and debug must stay unlocked.
- OTA receiver contracts: DATA offsets are u32 (images > 64 KB); chunks never
  cross an 8 KB page and are at most 238 B on the wire (`OTA_PEND_MAX` 240),
  but the uploader caps payload at **115 B** (6 B header -> 121 B ATT value):
  measured on Windows/DK, a Write Request value <= 121 B completes in one
  connection interval (30 ms) while 122 B+ costs 4 (120 ms). `OTA BEGIN`
  requests a 7.5 ms connection interval (`sl_bt_connection_set_parameters
  (conn, 6, 6, 0, 200, 0, 0xffff)`), `OTA ABORT` restores 30 ms; together
  ~7 KB/s (~29 s data phase, ~47 s incl. scan for a 208 KB image). The whole
  page is programmed in one `MSC_WriteWord` call in `ring_ota_process` (never
  in the write event), with one chunk held in `pend[]` while the flush runs.
  The pre-reset 600 ms delay uses `sl_sleeptimer` ticks, not `board_ms()`
  (DWT stops in sleep, so the reset would stall for minutes). A pending meta
  record overrides a freshly SWD-flashed app slot on the next reset (stager
  reinstalls the staged image). `ble_ota.py` never reads FFE1 to force the
  MTU exchange — a read of the `user` characteristic drops the link; poll
  `client.mtu_size` instead. Write Commands (no response) are silently
  dropped by the stack because FFE1 has no Write-Without-Response property
  (the btconf schema only has read/write/notify); centrals must use a Write
  Request. The uploader does not wait for per-chunk acks (ATT write
  responses already order the stream); it only syncs at page boundaries.
- **One central at a time**: tests 4/5/8 advertise only while unconnected
  (single advertising set, single tracked `ring_ble_connected`/`ring_ble_conn`
  in `ring_ble.c`); the stack reserves 4 connections but the app handles one.
  While a phone is connected the PC uploader cannot discover the device at
  all — it must disconnect the phone (device re-advertises on
  `connection_closed`) or use `--wait-free` / `ble-flash-wait-free.ps1`.
  Concurrent phone+PC OTA would need a second advertising set plus
  per-connection OTA state.
- RTT debug lines for BLE tests: `[t4]/[t5] ccc … flags=0x0001 (notify ON)`
  (use `client_config_flags`, not `client_config` = CCCD handle),
  `user-write op=…` (0x12 request, 0x16/0x18 prepare/execute, 0x52 cmd),
  `write len=… hex=…`, `echo #N`, and `notify sc=0x2 (CCC not enabled)`.
  No `ccc`/`user-write` line after `connected` means the app never sent
  an accepted write (likely Write Command or wrong characteristic).

## Code layout & rules

- `app/ring_board.*` — shared board layer: RGB SW-PWM (PA03/04/05), IR
  gate (PC03), SW1 (PC02 pull-up, active low), CHG_STAT (PB01, no pull-up),
  IADC vbat (PB00 ÷2.5) and TS (PD00, input only — **never drive PD00**:
  TTDM), DWT ms clock, RTT log (`SEGGER_RTT_printf`), stage patterns.
- `app/ring_logic.h` — pure logic (HSV, civil-days, IR +8 h payload, battery
  divider, NTC estimate, touch classifier). **No SDK/board includes**, so
  host tests compile it. Put new pure logic here and add cases to
  `tests/host/test_ring_logic.c`.
- `app/ring_ble.*` — shared BLE helpers (advertising `pilOt-…` names, FFE0/
  FFE1 notify, bonding). TX power stays the default (+8 dBm) — there is no
  series DC block (pcb-v2 open item 14); **never select the 0 dBm PA stage**.
- `tests/testNN_*.c` — one hook set each (`testNN_init/process/on_bt_event`),
  dispatched by `app/app.c`. Add tests by extending the table in `app.c`,
  `app/ring_tests.h`, `pilOt.project.json` presets and README (DRY: one test
  file per feature).
- **RGB stage language** (`board_stage`): purple blink = boot, green pulse
  = healthy, red blink = fault, blue blink = BLE advertising, green solid =
  BLE connected, amber = busy. Tests that own the LED use explicit colours.
- **IR frame (test 3)**: pulse-distance, marks 500 µs, spaces 500/1000 µs,
  start 500 + 2000 µs, end mark, LSB-first, payload `(uint32)(epoch_utc +
  8*3600)` — pcb-v2 §IR. The carrier is bit-banged test-grade; a production
  build moves it to TIMER0 (same envelope).
- **BMI270 / gesture-visualiser contract**: name contains `BMI270`, service
  FFE0, char FFE1 notify, six-dof JSON (`seq,t,acc,gyro,gravity,quat,temp`)
  at 50 Hz, ±4 g / ±2000 dps — must stay compatible with
  `code/test BMI270/README.md` and `gesture-visualiser -ble-bmi270`.
- Keep board facts in README/pcb-v2, not in code comments that duplicate
  them; reference them (`pcb-v2 §Clock`, `§IR`). Doc style: present tense,
  no changelog prose in the README body beyond the existing Status line.
- Any geometry/pin-map-affecting fact: the board (`ring.kicad_pcb`/netlist)
  is truth; re-extract before coding.

## Toolchain / dev-board integration

`pilOt.project.json` exposes 9 presets (tests 1..8 = BuildFlash, plus erase);
the dev-board IDE runner reads `command`, `args` and `preflight`. Keep presets
one-action per test, keep the `test` enum 1..8, keep preflight checks
(`slc.bat`, generated project, README). Do not add separate Build/Flash
tabs for ring-fw — build+flash is one task.

## Status

- Host unit tests: 39 checks passing (`scripts/host-test.ps1`).
- Firmware: all 7 test images compile; BuildFlash path timing ~11 s per
  test switch, ~34 s after a regen. Hardware run with the DBG1015A is the
  open verification (HFXO CTUNE trim, FFE1 user-write path, IADC cal).
