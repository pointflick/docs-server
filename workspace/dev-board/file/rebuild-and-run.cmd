@echo off
rem Rebuild dev-board.exe from the current server.py/manager.py sources, then relaunch.
rem This is what the Desktop "Dev-Board" shortcut points at: the plain exe only
rem relaunches the binary that was frozen at build time.
cd /d "%~dp0"
for /f "tokens=5" %%a in ('netstat -ano -p TCP ^| findstr LISTENING ^| findstr :8765') do taskkill /PID %%a /F >nul 2>&1
timeout /t 2 /nobreak >nul
call build-exe.cmd
if errorlevel 1 pause & exit /b 1
start "" "%~dp0dev-board.exe" --open-browser >nul 2>&1
