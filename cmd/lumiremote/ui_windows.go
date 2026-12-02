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
  internal static class LrPath {
    public static GraphicsPath Round(Rectangle r, int d) {
      GraphicsPath p = new GraphicsPath();
      p.AddArc(r.X, r.Y, d, d, 180, 90);
      p.AddArc(r.Right - d, r.Y, d, d, 270, 90);
      p.AddArc(r.Right - d, r.Bottom - d, d, d, 0, 90);
      p.AddArc(r.X, r.Bottom - d, d, d, 90, 90);
      p.CloseFigure();
      return p;
    }
  }
  internal static class LrFonts {
    public static Font Mk(float size, FontStyle st) {
      try { return new Font("Segoe UI Variable Text", size, st); } catch {}
      try { return new Font("Segoe UI", size, st); } catch {}
      return new Font("Microsoft Sans Serif", size, st);
    }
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
    protected override void OnPaint(PaintEventArgs e) {
      Graphics g = e.Graphics;
      g.SmoothingMode = SmoothingMode.AntiAlias;
      Rectangle r = new Rectangle(0, 0, Width - 1, Height - 1);
      Color top = FillTop, bot = FillBottom, bd = BorderColor, tx = TextColor;
      if (!Enabled) { top = Color.FromArgb(70, top); bot = Color.FromArgb(70, bot); bd = Color.FromArgb(70, bd); tx = Color.FromArgb(120, tx); }
      else if (press) { top = PressTop; bot = PressBottom; }
      else if (hover) { top = HoverTop; bot = HoverBottom; }
      using (GraphicsPath pth = LrPath.Round(r, 16)) {
        using (LinearGradientBrush br = new LinearGradientBrush(r, top, bot, LinearGradientMode.Vertical)) g.FillPath(br, pth);
        if (Enabled) {
          g.SetClip(pth);
          Rectangle hr = new Rectangle(0, 0, Width, Height / 2);
          int sa = Primary ? 16 : 10;
          using (LinearGradientBrush sp = new LinearGradientBrush(hr, Color.FromArgb(sa, Color.White), Color.FromArgb(0, Color.White), LinearGradientMode.Vertical)) g.FillRectangle(sp, hr);
          g.ResetClip();
        }
        using (Pen pen = new Pen(bd, 1f)) g.DrawPath(pen, pth);
        if (Focused && Enabled) {
          Rectangle fr = new Rectangle(3, 3, Width - 7, Height - 7);
          using (GraphicsPath fp = LrPath.Round(fr, 10))
          using (Pen pen = new Pen(Color.FromArgb(160, Color.White), 1f)) g.DrawPath(pen, fp);
        }
      }
      TextRenderer.DrawText(g, Text, Font, new Rectangle(0, 0, Width, Height), tx, TextFormatFlags.HorizontalCenter | TextFormatFlags.VerticalCenter | TextFormatFlags.SingleLine);
    }
  }
  public class GlassCard : Panel {
    public GlassCard() {
      SetStyle(ControlStyles.UserPaint | ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer | ControlStyles.ResizeRedraw | ControlStyles.SupportsTransparentBackColor, true);
      BackColor = Color.Transparent;
    }
    protected override void OnPaint(PaintEventArgs e) {
      Graphics g = e.Graphics;
      g.SmoothingMode = SmoothingMode.AntiAlias;
      Rectangle r = new Rectangle(0, 0, Width - 1, Height - 1);
      using (GraphicsPath p = LrPath.Round(r, 20)) {
        using (SolidBrush br = new SolidBrush(Color.FromArgb(16, 255, 255, 255))) g.FillPath(br, p);
        g.SetClip(p);
        using (LinearGradientBrush hi = new LinearGradientBrush(new Rectangle(0, 0, Width, Height / 2), Color.FromArgb(14, 255, 255, 255), Color.FromArgb(0, 255, 255, 255), LinearGradientMode.Vertical)) g.FillRectangle(hi, 0, 0, Width, Height / 2);
        g.ResetClip();
        using (Pen pen = new Pen(Color.FromArgb(38, 127, 212, 168), 1f)) g.DrawPath(pen, p);
      }
    }
  }
  public class LumioForm : Form {
    public string Subtitle = "";
    public Image LogoImage = null;
    public GlassButton CloseBtn;
    public LumioForm() {
      FormBorderStyle = FormBorderStyle.None;
      StartPosition = FormStartPosition.CenterScreen;
      SetStyle(ControlStyles.AllPaintingInWmPaint | ControlStyles.OptimizedDoubleBuffer | ControlStyles.ResizeRedraw | ControlStyles.DoubleBuffer | ControlStyles.UserPaint, true);
      BackColor = Color.FromArgb(11, 36, 27);
      CloseBtn = new GlassButton();
      CloseBtn.Primary = false;
      CloseBtn.FillTop = Color.FromArgb(30, 68, 53); CloseBtn.FillBottom = Color.FromArgb(20, 52, 40);
      CloseBtn.HoverTop = Color.FromArgb(196, 68, 60); CloseBtn.HoverBottom = Color.FromArgb(176, 52, 46);
      CloseBtn.PressTop = Color.FromArgb(160, 44, 40); CloseBtn.PressBottom = Color.FromArgb(140, 38, 34);
      CloseBtn.BorderColor = Color.FromArgb(70, 104, 86);
      CloseBtn.TextColor = Color.FromArgb(200, 214, 206);
      CloseBtn.Text = "X";
      CloseBtn.Font = LrFonts.Mk(9f, FontStyle.Bold);
      CloseBtn.Size = new Size(30, 26);
      CloseBtn.TabStop = false;
      CloseBtn.Click += delegate { Close(); };
      Controls.Add(CloseBtn);
    }
    protected override void OnResize(EventArgs e) {
      base.OnResize(e);
      if (Width > 0 && Height > 0) {
        using (GraphicsPath p = LrPath.Round(new Rectangle(0, 0, Width, Height), 24)) { Region = new Region(p); }
      }
      if (CloseBtn != null) CloseBtn.Location = new Point(Width - 40, 8);
      Invalidate();
    }
    protected override void OnPaint(PaintEventArgs e) {
      Graphics g = e.Graphics;
      g.SmoothingMode = SmoothingMode.AntiAlias;
      Rectangle r = ClientRectangle;
      using (LinearGradientBrush br = new LinearGradientBrush(r, Color.FromArgb(15, 46, 35), Color.FromArgb(8, 27, 21), LinearGradientMode.Vertical)) g.FillRectangle(br, r);
      using (LinearGradientBrush sb = new LinearGradientBrush(new Rectangle(0, 0, r.Width, 96), Color.FromArgb(26, 255, 255, 255), Color.FromArgb(0, 255, 255, 255), LinearGradientMode.Vertical)) g.FillRectangle(sb, 0, 0, r.Width, 96);
      GraphicsPath gp = new GraphicsPath();
      gp.AddEllipse(r.Width - 300, -160, 420, 300);
      using (PathGradientBrush pg = new PathGradientBrush(gp)) {
        pg.CenterColor = Color.FromArgb(22, 127, 212, 168);
        pg.SurroundColors = new Color[] { Color.FromArgb(0, 127, 212, 168) };
        g.FillEllipse(pg, r.Width - 300, -160, 420, 300);
      }
      gp.Dispose();
      using (LinearGradientBrush vb = new LinearGradientBrush(new Rectangle(0, r.Height - 130, r.Width, 130), Color.FromArgb(0, 0, 0, 0), Color.FromArgb(64, 0, 0, 0), LinearGradientMode.Vertical)) g.FillRectangle(vb, 0, r.Height - 130, r.Width, 130);
      using (GraphicsPath bp = LrPath.Round(new Rectangle(0, 0, Width - 1, Height - 1), 23))
      using (Pen pen = new Pen(Color.FromArgb(70, 127, 212, 168), 1.2f)) g.DrawPath(pen, bp);
      TextRenderer.DrawText(g, Text, LrFonts.Mk(9f, FontStyle.Regular), new Rectangle(16, 0, Width - 70, 40), Color.FromArgb(150, 170, 160), TextFormatFlags.Left | TextFormatFlags.VerticalCenter | TextFormatFlags.SingleLine | TextFormatFlags.EndEllipsis);
      g.InterpolationMode = InterpolationMode.HighQualityBicubic;
      if (LogoImage != null) g.DrawImage(LogoImage, 20, 56, 44, 44);
      TextRenderer.DrawText(g, "Lumio Windows Remote", LrFonts.Mk(13.5f, FontStyle.Bold), new Rectangle(76, 54, Width - 100, 24), Color.FromArgb(240, 247, 243), TextFormatFlags.Left | TextFormatFlags.VerticalCenter | TextFormatFlags.SingleLine);
      TextRenderer.DrawText(g, Subtitle, LrFonts.Mk(9f, FontStyle.Regular), new Rectangle(76, 80, Width - 100, 18), Color.FromArgb(176, 205, 193), TextFormatFlags.Left | TextFormatFlags.VerticalCenter | TextFormatFlags.SingleLine | TextFormatFlags.EndEllipsis);
      using (LinearGradientBrush ab = new LinearGradientBrush(new Rectangle(1, 106, Width - 2, 2), Color.FromArgb(127, 212, 168), Color.FromArgb(52, 211, 153), LinearGradientMode.Horizontal)) g.FillRectangle(ab, 1, 106, Width - 2, 2);
    }
    protected override void WndProc(ref Message m) {
      base.WndProc(ref m);
      if (m.Msg == 0x84 && m.Result == (IntPtr)1) {
        int lp = m.LParam.ToInt32();
        int x = (short)(lp & 0xFFFF);
        int y = (short)(lp >> 16);
        Point pt = PointToClient(new Point(x, y));
        if (pt.Y >= 0 && pt.Y < 40 && pt.X < Width - 48) m.Result = (IntPtr)2;
      }
    }
  }
}
'@
if (-not ('LrGlass.GlassButton' -as [type])) {
  Add-Type -TypeDefinition $lrCsharp -ReferencedAssemblies System.Windows.Forms,System.Drawing
}
[LrGlass.Dpi]::Init()
[System.Windows.Forms.Application]::EnableVisualStyles()
$script:LrInk   = [System.Drawing.Color]::FromArgb(240,247,243)
$script:LrMute  = [System.Drawing.Color]::FromArgb(176,205,193)
$script:LrRed   = [System.Drawing.Color]::FromArgb(248,113,113)
$script:LrSky   = [System.Drawing.Color]::FromArgb(127,212,168)
$script:LrNavy2 = [System.Drawing.Color]::FromArgb(20,56,42)
$script:LrBtnInk= [System.Drawing.Color]::FromArgb(6,32,22)
$script:LrGhostLn= [System.Drawing.Color]::FromArgb(70,104,86)
if (-not ('LrWin' -as [type])) {
  Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrWin { [DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr h, int c); [DllImport("user32.dll")] public static extern bool SetForegroundWindow(System.IntPtr h); }'
}

