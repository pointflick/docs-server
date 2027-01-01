# Bluetooth-flash and wait for the BG27 to be free first.
# The current firmware advertises only while unconnected, so a phone-held
# link blocks a PC upload. This wrapper builds the chosen test, then uploads
# with --wait-free so it waits for the device to re-advertise (disconnect the
# phone when the prompt says so) instead of failing the scan.
#   .\scripts\ble-flash-wait-free.ps1 -Test 4 -WaitSeconds 180
#   .\scripts\ble-flash-wait-free.ps1 -Test 5 -WaitSeconds 180 -Address A4:6D:D4:64:5D:5A
param(
  [ValidateRange(4,8)][int]$Test = 5,
  [int]$WaitSeconds = 180,
  [string]$Address = '',
  [string]$File = ''
)
$ErrorActionPreference = 'Stop'
if ($Test -notin @(4, 5, 8)) { throw "BLE flash supports tests 4, 5 and 8 only (got $Test)" }
$Here = $PSScriptRoot
& (Join-Path $Here 'build-flash.ps1') -Test $Test -Action Build
if ($LASTEXITCODE -ne 0) { throw "test $Test build failed (exit $LASTEXITCODE)" }
$otaArgs = @('--name', "pilOt-RING-T$Test", '--wait-free', [string]$WaitSeconds)
if ($Address) { $otaArgs += @('--address', $Address) }
if ($File) { $otaArgs += @('--file', $File) }
& python (Join-Path $Here 'ble_ota.py') @otaArgs
exit $LASTEXITCODE
