# Dev-board guided BLE-flash flow for the ring BG27 (steps 1-6).
# One run walks the whole sequence, pausing at each manual gate so the
# operator can move hardware / the phone between steps:
#   1. SWD-flash test 8 (stager + app slot) via USB probe on J2.
#   2. (gate) disconnect USB/SWD entirely.
#   3. (gate) power the BG27 externally (J1 5.0 V, DBG switch OFF; or cell).
#   4. BLE-flash test 4 over the air from this PC (distinct image 1: echo).
#   5. (gate) connect the phone, enable FFE1 notifications, write text and
#      read back the "OK ..." echo; then disconnect the phone.
#   6. BLE-flash test 5 over the air, waiting for the phone to disconnect
#      first (distinct image 2: 1 Hz t5 beacon + pong).
# Gates read a line from stdin (press Enter). NOTE: the dev-board runner
# spawns presets with stdin=DEVNULL (see dev-board/manager.py _spawn), so
# ReadLine() returns immediately there and gates do NOT pause - the
# dev-board way is one preset per click (see "BLE flow" in README); run
# this full script in a terminal if you want the pauses. -SkipSwd skips
# step 1 when the stager is already installed (later runs); -Yes skips gates.
#   .\scripts\ble-flow.ps1                       # full flow, gates on
#   .\scripts\ble-flow.ps1 -SkipSwd              # stager already on the chip
#   .\scripts\ble-flow.ps1 -SkipSwd -Test4Image <bin> -Test5Image <bin>
param(
  [switch]$SkipSwd,
  [switch]$Yes,
  [string]$Test4Image = '',
  [string]$Test5Image = '',
  [int]$WaitSeconds = 300,
  [string]$Address = ''
)
$ErrorActionPreference = 'Stop'
$Here = $PSScriptRoot
$script:Stopwatch = [Diagnostics.Stopwatch]::StartNew()
function Say([string]$m) {
  $el = $script:Stopwatch.Elapsed.TotalSeconds
  [Console]::Out.WriteLine("[ble-flow +" + ("{0:N1}" -f $el) + "s] " + $m); [Console]::Out.Flush()
}
function Gate([string]$label) {
  if ($Yes) { Say "gate skipped (-Yes): $label"; return }
  Say "== GATE: $label"
  [Console]::Out.Write(">> press Enter when done... "); [Console]::Out.Flush()
  $line = [Console]::In.ReadLine()
  if ($null -eq $line) { Say "WARN: stdin EOF (dev-board DEVNULL?) - gate did not pause; do this step manually now, then continue with the next step preset" }
}
function Rule([string]$t) {
  Say ''
  Say ("==== " + $t + " ====")
  Say ''
}

$Proj = Join-Path $Here '..\studio\ring_hw_tests'
$AppBin = Join-Path $Proj 'cmake_gcc\build\base\ring_hw_tests_app.bin'

if (-not $SkipSwd) {
  Rule "STEP 1/6 - SWD-flash stager + test 8 over USB (probe on J2, DBG switch OFF, ring powered)"
  Gate "connect the DBG1015A to J2 (GND->J2.4, SWDIO->J2.3, SWCLK->J2.2, VTARGET->J2.1), ring powered by J1 5.0 V or cell, DBG switch OFF"
  & (Join-Path $Here 'build-flash.ps1') -Test 8 -Action BuildFlash -NoRtt
  if ($LASTEXITCODE -ne 0) { throw "step 1 SWD flash failed (exit $LASTEXITCODE) - check probe/power (scripts\jlink_check.py); stager not installed" }
  Say "step 1 done: stager @0x08000000 + test 8 app slot installed via SWD."
} else {
  Say "step 1 skipped (-SkipSwd): assuming stager + OTA image already on the chip."
}

Rule "STEP 2/6 - Disconnect USB/SWD"
Gate "unplug the DBG1015A USB cable and remove all four J2 wires from the ring (no probe on the pads)"

Rule "STEP 3/6 - Power the BG27 externally"
Gate "apply external power: J1.1 = regulated 5.0 V (limit ~100 mA) with J1.2 = GND, DBG switch stays OFF - or fit the cell. The BG27 should now advertise pilOt-RING-T8"

Rule "STEP 4/6 - BLE-flash distinct image 1 (test 4 echo) from this PC"
Say "connecting to the advertising device and uploading test 4 over FFE1 (OTA)..."
if ($Test4Image) {
  $t4img = $Test4Image
} else {
  & (Join-Path $Here 'build-flash.ps1') -Test 4 -Action Build
  if ($LASTEXITCODE -ne 0) { throw "test 4 build failed (exit $LASTEXITCODE)" }
  $t4img = $AppBin
}
$otaArgs = @('--name', 'pilOt-RING-T8', '--file', $t4img, '--wait-free', [string]$WaitSeconds)
if ($Address) { $otaArgs += @('--address', $Address) }
& python (Join-Path $Here 'ble_ota.py') @otaArgs
if ($LASTEXITCODE -ne 0) { throw "step 4 BLE upload of test 4 failed (exit $LASTEXITCODE) - device must be idle/advertising as pilOt-RING-T8 (or -T4/-T5); disconnect the phone and retry" }
Say "step 4 done: test 4 installed over BLE; device resets and advertises pilOt-RING-T4."

Rule "STEP 5/6 - Phone check of distinct image 1 (test 4 echo)"
Say "on the phone (nRF Connect): connect pilOt-RING-T4, enable notifications on FFE1, Write Request (not Command) any text -> expect notification 'OK <text>'."
Gate "verify the OK echo on the phone, then disconnect the phone from the BG27"

Rule "STEP 6/6 - BLE-flash distinct image 2 (test 5 beacon) from this PC"
Say "waiting for the phone-held device to disconnect, then uploading test 5 over FFE1 (OTA)..."
if ($Test5Image) {
  $t5img = $Test5Image
} else {
  & (Join-Path $Here 'build-flash.ps1') -Test 5 -Action Build
  if ($LASTEXITCODE -ne 0) { throw "test 5 build failed (exit $LASTEXITCODE)" }
  $t5img = $AppBin
}
$otaArgs2 = @('--name', 'pilOt-RING-T4', '--file', $t5img, '--wait-free', [string]$WaitSeconds)
if ($Address) { $otaArgs2 += @('--address', $Address) }
& python (Join-Path $Here 'ble_ota.py') @otaArgs2
if ($LASTEXITCODE -ne 0) { throw "step 6 BLE upload of test 5 failed (exit $LASTEXITCODE)" }
Say "step 6 done: test 5 installed over BLE; device resets and advertises pilOt-RING-T5."
Say "final check (optional): connect the phone to pilOt-RING-T5, enable FFE1 notifications -> 1 Hz 't5 up=...' beacon; write text -> 'pong ...'."
Say "FLOW COMPLETE - stager was installed once over SWD and never touched by the two BLE uploads above."
