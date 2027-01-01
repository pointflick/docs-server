@echo off
rem Board electrical + geometry checks for ring.kicad_pcb:
rem   1. ring_board_audit.mjs  (node)   - vias, clearances, zones, keepout, inventory
rem   2. kicad-cli pcb drc     (KiCad)  - connectivity + schematic parity (the authority)
rem Override node with:  set NODE=C:\path\to\node.exe
setlocal
set "PCB=%~dp0..\ring.kicad_pcb"
set "OUT=%TEMP%\ring_drc.json"
set EXITCODE=0

if not defined NODE set "NODE=node.exe"

echo === 1. board geometry audit ===
"%NODE%" "%~dp0ring_board_audit.mjs" %*
if errorlevel 3 ( exit /b 3 ) else if errorlevel 1 set EXITCODE=1

echo.
echo === 2. kicad-cli DRC + schematic parity ===
if not exist "%KICAD_CLI%" set "KICAD_CLI=C:\Program Files\KiCad\10.0\bin\kicad-cli.exe"
if not exist "%KICAD_CLI%" (
    echo error: kicad-cli not found at "%KICAD_CLI%"
    echo set KICAD_CLI to your kicad-cli.exe and retry
    exit /b 3
)
"%KICAD_CLI%" pcb drc --output "%OUT%" --format json --units mm --schematic-parity --exit-code-violations "%PCB%"
if errorlevel 1 (
    echo DRC/parity violations found - full report: %OUT%
    set EXITCODE=1
)

exit /b %EXITCODE%
