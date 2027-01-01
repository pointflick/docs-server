# Bluetooth-flash test 4 (BLE echo) over FFE1 OTA.
# Builds the app-slot image with build-flash.ps1 -Action Build, then uploads it
# with ble_ota.py to a BG27 already running test 4/5/8 (stager installed over SWD).
# Optional: -Address <BLE address> to target a specific device.
param(
  [string]$Address = '',
  [string]$File = ''
)
$ErrorActionPreference = 'Stop'
$Here = $PSScriptRoot
& (Join-Path $Here 'build-flash.ps1') -Test 4 -Action Build
if ($LASTEXITCODE -ne 0) { throw "test 4 build failed (exit $LASTEXITCODE)" }
# First BLE upload after step 1 targets the idle test 8 image; later runs
# may already be on T4/T5. ble_ota.py accepts a single --name, so try the
# step-1 name first, then fall back to T4/T5.
$otaArgs = @('--name', 'pilOt-RING-T8')
if ($Address) { $otaArgs += @('--address', $Address) }
if ($File) { $otaArgs += @('--file', $File) }
$bleOta = Join-Path $Here 'ble_ota.py'
& python $bleOta @otaArgs
$rc = $LASTEXITCODE
if ($rc -ne 0 -and -not $Address) {
  foreach ($n in @('pilOt-RING-T4', 'pilOt-RING-T5')) {
    $retry = @('--name', $n)
    if ($File) { $retry += @('--file', $File) }
    & python $bleOta @retry
    $rc = $LASTEXITCODE
    if ($rc -eq 0) { break }
  }
}
exit $rc
