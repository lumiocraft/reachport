@echo off
rem Installs LumiRemote: starts it now and every time you sign in to Windows.
cd /d "%~dp0"
echo "%~dp0" | find /i "\Temp\" >nul && (
  echo Please extract the whole zip first, then run Install.bat from the extracted folder.
  pause
  exit /b 1
)
if not exist "LumiRemote.exe" (
  echo LumiRemote.exe was not found next to Install.bat.
  pause
  exit /b 1
)
start "" "%~dp0LumiRemote.exe" install
