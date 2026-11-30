@echo off
setlocal
cd /d "%~dp0"
title Lumio Windows Remote - Uninstall
echo.
echo   ==========================================================
echo    LUMIO WINDOWS REMOTE  (LumiRemote)  -  Uninstall
echo   ==========================================================
echo.
echo  [1/2] Stopping LumiRemote...
taskkill /im LumiRemote.exe /f >nul 2>&1 && (echo        stopped) || (echo        it was not running)
echo  [2/2] Removing it from Windows startup...
reg delete "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v LumiRemote /f >nul 2>&1 && (echo        done) || (echo        it was not set to start with Windows)
echo.
echo  Your files are not deleted. You can delete this folder yourself.
echo.
pause
