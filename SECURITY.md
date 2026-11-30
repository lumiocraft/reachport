# Security

LumiRemote can shut down, restart and screenshot a computer, so it is kept small on purpose.

## What protects you
- **Owner only.** Every message and button press is checked against your numeric Telegram user id and your private chat. Anyone else is ignored (their id is written to the local log, nothing else happens).
- **Pairing needs the laptop.** Until an owner is set, the bot controls nothing. Pressing Start in the bot shows a 6-digit code on the laptop screen, and only that code pairs an account. The code lasts 10 minutes, gets 5 tries, and pairing locks after 15 wrong codes until the program is restarted.
- **No open port.** Outbound HTTPS to `api.telegram.org` only. No inbound rule, no server.
- **Token stays local.** It lives in `config.ini` next to the program, is never logged and is removed from error messages.
- **Confirmation for shutdown and restart**, valid for 60 seconds. Commands that waited in Telegram's queue for more than 2 minutes are dropped.
- **Replies go only to the owner.** There is no code path that messages anyone else.
- Text you type in commands (`/open`, `/close`) reaches PowerShell as data through environment variables, never inside a script.

## What you should do
- Keep `config.ini` private. If the token leaks, revoke it in BotFather (`/revoke`) and run the program again to enter the new one.
- Anyone who controls your Telegram account (or your token) controls the laptop through this bot. Use Telegram two-step verification.
- Download only from this repository's Releases and compare the SHA-256 in `SHA256SUMS.txt`, or build it yourself with `scripts/build.sh`.

## Limits
- The program is not code-signed, so SmartScreen warns on first run, and some antivirus tools distrust unsigned programs that take screenshots. The source is here to read.
- It cannot wake a fully powered-off computer.

## Reporting a vulnerability
Open a private security advisory on this repository (Security tab, "Report a vulnerability"). Please do not post details publicly first.
