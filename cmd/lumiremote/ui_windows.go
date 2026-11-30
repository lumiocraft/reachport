package main

import (
	_ "embed"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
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

// uiPreamble is the shared brand kit every dialog starts with.
const uiPreamble = `
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$script:LrNavy  = [System.Drawing.Color]::FromArgb(15,23,42)
$script:LrNavy2 = [System.Drawing.Color]::FromArgb(30,27,75)
$script:LrSky   = [System.Drawing.Color]::FromArgb(56,189,248)
$script:LrViol  = [System.Drawing.Color]::FromArgb(139,92,246)
$script:LrInk   = [System.Drawing.Color]::FromArgb(248,250,252)
$script:LrMute  = [System.Drawing.Color]::FromArgb(203,213,225)
$script:LrRed   = [System.Drawing.Color]::FromArgb(248,113,113)
if (-not ('LrWin' -as [type])) {
  Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrWin { [DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr h, int c); [DllImport("user32.dll")] public static extern bool SetForegroundWindow(System.IntPtr h); }'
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
  $f.Font = New-Object System.Drawing.Font('Segoe UI', 10)

  $bar = New-Object System.Windows.Forms.Panel
  $bar.Dock = 'Top'
  $bar.Height = 4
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
  $t.Font = New-Object System.Drawing.Font('Segoe UI Semibold', 13)
  $t.ForeColor = $script:LrInk
  $t.AutoSize = $true
  $t.Location = New-Object System.Drawing.Point(74, 18)
  $f.Controls.Add($t)

  $s = New-Object System.Windows.Forms.Label
  $s.Text = $subtitle
  $s.Font = New-Object System.Drawing.Font('Segoe UI', 9)
  $s.ForeColor = $script:LrMute
  $s.AutoSize = $true
  $s.Location = New-Object System.Drawing.Point(74, 46)
  $f.Controls.Add($s)

  $tm = New-Object System.Windows.Forms.Timer
  $tm.Interval = 250
  $tm.Add_Tick({ try { [void][LrWin]::ShowWindow($f.Handle, 5); [void][LrWin]::SetForegroundWindow($f.Handle) } catch {}; $tm.Stop() })
  $tm.Start()
  $f.Add_Shown({ try { [void][LrWin]::ShowWindow($f.Handle, 5) } catch {} })
  return $f
}

function New-LumioButton([string]$text, [bool]$primary, [int]$x, [int]$y) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = $text
  $b.FlatStyle = 'Flat'
  $b.Size = New-Object System.Drawing.Size(96, 32)
  $b.Location = New-Object System.Drawing.Point($x, $y)
  $b.Font = New-Object System.Drawing.Font('Segoe UI Semibold', 9.5)
  if ($primary) {
    $b.BackColor = $script:LrSky
    $b.ForeColor = $script:LrNavy
    $b.FlatAppearance.BorderSize = 0
  } else {
    $b.BackColor = $script:LrNavy2
    $b.ForeColor = $script:LrInk
    $b.FlatAppearance.BorderSize = 1
    $b.FlatAppearance.BorderColor = $script:LrMute
  }
  return $b
}
`

// notify shows a branded message window on the laptop screen. It never blocks
// the caller: the window lives in its own PowerShell process.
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
  $watch = New-Object System.Windows.Forms.Timer
  $watch.Interval = 1000
  $watch.Add_Tick({
    if (Test-Path $done) { $watch.Stop(); $f.Close(); return }
    try {
      $c = (Get-Content $codeFile -Raw).Trim()
      if ($c -and $c -ne $code.Text) { $code.Text = $c }
    } catch {}
  })
  $watch.Start()
  [void]$f.ShowDialog()
} finally {
  Remove-Item $lock -Force -ErrorAction SilentlyContinue
}
`, "LR_DIR="+dir, "LR_LOGO="+logoPath())
}
