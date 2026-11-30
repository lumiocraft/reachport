@echo off
rem Stops LumiRemote and removes it from Windows startup. Nothing is deleted.
cd /d "%~dp0"
taskkill /im LumiRemote.exe /f >nul 2>&1
start "" "%~dp0LumiRemote.exe" uninstall
