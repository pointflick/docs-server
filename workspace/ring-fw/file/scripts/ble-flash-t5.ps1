# Bluetooth-flash test 5 (BLE range) over FFE1 OTA.
# Builds the app-slot image with build-flash.ps1 -Action Build, then uploads it
# with ble_ota.py to a BG27 already running test 4/5/8 (stager installed over SWD).
# Optional: -Address <BLE address> to target a specific device.
param(
  [string]$Address = '',
  [string]$File = ''
)
$ErrorActionPreference = 'Stop'
$Here = $PSScriptRoot
& (Join-Path $Here 'build-flash.ps1') -Test 5 -Action Build
if ($LASTEXITCODE -ne 0) { throw "test 5 build failed (exit $LASTEXITCODE)" }
$otaArgs = @('--name', 'pilOt-RING-T5')
if ($Address) { $otaArgs += @('--address', $Address) }
if ($File) { $otaArgs += @('--file', $File) }
& python (Join-Path $Here 'ble_ota.py') @otaArgs
exit $LASTEXITCODE
