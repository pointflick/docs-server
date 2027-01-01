# Build (+flash) one ring hardware test (RING_TEST_ID 1..8).
# Toolchain: SLT-CLI install (Simplicity SDK 2026.12.0, slc-cli, gcc-arm,
# commander) under %USERPROFILE%\.silabs\slt\installs - see README "Setup".
# Flow: copy canonical app/+tests/ into the generated Studio project, write
# ring_test_cfg.h (RING_TEST_ID), `slc generate --with ...` ONLY when the
# slcp/btconf changed (cached hash), patch the i2cspm bmi270 instance config,
# CMake/Ninja GCC build, then (BuildFlash) Commander target check + flash.
# Flashing needs the DBG1015A on J2 and the ring powered (cell or J1 5.0V,
# DBG switch OFF/sensing) - see README "Wiring" / "Power".
# After a successful flash+reset this script streams the MCU's RTT logs
# (scripts\rtt_read.py) by default until disconnect/Ctrl+C; a disconnect
# there only logs an error and the script still exits 0. -NoRtt skips the
# stream, -RttSeconds N bounds it to N seconds.
param(
  [ValidateRange(1,8)][int]$Test = 1,
  [ValidateSet('Build','Flash','BuildFlash','Erase')][string]$Action = 'BuildFlash',
  [switch]$Regen,  # force `slc generate` even when the cached hash matches
  [switch]$NoRtt,  # do not stream RTT logs after flash/reset
  [ValidateRange(0,3600)][int]$RttSeconds = 0  # 0 = stream until disconnect/Ctrl+C
)
$ErrorActionPreference = 'Stop'
# line-flushed output so the dev-board log streams instead of appearing stuck
$script:Stopwatch = [Diagnostics.Stopwatch]::StartNew()
function Say([string]$m) {
  $el = $script:Stopwatch.Elapsed.TotalSeconds
  [Console]::Out.WriteLine("[ring +" + ("{0:N1}" -f $el) + "s] " + $m); [Console]::Out.Flush()
}
# Run a console tool while streaming progress dots (one every ~0.3 s) so a
# long-running step (flash, erase) visibly ticks in the live log; the tool's
# captured stdout/stderr is printed when it finishes. Returns the exit code.
function Invoke-WithDots([string]$exe, [string[]]$argList, [string]$label) {
  $psi = New-Object System.Diagnostics.ProcessStartInfo
  $psi.FileName = $exe
  $quoted = @()
  foreach ($a in $argList) { if ($a -match '\s') { $quoted += ('"' + $a + '"') } else { $quoted += $a } }
  $psi.Arguments = ($quoted -join ' ')
  $psi.UseShellExecute = $false
  $psi.RedirectStandardOutput = $true
  $psi.RedirectStandardError = $true
  $psi.CreateNoWindow = $true
  $proc = [System.Diagnostics.Process]::Start($psi)
  $outTask = $proc.StandardOutput.ReadToEndAsync()
  $errTask = $proc.StandardError.ReadToEndAsync()
  [Console]::Out.Write("[ring +" + ("{0:N1}" -f $script:Stopwatch.Elapsed.TotalSeconds) + "s] " + $label + " "); [Console]::Out.Flush()
  while (-not $proc.WaitForExit(300)) { [Console]::Out.Write('.'); [Console]::Out.Flush() }
  $rc = $proc.ExitCode
  [Console]::Out.WriteLine(" done (exit $rc)"); [Console]::Out.Flush()
  $out = $outTask.Result; $err = $errTask.Result
  if ($out) { [Console]::Out.WriteLine($out.TrimEnd()); [Console]::Out.Flush() }
  if ($err) { [Console]::Out.WriteLine($err.TrimEnd()); [Console]::Out.Flush() }
  return $rc
}

function Find-One([string]$Pattern, [string]$What) {
  $hits = Get-ChildItem "$env:USERPROFILE\.silabs\slt\installs" -Recurse -Filter $Pattern -ErrorAction SilentlyContinue |
          Where-Object { $_.FullName -notmatch 'download_cache' }
  if (-not $hits) { throw "$What ('$Pattern') not found under ~/.silabs/slt/installs. Run the SLT install in README Setup first." }
  return $hits[0].FullName
}

