# Build the OTA stager hex (stager/stager.c @ 0x08000000, 16 KB) with a direct
# arm-none-eabi-gcc build (no slc project): SDK startup + em_msc/em_cmu + our
# stager main, linked by stager/stager.ld. Output: studio\ring_hw_tests\
# stager_build\stager.hex. Rebuilds only when a source is newer than the hex
# (-Force overrides). Toolchain paths come from the cache written by
# build-flash.ps1 (studio\ring_hw_tests\.toolchain_paths.json).
param([switch]$Force)
$ErrorActionPreference = 'Stop'
function Say([string]$m) {
  [Console]::Out.WriteLine("[stager] $m"); [Console]::Out.Flush()
}

$RingDir = Split-Path $PSScriptRoot -Parent
$Proj    = Join-Path $RingDir 'studio\ring_hw_tests'
$Sdk     = Get-ChildItem $Proj -Directory -Filter 'simplicity_sdk_*' | Select-Object -First 1 | Select-Object -ExpandProperty FullName
if (-not $Sdk) { throw "Simplicity SDK copy not found under $Proj (generate the project first, see README Setup)." }

$CachePath = Join-Path $Proj '.toolchain_paths.json'
if (-not (Test-Path $CachePath)) { throw "Toolchain cache $CachePath missing - run build-flash.ps1 once first (it locates the toolchain)." }
$tools = Get-Content $CachePath -Raw | ConvertFrom-Json
$GccBin  = $tools.gcc
$gcc     = Join-Path $GccBin 'arm-none-eabi-gcc.exe'
$objcopy = Join-Path $GccBin 'arm-none-eabi-objcopy.exe'
if (-not (Test-Path $gcc))     { throw "gcc not found at $gcc (cache stale? delete $CachePath and re-run build-flash.ps1)" }
if (-not (Test-Path $objcopy)) { throw "objcopy not found at $objcopy" }

$OutDir = Join-Path $Proj 'stager_build'
New-Item -ItemType Directory -Force $OutDir | Out-Null
$Hex = Join-Path $OutDir 'stager.hex'
$Elf = Join-Path $OutDir 'stager.elf'

$SrcStartup = Join-Path $Sdk 'platform_core\platform\Device\SiliconLabs\EFR32BG27\Source\startup_efr32bg27.c'
$SrcMsc     = Join-Path $Sdk 'platform_core\platform\emlib\src\em_msc.c'
$SrcCmu     = Join-Path $Sdk 'platform_core\platform\emlib\src\em_cmu.c'
$SrcMain    = Join-Path $RingDir 'stager\stager.c'
$LdScript   = Join-Path $RingDir 'stager\stager.ld'
$Srcs = @($SrcMain, $SrcStartup, $SrcMsc, $SrcCmu)

$need = $Force -or -not (Test-Path $Hex)
if (-not $need) {
  $hexTime = (Get-Item $Hex).LastWriteTime
  foreach ($s in ($Srcs + $LdScript)) {
    if ((Get-Item $s).LastWriteTime -gt $hexTime) { $need = $true; break }
  }
}
if (-not $need) { Say "stager.hex up to date ($Hex)"; return }

$incs = @(
  (Join-Path $Proj 'config'),
  (Join-Path $Proj 'autogen'),
  (Join-Path $Sdk 'platform_core\platform\Device\SiliconLabs\EFR32BG27\Include'),
  (Join-Path $Sdk 'platform_core\platform\emlib\inc'),
  (Join-Path $Sdk 'platform_core\platform\common\inc'),
  (Join-Path $Sdk 'platform_core\platform\common\inc\errno_error_codes\inc'),
  (Join-Path $Sdk 'platform_core\platform\service\sl_log\inc'),
  (Join-Path $Sdk 'platform_core\platform\driver\gpio\inc'),
  (Join-Path $Sdk 'platform_core\platform\service\device_manager\inc'),
  (Join-Path $Sdk 'cmsis\Core\Include'),
  (Join-Path $Sdk 'cmsis\Core\Include\m-profile')
)
$incArgs = $incs | ForEach-Object { "-I$_" }
$args = @('-mcpu=cortex-m33', '-mthumb', '-mfpu=fpv5-sp-d16', '-mfloat-abi=hard',
          '-Os', '-g', '--specs=nano.specs', '-ffunction-sections', '-fdata-sections',
          '-DEFR32BG27C140F768IM40=1', '-D__NO_SYSTEM_INIT=1',
          '-T', $LdScript, '-Wl,--gc-sections', '-nostdlib', '-o', $Elf) + $incArgs + $Srcs + @('-lgcc', '-lc_nano', '-lm')
Say "compiling stager (gcc direct, no slc)..."
& $gcc @args
if ($LASTEXITCODE -ne 0) { throw "stager compile failed (exit $LASTEXITCODE)." }
& $objcopy -O ihex $Elf $Hex
if ($LASTEXITCODE -ne 0) { throw "stager objcopy failed (exit $LASTEXITCODE)." }
$size = (Get-Item $Elf).Length
Say "stager built: $Hex (elf $size bytes)"
