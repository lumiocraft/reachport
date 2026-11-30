package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
	// See psScript: the encoded command line overflows the Windows limit.
	// The script deletes its own file when it is done.
	cleanup := ";try{Remove-Item -LiteralPath $env:LR_SCRIPT -Force -ErrorAction SilentlyContinue}catch{}"
	path, err := psScript(pre + script + cleanup)
	if err != nil {
		return
	}
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-File", path)
	c.Env = append(os.Environ(), append(env, "LR_SCRIPT="+path)...)
	hide(c)
	if ef, err := os.OpenFile(uiErrLog(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		c.Stderr = ef
		if err := c.Start(); err == nil {
			go func() { _ = c.Wait(); ef.Close() }()
		} else {
			ef.Close()
		}
	} else {
		_ = c.Start()
	}
}

// uiErrLog is where UI host errors land so a failing window never fails silent.
func uiErrLog() string {
	exe, err := os.Executable()
	if err != nil {
		return filepath.Join(os.TempDir(), "lumiremote-ui-errors.txt")
	}
	return filepath.Join(filepath.Dir(exe), "lumiremote-ui-errors.txt")
}

// uiPreamble is the shared brand kit every dialog starts with: deep-green
// glass surfaces, mint accent, rounded corners (DWM on Windows 11, a rounded
// region elsewhere), a dark title bar and the Lumio logo.
const uiPreamble = `
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$lrCsharp = @'
using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Windows.Forms;
namespace LrGlass {
  public class Dpi {
    [System.Runtime.InteropServices.DllImport("user32.dll")]
    static extern bool SetProcessDpiAwarenessContext(IntPtr c);
    public static void Init() { try { SetProcessDpiAwarenessContext(new IntPtr(-4)); } catch {} }
  }
  public class GlassButton : Button {
    public bool Primary;
    public Color FillTop; public Color FillBottom; public Color BorderColor;
    public Color HoverTop; public Color HoverBottom;
    public Color PressTop; public Color PressBottom;
    public Color TextColor;
    bool hover; bool press;
    public GlassButton() {
      SetStyle(ControlStyles.UserPaint | ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer | ControlStyles.ResizeRedraw | ControlStyles.SupportsTransparentBackColor, true);
      BackColor = Color.Transparent;
      Size = new Size(96, 32);
    }
    protected override void OnMouseEnter(EventArgs e) { hover = true; Invalidate(); base.OnMouseEnter(e); }
    protected override void OnMouseLeave(EventArgs e) { hover = false; Invalidate(); base.OnMouseLeave(e); }
    protected override void OnMouseDown(MouseEventArgs e) { press = true; Invalidate(); base.OnMouseDown(e); }
    protected override void OnMouseUp(MouseEventArgs e) { press = false; Invalidate(); base.OnMouseUp(e); }
    protected override void OnGotFocus(EventArgs e) { Invalidate(); base.OnGotFocus(e); }
    protected override void OnLostFocus(EventArgs e) { Invalidate(); base.OnLostFocus(e); }
    protected override void OnEnabledChanged(EventArgs e) { Invalidate(); base.OnEnabledChanged(e); }
    static GraphicsPath Round(Rectangle r, int d) {
      GraphicsPath p = new GraphicsPath();
      p.AddArc(r.X, r.Y, d, d, 180, 90);
      p.AddArc(r.Right - d, r.Y, d, d, 270, 90);
      p.AddArc(r.Right - d, r.Bottom - d, d, d, 0, 90);
      p.AddArc(r.X, r.Bottom - d, d, d, 90, 90);
      p.CloseFigure();
      return p;
    }
    protected override void OnPaint(PaintEventArgs e) {
      Graphics g = e.Graphics;
      g.SmoothingMode = SmoothingMode.AntiAlias;
      Rectangle r = new Rectangle(0, 0, Width - 1, Height - 1);
      Color top = FillTop, bot = FillBottom, bd = BorderColor, tx = TextColor;
      if (!Enabled) { top = Color.FromArgb(70, top); bot = Color.FromArgb(70, bot); bd = Color.FromArgb(70, bd); tx = Color.FromArgb(120, tx); }
      else if (press) { top = PressTop; bot = PressBottom; }
      else if (hover) { top = HoverTop; bot = HoverBottom; }
      using (GraphicsPath pth = Round(r, 16)) {
        using (LinearGradientBrush br = new LinearGradientBrush(r, top, bot, LinearGradientMode.Vertical)) g.FillPath(br, pth);
        if (Enabled) {
          g.SetClip(pth);
          Rectangle hr = new Rectangle(0, 0, Width, Height / 2);
          int sa = Primary ? 46 : 26;
          using (LinearGradientBrush sp = new LinearGradientBrush(hr, Color.FromArgb(sa, Color.White), Color.FromArgb(0, Color.White), LinearGradientMode.Vertical)) g.FillRectangle(sp, hr);
          g.ResetClip();
        }
        using (Pen pen = new Pen(bd, 1f)) g.DrawPath(pen, pth);
        if (Focused && Enabled) {
          Rectangle fr = new Rectangle(3, 3, Width - 7, Height - 7);
          using (GraphicsPath fp = Round(fr, 10))
          using (Pen pen = new Pen(Color.FromArgb(160, Color.White), 1f)) g.DrawPath(pen, fp);
        }
      }
      TextRenderer.DrawText(g, Text, Font, new Rectangle(0, 0, Width, Height), tx, TextFormatFlags.HorizontalCenter | TextFormatFlags.VerticalCenter | TextFormatFlags.SingleLine);
    }
  }
}
'@
if (-not ('LrGlass.GlassButton' -as [type])) {
  Add-Type -TypeDefinition $lrCsharp -ReferencedAssemblies System.Windows.Forms,System.Drawing
}
[LrGlass.Dpi]::Init()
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
  try { $f.GetType().GetProperty('DoubleBuffered', [System.Reflection.BindingFlags]'NonPublic, Instance').SetValue($f, $true, $null) } catch {}

  # layered glass material, painted: deep gradient, a specular band on top,
  # a soft light bloom and a vignette at the bottom
  $f.Add_Paint({ param($s, $e)
    $r = $s.ClientRectangle
    if ($r.Width -le 0 -or $r.Height -le 0) { return }
    $g = $e.Graphics
    $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $top = [System.Drawing.Color]::FromArgb(14,44,34)
    $bot = [System.Drawing.Color]::FromArgb(8,28,21)
    $br = New-Object System.Drawing.Drawing2D.LinearGradientBrush($r, $top, $bot, [System.Drawing.Drawing2D.LinearGradientMode]::Vertical)
    $g.FillRectangle($br, $r)
    $br.Dispose()
    $sr = New-Object System.Drawing.Rectangle(0, 0, $r.Width, 100)
    $sb = New-Object System.Drawing.Drawing2D.LinearGradientBrush($sr, [System.Drawing.Color]::FromArgb(30,255,255,255), [System.Drawing.Color]::FromArgb(0,255,255,255), [System.Drawing.Drawing2D.LinearGradientMode]::Vertical)
    $g.FillRectangle($sb, $sr)
    $sb.Dispose()
    $gp = New-Object System.Drawing.Drawing2D.GraphicsPath
    $gp.AddEllipse($r.Width - 300, -160, 420, 300)
    $pg = New-Object System.Drawing.Drawing2D.PathGradientBrush($gp)
    $pg.CenterColor = [System.Drawing.Color]::FromArgb(24,127,212,168)
    $pg.SurroundColors = @([System.Drawing.Color]::FromArgb(0,127,212,168))
    $g.FillEllipse($pg, $r.Width - 300, -160, 420, 300)
    $pg.Dispose(); $gp.Dispose()
    $vr = New-Object System.Drawing.Rectangle(0, ($r.Height - 130), $r.Width, 130)
    $vb = New-Object System.Drawing.Drawing2D.LinearGradientBrush($vr, [System.Drawing.Color]::FromArgb(0,0,0,0), [System.Drawing.Color]::FromArgb(64,0,0,0), [System.Drawing.Drawing2D.LinearGradientMode]::Vertical)
    $g.FillRectangle($vb, $vr)
    $vb.Dispose()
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
    $pb.Location = New-Object System.Drawing.Point(20, 18)
    $pb.SizeMode = 'Zoom'
    $pb.Image = [System.Drawing.Image]::FromFile($env:LR_LOGO)
    $pb.BackColor = [System.Drawing.Color]::Transparent
    $f.Controls.Add($pb)
  }

  $t = New-Object System.Windows.Forms.Label
  $t.Text = 'Lumio Windows Remote'
  $t.Font = LrFont 13.5 1
  $t.ForeColor = $script:LrInk
  $t.BackColor = [System.Drawing.Color]::Transparent
  $t.AutoSize = $true
  $t.Location = New-Object System.Drawing.Point(76, 20)
  $f.Controls.Add($t)

  $s = New-Object System.Windows.Forms.Label
  $s.Text = $subtitle
  $s.Font = LrFont 9
  $s.ForeColor = $script:LrMute
  $s.BackColor = [System.Drawing.Color]::Transparent
  $s.AutoSize = $true
  $s.Location = New-Object System.Drawing.Point(76, 47)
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
  $b = New-Object LrGlass.GlassButton
  $b.Text = $text
  $b.Size = New-Object System.Drawing.Size(96, 32)
  $b.Location = New-Object System.Drawing.Point($x, $y)
  $b.Font = LrFont 9.5 1
  $b.Primary = $primary
  if ($primary) {
    $b.FillTop = [System.Drawing.Color]::FromArgb(146,224,186)
    $b.FillBottom = [System.Drawing.Color]::FromArgb(96,196,148)
    $b.HoverTop = [System.Drawing.Color]::FromArgb(170,234,203)
    $b.HoverBottom = [System.Drawing.Color]::FromArgb(114,208,162)
    $b.PressTop = [System.Drawing.Color]::FromArgb(88,176,132)
    $b.PressBottom = [System.Drawing.Color]::FromArgb(74,156,112)
    $b.BorderColor = [System.Drawing.Color]::FromArgb(88,164,124)
    $b.TextColor = $script:LrBtnInk
  } else {
    $b.FillTop = [System.Drawing.Color]::FromArgb(35,82,62)
    $b.FillBottom = [System.Drawing.Color]::FromArgb(23,60,46)
    $b.HoverTop = [System.Drawing.Color]::FromArgb(45,100,76)
    $b.HoverBottom = [System.Drawing.Color]::FromArgb(30,74,56)
    $b.PressTop = [System.Drawing.Color]::FromArgb(20,52,40)
    $b.PressBottom = [System.Drawing.Color]::FromArgb(15,42,33)
    $b.BorderColor = $script:LrGhostLn
    $b.TextColor = $script:LrInk
  }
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
$m.BackColor = [System.Drawing.Color]::Transparent
$m.Text = $env:LR_TEXT
$f.Controls.Add($m)
$ok = New-LumioButton 'OK' $true ($f.ClientSize.Width - 116) ($h - 52)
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
$h.BackColor = [System.Drawing.Color]::Transparent
$h.Text = "Create your own free Telegram bot first (1 minute):" + [Environment]::NewLine + [Environment]::NewLine + "1. In Telegram, open @BotFather and send /newbot" + [Environment]::NewLine + "2. Choose a name, then a username that ends with bot" + [Environment]::NewLine + "3. BotFather sends a token like 123456789:AAE... Copy it" + [Environment]::NewLine + [Environment]::NewLine + "Then paste the token below and click OK."
$f.Controls.Add($h)
$e = New-Object System.Windows.Forms.Label
$e.Location = New-Object System.Drawing.Point(20, 252)
$e.Size = New-Object System.Drawing.Size(520, 22)
$e.ForeColor = $script:LrRed
$e.BackColor = [System.Drawing.Color]::Transparent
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
  $cap.BackColor = [System.Drawing.Color]::Transparent
  $cap.AutoSize = $true
  $cap.Location = New-Object System.Drawing.Point(20, 86)
  $f.Controls.Add($cap)
  $code = New-Object System.Windows.Forms.Label
  $code.Text = (Get-Content $codeFile -Raw).Trim()
  $code.Font = New-Object System.Drawing.Font('Consolas', 36, [System.Drawing.FontStyle]::Bold)
  $code.ForeColor = $script:LrSky
  $code.BackColor = [System.Drawing.Color]::Transparent
  $code.AutoSize = $true
  $code.Location = New-Object System.Drawing.Point(20, 116)
  $f.Controls.Add($code)
  $note = New-Object System.Windows.Forms.Label
  $note.Text = "The code works for 10 minutes." + [Environment]::NewLine + "If you did not ask for it, just ignore it."
  $note.ForeColor = $script:LrMute
  $note.BackColor = [System.Drawing.Color]::Transparent
  $note.Size = New-Object System.Drawing.Size(440, 44)
  $note.Location = New-Object System.Drawing.Point(20, 196)
  $f.Controls.Add($note)
  $ok = New-LumioButton 'OK' $true 364 268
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
$f = New-LumioForm 'Lumio Windows Remote' 'Control this laptop from Telegram' 560 300
$h = New-Object System.Windows.Forms.Label
$h.Location = New-Object System.Drawing.Point(20, 84)
$h.Size = New-Object System.Drawing.Size(520, 110)
$h.ForeColor = $script:LrMute
$h.BackColor = [System.Drawing.Color]::Transparent
$h.Text = "Welcome. LumiRemote runs quietly in the background and answers only your Telegram account: safe shutdown, restart, sleep, lock, screenshot, volume and more." + [Environment]::NewLine + [Environment]::NewLine + "Set it up once (about 3 minutes) and it starts with Windows. No server, no open port, no account except your own free Telegram bot."
$f.Controls.Add($h)
$ok = New-LumioButton 'Set up' $true 232 248
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$once = New-LumioButton 'Run once' $false 338 248
$once.DialogResult = [System.Windows.Forms.DialogResult]::No
$f.Controls.Add($once)
$c = New-LumioButton 'Quit' $false 444 248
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
$f = New-LumioForm 'Lumio Windows Remote settings' 'Saved in config.ini next to the program' 560 404
$l1 = New-Object System.Windows.Forms.Label
$l1.Text = 'Seconds apps get to close politely during a safe shutdown (5 to 600):'
$l1.ForeColor = $script:LrMute
$l1.BackColor = [System.Drawing.Color]::Transparent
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
$l2.BackColor = [System.Drawing.Color]::Transparent
$l2.AutoSize = $true
$l2.Location = New-Object System.Drawing.Point(20, 156)
$f.Controls.Add($l2)
$t2 = New-Object System.Windows.Forms.TextBox
$t2.Location = New-Object System.Drawing.Point(20, 180)
$t2.Size = New-Object System.Drawing.Size(520, 64)
$t2.Multiline = $true
$t2.ScrollBars = 'Vertical'
$t2.BackColor = $script:LrNavy2
$t2.ForeColor = $script:LrInk
$t2.BorderStyle = 'FixedSingle'
$t2.Text = $env:LR_NEVER
$f.Controls.Add($t2)
$hint = New-Object System.Windows.Forms.Label
$hint.Text = 'Changes apply the next time LumiRemote starts.'
$hint.ForeColor = $script:LrMute
$hint.BackColor = [System.Drawing.Color]::Transparent
$hint.AutoSize = $true
$hint.Location = New-Object System.Drawing.Point(20, 258)
$f.Controls.Add($hint)
$ok = New-LumioButton 'Save' $true 348 352
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-LumioButton 'Cancel' $false 452 352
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
$h.BackColor = [System.Drawing.Color]::Transparent
$h.Text = "This stops LumiRemote and removes it from Windows startup." + [Environment]::NewLine + "Your files stay in this folder; you can delete the folder yourself."
$f.Controls.Add($h)
$ok = New-LumioButton 'Uninstall' $true 348 216
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-LumioButton 'Cancel' $false 452 216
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