function LrFont([single]$size, [int]$style = 0) {
  foreach ($fam in @('Segoe UI Variable Text', 'Segoe UI')) {
    try { return New-Object System.Drawing.Font($fam, $size, [System.Drawing.FontStyle]$style) } catch {}
  }
  return New-Object System.Drawing.Font('Microsoft Sans Serif', $size, [System.Drawing.FontStyle]$style)
}

function New-LumioForm([string]$title, [string]$subtitle, [int]$w, [int]$h) {
  $f = New-Object LrGlass.LumioForm
  $f.Text = $title
  $f.Subtitle = $subtitle
  $f.ClientSize = New-Object System.Drawing.Size($w, $h)
  $f.TopMost = $true
  $f.ForeColor = $script:LrInk
  $f.Font = LrFont 10
  if ($env:LR_LOGO -and (Test-Path $env:LR_LOGO)) { $f.LogoImage = [System.Drawing.Image]::FromFile($env:LR_LOGO) }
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

function New-LumioCard([int]$x, [int]$y, [int]$w, [int]$h) {
  $c = New-Object LrGlass.GlassCard
  $c.Location = New-Object System.Drawing.Point($x, $y)
  $c.Size = New-Object System.Drawing.Size($w, $h)
  return $c
}

function New-LumioLabel([string]$text, [int]$x, [int]$y, [int]$w, [int]$h, $color) {
  $l = New-Object System.Windows.Forms.Label
  $l.Text = $text
  $l.Location = New-Object System.Drawing.Point($x, $y)
  $l.Size = New-Object System.Drawing.Size($w, $h)
  $l.ForeColor = $color
  $l.BackColor = [System.Drawing.Color]::Transparent
  return $l
}

function New-LumioButton([string]$text, [bool]$primary, [int]$x, [int]$y) {
  $b = New-Object LrGlass.GlassButton
  $b.Text = $text
  $b.Size = New-Object System.Drawing.Size(96, 32)
  $b.Location = New-Object System.Drawing.Point($x, $y)
  $b.Font = LrFont 9.5 1
  $b.Primary = $primary
  if ($primary) {
    $b.FillTop = [System.Drawing.Color]::FromArgb(134,214,176)
    $b.FillBottom = [System.Drawing.Color]::FromArgb(104,194,150)
    $b.HoverTop = [System.Drawing.Color]::FromArgb(152,226,192)
    $b.HoverBottom = [System.Drawing.Color]::FromArgb(118,206,162)
    $b.PressTop = [System.Drawing.Color]::FromArgb(92,178,134)
    $b.PressBottom = [System.Drawing.Color]::FromArgb(78,158,116)
    $b.BorderColor = [System.Drawing.Color]::FromArgb(88,164,124)
    $b.TextColor = $script:LrBtnInk
  } else {
    $b.FillTop = [System.Drawing.Color]::FromArgb(31,74,56)
    $b.FillBottom = [System.Drawing.Color]::FromArgb(24,60,46)
    $b.HoverTop = [System.Drawing.Color]::FromArgb(40,92,70)
    $b.HoverBottom = [System.Drawing.Color]::FromArgb(30,74,56)
    $b.PressTop = [System.Drawing.Color]::FromArgb(19,50,39)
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
$cardH = 24 * $lines + 30
$h = 116 + $cardH + 70
if ($h -gt 480) { $h = 480; $cardH = $h - 186 }
$f = New-LumioForm $env:LR_TITLE '' 540 $h
$card = New-LumioCard 16 116 508 $cardH
$m = New-LumioLabel $env:LR_TEXT 16 14 476 ($cardH - 28) $script:LrInk
$card.Controls.Add($m)
$f.Controls.Add($card)
$ok = New-LumioButton 'OK' $true 424 ($h - 52)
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
$f = New-LumioForm 'LumiRemote setup' 'One-time setup, about a minute' 560 396
$card = New-LumioCard 16 116 528 158
$nl = [Environment]::NewLine
$h = New-LumioLabel ("Create your own free Telegram bot first (1 minute):" + $nl + $nl + "1. In Telegram, open @BotFather and send /newbot" + $nl + "2. Choose a name, then a username that ends with bot" + $nl + "3. BotFather sends a token like 123456789:AAE... Copy it" + $nl + $nl + "Then paste the token below and click OK.") 16 14 496 130 $script:LrMute
$h.Font = LrFont 9.5
$card.Controls.Add($h)
$f.Controls.Add($card)
$e = New-LumioLabel $env:LR_ARG 16 284 528 20 $script:LrRed
$e.Font = LrFont 9
$f.Controls.Add($e)
$t = New-Object System.Windows.Forms.TextBox
$t.Location = New-Object System.Drawing.Point(16, 308)
$t.Size = New-Object System.Drawing.Size(528, 28)
$t.BackColor = $script:LrNavy2
$t.ForeColor = $script:LrInk
$t.BorderStyle = 'FixedSingle'
$f.Controls.Add($t)
$c = New-LumioButton 'Cancel' $false 348 348
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$ok = New-LumioButton 'OK' $true 452 348
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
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
  $f = New-LumioForm 'LumiRemote pairing' 'Connect your Telegram account' 480 352
  $cap = New-LumioLabel 'Type this code in your bot in Telegram:' 16 118 448 22 $script:LrMute
  $f.Controls.Add($cap)
  $card = New-LumioCard 16 142 448 140
  $code = New-LumioLabel ((Get-Content $codeFile -Raw).Trim()) 16 16 416 58 $script:LrSky
  $code.Font = New-Object System.Drawing.Font('Consolas', 32, [System.Drawing.FontStyle]::Bold)
  $card.Controls.Add($code)
  $note = New-LumioLabel ("The code works for 10 minutes." + [Environment]::NewLine + "If you did not ask for it, just ignore it.") 16 86 416 44 $script:LrMute
  $note.Font = LrFont 9
  $card.Controls.Add($note)
  $f.Controls.Add($card)
  $ok = New-LumioButton 'OK' $true 368 300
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
$f = New-LumioForm 'Lumio Windows Remote' 'Control this laptop from Telegram' 560 312
$nl = [Environment]::NewLine
$card = New-LumioCard 16 116 528 122
$h = New-LumioLabel ("Welcome. LumiRemote runs quietly in the background and answers only your Telegram account: safe shutdown, restart, sleep, lock, screenshot, volume and more." + $nl + $nl + "Set it up once (about 3 minutes) and it starts with Windows. No server, no open port, no account except your own free Telegram bot.") 16 13 496 96 $script:LrMute
$h.Font = LrFont 9.5
$card.Controls.Add($h)
$f.Controls.Add($card)
$lk = New-Object System.Windows.Forms.LinkLabel
$lk.Text = 'Copyright (c) 2026 Lumiocraft' + [Environment]::NewLine + 'github.com/lumiocraft'
$lk.Location = New-Object System.Drawing.Point(16, 252)
$lk.Size = New-Object System.Drawing.Size(210, 40)
$lk.Font = LrFont 8.5
$lk.LinkColor = $script:LrMute
$lk.ActiveLinkColor = $script:LrInk
$lk.LinkArea = New-Object System.Windows.Forms.LinkArea(($lk.Text.IndexOf('github')), 'github.com/lumiocraft'.Length)
$lk.Add_LinkClicked({ Start-Process 'https://github.com/lumiocraft' })
$f.Controls.Add($lk)
$c = New-LumioButton 'Quit' $false 232 260
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$once = New-LumioButton 'Run once' $false 338 260
$once.DialogResult = [System.Windows.Forms.DialogResult]::No
$f.Controls.Add($once)
$ok = New-LumioButton 'Set up' $true 444 260
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$f.Add_Shown({ $ok.Select() })
switch ($f.ShowDialog()) {
  ([System.Windows.Forms.DialogResult]::OK) { 'install' }
  ([System.Windows.Forms.DialogResult]::No) { 'once' }
  default { 'quit' }
}
`, "LR_LOGO="+logoPath())
	choice := strings.TrimSpace(out)
	if err != nil {
		return "quit"
	}
	return choice
}

// settingsWindow edits the two user-facing settings in config.ini.
func settingsWindow(cfgPath string) {
	cfg, err := loadConfig(cfgPath)
	if err != nil && !os.IsNotExist(unwrap(err)) {
		notify("LumiRemote", "There is a problem in config.ini: "+err.Error()+"\n\nFile: "+cfgPath)
		return
	}
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'Lumio Windows Remote settings' 'Saved in config.ini next to the program' 560 362
$l1 = New-LumioLabel 'Seconds apps get to close politely during a safe shutdown (5 to 600):' 16 118 528 20 $script:LrMute
$l1.AutoSize = $true
$f.Controls.Add($l1)
$t1 = New-Object System.Windows.Forms.TextBox
$t1.Location = New-Object System.Drawing.Point(16, 142)
$t1.Size = New-Object System.Drawing.Size(120, 28)
$t1.BackColor = $script:LrNavy2
$t1.ForeColor = $script:LrInk
$t1.BorderStyle = 'FixedSingle'
$t1.Text = $env:LR_TIMEOUT
$f.Controls.Add($t1)
$l2 = New-LumioLabel 'Programs LumiRemote must never close (comma separated, without .exe):' 16 184 528 20 $script:LrMute
$l2.AutoSize = $true
$f.Controls.Add($l2)
$t2 = New-Object System.Windows.Forms.TextBox
$t2.Location = New-Object System.Drawing.Point(16, 208)
$t2.Size = New-Object System.Drawing.Size(528, 64)
$t2.Multiline = $true
$t2.ScrollBars = 'Vertical'
$t2.BackColor = $script:LrNavy2
$t2.ForeColor = $script:LrInk
$t2.BorderStyle = 'FixedSingle'
$t2.Text = $env:LR_NEVER
$f.Controls.Add($t2)
$hint = New-LumioLabel 'Changes apply the next time LumiRemote starts.' 16 284 528 20 $script:LrMute
$hint.Font = LrFont 9
$hint.AutoSize = $true
$f.Controls.Add($hint)
$c = New-LumioButton 'Cancel' $false 348 310
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$ok = New-LumioButton 'Save' $true 452 310
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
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
$f = New-LumioForm 'Lumio Windows Remote uninstall' 'Stop and remove from Windows startup' 560 252
$nl = [Environment]::NewLine
$card = New-LumioCard 16 116 528 66
$h = New-LumioLabel ("This stops LumiRemote and removes it from Windows startup." + $nl + "Your files stay in this folder; you can delete the folder yourself.") 16 12 496 42 $script:LrMute
$h.Font = LrFont 9.5
$card.Controls.Add($h)
$f.Controls.Add($card)
$c = New-LumioButton 'Cancel' $false 348 200
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$ok = New-LumioButton 'Uninstall' $true 452 200
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$f.Add_Shown({ $ok.Select() })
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

// setupStep is one line of the Set up progress window.
type setupStep struct{ state, text string }

func writeSetupStatus(steps []setupStep, finished bool) {
	_ = os.MkdirAll(pairDir(), 0o755)
	var sb strings.Builder
	for _, s := range steps {
		sb.WriteString(s.state + "|" + s.text + "\n")
	}
	if finished {
		sb.WriteString("END|\n")
	}
	_ = os.WriteFile(filepath.Join(pairDir(), "setup-status.txt"), []byte(sb.String()), 0o644)
}

// runSetup does what Install.bat used to do, inside the program and with no console:
// unblock the downloaded files, add the Windows startup entry, start a copy that continues
// with the token window, and check that it is running. A window shows each step. It returns
// true when the new copy is running and this copy should exit.
func runSetup(exe string) bool {
	dir := filepath.Dir(exe)
	steps := []setupStep{
		{"todo", "Unblocking the downloaded files"},
		{"todo", "Turning on start with Windows"},
		{"todo", "Starting LumiRemote"},
		{"todo", "Checking that it is running"},
	}
	set := func(i int, state, suffix string) {
		steps[i].state = state
		if suffix != "" {
			steps[i].text += " (" + suffix + ")"
		}
		writeSetupStatus(steps, false)
	}
	writeSetupStatus(steps, false)
	psAsync(uiPreamble+`
$status = Join-Path $env:LR_DIR 'setup-status.txt'
$f = New-LumioForm 'LumiRemote setting up' 'Setting up, one moment' 540 330
$card = New-LumioCard 16 116 508 150
$labels = @()
for ($i = 0; $i -lt 4; $i++) {
  $l = New-LumioLabel '' 16 (14 + 32 * $i) 476 26 $script:LrMute
  $card.Controls.Add($l)
  $labels += $l
}
$f.Controls.Add($card)
$script:LrLabels = $labels
$script:LrStatus = $status
$script:LrSetupForm = $f
$t = New-Object System.Windows.Forms.Timer
$t.Interval = 300
$t.Add_Tick({
  try {
    $i = 0
    foreach ($line in (Get-Content -LiteralPath $script:LrStatus)) {
      $p = $line -split '\|', 2
      if ($p[0] -eq 'END') { $script:LrSetupForm.Close(); return }
      $mark = switch ($p[0]) { 'ok' { '[done]  ' } 'fail' { '[failed]  ' } 'run' { '[...]  ' } default { '[ ]  ' } }
      if ($i -lt 4) { $script:LrLabels[$i].Text = $mark + $p[1] }
      $i++
    }
  } catch {}
})
$t.Start()
[void]$f.ShowDialog()
`, "LR_DIR="+pairDir(), "LR_LOGO="+logoPath())
	time.Sleep(700 * time.Millisecond) // let the window appear

	fail := func(msg string) bool {
		writeSetupStatus(steps, true)
		notify("LumiRemote setup", msg)
		return false
	}

	set(0, "run", "")
	if _, err := ps(`Get-ChildItem -LiteralPath $env:LR_DIR -File | Unblock-File`, "LR_DIR="+dir); err != nil {
		set(0, "ok", "skipped, continuing")
	} else {
		set(0, "ok", "")
	}
	set(1, "run", "")
	if err := installAutostart(exe); err != nil {
		set(1, "fail", "")
		return fail("Could not turn on start with Windows: " + err.Error())
	}
	set(1, "ok", "")
	set(2, "run", "")
	startDetachedArgs(exe, "--after-setup")
	set(2, "ok", "")
	set(3, "run", "")
	running := false
	for i := 0; i < 20 && !running; i++ {
		time.Sleep(500 * time.Millisecond)
		out, _ := runCmd("tasklist", "/fi", "imagename eq "+filepath.Base(exe), "/nh")
		running = strings.Count(strings.ToLower(out), strings.ToLower(filepath.Base(exe))) >= 2 // this copy and the new one
	}
	if !running {
		set(3, "fail", "")
		return fail("LumiRemote did not start.\n\nLikely causes:\n- Windows Security or another antivirus blocked or removed LumiRemote.exe. Open Windows Security, Virus and threat protection, Protection history, choose Restore and Allow on device, then double-click LumiRemote.exe again.\n- A \"Windows protected your PC\" box is waiting: click More info, Run anyway.")
	}
	set(3, "ok", "")
	time.Sleep(1500 * time.Millisecond)
	writeSetupStatus(steps, true)
	return true
}

// waitSetupExit blocks (up to 15 s) until the Set up copy has exited, so this copy can take
// the single-instance lock. It counts running copies of this program; one means only us.
func waitSetupExit() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	name := strings.ToLower(filepath.Base(exe))
	for i := 0; i < 30; i++ {
		out, _ := runCmd("tasklist", "/fi", "imagename eq "+filepath.Base(exe), "/nh")
		if strings.Count(strings.ToLower(out), name) <= 1 {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// appMenu is shown when LumiRemote.exe is double-clicked while it is already running. It is how
// Settings and Uninstall are reached without any console or .bat file. It returns "settings",
// "uninstall", "about" or "".
func appMenu() string {
	out, err := psRun(30*time.Minute, uiPreamble+`
$f = New-LumioForm 'Lumio Windows Remote' 'Already running in the background' 560 252
$nl = [Environment]::NewLine
$card = New-LumioCard 16 116 528 66
$h = New-LumioLabel ("LumiRemote is running. Open your bot in Telegram and send /menu." + $nl + "You can also change its settings or remove it from Windows startup here.") 16 12 496 42 $script:LrMute
$h.Font = LrFont 9.5
$card.Controls.Add($h)
$f.Controls.Add($card)
$c = New-LumioButton 'Close' $false 126 200
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
$a = New-LumioButton 'About' $false 232 200
$a.DialogResult = [System.Windows.Forms.DialogResult]::Retry
$f.Controls.Add($a)
$s = New-LumioButton 'Settings' $false 338 200
$s.DialogResult = [System.Windows.Forms.DialogResult]::Yes
$f.Controls.Add($s)
$u = New-LumioButton 'Uninstall' $false 444 200
$u.DialogResult = [System.Windows.Forms.DialogResult]::No
$f.Controls.Add($u)
switch ($f.ShowDialog()) {
  ([System.Windows.Forms.DialogResult]::Yes) { 'settings' }
  ([System.Windows.Forms.DialogResult]::No) { 'uninstall' }
  ([System.Windows.Forms.DialogResult]::Retry) { 'about' }
  default { '' }
}
`, "LR_LOGO="+logoPath())
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// aboutWindow shows the name, version, copyright and the link to the author.
func aboutWindow() {
	psAsync(uiPreamble+`
$f = New-LumioForm 'About LumiRemote' 'Control this laptop from Telegram' 540 330
$card = New-LumioCard 16 116 508 110
$nl = [Environment]::NewLine
$m = New-LumioLabel ('LumiRemote ' + $env:LR_VER + $nl + 'Copyright (c) 2026 Lumiocraft' + $nl + 'Released under the MIT License.' + $nl + 'No server, no open port: it only talks to your own Telegram bot.') 16 12 476 88 $script:LrInk
$card.Controls.Add($m)
$f.Controls.Add($card)
$lk = New-Object System.Windows.Forms.LinkLabel
$lk.Text = 'https://github.com/lumiocraft'
$lk.Location = New-Object System.Drawing.Point(16, 244)
$lk.Size = New-Object System.Drawing.Size(300, 24)
$lk.LinkColor = $script:LrMute
$lk.ActiveLinkColor = $script:LrInk
$lk.Add_LinkClicked({ Start-Process 'https://github.com/lumiocraft' })
$f.Controls.Add($lk)
$ok = New-LumioButton 'OK' $true 424 ($f.ClientSize.Height - 52)
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
[void]$f.ShowDialog()
`, "LR_VER="+version, "LR_LOGO="+logoPath())
}
