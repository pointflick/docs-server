# Bluetooth preset flow — Dev-Board runbook

Operate the ring BG27 Bluetooth flashing sequence from the Dev-Board IDE,
one preset per click. Each preset runs to completion in the IDE console;
you do the manual hardware/phone step between clicks. The runner kills any
previous slot for the project when a new preset starts, so never start the
next preset until the console shows the current one finished successfully.

Contract for this flow:

- Step 1 installs the initial Bluetooth bootloader/stager over SWD together
  with the test 8 app image.
- Steps 4 and 6 flash over Bluetooth only. No Bluetooth-flashed image ever
  replaces the stager/bootloader or the meta page.
- The phone and the PC cannot hold the BG27 at the same time in this
  firmware: it advertises only while unconnected. Disconnect the phone
  before each PC BLE upload.

## Before you start

| Item | State |
|---|---|
| Dev-Board | running; project page open: `http://127.0.0.1:8765/project/ring-fw` |
| Project tab | `ring-fw` — Ring firmware (BG27 hardware tests) |
| DBG1015A | USB connected to this PC for step 1 only |
| J2 wiring | `GND -> J2.4`, `SWDIO/C2D -> J2.3`, `SWCLK/C2CK -> J2.2`, `VTARGET -> J2.1` |
| DBG power switch | OFF (sensing) for SWD step 1 |
| Ring power for step 1 | J1 5.0 V (`J1.1 = +5V`, `J1.2 = GND`, limit ~100 mA) or cell |
| Phone | nRF Connect available for step 5 |

Do not use DBG sourcing ON while J1 5 V or the cell powers the ring. Never
put 5 V on J2/`VTARGET`.

## Step 0 — Open the Dev-Board IDE tab

1. Open `http://127.0.0.1:8765/project/ring-fw` in the browser.
2. Scroll to the IDE runner for `ring-fw`.
3. Confirm the preflight/toolchain rows are present for the project.
4. Leave the `test` arg alone for the flow presets below — each flow preset
   hard-codes its own test/script. The arg only matters for the base
   BuildFlash command.

## Step 1 — SWD-flash the stager (USB)

Manual setup first:

1. Connect DBG1015A USB to this PC.
2. Connect the four J2 wires:
   - `GND -> J2.4`
   - `SWDIO/C2D (7) -> J2.3`
   - `SWCLK/C2CK (8) -> J2.2`
   - `VTARGET (1) -> J2.1`
3. Set the DBG1015A power switch **OFF**.
4. Power the ring by J1 5.0 V or cell.

IDE clicks:

1. Click the task tab/dropdown and select **`BLE flow step 1 SWD stager`**.
2. Click the IDE **▶ Run** button.
3. Watch the console. It builds/flashes the stager + test 8 app slot over SWD.
4. Wait until the preset exits successfully (`FLASH DONE` / exit 0 in the log).

Pass evidence: test 8 banner in the flash log and the device then boots
through the stager into test 8.

If this step fails, stop here. Fix J2 contact, DBG switch OFF, and ring
power before continuing. Useful check: `python scripts\jlink_check.py`
(expect `VTARGET` ≈ 3000 mV on J1/cell power with DBG sensing).

## Step 2 — Disconnect USB/SWD

Manual step only (no IDE click):

1. Unplug the DBG1015A USB cable from this PC.
2. Remove all four J2 wires from the ring pads.
3. Leave the J2 pads completely free — no probe leads attached.

## Step 3 — Power the BG27 externally

Manual step only (no IDE click):

1. Keep the DBG1015A disconnected.
2. Power the ring externally:
   - bench: regulated **5.0 V at `J1.1`**, `J1.2 = GND`, limit ≈100 mA; or
   - fit/use the cell.
3. Confirm the BG27 boots and advertises as **`pilOt-RING-T8`**.
4. Make sure the phone is **not** connected to the BG27.

## Step 4 — BLE-flash distinct image 1 (test 4 echo)

IDE clicks:

1. In the `ring-fw` IDE runner, select **`BLE flow step 4 flash test 4`**.
2. Click **▶ Run**.
3. Watch the console: it builds test 4, scans for the idle device
   (`pilOt-RING-T8` first after step 1, then `pilOt-RING-T4`/`-T5`
   fallbacks), uploads over FFE1 OTA, and reports PASS.
4. Wait for the upload to finish. The device resets, the stager installs
   test 4, and the device advertises as **`pilOt-RING-T4`**.

Pass evidence: uploader log ends with the reset/install PASS line, and a
later scan shows `pilOt-RING-T4`.

If the scan fails here, check in this order: phone still connected,
external power missing, J2/USB still attached, previous preset still running.

## Step 5 — Phone-check distinct image 1 (test 4 echo)

Manual phone step (no IDE click):

1. Open nRF Connect on the phone.
2. Scan and connect to **`pilOt-RING-T4`**.
3. Open service `FFE0`, characteristic `FFE1`.
4. Enable notifications on `FFE1`.
5. Write with **Write Request** (not Write Command), for example text `hello`.
6. Expected notification back: **`OK hello`**.
7. Disconnect the phone from the BG27.

The disconnect in sub-step 7 is mandatory before step 6: while the phone is
connected the BG27 does not advertise, so the PC cannot connect for the next
BLE upload.

## Step 6 — BLE-flash distinct image 2 (test 5 beacon/pong)

IDE clicks:

1. Confirm the phone is disconnected.
2. In the `ring-fw` IDE runner, select **`BLE flow step 6 flash test 5`**.
3. Click **▶ Run**.
4. Watch the console: it builds test 5 and uploads over BLE, waiting up to
   300 s for the device to be free/re-advertising if it was phone-held.
5. Wait for PASS. The device resets/installs and advertises as
   **`pilOt-RING-T5`**.

Optional final phone check:

1. Connect the phone to `pilOt-RING-T5`.
2. Enable `FFE1` notifications.
3. Expect a 1 Hz beacon: `t5 up=... seq=... rx=... echoed=...`.
4. Write any text with Write Request.
5. Expect: `pong "..." ...`.

## Repeat runs (stager already installed)

Skip step 1. Start at step 3 (external power), then run step 4 and step 6
presets as above. Re-run step 1 only to reinstall/recover the
stager + test 8 image over SWD.

## Terminal alternative (same sequence, Enter-gated)

`scripts\ble-flow.ps1` runs steps 1–6 in one terminal run and pauses at
each manual gate. The Dev-Board IDE cannot run those gates — preset
processes get `DEVNULL` stdin, so the guided presets above are the IDE path.

## Preset reference

| IDE preset id | Label | Script |
|---|---|---|
| `ble-flow-swd-stager` | BLE flow step 1 SWD stager | `scripts\build-flash.ps1 -Test 8 -Action BuildFlash -NoRtt` |
| `ble-flow-t4` | BLE flow step 4 flash test 4 | `scripts\ble-flash-t4.ps1` |
| `ble-flow-t5-wait` | BLE flow step 6 flash test 5 | `scripts\ble-flash-wait-free.ps1 -Test 5 -WaitSeconds 300` |
| `ble-flow-full` | BLE flow 1-6 (guided) | `scripts\ble-flow.ps1` (terminal only) |

Safety invariants for every run:

- SWD stays the recovery path; debug is never locked.
- The stager at `0x08000000` and the meta page are never BLE-flash targets.
- BLE uploads target the staging slot only; the stager copies them into the
  app slot after CRC verification.
- Never flash over BLE from a low cell during a walk — update docked and
  externally powered.
