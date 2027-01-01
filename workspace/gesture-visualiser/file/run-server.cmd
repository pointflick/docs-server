@echo off
setlocal
title Gesture Visualiser
cd /d "%~dp0"

echo Starting Gesture Visualiser...
set "GS_EXE=%~dp0bin\gesture-server.exe"
if not exist "%GS_EXE%" set "GS_EXE=%~dp0gesture-server.exe"
powershell -NoProfile -Command "$p=Get-CimInstance Win32_Process -Filter \"Name='gesture-server.exe'\" | Where-Object ExecutablePath -EQ $env:GS_EXE; if ($p) { $p | ForEach-Object { Stop-Process -Id $_.ProcessId -Force }; Write-Host 'Stopped previous gesture-server instance.' }"
echo.

if exist "bin\gesture-server.exe" (
  "bin\gesture-server.exe" -source sample %*
) else if exist "gesture-server.exe" (
  "gesture-server.exe" -source sample %*
) else (
  echo gesture-server.exe not found.
  echo.
  echo Build it first:
  echo   go build -o bin\gesture-server.exe ./cmd/gesture-server
  echo.
  pause
  exit /b 1
)

if errorlevel 1 (
  echo.
  echo gesture-server exited with an error.
  echo Scroll up for the FATAL / PANIC / server message, or run in PowerShell:
  echo   .\bin\gesture-server.exe -source sample
  echo.
  pause
)
