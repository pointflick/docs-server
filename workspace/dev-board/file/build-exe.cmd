@echo off
rem Rebuild dev-board.exe (one-file PyInstaller build of server.py).
rem Requires: python -m pip install pyinstaller
cd /d "%~dp0"
python -m PyInstaller --onefile --noconfirm --name dev-board ^
  --distpath . --workpath build --specpath . ^
  --add-data "config.json;." server.py
if errorlevel 1 pause
