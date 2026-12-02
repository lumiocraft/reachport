<p align="center"><img src="docs/images/banner.svg" alt="LumiRemote: control your Windows laptop from Telegram" width="100%"></p>

<p align="center">
  <a href="../../actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/lumiocraft/reachport/ci.yml?branch=main&label=CI"></a>
  <a href="../../actions/workflows/e2e.yml"><img alt="Windows end-to-end" src="https://img.shields.io/github/actions/workflow/status/lumiocraft/reachport/e2e.yml?branch=main&label=Windows%20end-to-end"></a>
  <a href="../../releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/lumiocraft/reachport?color=e8a333"></a>
  <a href="LICENSE"><img alt="MIT" src="https://img.shields.io/badge/license-MIT-e8a333"></a>
  <img alt="Windows 10/11 x64" src="https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-2e7d4f">
</p>

# Reachport (formerly Lumio Windows Remote)

Control your Windows laptop from your phone with buttons in a private Telegram chat: shut down, restart, sleep, lock, screenshot, volume and more. The shutdown is **safe**: it asks your apps to close first and warns you before forcing anything.

One small program. No server, no open port, no account except your own free Telegram bot.

## Install

1. Download **LumiRemote-Windows.zip** from the [latest release](../../releases/latest) and extract it to a folder you will keep. Nothing in it needs editing.
2. Double-click **LumiRemote.exe** and click **Set up**. A window shows each of the four steps. No console window opens at any point.
3. Paste your bot token when asked. Get one free in Telegram: **@BotFather** > `/newbot` > pick a name and a username ending in `bot` > copy the token.
4. Open your bot in Telegram, press **Start**, and type the 6-digit code shown on the laptop screen.

Done. It now starts with Windows and messages you **"Laptop is on now"** (time, battery, buttons) every time the laptop starts or wakes from sleep. To remove it, double-click **LumiRemote.exe** again and click **Uninstall**.

Windows may show "protected your PC" because the program is not code-signed: **More info > Run anyway**.

## What it looks like

Every picture below is a real capture from the repo's own Windows end-to-end run (full screens and logs on the [ci-evidence branch](../../tree/ci-evidence)); the Telegram messages are quoted verbatim from the same run.

Setup, step by step:

1. First double-click: the welcome window offers a one-time **Set up** (about 3 minutes) or a single **Run once**.

   <img src="docs/images/steps/step-1-welcome.png" alt="Welcome window with Quit, Run once and Set up buttons" width="576">

2. A small window shows the four setup steps (unblock the downloaded files, turn on start with Windows, start LumiRemote, check it is running). It is part of the program: no console or `.bat` window opens.

   *Screenshot of this window: not captured yet. It needs a run on a real Windows machine (see below).*

3. Paste the bot token you got from **@BotFather**.

   <img src="docs/images/steps/step-3-token.png" alt="Token window asking for the Telegram bot token" width="580">

4. Type the 6-digit code from the laptop screen into your bot chat in Telegram.

   <img src="docs/images/steps/step-4-pairing.png" alt="Pairing window showing a 6-digit code" width="536">

5. Done: it confirms it is running and tells you to expect "Laptop is on now" in Telegram.

   <img src="docs/images/steps/step-5-running.png" alt="Confirmation that LumiRemote is running in the background" width="556">

In Telegram, from the same run:

> 💻 **Laptop is on now**
> 🕒 Tue 01 Dec, 11:40
> ⚡ Windows just started (booted a moment ago)
>
> *Tap a button:* the full grid from the Buttons table above.

`/status` answers with the real numbers:

> 💻 runnervmop6rv
> 🔌 No battery (plugged in)
> 🧠 CPU 0%
> 🧮 RAM 18% used (3.1 of 17.2 GB)
> 💾 C: 28 GB free of 161 GB
> ⏱ Up 0d 0h 7m

And a safe shutdown asks first, with a way out (this run used a 5-second close timeout; the default is 30):

> **Shut down the laptop?**
>
> I will ask every open app to close first (5s). Apps that still refuse (for example waiting on a "Save changes?" box) are force-closed after a short warning, so unsaved work in them can be lost. Press 🛑 Cancel any time before it finishes.
>
> *Buttons:* ✅ Yes, shut down safely · ❌ No

Day to day: the settings window saves to `config.ini` for you, and double-clicking `LumiRemote.exe` while it runs offers **Settings** and **Uninstall**; Uninstall stops the program and removes it from Windows startup without touching your files.

<img src="docs/images/steps/operation-settings.png" alt="Settings window with close timeout and never-close list" width="576">

<img src="docs/images/steps/operation-uninstall.png" alt="Uninstall window offering Cancel or Uninstall" width="580">


Double-clicking `LumiRemote.exe` also works: it shows a message saying it is running (or already running) and asks for what it still needs. After that it only runs quietly in the background.

If something does not work, `lumiremote.log` next to the program says why (it never contains your token). Common causes: antivirus removed the exe (restore it in Windows Security > Protection history), or you have not pressed **Start** in your bot yet (Telegram does not let a bot message you first).