$RingDir = Split-Path $PSScriptRoot -Parent
$Proj    = Join-Path $RingDir 'studio\ring_hw_tests'
if (-not (Test-Path "$Proj\ring_hw_tests.slcp")) {
  throw "Generated project not found at $Proj. Create it once per README Setup (example create bt_soc_empty --device efr32bg27c140f768im40)."
}
$Device = 'efr32bg27c140f768im40'
# Same TEST labels as RING_TEST_BANNER(...) in each tests/testNN_*.c: the
# FLASH NOW banner names the test before flashing and the firmware repeats it
# as the first RTT lines after reset.
$TestLabels = @{
  1 = 'TEST 1 - RGB rainbow'
  2 = 'TEST 2 - Battery / charger / NTC'
  3 = 'TEST 3 - IR 40 kHz pulse-distance'
  4 = 'TEST 4 - BLE echo (pilOt-RING-T4)'
  5 = 'TEST 5 - BLE range (pilOt-RING-T5)'
  6 = 'TEST 6 - Touch switch SW1'
  7 = 'TEST 7 - BMI270 BLE stream (pilOt-BMI270-ring)'
  8 = 'TEST 8 - BLE OTA (pilOt-RING-T8)'
}
# Tests 4/5/8 carry the BLE OTA receiver and link into the app slot behind the
# stager (layout in stager/stager.c + ring_logic.h RING_OTA_*). Other tests
# link at flash base as before and need no stager.
$OtaTests = @(4, 5, 8)
$OtaSlotSize = 0x56000
$TestLabel = $TestLabels[$Test]
$Ruler = '======================================================================'

# --- SLT toolchain lookup, cached -------------------------------------------
# Six recursive searches under ~/.silabs/slt/installs take ~33 s on a cold
# run, which made Play look jammed; resolve once and keep the paths in
# studio\ring_hw_tests\.toolchain_paths.json (regenerated if any path is gone).
Say ("build-flash: {0} / Action {1}" -f $TestLabel, $Action)
$CachePath = Join-Path $Proj '.toolchain_paths.json'
$tools = $null
if (Test-Path $CachePath) {
  try { $tools = Get-Content $CachePath -Raw | ConvertFrom-Json } catch { $tools = $null }
}
$toolsOk = $tools -and
  (Test-Path $tools.slc) -and (Test-Path $tools.java) -and (Test-Path $tools.cmake) -and
  (Test-Path $tools.ninja) -and (Test-Path $tools.gcc) -and (Test-Path $tools.cmdr)
if ($toolsOk) {
  $SlcBat = $tools.slc; $JavaBin = $tools.java; $Cmake = $tools.cmake
  $NinjaDir = $tools.ninja; $GccBin = $tools.gcc; $Cmdr = $tools.cmdr
} else {
  Say "locating SLT toolchain (first run only, ~30 s; the result is cached)..."
  $SlcBat   = Find-One 'slc.bat'        'slc-cli'
  $JavaBin  = Find-One 'java.exe'       'Java 21 (slc dependency)' | Split-Path -Parent
  $Cmake    = Find-One 'cmake.exe'      'cmake'
  $NinjaDir = Find-One 'ninja.exe'      'ninja' | Split-Path -Parent
  $GccBin   = Find-One 'arm-none-eabi-gcc.exe' 'gcc-arm-none-eabi' | Split-Path -Parent
  $Cmdr     = Find-One 'commander.exe'  'Simplicity Commander'
  $cacheObj = [ordered]@{ slc = $SlcBat; java = $JavaBin; cmake = $Cmake; ninja = $NinjaDir; gcc = $GccBin; cmdr = $Cmdr }
  try { $cacheObj | ConvertTo-Json | Set-Content $CachePath -Encoding ASCII } catch { }
  Say "toolchain located and cached"
}
$SlcDir = Split-Path $SlcBat -Parent
$env:PATH = "$JavaBin;$SlcDir;$(Split-Path $Cmake);$NinjaDir;$GccBin;" + $env:PATH

# --- sync canonical sources into the project ---------------------------------
Copy-Item "$RingDir\app\ring_board.*","$RingDir\app\ring_ble.*","$RingDir\app\ring_tests.h","$RingDir\app\ring_logic.h","$RingDir\app\madgwick.*" $Proj -Force
Copy-Item "$RingDir\app\app.c"     "$Proj\app.c" -Force
Copy-Item "$RingDir\tests\*.c"     "$Proj\tests" -Force
# The generated .slcp lists sources explicitly; a new tests/testNN_*.c must be
# added there (and slc regenerated) or it never reaches the CMake build.
$SlcpSrc = "$Proj\ring_hw_tests.slcp"
$slcpText = Get-Content $SlcpSrc -Raw
foreach ($tf in (Get-ChildItem "$RingDir\tests\test*.c")) {
  $rel = 'tests/' + $tf.Name
  if ($slcpText -notmatch [regex]::Escape($rel)) {
    Say "adding new test source to .slcp: $rel (forces slc generate)"
    $lines = $slcpText -split "`r?`n"
    $lastIdx = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
      if ($lines[$i] -match '^\s*- path: tests/test\d+_\w+\.c') { $lastIdx = $i }
    }
    if ($lastIdx -ge 0) {
      $indent = $lines[$lastIdx] -replace '(\S.*)$', ''
      $newLines = @($lines[0..$lastIdx]) + @("$indent- path: $rel") + @($lines[($lastIdx + 1)..($lines.Count - 1)])
      $slcpText = ($newLines -join "`n")
    }
    Set-Content $SlcpSrc $slcpText -NoNewline
    $Regen = $true
  }
}
# BMI270 driver (test 7) is staged in $Proj\bmi270 by scripts\stage-bmi270.ps1

