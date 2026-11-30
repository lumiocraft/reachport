@echo off
setlocal
cd /d "%~dp0"
set "LR_DIR=%~dp0"
title Lumio Windows Remote - Install
echo.
echo   ==========================================================
echo    LUMIO WINDOWS REMOTE  (LumiRemote)
echo    Control this laptop from Telegram - safe shutdown included
echo   ==========================================================
echo.
echo  Folder: %~dp0
echo.
echo "%~dp0" | find /i "\Temp\" >nul && (
  echo  [X] You are running this from inside the zip. Extract the whole zip first,
  echo      then run Install.bat from the extracted folder.
  goto :end
)
if not exist "LumiRemote.exe" (
  echo  [X] LumiRemote.exe is missing next to Install.bat.
  echo      Windows Security may have removed it. Open Windows Security, Virus and threat
  echo      protection, Protection history. If it is listed, choose Restore and Allow.
  echo      Then extract the zip again and run Install.bat.
  goto :end
)

echo  [1/4] Unblocking the downloaded files ^(removes the "protected your PC" prompt^)...
powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-ChildItem -LiteralPath $env:LR_DIR -File | Unblock-File" && (echo        done) || (echo        skipped, continuing)

echo  [2/4] Turning on start with Windows...
reg add "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v LumiRemote /t REG_SZ /d "\"%~dp0LumiRemote.exe\" --autostart" /f >nul && (echo        done) || (echo        FAILED to write the startup entry)

echo  [3/4] Starting LumiRemote...
taskkill /im LumiRemote.exe /f >nul 2>&1
start "" /d "%~dp0" "%~dp0LumiRemote.exe"
ping -n 7 127.0.0.1 >nul

tasklist /fi "imagename eq LumiRemote.exe" 2>nul | find /i "LumiRemote.exe" >nul && (
  echo  [4/4] LumiRemote is RUNNING in the background.
  echo.
  echo  Next: open your bot in Telegram and press Start. It will message you
  echo        "Laptop is on now" with the buttons.
) || (
  echo  [4/4] LumiRemote is NOT running.
  echo.
  echo  Likely causes:
  echo    - Windows Security or another antivirus blocked or removed LumiRemote.exe:
  echo      Windows Security, Virus and threat protection, Protection history,
  echo      then Restore and Allow on device, and run Install.bat again.
  echo    - A "Windows protected your PC" box is waiting: click More info, Run anyway.
)

echo.
echo  --- last lines of lumiremote.log ---
if exist "lumiremote.log" (
  powershell -NoProfile -ExecutionPolicy Bypass -Command "Get-Content -LiteralPath (Join-Path $env:LR_DIR 'lumiremote.log') -Tail 8"
) else (
  echo  ^(no log yet: the program never started^)
)

:end
echo.
pause
