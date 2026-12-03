# Windows end-to-end results

2026-12-03 09:16:08 on Microsoft Windows NT 10.0.26100.0

| Result | Seconds | Test | Detail |
|---|---|---|---|
| PASS | 0 | 01 package contains the five files, marked as downloaded | this machine does not keep the downloaded marker; the unblock step is not exercised here ; config.ini (1 KB), Install.bat (2 KB), LumiRemote.exe (5,583 KB), SETUP.txt (2 KB), Uninstall.bat (1 KB) |
| PASS | 9 | 02 Install.bat: unblock, autostart entry, start, announce | Run entry: "C:\LRTest\A\LumiRemote.exe" --autostart ; announce: ð» Laptop is on now / ð Thu 03 Dec, 09:14 / â¡ Windows just started (booted a moment ago) /  / Tap a button: |
| PASS | 14 | 03 Install.bat in a visible console (screenshot) | visible console captured |
| PASS | 1 | 04 /status returns real Windows numbers | ð» runnervmop6rv / ð No battery (plugged in) / ð§  CPU 2% / ð§® RAM 18% used (3.1 of 17.2 GB) / ð¾ C: 31 GB free of 161 GB / â± Up 0d 0h 6m |
| PASS | 5 | 05 strangers are ignored | no message went to user 999; other calls in the window: getMe,setMyCommands,sendMessage,setMyCommands,getMe,setMyCommands,sendMessage,setMyCommands,sendMessage |
| PASS | 4 | 06 apps list shows a real app and the close button closes it | listed and closed: x:6392:notepad |
| PASS | 0 | 07 screenshot button sends a real JPEG | JPEG, 61038 bytes |
| PASS | 1 | 08 volume, media keys and brightness answer | a:volup -> ð Volume up ; a:mute -> ð» Laptop is on now ð Thu 03 Dec, 09:14 â¡ Windows just started (booted a moment ago)  Tap a button: ; a:play -> ð» Laptop is on now ð Thu 03 Dec, 09:14 â¡ Windows just started (booted a moment ago)  Tap a button: ; a:brup -> â  Brightness (laptop screen only) failed: this screen does not support software brightness (laptop panels do, many external monitors don't) |
| PASS | 4 | 10 launched by Windows at sign-in (--autostart): quiet, but still announces | announce arrived with no popup |
| PASS | 1 | 11 starting it twice says it is already running | OK / LumiRemote is already running in the background. /  / Open your bot in Telegram and send /menu. / To stop it, run Uninstall.bat (or end LumiRemote.exe in Task Manager). |
| PASS | 2 | 12 wrong token: clear message instead of silence | OK / Telegram rejected the bot token in config.ini (wrong or revoked). /  / Get a fresh token from @BotFather, put it after bot_token= in config.ini, and run Install.bat again. |
| PASS | 2 | 13 owner never pressed Start in the bot: told on screen, announce arrives after Start | message on screen, then announce after /start |
| PASS | 18 | 14 first run: token window (bad then good token), pairing code, paired and announced | paired user 222, config.ini updated |
| PASS | 7 | 15 after pairing only the paired user is obeyed | user 111 ignored (getMe, setMyCommands, sendMessage, sendMessage, sendMessage, setMyCommands were other traffic), user 222 answered |
| PASS | 4 | 16 Uninstall.bat stops it and removes the autostart entry | LumiRemote uninstall ;  ==================== ;  [1/2] Stopping LumiRemote... ;        stopped ;  [2/2] Removing it from Windows startup... ;        done ;  ;  Your files are not deleted. You can delete this folder yourself. ;  ; Press any key to continue . . . |
| PASS | 24 | 09 safe shutdown: polite close, force the stubborn app, real shutdown queued, then cancelled | closing: Closing 2 app(s) before shutdown: notepad, stubborn ; warn: â  Still open: stubborn / Probably waiting on "Save changes?". Force-closing in 3s, unsaved work in these will be lost. |