# --- test selector: generated header (NOT the .slcp) so switching tests does
#     not change the slc inputs and the expensive `slc generate` is skipped ---
$cfgHeader = Join-Path $Proj 'ring_test_cfg.h'
$newCfg = "#pragma once`n#define RING_TEST_ID $Test`n"
if (-not (Test-Path $cfgHeader) -or ((Get-Content $cfgHeader -Raw) -ne $newCfg)) {
  Set-Content $cfgHeader $newCfg -NoNewline
  Say "test selector -> RING_TEST_ID=$Test"
}

if ($Action -in @('Build','BuildFlash')) {
  # Keep RING_TEST_ID out of the .slcp define block (legacy configs may carry it)
  $Slcp = "$Proj\ring_hw_tests.slcp"
  $s = Get-Content $Slcp -Raw
  if ($s -match '(?sm)\ndefine:\s*\n- name: RING_TEST_ID\s*\n\s*value:.*?(?=\n\S|\z)') {
    $s = $s -replace '(?sm)\ndefine:\s*\n- name: RING_TEST_ID\s*\n\s*value:.*?(?=\n\S|\z)', ''
    Set-Content $Slcp $s.TrimEnd() -NoNewline
  }

  # --- slc generate only when inputs changed (cached hash) -------------------
  $Btconf = "$Proj\config\btconf\gatt_configuration.btconf"
  $stamp  = "$Proj\.slc_gen_hash"
  $hash = (Get-FileHash $Slcp, $Btconf -Algorithm SHA256 | ForEach-Object Hash) -join ''
  $needGen = $Regen -or (-not (Test-Path $stamp)) -or (-not (Test-Path "$Proj\autogen\gatt_db.h")) -or ([string](Get-Content $stamp -Raw)).Trim() -ne $hash
  if ($needGen) {
    Say "slc generate (first build or slcp/btconf changed)..."
    Push-Location $Proj
    & $SlcBat generate -p ring_hw_tests.slcp --with segger_rtt,segger_rtt_printf,emlib_iadc,i2cspm:bmi270 2>&1 |
      ForEach-Object { [Console]::Out.WriteLine($_) }
    $genRc = $LASTEXITCODE
    Pop-Location
    if ($genRc -ne 0) { throw "slc generate failed (exit $genRc)." }
    Set-Content $stamp $hash -NoNewline
    Say "slc generate done"
  } else {
    Say "slc generate skipped (inputs unchanged - use -Regen to force)"
  }

  # Pin-tool leaves the bmi270 I2CSPM instance unconfigured (no board):
  # force I2C0, SCL=PC07, SDA=PC06, 400 kHz. Idempotent.
  $Cfg = "$Proj\config\sl_i2cspm_bmi270_config.h"
  $c = Get-Content $Cfg -Raw
  $c = $c -replace '(?m)^#define SL_I2CSPM_BMI270_SPEED_MODE\s+0', '#define SL_I2CSPM_BMI270_SPEED_MODE      1'
  $c = $c -replace '(?m)^//\s*#define SL_I2CSPM_BMI270_PERIPHERAL\s+I2C0', '#define SL_I2CSPM_BMI270_PERIPHERAL      I2C0'
  $c = $c -replace '(?m)^// #define SL_I2CSPM_BMI270_SCL_PIN\s+11', '#define SL_I2CSPM_BMI270_SCL_PIN         7'
  $c = $c -replace '(?m)^//\s*#define SL_I2CSPM_BMI270_SCL_PORT\s+SL_GPIO_PORT_C', '#define SL_I2CSPM_BMI270_SCL_PORT        SL_GPIO_PORT_C'
  $c = $c -replace '(?m)^// #define SL_I2CSPM_BMI270_SDA_PIN\s+10', '#define SL_I2CSPM_BMI270_SDA_PIN         6'
  $c = $c -replace '(?m)^//\s*#define SL_I2CSPM_BMI270_SDA_PORT\s+SL_GPIO_PORT_C', '#define SL_I2CSPM_BMI270_SDA_PORT        SL_GPIO_PORT_C'
  Set-Content $Cfg $c -NoNewline

  # --- OTA slot linker origin (tests 4/5/8): app at 0x08006000 behind stager ---
  # Flash end (0x080BE000) is unchanged in both forms, so the NVM3 region the
  # linker derives at the top of flash stays at the same absolute address.
  $LdFile = "$Proj\autogen\linkerfile.ld"
  $ld = Get-Content $LdFile -Raw
  if ($Test -in $OtaTests) {
    $ld2 = $ld -replace 'ORIGIN = 0x8000000, LENGTH = 0xbe000', 'ORIGIN = 0x8006000, LENGTH = 0xb8000'
    $ld2 = $ld2 -replace '0x8000000 \+ 0xbe000', '0x8006000 + 0xb8000'
  } else {
    $ld2 = $ld -replace 'ORIGIN = 0x8006000, LENGTH = 0xb8000', 'ORIGIN = 0x8000000, LENGTH = 0xbe000'
    $ld2 = $ld2 -replace '0x8006000 \+ 0xb8000', '0x8000000 + 0xbe000'
  }
  if ($ld2 -ne $ld) {
    Set-Content $LdFile $ld2 -NoNewline
    Say "linker flash origin patched (OTA slot for test $Test)" 
  }

  Say "cmake build (gcc/ninja, test $Test)..."
  Push-Location "$Proj\cmake_gcc"
  & $Cmake --workflow --preset project 2>&1 | ForEach-Object { [Console]::Out.WriteLine($_) }
  $cmRc = $LASTEXITCODE
  Pop-Location
  if ($cmRc -ne 0) { throw "CMake build failed (exit $cmRc)." }
  Say "build complete"
  if ($Test -in $OtaTests) {
    $Objcopy = Join-Path $GccBin 'arm-none-eabi-objcopy.exe'
    $Bin = "$Proj\cmake_gcc\build\base\ring_hw_tests_app.bin"
    & $Objcopy -O binary "$Proj\cmake_gcc\build\base\ring_hw_tests.out" $Bin
    if ($LASTEXITCODE -ne 0) { throw "objcopy to ring_hw_tests_app.bin failed (exit $LASTEXITCODE)." }
    $binSize = (Get-Item $Bin).Length
    if ($binSize -gt $OtaSlotSize) { throw "OTA app image too big for slot: $binSize > $OtaSlotSize bytes (trim the image or enlarge slots)" }
    Say "OTA payload ring_hw_tests_app.bin = $binSize bytes (slot max $OtaSlotSize); upload it later with scripts\ble_ota.py"
  }
}