## Buttons

| | |
|---|---|
| ⏻ 🔄 | **Shutdown / Restart**: safe, with confirmation, cancellable |
| 😴 🌙 🔒 | Sleep, hibernate, lock |
| 📸 🔋 | Screenshot, status (battery, CPU, RAM, disk, uptime) |
| 🔊 🔉 🔇 ⏯ ⏮ ⏭ | Volume and media keys |
| 🔆 🔅 | Laptop screen brightness |
| 🪟 🚀 | Running apps (tap ✖ to close one), open an app |

Commands also work: `/menu` `/status` `/screenshot` `/shutdown` `/restart` `/cancel` `/sleep` `/hibernate` `/lock` `/apps` `/open <app>` `/close <app>` `/kill <app>` `/brightness 40`.

## How it works

<p align="center"><img src="docs/images/architecture.svg" alt="Phone, Telegram, and LumiRemote on the laptop" width="100%"></p>

The program asks Telegram every few seconds whether you sent anything. The laptop always makes the call, so nothing connects into your laptop and your router needs no changes.

## Safe shutdown

<p align="center"><img src="docs/images/safe-shutdown.svg" alt="Safe shutdown sequence" width="100%"></p>

Apps that show a "Save changes?" box do not close by themselves. LumiRemote tells you which ones are still open, waits 10 seconds so you can cancel, then force-closes only those. Anything unsaved in them is lost, and the confirmation message says so.

## Settings

Everything is in `config.ini` next to the program. You normally never open it: the token and your Telegram id are filled in for you. Two settings are worth knowing:

- `close_timeout_seconds` (default 30, 5 to 600): how long apps get to close politely before the force-close warning.
- `never_close`: programs whose windows must never be closed or force-closed, even during a safe shutdown, comma separated and without `.exe`. Example: `never_close=AnyDesk,TeamViewer`. The window list and the shutdown sequence both skip them.

## Safety

- Only the Telegram account you paired can use it. Everyone else is ignored.
- Pairing needs a code that appears only on the laptop screen.
- Outbound HTTPS to Telegram only. The bot token stays in `config.ini` next to the program and is never logged.
- Shutdown and restart need a confirmation that expires after 60 seconds.

Details, limits and how to report a problem: [SECURITY.md](SECURITY.md). Anyone who controls your Telegram account controls your laptop through this bot, so turn on Telegram two-step verification.

## Limits

- It cannot turn on a laptop that is fully powered off, and cannot hear you while the laptop sleeps.
- A locked screen cannot be screenshotted. Brightness works on laptop panels, not most external monitors.
- Windows 10 and 11, 64-bit.

## Build from source

```
go test ./...
./scripts/build.sh v1.0.0     # dist/LumiRemote.exe and dist/LumiRemote-Windows.zip
```

Needs Go 1.22+ and `zip`. The icon, the version info shown in Explorer's Properties, and the manifest (DPI aware, no admin rights) are in `cmd/lumiremote/rsrc_windows_amd64.syso`, built from `winres/`:

```
go install github.com/tc-hib/go-winres@latest
cd winres && go-winres make --in winres.json --out ../cmd/lumiremote/rsrc --arch amd64
```

The Windows-specific code is in `cmd/lumiremote/platform_windows.go`; the rest (access control, pairing, confirmations, safe-shutdown sequence) is tested on any OS against a fake Telegram server and a fake computer.

## Tests

Two layers, both run by GitHub Actions on every push. Last full run: **all 21 Windows scenarios passed**, including a real `shutdown /s` that was then really cancelled, on a Windows Server 2025 runner. The Windows 10/11 desktop is the same code path but has not been run on a Windows 11 machine yet.

- `go test ./...` on Linux: access control, pairing, confirmations, the safe-shutdown sequence, all against a fake Telegram server and a fake computer.
- `test/e2e.ps1` on a real Windows machine (`.github/workflows/e2e.yml`): unpacks the release zip, runs `LumiRemote.exe install` (the same code as the Set up button), and drives the real windows and the real program while `test/mocktg` plays Telegram. It checks the startup entry, the popups, the token window, pairing, `/status`, the apps list, a real screenshot upload, the media keys, and the full safe-shutdown path including a real `shutdown /s` and a real `shutdown /a` cancel. Screenshots and logs are kept on the `ci-evidence` branch of each run.

```
# on Windows, after scripts/build.sh or the release zip exists
go build -o dist/mocktg.exe ./test/mocktg
powershell -ExecutionPolicy Bypass -File test/e2e.ps1 -Zip dist/LumiRemote-Windows.zip -Mock dist/mocktg.exe -Out evidence
```

The program reads three optional environment variables (`LUMIREMOTE_DRYRUN`, `LUMIREMOTE_SHUTDOWN_DELAY`, `LUMIREMOTE_FORCE_GRACE`) that only the tests set, so a test run never really locks, sleeps or shuts the machine down by accident.

## Credits

Copyright (c) 2026 [Lumiocraft](https://github.com/lumiocraft). Released under the [MIT License](LICENSE).
