<p align="center"><img src="docs/images/banner.svg" alt="LumiRemote: control your Windows laptop from Telegram" width="100%"></p>

<p align="center">
  <a href="../../actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/lumiocraft/lumiremote/ci.yml?branch=main&label=CI"></a>
  <a href="../../releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/lumiocraft/lumiremote"></a>
  <a href="LICENSE"><img alt="MIT" src="https://img.shields.io/badge/license-MIT-blue"></a>
  <img alt="Windows 10/11 x64" src="https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-0078d4">
</p>

# LumiRemote

Control your Windows laptop from your phone with buttons in a private Telegram chat: shut down, restart, sleep, lock, screenshot, volume and more. The shutdown is **safe**: it asks your apps to close first and warns you before forcing anything.

One small program. No server, no open port, no account except your own free Telegram bot.

<!-- Screenshots: when docs/screenshots/menu.png, shutdown-confirm.png and status.png exist, delete this line and the closing line below.
<p align="center">
  <img src="docs/screenshots/menu.png" alt="Control panel" width="30%">
  <img src="docs/screenshots/shutdown-confirm.png" alt="Shutdown confirmation" width="30%">
  <img src="docs/screenshots/status.png" alt="Status" width="30%">
</p>
Screenshots: end of comment -->

## Install

1. Download **LumiRemote-Windows.zip** from the [latest release](../../releases/latest) and extract it to a folder you will keep.
2. Double-click **Install.bat**.
3. Paste your bot token when asked. Get one free in Telegram: **@BotFather** > `/newbot` > pick a name and a username ending in `bot` > copy the token.
4. Open your bot in Telegram, press **Start**, and type the 6-digit code shown on the laptop screen.

Done. It now starts with Windows and messages you **"Laptop is on now"** (time, battery, buttons) every time the laptop starts or wakes from sleep. Remove it with **Uninstall.bat**.

Windows may show "protected your PC" because the program is not code-signed: **More info > Run anyway**.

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

Needs Go 1.22+ and `zip`. The Windows-specific code is in `cmd/lumiremote/platform_windows.go`; the rest (access control, pairing, confirmations, safe-shutdown sequence) is tested on any OS against a fake Telegram server and a fake computer.

## Credits

Created by **Ahmed Mohamed Gomaa** ([lumiocraft](https://github.com/lumiocraft)). Released under the [MIT License](LICENSE). Copyright (c) 2026 Ahmed Mohamed Gomaa (lumiocraft).
