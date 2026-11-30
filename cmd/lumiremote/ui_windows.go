package main

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// This file owns every window LumiRemote shows on the laptop screen. They all
// share one brand kit (navy background, sky-to-violet accent, the Lumio logo)
// so setup, pairing and messages look like one product. The windows are small
// PowerShell/WinForms dialogs: no extra dependencies, and the background
// process itself never loads any UI library, so its memory use stays tiny.

//go:embed logo.png
var logoPNG []byte

// logoPath writes the embedded logo to the temp dir once and returns its path.
func logoPath() string {
	p := filepath.Join(os.TempDir(), "lumio-windows-remote", "logo.png")
	if st, err := os.Stat(p); err == nil && st.Size() == int64(len(logoPNG)) {
		return p
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, logoPNG, 0o644); err != nil {
		return ""
	}
	return p
}

func pairDir() string { return filepath.Join(os.TempDir(), "lumio-windows-remote") }

// pairingDone tells an open pairing window to close (the user just paired).
func pairingDone() {
	_ = os.MkdirAll(pairDir(), 0o755)
	_ = os.WriteFile(filepath.Join(pairDir(), "pairing-done.flag"), []byte("done"), 0o644)
}

// psAsync starts a PowerShell UI script and returns immediately; the window
// outlives the caller, so message windows never block the bot.
func psAsync(script string, env ...string) {
	pre := "$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';try{[Console]::OutputEncoding=[Text.Encoding]::UTF8}catch{};"
	u := utf16.Encode([]rune(pre + script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.Env = append(os.Environ(), env...)
	hide(c)
	_ = c.Start()
}

// uiPreamble is the shared brand kit every dialog starts with: deep-green
// glass surfaces, mint accent, rounded corners (DWM on Windows 11, a rounded
// region elsewhere), a dark title bar and the Lumio logo.
const uiPreamble = `
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$script:LrNavy  = [System.Drawing.Color]::FromArgb(11,36,27)
$script:LrNavy2 = [System.Drawing.Color]::FromArgb(20,56,42)
$script:LrSky   = [System.Drawing.Color]::FromArgb(127,212,168)
$script:LrViol  = [System.Drawing.Color]::FromArgb(52,211,153)
$script:LrInk   = [System.Drawing.Color]::FromArgb(240,247,243)
$script:LrMute  = [System.Drawing.Color]::FromArgb(176,205,193)
$script:LrRed   = [System.Drawing.Color]::FromArgb(248,113,113)
$script:LrGhost  = [System.Drawing.Color]::FromArgb(24,62,47)
$script:LrGhostH = [System.Drawing.Color]::FromArgb(33,80,60)
$script:LrGhostLn= [System.Drawing.Color]::FromArgb(70,104,86)
$script:LrMintH = [System.Drawing.Color]::FromArgb(152,224,188)
$script:LrMintD = [System.Drawing.Color]::FromArgb(100,184,142)
$script:LrBtnInk= [System.Drawing.Color]::FromArgb(6,32,22)
if (-not ('LrWin' -as [type])) {
  Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrWin { [DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr h, int c); [DllImport("user32.dll")] public static extern bool SetForegroundWindow(System.IntPtr h); [DllImport("dwmapi.dll")] public static extern int DwmSetWindowAttribute(System.IntPtr h, int attr, ref int val, int size); }'
}

function LrFont([single]$size, [int]$style = 0) {
  foreach ($fam in @('Segoe UI Variable Text', 'Segoe UI')) {
    try { return New-Object System.Drawing.Font($fam, $size, [System.Drawing.FontStyle]$style) } catch {}
  }
  return New-Object System.Drawing.Font('Microsoft Sans Serif', $size, [System.Drawing.FontStyle]$style)
}

function Set-LrRounded($ctrl, [int]$radius) {
  $r = $ctrl.ClientRectangle
  if ($r.Width -le 0 -or $r.Height -le 0) { return }
  $d = $radius * 2
  $gp = New-Object System.Drawing.Drawing2D.GraphicsPath
  $gp.AddArc($r.X, $r.Y, $d, $d, 180, 90)
  $gp.AddArc($r.Right - $d, $r.Y, $d, $d, 270, 90)
  $gp.AddArc($r.Right - $d, $r.Bottom - $d, $d, $d, 0, 90)
  $gp.AddArc($r.X, $r.Bottom - $d, $d, $d, 90, 90)
  $gp.CloseFigure()
  $old = $ctrl.Region
  $ctrl.Region = New-Object System.Drawing.Region($gp)
  if ($old) { $old.Dispose() }
  $gp.Dispose()
}

function New-LumioForm([string]$title, [string]$subtitle, [int]$w, [int]$h) {
  $f = New-Object System.Windows.Forms.Form
  $f.Text = $title
  $f.ClientSize = New-Object System.Drawing.Size($w, $h)
  $f.StartPosition = 'CenterScreen'
  $f.FormBorderStyle = 'FixedDialog'
  $f.MaximizeBox = $false
  $f.MinimizeBox = $false
  $f.TopMost = $true
  $f.BackColor = $script:LrNavy
  $f.ForeColor = $script:LrInk
  $f.Font = LrFont 10

  # glass body: soft vertical gradient instead of a flat fill
  $f.Add_Paint({ param($s, $e)
    $r = $s.ClientRectangle
    if ($r.Width -gt 0 -and $r.Height -gt 0) {
      $br = New-Object System.Drawing.Drawing2D.LinearGradientBrush($r, $script:LrNavy, $script:LrNavy2, [System.Drawing.Drawing2D.LinearGradientMode]::Vertical)
      $e.Graphics.FillRectangle($br, $r)
      $br.Dispose()
    }
  })

  # rounded corners and a dark title bar from the Desktop Window Manager;
  # on older Windows the rounded region below does the corners instead
  [void]$f.Handle
  $setDark = { try { $on = 1; [void][LrWin]::DwmSetWindowAttribute($script:LrForm.Handle, 20, [ref]$on, 4); [void][LrWin]::DwmSetWindowAttribute($script:LrForm.Handle, 19, [ref]$on, 4) } catch {} }
  $script:LrForm = $f
  & $setDark
  $f.Add_Shown({ try { $on = 1; [void][LrWin]::DwmSetWindowAttribute($script:LrForm.Handle, 20, [ref]$on, 4); [void][LrWin]::DwmSetWindowAttribute($script:LrForm.Handle, 19, [ref]$on, 4) } catch {} })
  $rounded = $false
  try { $corner = 2; $rounded = ([LrWin]::DwmSetWindowAttribute($f.Handle, 33, [ref]$corner, 4) -eq 0) } catch {}
  if (-not $rounded) { Set-LrRounded $f 14 }
  try { $backdrop = 3; [void][LrWin]::DwmSetWindowAttribute($f.Handle, 38, [ref]$backdrop, 4) } catch {}

  $bar = New-Object System.Windows.Forms.Panel
  $bar.Dock = 'Top'
  $bar.Height = 3
  $bar.Add_Paint({ param($s, $e)
    $r = $s.ClientRectangle
    if ($r.Width -gt 0 -and $r.Height -gt 0) {
      $br = New-Object System.Drawing.Drawing2D.LinearGradientBrush($r, $script:LrSky, $script:LrViol, [System.Drawing.Drawing2D.LinearGradientMode]::Horizontal)
      $e.Graphics.FillRectangle($br, $r)
      $br.Dispose()
    }
  })
  $f.Controls.Add($bar)

  if ($env:LR_LOGO -and (Test-Path $env:LR_LOGO)) {
    $pb = New-Object System.Windows.Forms.PictureBox
    $pb.Size = New-Object System.Drawing.Size(44, 44)
    $pb.Location = New-Object System.Drawing.Point(18, 16)
    $pb.SizeMode = 'Zoom'
    $pb.Image = [System.Drawing.Image]::FromFile($env:LR_LOGO)
    $f.Controls.Add($pb)
  }

  $t = New-Object System.Windows.Forms.Label
  $t.Text = 'Lumio Windows Remote'
  $t.Font = LrFont 13.5 1
  $t.ForeColor = $script:LrInk
  $t.AutoSize = $true
  $t.Location = New-Object System.Drawing.Point(74, 18)
  $f.Controls.Add($t)

  $s = New-Object System.Windows.Forms.Label
  $s.Text = $subtitle
  $s.Font = LrFont 9
  $s.ForeColor = $script:LrMute
  $s.AutoSize = $true
  $s.Location = New-Object System.Drawing.Point(74, 46)
  $f.Controls.Add($s)

  # Event handlers run after this function returns, when its locals are gone.
  # Anything they touch must live in script scope.
  $script:LrForm = $f
  $script:LrTimer = New-Object System.Windows.Forms.Timer
  $script:LrTimer.Interval = 250
  $script:LrTimer.Add_Tick({ try { [void][LrWin]::ShowWindow($script:LrForm.Handle, 5); [void][LrWin]::SetForegroundWindow($script:LrForm.Handle) } catch {}; try { $script:LrTimer.Stop() } catch {} })
  $script:LrTimer.Start()
  $f.Add_Shown({ try { [void][LrWin]::ShowWindow($script:LrForm.Handle, 5) } catch {} })
  return $f
}

function New-LumioButton([string]$text, [bool]$primary, [int]$x, [int]$y) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = $text
  $b.FlatStyle = 'Flat'
  $b.Size = New-Object System.Drawing.Size(96, 32)
  $b.Location = New-Object System.Drawing.Point($x, $y)
  $b.Font = LrFont 9.5 1
  if ($primary) {
    $b.BackColor = $script:LrSky
    $b.ForeColor = $script:LrBtnInk
    $b.FlatAppearance.BorderSize = 0
    $b.FlatAppearance.MouseOverBackColor = $script:LrMintH
    $b.FlatAppearance.MouseDownBackColor = $script:LrMintD
  } else {
    $b.BackColor = $script:LrGhost
    $b.ForeColor = $script:LrInk
    $b.FlatAppearance.BorderSize = 1
    $b.FlatAppearance.BorderColor = $script:LrGhostLn
    $b.FlatAppearance.MouseOverBackColor = $script:LrGhostH
    $b.FlatAppearance.MouseDownBackColor = $script:LrNavy2
  }
  Set-LrRounded $b 10
  return $b
}
`

func notify(title, text string) {
	psAsync(uiPreamble+`
$lines = ($env:LR_TEXT -split [char]10).Count
$h = 150 + 24 * $lines
if ($h -gt 460) { $h = 460 }
$f = New-LumioForm $env:LR_TITLE '' 540 $h
$m = New-Object System.Windows.Forms.Label
$m.Location = New-Object System.Drawing.Point(20, 78)
$m.Size = New-Object System.Drawing.Size(500, ($h - 140))
$m.ForeColor = $script:LrInk
$m.Text = $env:LR_TEXT
$f.Controls.Add($m)
$ok = New-LumioButton 'OK' $true (($f.ClientSize.Width - 96) / 2) ($h - 52)
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
[void]$f.ShowDialog()
`, "LR_TITLE="+title, "LR_TEXT="+text, "LR_LOGO="+logoPath())
}

// promptToken shows the branded setup window asking for the bot token.
// ok is false if the user cancels.
func promptToken(msg string) (string, bool) {
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'LumiRemote setup' 'One-time setup, about a minute' 560 384
$h = New-Object System.Windows.Forms.Label
$h.Location = New-Object System.Drawing.Point(20, 82)
$h.Size = New-Object System.Drawing.Size(520, 168)
$h.ForeColor = $script:LrMute
$h.Text = "Create your own free Telegram bot first (1 minute):" + [Environment]::NewLine + [Environment]::NewLine + "1. In Telegram, open @BotFather and send /newbot" + [Environment]::NewLine + "2. Choose a name, then a username that ends with bot" + [Environment]::NewLine + "3. BotFather sends a token like 123456789:AAE... Copy it" + [Environment]::NewLine + [Environment]::NewLine + "Then paste the token below and click OK."
$f.Controls.Add($h)
$e = New-Object System.Windows.Forms.Label
$e.Location = New-Object System.Drawing.Point(20, 252)
$e.Size = New-Object System.Drawing.Size(520, 22)
$e.ForeColor = $script:LrRed
$e.Text = $env:LR_ARG
$f.Controls.Add($e)
$t = New-Object System.Windows.Forms.TextBox
$t.Location = New-Object System.Drawing.Point(20, 278)
$t.Size = New-Object System.Drawing.Size(520, 28)
$t.BackColor = $script:LrNavy2
$t.ForeColor = $script:LrInk
$t.BorderStyle = 'FixedSingle'
$f.Controls.Add($t)
$ok = New-LumioButton 'OK' $true 348 330
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-LumioButton 'Cancel' $false 452 330
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$f.Add_Shown({ $t.Focus() })
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { $t.Text.Trim() }
`, "LR_ARG="+msg, "LR_LOGO="+logoPath())
	out = strings.TrimSpace(out)
	return out, err == nil && out != ""
}

// showPairing displays the pairing code in a branded window. If a pairing
// window is already open it picks up the new code from the file, so repeated
// /start messages do not stack windows. The window closes itself when pairing
// completes (pairingDone) or when the user clicks OK.
func showPairing(code string) {
	dir := pairDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	_ = os.Remove(filepath.Join(dir, "pairing-done.flag"))
	_ = os.WriteFile(filepath.Join(dir, "pairing-code.txt"), []byte(code), 0o644)
	// Fresh lock = a window is already open and watching the code file.
	if st, err := os.Stat(filepath.Join(dir, "pairing-open.lock")); err == nil && time.Since(st.ModTime()) < 12*time.Minute {
		return
	}
	psAsync(uiPreamble+`
$lock = Join-Path $env:LR_DIR 'pairing-open.lock'
$done = Join-Path $env:LR_DIR 'pairing-done.flag'
$codeFile = Join-Path $env:LR_DIR 'pairing-code.txt'
New-Item -Path $lock -ItemType File -Force | Out-Null
try {
  $f = New-LumioForm 'LumiRemote pairing' 'Connect your Telegram account' 480 330
  $cap = New-Object System.Windows.Forms.Label
  $cap.Text = 'Type this code in your bot in Telegram:'
  $cap.ForeColor = $script:LrMute
  $cap.AutoSize = $true
  $cap.Location = New-Object System.Drawing.Point(20, 86)
  $f.Controls.Add($cap)
  $code = New-Object System.Windows.Forms.Label
  $code.Text = (Get-Content $codeFile -Raw).Trim()
  $code.Font = New-Object System.Drawing.Font('Consolas', 36, [System.Drawing.FontStyle]::Bold)
  $code.ForeColor = $script:LrSky
  $code.AutoSize = $true
  $code.Location = New-Object System.Drawing.Point(20, 116)
  $f.Controls.Add($code)
  $note = New-Object System.Windows.Forms.Label
  $note.Text = "The code works for 10 minutes." + [Environment]::NewLine + "If you did not ask for it, just ignore it."
  $note.ForeColor = $script:LrMute
  $note.Size = New-Object System.Drawing.Size(440, 44)
  $note.Location = New-Object System.Drawing.Point(20, 196)
  $f.Controls.Add($note)
  $ok = New-LumioButton 'OK' $true 192 256
  $ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
  $f.AcceptButton = $ok
  $f.Controls.Add($ok)
  $script:LrDone = $done
  $script:LrCodeFile = $codeFile
  $script:LrCodeLabel = $code
  $script:LrPairForm = $f
  $script:LrWatch = New-Object System.Windows.Forms.Timer
  $script:LrWatch.Interval = 1000
  $script:LrWatch.Add_Tick({
    if (Test-Path $script:LrDone) { $script:LrWatch.Stop(); $script:LrPairForm.Close(); return }
    try {
      $c = (Get-Content $script:LrCodeFile -Raw).Trim()
      if ($c -and $c -ne $script:LrCodeLabel.Text) { $script:LrCodeLabel.Text = $c }
    } catch {}
  })
  $script:LrWatch.Start()
  [void]$f.ShowDialog()
} finally {
  Remove-Item $lock -Force -ErrorAction SilentlyContinue
}
`, "LR_DIR="+dir, "LR_LOGO="+logoPath())
}

// welcomeChoice is shown when LumiRemote is double-clicked but not installed
// yet. It returns "install", "once" or "quit".
func welcomeChoice() string {
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'Lumio Windows Remote' 'Control this laptop from Telegram' 560 330
$h = New-Object System.Windows.Forms.Label
$h.Location = New-Object System.Drawing.Point(20, 84)
$h.Size = New-Object System.Drawing.Size(520, 110)
$h.ForeColor = $script:LrMute
$h.Text = "Welcome. LumiRemote runs quietly in the background and answers only your Telegram account: safe shutdown, restart, sleep, lock, screenshot, volume and more." + [Environment]::NewLine + [Environment]::NewLine + "Set it up once (about 3 minutes) and it starts with Windows. No server, no open port, no account except your own free Telegram bot."
$f.Controls.Add($h)
$ok = New-LumioButton 'Set up' $true 130 236
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$once = New-LumioButton 'Run once' $false 236 236
$once.DialogResult = [System.Windows.Forms.DialogResult]::No
$f.Controls.Add($once)
$c = New-LumioButton 'Quit' $false 342 236
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
switch ($f.ShowDialog()) {
  ([System.Windows.Forms.DialogResult]::OK) { 'install' }
  ([System.Windows.Forms.DialogResult]::No) { 'once' }
  default { 'quit' }
}
`, "LR_LOGO="+logoPath())
	if err != nil {
		return "quit"
	}
	return strings.TrimSpace(out)
}

// settingsWindow edits the two user-facing settings in config.ini.
func settingsWindow(cfgPath string) {
	cfg, err := loadConfig(cfgPath)
	if err != nil && !os.IsNotExist(unwrap(err)) {
		notify("LumiRemote", "There is a problem in config.ini: "+err.Error()+"\n\nFile: "+cfgPath)
		return
	}
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'Lumio Windows Remote settings' 'Saved in config.ini next to the program' 560 356
$l1 = New-Object System.Windows.Forms.Label
$l1.Text = 'Seconds apps get to close politely during a safe shutdown (5 to 600):'
$l1.ForeColor = $script:LrMute
$l1.AutoSize = $true
$l1.Location = New-Object System.Drawing.Point(20, 86)
$f.Controls.Add($l1)
$t1 = New-Object System.Windows.Forms.TextBox
$t1.Location = New-Object System.Drawing.Point(20, 110)
$t1.Size = New-Object System.Drawing.Size(120, 28)
$t1.BackColor = $script:LrNavy2
$t1.ForeColor = $script:LrInk
$t1.BorderStyle = 'FixedSingle'
$t1.Text = $env:LR_TIMEOUT
$f.Controls.Add($t1)
$l2 = New-Object System.Windows.Forms.Label
$l2.Text = 'Programs LumiRemote must never close (comma separated, without .exe):'
$l2.ForeColor = $script:LrMute
$l2.AutoSize = $true
$l2.Location = New-Object System.Drawing.Point(20, 156)
$f.Controls.Add($l2)
$t2 = New-Object System.Windows.Forms.TextBox
$t2.Location = New-Object System.Drawing.Point(20, 180)
$t2.Size = New-Object System.Drawing.Size(520, 28)
$t2.BackColor = $script:LrNavy2
$t2.ForeColor = $script:LrInk
$t2.BorderStyle = 'FixedSingle'
$t2.Text = $env:LR_NEVER
$f.Controls.Add($t2)
$hint = New-Object System.Windows.Forms.Label
$hint.Text = 'Changes apply the next time LumiRemote starts.'
$hint.ForeColor = $script:LrMute
$hint.AutoSize = $true
$hint.Location = New-Object System.Drawing.Point(20, 226)
$f.Controls.Add($hint)
$ok = New-LumioButton 'Save' $true 348 288
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-LumioButton 'Cancel' $false 452 288
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { $t1.Text.Trim() + '|' + $t2.Text.Trim() }
`, "LR_TIMEOUT="+fmt.Sprint(cfg.CloseTimeoutSeconds), "LR_NEVER="+strings.Join(cfg.NeverClose, ","), "LR_LOGO="+logoPath())
	out = strings.TrimSpace(out)
	if err != nil || out == "" {
		return
	}
	parts := strings.SplitN(out, "|", 2)
	if len(parts) != 2 {
		return
	}
	n, cerr := strconv.Atoi(parts[0])
	if cerr != nil || n < 5 || n > 600 {
		notify("LumiRemote", "Not saved: the close timeout must be a number from 5 to 600.")
		return
	}
	names := []string{}
	for _, w := range strings.Split(parts[1], ",") {
		w = strings.TrimSpace(w)
		if w != "" && !strings.ContainsAny(w, "/\\\r\n") {
			names = append(names, w)
		}
	}
	if err := setKey(cfgPath, "close_timeout_seconds", fmt.Sprint(n)); err != nil {
		notify("LumiRemote", "Could not save config.ini: "+err.Error())
		return
	}
	if err := setKey(cfgPath, "never_close", strings.Join(names, ",")); err != nil {
		notify("LumiRemote", "Could not save config.ini: "+err.Error())
		return
	}
	notify("LumiRemote", "Settings saved. They apply the next time LumiRemote starts.")
}

// uninstallWindow asks, then stops the background instance and removes the
// startup entry. Files are left for the user to delete.
func uninstallWindow() {
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'Lumio Windows Remote uninstall' 'Stop and remove from Windows startup' 560 268
$h = New-Object System.Windows.Forms.Label
$h.Location = New-Object System.Drawing.Point(20, 84)
$h.Size = New-Object System.Drawing.Size(520, 66)
$h.ForeColor = $script:LrMute
$h.Text = "This stops LumiRemote and removes it from Windows startup." + [Environment]::NewLine + "Your files stay in this folder; you can delete the folder yourself."
$f.Controls.Add($h)
$ok = New-LumioButton 'Uninstall' $true 236 200
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-LumioButton 'Cancel' $false 342 200
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { 'yes' }
`, "LR_LOGO="+logoPath())
	if err != nil || strings.TrimSpace(out) != "yes" {
		return
	}
	_, _ = ps(`Get-Process LumiRemote -ErrorAction SilentlyContinue | Where-Object { $_.Id -ne $env:LR_SELF } | Stop-Process -Force`, "LR_SELF="+strconv.Itoa(os.Getpid()))
	if err := removeAutostart(); err != nil {
		notify("LumiRemote", "Could not remove the startup entry: "+err.Error())
		return
	}
	notify("LumiRemote", "LumiRemote is stopped and will no longer start with Windows.\n\nYour files are not deleted. You can delete this folder yourself.")
}

// autostartInstalled reports whether the Windows startup entry points at this exe.
func autostartInstalled(exe string) bool {
	out, err := runCmd("reg", "query", runKey, "/v", "LumiRemote")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(out), strings.ToLower(exe))
}