$Hex = "$Proj\cmake_gcc\build\base\ring_hw_tests.hex"
if ($Action -in @('Flash','BuildFlash','Erase')) {
  $verb = 'FLASHING NOW'
  if ($Action -eq 'Erase') { $verb = 'ERASING NOW' }
  Say $Ruler
  Say ("  >>> {0}: {1}" -f $verb, $TestLabel)
  Say '  >>> Build is over - relax. Touch the 4-wire probe on J2 now and hold it for the dots until done:'
  Say '  >>>   GND=J2.4   SWDIO=J2.3   SWCLK=J2.2   VTARGET=J2.1 (3V)   DBG switch OFF'
  Say '  >>>   (README mirrored ref, left to right: TP2 RESET | 1 3V | 2 SWCLK | 3 SWDIO | 4 GND)'
  Say $Ruler
  Say "commander target check (expect ~3.0V on J2.1, DBG switch OFF)..."
  Say "probe check via commander device info..."
  $info = & $Cmdr device info --device $Device 2>&1 | Out-String
  if ($info -match 'ERROR|Cannot connect') {
    [Console]::Out.WriteLine($info); [Console]::Out.Flush()
    Say "diagnostics: USB J-Link probes visible to Windows:"
    $probes = Get-PnpDevice -PresentOnly -ErrorAction SilentlyContinue |
              Where-Object { $_.InstanceId -match 'VID_1366' }
    if ($probes) {
      $probes | ForEach-Object { Say ("  [{0}] {1}  ({2})" -f $_.Status, $_.FriendlyName, $_.InstanceId) }
    } else {
      Say "  (none found - probe not enumerated: replug USB data cable, try another port/cable)"
    }
    $bulkBad = $probes | Where-Object { $_.Status -ne 'OK' }
    $hint = ""
    if ($bulkBad) {
      $hint = ' A J-Link interface is in Error state (driver missing): install the SEGGER drivers from the SLT package: & "' + $env:USERPROFILE + '\.silabs\slt\installs\archive\segger-legacy-jlink-drivers\dpinst_x64.exe" /se /sw (admin), then replug.'
    }
    # Layer split: InitTarget()/Could not connect with the probe OK = probe USB
    # fine, ring did not answer SWD. jlink_check prints VTARGET mV + SWD answer.
    $JlinkCheck = Join-Path $PSScriptRoot 'jlink_check.py'
    if (Test-Path $JlinkCheck) {
      try {
        & python -u $JlinkCheck 2>&1 | ForEach-Object { Say ("  " + $_) }
        [Console]::Out.Flush()
      } catch { }
    }
    throw "NO J-LINK TARGET: Commander cannot see a target over SWD (DK2602A onboard J-Link or DBG1015A). If the probe is listed OK above, the J-Link opened fine but the ring did not answer (InitTarget) - see the [jlink] lines: VTARGET ~3000 mV expected, SWD order left to right TP2(RESET) | 1 3V | 2 SWCLK | 3 SWDIO | 4 GND, leads touching, target powered. Fail-fast before any flash/erase. Check: probe USB data cable plugged in, DBG1015A switch OFF (sensing) if used, ring wiring GND=J2.4 SWDIO=J2.3 SWCLK=J2.2 VTARGET=J2.1, target powered (DK USB / ring cell or J1 5.0V; meter J2.1 ~3.0V).$hint"
  }
  Say "target OK:`n$info"
  if ($Action -eq 'Erase') {
    $eRc = Invoke-WithDots $Cmdr @('erase', '--device', $Device) 'erasing target ...'
    if ($eRc -ne 0) { throw "Erase failed (commander exit $eRc)." }
    Say $Ruler
    Say ("  <<< ERASE DONE: {0} - probe may be removed" -f $TestLabel)
    Say $Ruler
    Say "erased."
    return
  }
  if (-not (Test-Path $Hex)) { throw "No hex at $Hex - run -Action Build first." }
  $flashFiles = @($Hex)
  if ($Test -in $OtaTests) {
    & (Join-Path $PSScriptRoot 'build-stager.ps1')
    $StagerHex = "$Proj\stager_build\stager.hex"
    if (-not (Test-Path $StagerHex)) { throw "Stager hex missing at $StagerHex (build-stager.ps1 failed)." }
    $flashFiles = @($StagerHex, $Hex)
    Say "OTA layout: flashing stager (0x08000000) + app slot (0x08006000) together"
  }
  $fRc = Invoke-WithDots $Cmdr (@('flash') + $flashFiles + @('--device', $Device)) ("FLASHING NOW $TestLabel ...")
  if ($fRc -ne 0) { throw "Flash failed (commander exit $fRc)." }
  $rRc = Invoke-WithDots $Cmdr @('device', 'reset', '--device', $Device) 'resetting target ...'
  if ($rRc -ne 0) { Say "WARN: reset exited $rRc (flash itself succeeded)" }
  Say $Ruler
  Say ("  <<< FLASH DONE: {0} - probe may be removed now" -f $TestLabel)
  Say '  <<< (keep the probe on J2 to stream the RTT log below; removing it only ends the stream, exit 0)'
  Say $Ruler
  Say "completed - logs via RTT over SWD (not VCOM)."
  if (-not $NoRtt) {
    $RttScript = Join-Path $PSScriptRoot 'rtt_read.py'
    $Elf = "$Proj\cmake_gcc\build\base\ring_hw_tests.out"
    $rttArgs = @('-u', $RttScript, '--elf', $Elf)
    if ($RttSeconds -gt 0) { $rttArgs += @('--duration', [string]$RttSeconds) }
    Say "streaming RTT logs via scripts\rtt_read.py (Ctrl+C to stop; a disconnect only logs an error and exits 0)..."
    $rttRc = 0
    try {
      & python @rttArgs
      $rttRc = $LASTEXITCODE
    } catch {
      Say "RTT reader failed to start: $($_.Exception.Message) (needs: pip install pylink-square)"
      $rttRc = -1
    }
    if ($rttRc -ne 0) {
      Say "RTT reader exited code $rttRc (see ERROR log above) - build/flash result unchanged, exiting 0."
    } else {
      Say "RTT stream ended (stop/disconnect) - build/flash result unchanged, exiting 0."
    }
  }
}
