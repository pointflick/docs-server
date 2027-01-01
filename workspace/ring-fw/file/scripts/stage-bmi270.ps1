# Stage the Bosch BMI270 driver (test 7) into the generated Studio project.
# Source of truth stays code/test BMI270/components/bmi270 (BSD-3, keep LICENSE).
param(
  [string]$Project = (Join-Path (Split-Path $PSScriptRoot -Parent) 'studio\ring_hw_tests')
)
$ErrorActionPreference = 'Stop'
$SrcRoot = 'C:\Users\t11zw\OneDrive\Documents\projects\pilOt\code\test BMI270\components\bmi270'
$Files = @('bmi2.c','bmi270.c','bmi2.h','bmi270.h','bmi2_defs.h','LICENSE')
foreach ($f in $Files) {
  $src = Join-Path $SrcRoot $f
  if (-not (Test-Path $src)) { throw "Missing $src - sibling test BMI270 project not found." }
}
if (-not (Test-Path $Project)) {
  throw "Studio project '$Project' not found. Create it first (README Setup steps 1-6), or pass -Project."
}
$Dst = Join-Path $Project 'bmi270'
New-Item -ItemType Directory -Force -Path $Dst | Out-Null
foreach ($f in $Files) { Copy-Item (Join-Path $SrcRoot $f) (Join-Path $Dst $f) -Force }
Write-Host "Staged Bosch BMI270 driver -> $Dst"
Write-Host "In Studio: add bmi270/bmi2.c + bmi270/bmi270.c to the build, include path bmi270/."
