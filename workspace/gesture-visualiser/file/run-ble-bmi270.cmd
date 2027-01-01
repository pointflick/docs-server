@echo off
setlocal
cd /d "%~dp0"
set "GS_EXE=%~dp0bin\gesture-server.exe"
if not exist "%GS_EXE%" set "GS_EXE=%~dp0gesture-server.exe"
powershell -NoProfile -Command "$p=Get-CimInstance Win32_Process -Filter \"Name='gesture-server.exe'\" | Where-Object ExecutablePath -EQ $env:GS_EXE; if ($p) { $p | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }; Write-Host 'Stopped previous gesture-server instance.' }"
if exist bin\gesture-server.exe (
  bin\gesture-server.exe -ble-bmi270 -addr :8080 %*
) else if exist gesture-server.exe (
  gesture-server.exe -ble-bmi270 -addr :8080 %*
) else (
  echo gesture-server.exe not found. Build it first.
  pause
  exit /b 1
)
if errorlevel 1 pause
