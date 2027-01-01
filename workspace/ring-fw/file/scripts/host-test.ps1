# Host unit tests for the pure logic in app/ring_logic.h (no board/SDK needed).
# Finds any host C compiler on PATH (mingw gcc from WinLibs, clang, or MSVC cl).
# Exit code = test failures; throws if no host compiler is found.
$ErrorActionPreference = 'Stop'
$RingDir = Split-Path $PSScriptRoot -Parent
$Src = "$RingDir\tests\host\test_ring_logic.c"
$Out = "$RingDir\tests\host\test_ring_logic.exe"
if (Test-Path $Out) { Remove-Item $Out }

$gcc = Get-Command gcc -ErrorAction SilentlyContinue
$clang = Get-Command clang -ErrorAction SilentlyContinue
$cl = Get-Command cl -ErrorAction SilentlyContinue

if ($gcc) {
  # MinGW ld breaks on spaces in its own install path (WinGet installs under
  # "C:\Program Files\..."; junctions don't help — gcc canonicalizes).
  # Use a space-free copy at C:\mingw64 when present (see README Setup).
  $gccExe = $gcc.Source
  if ($gccExe -match ' ' -and (Test-Path 'C:\mingw64\bin\gcc.exe')) {
    $gccExe = 'C:\mingw64\bin\gcc.exe'
  }
  Write-Host "[host-test] gcc: $gccExe"
  & $gccExe -std=c11 -Wall -Wextra -I "$RingDir\app" $Src -o $Out -lm
} elseif ($clang) {
  Write-Host "[host-test] clang: $($clang.Source)"
  & $clang.Source -std=c11 -Wall -Wextra -I "$RingDir\app" $Src -o $Out -lm
} elseif ($cl) {
  Write-Host "[host-test] cl: $($cl.Source)"
  & $cl.Source /std:c11 /W4 /I "$RingDir\app" $Src /Fe:$Out /link msvcrt.lib
} else {
  throw "No host C compiler found (gcc/clang/cl). Install WinLibs GCC: winget install --id BrechtSanders.WinLibs.POSIX.UCRT --exact --scope machine"
}
if ($LASTEXITCODE -ne 0) { throw "Host test compile failed (exit $LASTEXITCODE)." }

Write-Host "[host-test] running..."
& $Out
$rc = $LASTEXITCODE
if ($rc -ne 0) { throw "Host tests FAILED ($rc checks failed)." }
Write-Host "[host-test] PASS"
