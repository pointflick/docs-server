@echo off
rem Run the ring footprint audit with KiCad's bundled Python.
rem Override the interpreter with:  set KICAD_PY=C:\path\to\python.exe
setlocal

if not defined KICAD_PY set "KICAD_PY=C:\Program Files\KiCad\10.0\bin\python.exe"
if not exist "%KICAD_PY%" (
    echo error: KiCad python not found at "%KICAD_PY%"
    echo set KICAD_PY to your KiCad python.exe and retry
    exit /b 3
)

"%KICAD_PY%" "%~dp0ring_footprint_audit.py" %*
exit /b %ERRORLEVEL%
