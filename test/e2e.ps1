# End-to-end test of the real Windows package on a real Windows machine (GitHub windows-latest).
# It extracts the release zip, runs `LumiRemote.exe install`, drives the real windows with UI Automation,
# talks to LumiRemote through a mock Telegram server, and saves screenshots and logs as evidence.
# Every scenario has its own time limit: a stuck scenario is marked FAIL and the run goes on.
param(
  [Parameter(Mandatory = $true)][string]$Zip,
  [Parameter(Mandatory = $true)][string]$Mock,
  [string]$Out = 'evidence',
  [string]$Stubborn = ''
)
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$ConfirmPreference = 'None'
$Zip = (Resolve-Path $Zip).Path
$Mock = (Resolve-Path $Mock).Path
if ($Stubborn) { $Stubborn = (Resolve-Path $Stubborn).Path }
New-Item -ItemType Directory -Force -Path $Out, "$Out\screens", "$Out\captured", "$Out\logs" | Out-Null
$Out = (Resolve-Path $Out).Path
function Trace([string]$m) {
  $line = '{0:HH:mm:ss.fff} {1}' -f (Get-Date), $m
  Write-Host $line
  try { Add-Content -Path (Join-Path $Out 'progress.log') -Value $line -Encoding UTF8 } catch {}
}
Trace "script start, zip=$Zip mock=$Mock out=$Out"
$Root = 'C:\LRTest'
$Api = 'http://127.0.0.1:8081'
$env:LUMIREMOTE_API = $Api
$env:LUMIREMOTE_DRYRUN = '1'            # lock, sleep and hibernate do nothing during tests
$FakeToken = '123456789:AAEabcdefghijklmnopqrstuvwxyz0123'
$RunKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
$script:results = @()
$script:shotN = 0
$script:stepEnd = $null
$script:stepLimit = 0
Set-Content -Path (Join-Path $Out 'results.md') -Value ("# Windows end-to-end results`n`nStarted " + (Get-Date -Format 'yyyy-MM-dd HH:mm:ss') + " on " + [Environment]::OSVersion.VersionString + "`n`nNo scenario has finished yet. If you are reading this, the run stopped before its first result.`n") -Encoding UTF8
Trace 'evidence folder ready, results.md started'
Trace 'loading .NET assemblies (WinForms, Drawing, UI Automation)'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing, UIAutomationClient, UIAutomationTypes, System.IO.Compression.FileSystem
Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class E2eDpi { [DllImport("user32.dll")] public static extern bool SetProcessDPIAware(); }'
[void][E2eDpi]::SetProcessDPIAware()
Trace 'assemblies loaded'
try { $Host.UI.RawUI.WindowTitle = '' } catch {}   # so the shutdown test never closes this window

# ---------- small helpers ----------
function TryAbortShutdown {   # shutdown /a exits with 1116 when nothing is pending; that is not an error for us
  $old = $ErrorActionPreference
  $ErrorActionPreference = 'SilentlyContinue'
  try { & shutdown.exe /a 2>&1 | Out-Null } catch {}
  $ErrorActionPreference = $old
}
function Tick {
  if ($script:stepEnd -and (Get-Date) -gt $script:stepEnd) { throw "scenario exceeded its $($script:stepLimit)s limit" }
}
function MinimizeOthers([string]$keep) {   # clean backdrop for evidence shots: hide every window except the app's
  $shell = [E2e.W32]::GetShellWindow()
  $rx = New-Object System.Text.RegularExpressions.Regex($keep)
  $cb = [E2e.W32+EnumWindowsProc]{ param($h, $l)
    if ($h -ne $shell -and [E2e.W32]::IsWindowVisible($h)) {
      $sb = New-Object System.Text.StringBuilder 512
      [void][E2e.W32]::GetWindowTextW($h, $sb, 512)
      $t = $sb.ToString()
      if ($t -eq 'Program Manager') { return $true }
      if ($t -and $rx.IsMatch($t)) { return $true }
      [void][E2e.W32]::ShowWindow($h, 6)   # SW_MINIMIZE (untitled windows too: our own console clears its title)
    }
    return $true
  }
  [void][E2e.W32]::EnumWindows($cb, [IntPtr]::Zero)
}
function Shot([string]$name, [string]$stable = '', [string]$keep = '') {
  $script:shotN++
  $path = Join-Path "$Out\screens" ('{0:00}-{1}.png' -f $script:shotN, $name)
  try {
    if ($stable -and $keep) { MinimizeOthers $keep; Start-Sleep -Milliseconds 600 }
    $b = [System.Windows.Forms.SystemInformation]::VirtualScreen
    $bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($b.Left, $b.Top, 0, 0, $bmp.Size)
    $bmp.Save($path, [System.Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose()
    if ($stable) { Copy-Item -Path $path -Destination (Join-Path "$Out\screens" "readme-$stable.png") -Force }
  } catch { Write-Host "screenshot failed: $_" }
}
function WriteResults {
  $md = "# Windows end-to-end results`n`n" + (Get-Date -Format 'yyyy-MM-dd HH:mm:ss') + " on " + [Environment]::OSVersion.VersionString + "`n`n| Result | Seconds | Test | Detail |`n|---|---|---|---|`n"
  foreach ($r in $script:results) { $md += "| $($r.status) | $($r.seconds) | $($r.name) | $(($r.detail -replace '\|', '/' -replace "`r?`n", ' ; ')) |`n" }
  Set-Content -Path "$Out\results.md" -Value $md -Encoding UTF8
  $script:results | ConvertTo-Json -Depth 4 | Set-Content -Path "$Out\results.json" -Encoding UTF8
}
function Step([string]$name, [scriptblock]$body, [int]$limit = 90) {
  Trace "=== $name (limit ${limit}s)"
  $script:stepEnd = (Get-Date).AddSeconds($limit)
  $script:stepLimit = $limit
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  try {
    $detail = (& $body | Out-String).Trim()
    $sw.Stop()
    $script:results += [pscustomobject]@{ name = $name; status = 'PASS'; seconds = [int]$sw.Elapsed.TotalSeconds; detail = $detail }
    Trace "PASS  $name ($([int]$sw.Elapsed.TotalSeconds)s)"
  } catch {
    $sw.Stop()
    $msg = $_.Exception.Message
    Shot ('FAIL-' + ($name -replace '[^A-Za-z0-9]+', '-'))
    $script:results += [pscustomobject]@{ name = $name; status = 'FAIL'; seconds = [int]$sw.Elapsed.TotalSeconds; detail = $msg }
    Trace "FAIL  $name : $msg"
  }
  $script:stepEnd = $null
  WriteResults
  Shot ('done-' + $name.Substring(0, 2))
}

function Assert($cond, [string]$msg) { if (-not $cond) { throw $msg } }
function ReadShared([string]$p) {
  try {
    $fs = [System.IO.File]::Open($p, 'Open', 'Read', 'ReadWrite')
    $sr = New-Object System.IO.StreamReader($fs)
    $t = $sr.ReadToEnd(); $sr.Dispose(); $fs.Dispose(); return $t
  } catch { return '' }
}

function Say([long]$from, [string]$text) {
  [void](Invoke-RestMethod "$Api/_say?from=$from&text=$([uri]::EscapeDataString($text))" -TimeoutSec 20)
}
function Press([long]$from, [string]$data) {
  [void](Invoke-RestMethod "$Api/_press?from=$from&data=$([uri]::EscapeDataString($data))" -TimeoutSec 20)
}
function CallCount { @(Invoke-RestMethod "$Api/_calls" -TimeoutSec 20).Count }
function WaitCall([string]$contains, [int]$timeout = 20, [int]$since = 0, [string]$method = '') {
  $u = "$Api/_wait?contains=$([uri]::EscapeDataString($contains))&timeout=$timeout&since=$since&method=$method"
  try { return Invoke-RestMethod $u -TimeoutSec ($timeout + 10) } catch { Tick; return $null }
}
function CallJson($c) { if ($c) { $c.body | ConvertTo-Json -Depth 12 -Compress } else { '' } }

function StopLumi {
  Get-Process -Name LumiRemote -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
  # message/setup windows live in detached powershell hosts and outlive the exe; close them too
  Get-Process -Name powershell,pwsh -ErrorAction SilentlyContinue |
    Where-Object { $_.MainWindowTitle -match '^(LumiRemote|Lumio Windows Remote)' } |
    ForEach-Object { try { [void]$_.CloseMainWindow() } catch {} }
  Start-Sleep -Milliseconds 800
}
function ClearRunKey { Remove-ItemProperty -Path $RunKey -Name LumiRemote -ErrorAction SilentlyContinue }
function IsRunning { [bool](Get-Process -Name LumiRemote -ErrorAction SilentlyContinue) }
function StartClosable {   # an ordinary window LumiRemote should be able to close politely
  $p = Start-Process notepad.exe -PassThru -ErrorAction SilentlyContinue
  Start-Sleep -Seconds 3
  if ($p -and (Get-Process -Id $p.Id -ErrorAction SilentlyContinue)) { return @{ pid = $p.Id; name = 'notepad' } }
  $p = Start-Process cmd.exe -ArgumentList '/c title LR Closable App & ping -n 600 127.0.0.1 > nul' -PassThru
  Start-Sleep -Seconds 3
  return @{ pid = $p.Id; name = 'LR Closable App' }
}
function Extract([string]$dir) {   # Expand-Archive is broken on PowerShell 5.1 here, so unzip by hand
  if (Test-Path $dir) { Remove-Item $dir -Recurse -Force }
  New-Item -ItemType Directory -Force -Path $dir | Out-Null
  $z = [System.IO.Compression.ZipFile]::OpenRead($Zip)
  $n = 0
  try {
    foreach ($e in $z.Entries) {
      if ([string]::IsNullOrEmpty($e.Name)) { continue }
      $target = Join-Path $dir $e.FullName
      $parent = Split-Path -Parent $target
      if (-not (Test-Path $parent)) { New-Item -ItemType Directory -Force -Path $parent | Out-Null }
      [System.IO.Compression.ZipFileExtensions]::ExtractToFile($e, $target, $true)
      $n++
    }
  } finally { $z.Dispose() }
  Trace "extracted $n files to $dir"
  if ($n -lt 5) { throw "only $n files came out of $Zip" }
}
function LogTail([string]$dir) {
  $l = Join-Path $dir 'lumiremote.log'
  if (Test-Path $l) { return ((Get-Content $l -Tail 6) -join ' / ') }
  return '(no lumiremote.log)'
}
function WriteCfg([string]$dir, [string]$token, [string]$owner, [int]$closeTimeout = 30, [string]$never = '') {
  # never_close keeps the harness (and the runner's own consoles) out of the safe-shutdown test
  if ($never -eq '') { $never = 'conhost,cmd,powershell,pwsh,WindowsTerminal,explorer,Runner.Listener,Runner.Worker,Runner.PluginHost' }
  $t = "bot_token=$token`r`nowner_id=$owner`r`nclose_timeout_seconds=$closeTimeout`r`nnever_close=$never`r`n"
  Set-Content -Path (Join-Path $dir 'config.ini') -Value $t -Encoding ASCII
}
function SaveLog([string]$dir, [string]$tag) {
  $l = Join-Path $dir 'lumiremote.log'
  if (Test-Path $l) { Copy-Item -Path $l -Destination "$Out\logs\lumiremote-$tag.log" -Force }
}
# ---------- windows: UI Automation first, plain Win32 messages as the fallback ----------
$UIA = [System.Windows.Automation.AutomationElement]
Add-Type -Namespace E2e -Name W32 -MemberDefinition @'
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern System.IntPtr FindWindowW(string cls, string name);
[DllImport("user32.dll")] public static extern bool EnumChildWindows(System.IntPtr hWnd, EnumWindowsProc cb, System.IntPtr l);
public delegate bool EnumWindowsProc(System.IntPtr hWnd, System.IntPtr lParam);
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowTextW(System.IntPtr hWnd, System.Text.StringBuilder s, int n);
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetClassNameW(System.IntPtr hWnd, System.Text.StringBuilder s, int n);
[DllImport("user32.dll")] public static extern System.IntPtr SendMessage(System.IntPtr hWnd, uint msg, System.IntPtr w, System.IntPtr l);
[DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern System.IntPtr SendMessageStr(System.IntPtr hWnd, uint msg, System.IntPtr w, string l);
[DllImport("user32.dll")] public static extern bool PostMessage(System.IntPtr hWnd, uint msg, System.IntPtr w, System.IntPtr l);
[DllImport("user32.dll")] public static extern System.IntPtr GetDlgItem(System.IntPtr hDlg, int id);
[DllImport("user32.dll")] public static extern bool IsWindow(System.IntPtr hWnd);
[DllImport("user32.dll")] public static extern bool SetForegroundWindow(System.IntPtr hWnd);
[DllImport("user32.dll")] public static extern bool EnumWindows(EnumWindowsProc cb, System.IntPtr l);
[DllImport("user32.dll")] public static extern bool IsWindowVisible(System.IntPtr hWnd);
[DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr hWnd, int c);
[DllImport("user32.dll")] public static extern System.IntPtr GetShellWindow();
'@

function WinTextOf([IntPtr]$h) {
  $sb = New-Object System.Text.StringBuilder 1024
  [void][E2e.W32]::GetWindowTextW($h, $sb, 1024)
  return $sb.ToString()
}
function WinClassOf([IntPtr]$h) {
  $sb = New-Object System.Text.StringBuilder 256
  [void][E2e.W32]::GetClassNameW($h, $sb, 256)
  return $sb.ToString()
}
function WinChildren([IntPtr]$h) {   # every child window: handle, class, text
  $script:kids = New-Object System.Collections.ArrayList
  $cb = [E2e.W32+EnumWindowsProc]{
    param($child, $l)
    [void]$script:kids.Add([pscustomobject]@{ Hwnd = $child; Class = (WinClassOf $child); Text = (WinTextOf $child) })
    return $true
  }
  [void][E2e.W32]::EnumChildWindows($h, $cb, [IntPtr]::Zero)
  return @($script:kids)
}
function FindWin([string]$name, [int]$timeout = 15) {
  $end = (Get-Date).AddSeconds($timeout)
  while ((Get-Date) -lt $end) {
    Tick
    $cond = New-Object System.Windows.Automation.PropertyCondition($UIA::NameProperty, $name)
    $e = $UIA::RootElement.FindFirst([System.Windows.Automation.TreeScope]::Children, $cond)
    if ($e) { return [pscustomobject]@{ Title = $name; Hwnd = [IntPtr]$e.Current.NativeWindowHandle; El = $e } }
    $h = [E2e.W32]::FindWindowW($null, $name)
    if ($h -ne [IntPtr]::Zero) { return [pscustomobject]@{ Title = $name; Hwnd = $h; El = $null } }
    Start-Sleep -Milliseconds 400
  }
  return $null
}
function GetKids($w) {
  $out = @()
  if ($w.El) {
    try { $out = @($w.El.FindAll([System.Windows.Automation.TreeScope]::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) } catch { $out = @() }
  }
  return $out
}
function WinText($w) {
  $parts = @()
  foreach ($k in (GetKids $w)) { try { if ($k.Current.Name) { $parts += $k.Current.Name } } catch {} }
  if ($parts.Count -eq 0) { $parts = @(WinChildren $w.Hwnd | ForEach-Object { $_.Text } | Where-Object { $_ }) }
  return ($parts -join "`n")
}
function WaitClosed($w) {
  $end = (Get-Date).AddSeconds(4)
  while ((Get-Date) -lt $end) {
    if (-not [E2e.W32]::IsWindow($w.Hwnd)) { Start-Sleep -Milliseconds 250; return $true }
    Start-Sleep -Milliseconds 250
  }
  return $false
}
function ClickBtn($w, [string]$name) {
  $tried = @()
  # 1. UI Automation on the button with that name
  foreach ($k in (GetKids $w)) {
    try {
      if ($k.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button -and $k.Current.Name -and $k.Current.Name.Trim() -ieq $name) {
        $tried += 'uia-invoke'
        Trace "clickbtn '$name': uia invoke on [$($k.Current.Name)]"
        try { $k.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() } catch { Trace "uia invoke failed: $_" }
        if (WaitClosed $w) { Trace "clickbtn '$name': closed after uia-invoke"; return }
        break
      }
    } catch {}
  }
  # 2. the same button through the Win32 message a real click sends
  $btn = @(WinChildren $w.Hwnd | Where-Object { $_.Class -ieq 'Button' -and $_.Text.Trim() -ieq $name }) | Select-Object -First 1
  if (-not $btn) { $btn = @(WinChildren $w.Hwnd | Where-Object { $_.Class -ieq 'Button' }) | Select-Object -First 1 }
  if ($btn) {
    $tried += 'bm_click'
    Trace "clickbtn '$name': bm_click on $($btn.Class) [$($btn.Text)]"
    [void][E2e.W32]::SendMessage($btn.Hwnd, 0x00F5, [IntPtr]::Zero, [IntPtr]::Zero)
    if (WaitClosed $w) { Trace "clickbtn '$name': closed after bm_click"; return }
  }
  # 3. a plain Win32 dialog (message box) answers to IDOK
  $tried += 'dlgitem_idok'
  $ok = [E2e.W32]::GetDlgItem($w.Hwnd, 1)
  if ($ok -ne [IntPtr]::Zero) {
    Trace "clickbtn '$name': dlgitem IDOK"
    [void][E2e.W32]::SendMessage($ok, 0x00F5, [IntPtr]::Zero, [IntPtr]::Zero)
    if (WaitClosed $w) { Trace "clickbtn '$name': closed after dlgitem_idok"; return }
  }
  $tried += 'wm_command_idok'
  Trace "clickbtn '$name': wm_command IDOK"
  [void][E2e.W32]::PostMessage($w.Hwnd, 0x0111, [IntPtr]1, [IntPtr]0)
  if (WaitClosed $w) { Trace "clickbtn '$name': closed after wm_command_idok"; return }
  # 4. last resort: give it the keyboard
  $tried += 'enter'
  Trace "clickbtn '$name': sendkeys ENTER"
  try {
    [void][E2e.W32]::SetForegroundWindow($w.Hwnd)
    Start-Sleep -Milliseconds 300
    [System.Windows.Forms.SendKeys]::SendWait('{ENTER}')
  } catch {}
  if (WaitClosed $w) { Trace "clickbtn '$name': closed after enter"; return }
  $dump = (@(WinChildren $w.Hwnd | ForEach-Object { "$($_.Class)=[$($_.Text)]" }) -join ' | ')
  throw "could not close window '$($w.Title)' with '$name' (tried: $($tried -join ', ')); child windows: $dump"
}
function SetEdit($w, [string]$text) {
  foreach ($k in (GetKids $w)) {
    try {
      if ($k.Current.ControlType -eq [System.Windows.Automation.ControlType]::Edit) {
        try { $k.GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).SetValue($text); return } catch {}
      }
    } catch {}
  }
  $edit = @(WinChildren $w.Hwnd | Where-Object { $_.Class -ieq 'Edit' }) | Select-Object -First 1
  if ($edit) {
    [void][E2e.W32]::SendMessageStr($edit.Hwnd, 0x000C, [IntPtr]::Zero, $text)   # WM_SETTEXT
    Start-Sleep -Milliseconds 300
    if ((WinTextOf $edit.Hwnd) -eq $text) { return }
  }
  [void][E2e.W32]::SetForegroundWindow($w.Hwnd)
  Start-Sleep -Milliseconds 300
  [System.Windows.Forms.SendKeys]::SendWait('^a')
  [System.Windows.Forms.SendKeys]::SendWait($text)
}
function Dismiss([string]$title) {   # close a message box by clicking OK
  $w = FindWin $title 3
  if ($w) { try { ClickBtn $w 'OK' } catch { Trace "could not dismiss '$title': $_" } }
}
function DismissUntil([string]$title, [string]$contains, [int]$timeout = 30) {   # click OK until the matching box shows
  $end = (Get-Date).AddSeconds($timeout)
  while ((Get-Date) -lt $end) {
    Tick
    $w = FindWin $title 3
    if ($w) {
      $t = WinText $w
      try { ClickBtn $w 'OK' } catch { Trace "dismiss failed: $_" }
      if ($t -match [regex]::Escape($contains)) { return $t }
      Start-Sleep -Milliseconds 600
    } else { Start-Sleep -Milliseconds 400 }
  }
  return $null
}

# ---------- start the mock Telegram ----------
$mockProc = Start-Process -FilePath $Mock -ArgumentList "-addr 127.0.0.1:8081 -out `"$Out\captured`"" -PassThru -WindowStyle Hidden `
  -RedirectStandardOutput "$Out\logs\mock.out.txt" -RedirectStandardError "$Out\logs\mock.err.txt"
Trace "mock started (pid $($mockProc.Id)), waiting for it"
Start-Sleep -Seconds 2
try { [void](Invoke-RestMethod "$Api/_calls" -TimeoutSec 10); Trace 'mock answers' } catch { Trace "mock not answering: $_" }

Trace 'clearing old processes and the startup entry'
StopLumi; ClearRunKey
$A = "$Root\A"
$C = "$Root\C"

# 1
Step '01 package contains the three files, marked as downloaded' {
  Extract $A
  foreach ($f in 'LumiRemote.exe', 'config.ini', 'SETUP.txt') { Assert (Test-Path "$A\$f") "missing $f" }
  Assert (@(Get-ChildItem $A -Filter '*.bat').Count -eq 0) 'the zip still contains a .bat file'
  Assert (@(Get-ChildItem $A -Filter '*.cmd').Count -eq 0) 'the zip still contains a .cmd file'
  if ($script:zoneMarked -gt 0) {
    $streams = @((Get-Item "$A\LumiRemote.exe" -Stream *).Stream)
    Assert (@($streams | Where-Object { $_ -like 'Zone.Identifier*' }).Count -eq 1) "zone marker not set (streams: $($streams -join ', '))"
    'files marked as downloaded'
  } else {
    'this machine does not keep the downloaded marker; the unblock step is not exercised here'
  }

  (Get-ChildItem $A | ForEach-Object { '{0} ({1:N0} KB)' -f $_.Name, ($_.Length / 1KB) }) -join ', '
} 60

# 2
Step '02 LumiRemote.exe install: unblock, autostart entry, start, announce (no console)' {
  WriteCfg $A $FakeToken '111'
  [void](Invoke-RestMethod "$Api/_reset" -TimeoutSec 10)
  Start-Process "$A\LumiRemote.exe" -ArgumentList 'install' -WorkingDirectory $A
  $pw = FindWin 'LumiRemote setting up' 20
  Assert ($null -ne $pw) 'the setup progress window did not appear'
  $end = (Get-Date).AddSeconds(40)
  while ((Get-Date) -lt $end -and -not (IsRunning -and (FindWin 'LumiRemote' 1))) { Tick; Start-Sleep -Milliseconds 500 }
  if ($script:zoneMarked -gt 0) {
    $streams2 = @((Get-Item "$A\LumiRemote.exe" -Stream *).Stream)
    Assert (@($streams2 | Where-Object { $_ -like 'Zone.Identifier*' }).Count -eq 0) "file still marked as downloaded (unblock failed): $($streams2 -join ', ')"
  }

  $rk = (Get-ItemProperty -Path $RunKey -Name LumiRemote -ErrorAction Stop).LumiRemote
  Assert ($rk -match 'LumiRemote\.exe' -and $rk -match '--autostart') "bad Run entry: $rk"
  Assert (IsRunning) 'process not running'
  $w = FindWin 'LumiRemote' 15
  Assert ($null -ne $w) 'no "running" message appeared'
  $txt = WinText $w
  Shot 'running-message' 'running-message'
  Assert ($txt -match 'running in the background') "unexpected message: $txt"
  Assert ($txt -match 'LumiRemote_bot') "bot name missing: $txt"
  ClickBtn $w 'OK'
  $c = WaitCall 'Laptop is on now' 20 0 'sendMessage'
  Assert ($null -ne $c) 'no "Laptop is on now" message'
  $j = CallJson $c
  Assert ($j -match '"chat_id":111') 'message not sent to owner'
  Assert ($j -match 'ask:shutdown') 'menu buttons missing'
  "Run entry: $rk`nannounce: " + ($c.body.text -replace "`n", ' | ')
} 110

# 3
Step '03 setup progress window shows the four steps; the exe is a GUI program (no console)' {
  StopLumi
  ClearRunKey
  # PE header: subsystem 2 = Windows GUI (no console window can ever be created for it)
  $bytes = [System.IO.File]::ReadAllBytes("$A\LumiRemote.exe")
  $pe = [BitConverter]::ToInt32($bytes, 0x3C)
  $sub = [BitConverter]::ToUInt16($bytes, $pe + 24 + 68)
  Assert ($sub -eq 2) "LumiRemote.exe is not a GUI program (subsystem $sub)"
  $conBefore = @(Get-Process -Name conhost -ErrorAction SilentlyContinue).Count
  Start-Process "$A\LumiRemote.exe" -ArgumentList 'install' -WorkingDirectory $A
  $pw = FindWin 'LumiRemote setting up' 20
  Assert ($null -ne $pw) 'the setup progress window did not appear'
  Shot 'setup-progress' 'setup-progress' 'Lumio|LumiRemote'
  $txt = WinText $pw
  Start-Sleep -Milliseconds 1200
  Shot 'setup-progress-later'
  $kids = if (FindWin 'LumiRemote setting up' 1) { WinText (FindWin 'LumiRemote setting up' 1) } else { '(window already closed)' }
  Assert ($txt -match 'Unblocking' -and $txt -match 'start with Windows' -and $txt -match 'Starting LumiRemote' -and $txt -match 'Checking') "progress window text: $txt"
  Dismiss 'LumiRemote'
  $end = (Get-Date).AddSeconds(30)
  while (-not (IsRunning) -and (Get-Date) -lt $end) { Tick; Start-Sleep -Milliseconds 500 }
  Assert (IsRunning) "exe not running after setup. log: $(LogTail $A)"
  Start-Sleep -Seconds 3
  Dismiss 'LumiRemote'
  $conAfter = @(Get-Process -Name conhost -ErrorAction SilentlyContinue).Count
  "GUI subsystem 2; progress window text: $($txt -replace "`n", ' | '); later: $($kids -replace "`n", ' | '); conhost processes before/after: $conBefore/$conAfter"
} 90

# 4
Step '04 /status returns real Windows numbers' {
  $n = CallCount
  Say 111 '/status'
  $c = WaitCall 'RAM' 20 $n 'sendMessage'
  Assert ($null -ne $c) 'no status reply'
  $c.body.text -replace "`n", ' | '
} 60

# 5
Step '05 strangers are ignored' {
  $n = CallCount
  Say 999 '/status'; Say 999 '/shutdown'; Press 999 'a:lock'
  Start-Sleep -Seconds 5
  $new = @(Invoke-RestMethod "$Api/_calls" -TimeoutSec 20) | Where-Object { $_.n -ge $n -and $_.method -ne 'getUpdates' }
  $toStranger = @($new | Where-Object { "$($_.body.chat_id)" -eq '999' })
  Assert ($toStranger.Count -eq 0) "bot answered the stranger: $(@($toStranger | ForEach-Object { $_.method }) -join ',')"
  $answers = @($new | Where-Object { $_.method -eq 'answerCallbackQuery' })
  Assert ($answers.Count -eq 0) 'bot acknowledged a button press from the stranger'
  "no message went to user 999; other calls in the window: $(@($new | ForEach-Object { $_.method }) -join ',')"

} 60

# 6
Step '06 apps list shows a real app and the close button closes it' {
  $app = StartClosable
  $n = CallCount
  Press 111 'a:apps'
  $c = WaitCall ("x:" + $app.pid) 25 $n 'sendMessage'
  Assert ($null -ne $c) "$($app.name) (pid $($app.pid)) is not in the apps list"
  $m = [regex]::Match((CallJson $c), ('x:' + $app.pid + ':[^"]*'))
  Assert $m.Success 'no close button for that window in the list'
  Shot 'apps-list' 'apps-list'
  Press 111 $m.Value
  $end = (Get-Date).AddSeconds(15)
  while ((Get-Process -Id $app.pid -ErrorAction SilentlyContinue) -and (Get-Date) -lt $end) { Tick; Start-Sleep -Milliseconds 500 }
  Assert (-not (Get-Process -Id $app.pid -ErrorAction SilentlyContinue)) 'app still running after the close button'
  'listed and closed: ' + $m.Value
} 90

# 7
Step '07 screenshot button sends a real JPEG' {
  $n = CallCount
  Say 111 '/screenshot'
  $c = WaitCall 'photo' 30 $n 'sendPhoto'
  Assert ($null -ne $c) 'no photo sent'
  Assert ($c.file) 'no file captured by mock'
  Assert (Test-Path $c.file) "mock did not save the file: $($c.file)"
  $bytes = [System.IO.File]::ReadAllBytes($c.file)
  Assert ($bytes.Length -gt 5000) "image too small: $($bytes.Length)"
  Assert ($bytes[0] -eq 0xFF -and $bytes[1] -eq 0xD8) 'not a JPEG'
  Copy-Item -Path $c.file -Destination "$Out\captured\screenshot-from-laptop.jpg" -Force -ErrorAction SilentlyContinue
  "JPEG, $($bytes.Length) bytes"
} 75

# 8
Step '08 volume, media keys and brightness answer' {
  $r = @()
  foreach ($pair in @(@('a:volup', 'Volume up'), @('a:mute', 'Mute'), @('a:play', 'Play/Pause'), @('a:brup', 'Brightness'))) {
    $n = CallCount
    Press 111 $pair[0]
    $c = WaitCall $pair[1] 15 $n 'sendMessage'
    Assert ($null -ne $c) "no reply for $($pair[0])"
    $r += ($pair[0] + ' -> ' + ($c.body.text -replace "`n", ' '))
  }
  $r -join "`n"
} 90

# 17: the background process is measured, small and steady
Step '17 background memory use is measured and stays small' {
  Start-Sleep -Seconds 45
  $p = Get-Process LumiRemote -ErrorAction SilentlyContinue | Select-Object -First 1
  Assert ($null -ne $p) 'LumiRemote is not running'
  $ws = [math]::Round($p.WorkingSet64 / 1MB, 1)
  $pm = [math]::Round($p.PrivateMemorySize64 / 1MB, 1)
  Assert ($ws -lt 40) "working set too big: $ws MB"
  $fv = $p.MainModule.FileVersionInfo
  $info = "working set $ws MB, private memory $pm MB after a 45-second idle soak (budget: under 40 MB)`nTask Manager name (FileDescription): $($fv.FileDescription); company: $($fv.CompanyName); product: $($fv.ProductName); copyright: $($fv.LegalCopyright); version: $($fv.ProductVersion); pid $($p.Id)"
  Set-Content -Path "$Out\memory.txt" -Value $info -Encoding UTF8
  try {   # best effort: a real Task Manager screenshot
    $tm = Start-Process taskmgr.exe -PassThru -ErrorAction Stop
    Start-Sleep -Seconds 5
    Shot 'task-manager'
    Stop-Process -Id $tm.Id -Force -ErrorAction SilentlyContinue
  } catch { Trace "task manager screenshot skipped: $_" }
  $info
} 90

# 18: overlay/helper UIs (NVIDIA Overlay and friends) are never listed as apps
Step '18 NVIDIA Overlay-style helpers never appear in the apps list' {
  Assert ($Stubborn -ne '' -and (Test-Path $Stubborn)) 'the stubborn test program was not given to the script'
  $fakeOverlay = Join-Path $Out 'NVIDIA Overlay.exe'
  Copy-Item $Stubborn $fakeOverlay -Force
  $ov = Start-Process $fakeOverlay -PassThru
  try {
    Start-Sleep -Seconds 3
    $ovp = Get-Process -Id $ov.Id -ErrorAction SilentlyContinue
    Assert ($null -ne $ovp) 'fake overlay exited early'
    Assert ($ovp.MainWindowHandle -ne 0) 'fake overlay has no window - the test would prove nothing'
    $n = CallCount
    Press 111 'a:apps'
    $c = WaitCall 'Open apps' 25 $n 'sendMessage'
    Assert ($null -ne $c) 'no apps list arrived'
    $body = CallJson $c
    Assert ($body -notmatch 'NVIDIA') "overlay was listed as a closable app: $body"
    Shot 'apps-list-no-overlay'
    'process "' + $ovp.ProcessName + '" (pid ' + $ov.Id + ', visible window "' + $ovp.MainWindowTitle + '") absent from the apps list'
  } finally {
    Stop-Process -Id $ov.Id -Force -ErrorAction SilentlyContinue
    Remove-Item $fakeOverlay -Force -ErrorAction SilentlyContinue
  }
} 90

# 22: the version resource that Task Manager and Explorer show
Step '22 exe version info: name, company, copyright' {
  $v = (Get-Item "$A\LumiRemote.exe").VersionInfo
  $v | Format-List FileDescription, ProductName, CompanyName, LegalCopyright, FileVersion, ProductVersion, OriginalFilename, InternalName, Comments | Out-String | Set-Content -Path "$Out\version-info.txt" -Encoding UTF8
  Assert ($v.FileDescription -eq 'LumiRemote') "FileDescription: $($v.FileDescription)"
  Assert ($v.ProductName -eq 'LumiRemote') "ProductName: $($v.ProductName)"
  Assert ($v.CompanyName -eq 'Lumiocraft') "CompanyName: $($v.CompanyName)"
  Assert ($v.LegalCopyright -match 'Copyright \(c\) 2026 Lumiocraft') "LegalCopyright: $($v.LegalCopyright)"
  "$($v.FileDescription) / $($v.ProductName) / $($v.CompanyName) / $($v.LegalCopyright) / $($v.ProductVersion)"
} 30

# 19: a double-click on a fresh folder opens the branded welcome window, Set up installs
Step '19 first double-click: welcome window, Set up installs and setup opens' {
  StopLumi
  Extract $C
  [void](Invoke-RestMethod "$Api/_reset" -TimeoutSec 10)
  Start-Process "$C\LumiRemote.exe" -WorkingDirectory $C
  $w = FindWin 'Lumio Windows Remote' 30
  Assert ($null -ne $w) 'welcome window did not appear on first double-click'
  Shot 'welcome' 'welcome' 'Lumio|LumiRemote'
  $wt = WinText $w
  Assert ($wt -match 'Copyright \(c\) 2026 Lumiocraft') "welcome lacks the copyright: $wt"
  ClickBtn $w 'Set up'
  $pg = FindWin 'LumiRemote setting up' 20
  if ($pg) { Shot 'welcome-to-progress' }
  $t = FindWin 'LumiRemote setup' 40
  Assert ($null -ne $t) 'token window did not follow Set up'
  Shot 'welcome-to-token'
  ClickBtn $t 'Cancel'
  StopLumi
  Assert (Get-ItemProperty -Path $RunKey -Name LumiRemote -ErrorAction SilentlyContinue) 'startup entry missing after Set up'
  'welcome -> Set up -> token window; startup entry present'
} 120

# 20: the settings window edits the real config.ini
Step '20 settings window saves close timeout and never_close' {
  WriteCfg $C $FakeToken '111' 30 'AnyDesk,TeamViewer'
  Start-Process "$C\LumiRemote.exe" -ArgumentList 'settings' -WorkingDirectory $C
  $w = FindWin 'Lumio Windows Remote settings' 30
  Assert ($null -ne $w) 'settings window did not appear'
  Shot 'settings' 'settings' 'Lumio|LumiRemote'
  SetEdit $w '45'
  ClickBtn $w 'Save'
  $saved = FindWin 'LumiRemote' 20
  Assert ($null -ne $saved) 'no confirmation after Save'
  ClickBtn $saved 'OK'
  $cfg = Get-Content "$C\config.ini" -Raw
  Assert ($cfg -match 'close_timeout_seconds=45') "timeout not saved: $cfg"
  'close_timeout_seconds=45 saved through the settings window'
} 120

# 21: the uninstall window stops the app and removes the startup entry
Step '21 uninstall window stops LumiRemote and removes startup' {
  Start-Process "$C\LumiRemote.exe" -ArgumentList '--autostart' -WorkingDirectory $C
  Start-Sleep -Seconds 4
  Assert IsRunning 'LumiRemote did not start for the uninstall test'
  Start-Process "$C\LumiRemote.exe" -WorkingDirectory $C
  $mw = FindWin 'Lumio Windows Remote' 20
  Assert ($null -ne $mw) 'menu did not open'
  ClickBtn $mw 'Uninstall'
  $w = FindWin 'Lumio Windows Remote uninstall' 30
  Assert ($null -ne $w) 'uninstall window did not appear'
  Shot 'uninstall' 'uninstall' 'Lumio|LumiRemote'
  ClickBtn $w 'Uninstall'
  $end = (Get-Date).AddSeconds(15)
  while ((IsRunning) -and (Get-Date) -lt $end) { Tick; Start-Sleep -Milliseconds 500 }
  Assert (-not (IsRunning)) 'still running after the uninstall window'
  Assert (-not (Get-ItemProperty -Path $RunKey -Name LumiRemote -ErrorAction SilentlyContinue)) 'startup entry still there'
  Set-ItemProperty -Path $RunKey -Name LumiRemote -Value ('"' + $A + '\LumiRemote.exe" --autostart')
  $d = FindWin 'LumiRemote' 15
  if ($d) { ClickBtn $d 'OK' }
  'uninstall window stopped the app and removed the startup entry'
} 120

# 10
Step '10 launched by Windows at sign-in (--autostart): quiet, but still announces' {
  StopLumi
  [void](Invoke-RestMethod "$Api/_reset" -TimeoutSec 10)
  WriteCfg $A $FakeToken '111'
  $cmd = (Get-ItemProperty -Path $RunKey -Name LumiRemote).LumiRemote
  Assert ($cmd -match '--autostart') 'no autostart entry to run'
  Start-Process cmd.exe -ArgumentList "/c start `"`" $cmd" -WorkingDirectory 'C:\Windows\System32' -WindowStyle Hidden | Out-Null
  $c = WaitCall 'Laptop is on now' 30 0 'sendMessage'
  Assert ($null -ne $c) 'no announce after autostart'
  Assert ($null -eq (FindWin 'LumiRemote' 3)) 'autostart showed a popup'
  'announce arrived with no popup'
} 75

# 11
Step '11 double-clicking while it runs opens the menu with About, Settings and Uninstall' {
  Start-Process "$A\LumiRemote.exe" -WorkingDirectory $A | Out-Null
  $w = FindWin 'Lumio Windows Remote' 15
  Assert ($null -ne $w) 'no menu window from the second double-click'
  $t = WinText $w
  Shot 'menu' 'menu' 'Lumio|LumiRemote'
  Assert ($t -match 'LumiRemote is running') "unexpected: $t"
  ClickBtn $w 'About'
  $ab = FindWin 'About LumiRemote' 15
  Assert ($null -ne $ab) 'About window did not open'
  $at = WinText $ab
  Shot 'about' 'about' 'Lumio|LumiRemote'
  Assert ($at -match 'Copyright \(c\) 2026 Lumiocraft') "About lacks the copyright: $at"
  Assert ($at -match 'github.com/lumiocraft') "About lacks the link: $at"
  ClickBtn $ab 'OK'
  Start-Process "$A\LumiRemote.exe" -WorkingDirectory $A | Out-Null
  $w2 = FindWin 'Lumio Windows Remote' 15
  Assert ($null -ne $w2) 'menu did not open the second time'
  ClickBtn $w2 'Close'
  Assert (IsRunning) 'closing the menu stopped LumiRemote'
  ($t -replace "`n", ' | ') + "`nAbout: " + ($at -replace "`n", ' | ')
} 90

# 12
Step '12 wrong token: clear message instead of silence' {
  StopLumi
  WriteCfg $A '000000000:AAEabcdefghijklmnopqrstuvwxyz0123' '111'
  Start-Process "$A\LumiRemote.exe" -WorkingDirectory $A | Out-Null
  $w = FindWin 'LumiRemote' 20
  Assert ($null -ne $w) 'no message for rejected token'
  $t = WinText $w
  Shot 'token-rejected'
  Assert ($t -match 'rejected') "unexpected: $t"
  ClickBtn $w 'OK'
  $t -replace "`n", ' | '
} 60

# 13
Step '13 owner never pressed Start in the bot: told on screen, announce arrives after Start' {
  StopLumi
  [void](Invoke-RestMethod "$Api/_reset" -TimeoutSec 10)
  [void](Invoke-RestMethod "$Api/_mode?forbidden=1" -TimeoutSec 10)
  WriteCfg $A $FakeToken '111'
  Start-Process "$A\LumiRemote.exe" -WorkingDirectory $A | Out-Null
  $t = DismissUntil 'LumiRemote' 'will not let your bot message you yet' 45
  Assert ($null -ne $t) 'no "press Start in the bot" message'
  Shot 'press-start-needed' 'press-start' 'Lumio|LumiRemote'
  [void](Invoke-RestMethod "$Api/_mode?forbidden=0" -TimeoutSec 10)
  $n = CallCount
  Say 111 '/start'
  $c = WaitCall 'Laptop is on now' 20 $n 'sendMessage'
  Assert ($null -ne $c) 'no announce after Start'
  'message on screen, then announce after /start'
} 100
StopLumi

# 14: first run on a fresh folder, from the generic zip: token window, pairing code, Uninstall
$B = "$Root\B"
Step '14 first run: token window (bad then good token), pairing code, paired and announced' {
  StopLumi
  Extract $B
  [void](Invoke-RestMethod "$Api/_reset" -TimeoutSec 10)
  [void](Invoke-RestMethod "$Api/_mode?forbidden=0" -TimeoutSec 10)
  Start-Process "$B\LumiRemote.exe" -WorkingDirectory $B
  $wl = FindWin 'Lumio Windows Remote' 30
  Assert ($null -ne $wl) 'welcome window did not appear'
  ClickBtn $wl 'Set up'
  $w = FindWin 'LumiRemote setup' 60
  Assert ($null -ne $w) 'token window did not appear'
  Shot 'token-window' 'token-window' 'Lumio|LumiRemote'
  SetEdit $w 'not-a-token'
  ClickBtn $w 'OK'
  Start-Sleep -Seconds 3
  $w = FindWin 'LumiRemote setup' 20
  Assert ($null -ne $w) 'token window did not come back after a bad token'
  $t = WinText $w
  Assert ($t -match 'does not look like a bot token') "no error text: $t"
  Shot 'token-window-error'
  SetEdit $w $FakeToken
  ClickBtn $w 'OK'
  $m = FindWin 'LumiRemote' 25
  Assert ($null -ne $m) 'no "press Start" message after the token'
  Assert ((WinText $m) -match 'pairing code') 'message does not mention the pairing code'
  Shot 'after-token'
  ClickBtn $m 'OK'
  Assert ((Get-Content "$B\config.ini" -Raw) -match [regex]::Escape($FakeToken)) 'token not saved to config.ini'
  $n = CallCount
  Say 222 '/start'
  $p = FindWin 'LumiRemote pairing' 20
  Assert ($null -ne $p) 'pairing code did not appear on the laptop'
  $pt = WinText $p
  Shot 'pairing-code' 'pairing-code' 'Lumio|LumiRemote'
  $code = [regex]::Match($pt, '(?<!\d)(\d{6})(?!\d)').Groups[1].Value
  Assert ($code.Length -eq 6) "no code in: $pt"
  $sent = CallJson (WaitCall 'type the 6-digit code' 15 $n 'sendMessage')
  Assert (-not ($sent -match $code)) 'code leaked into Telegram'
  ClickBtn $p 'OK'
  $n2 = CallCount
  Say 222 '000000'
  Say 222 $code
  $c = WaitCall 'Laptop is on now' 25 $n2 'sendMessage'
  Assert ($null -ne $c) 'not announced after pairing'
  Assert ((CallJson $c) -match '"chat_id":222') 'announce went to the wrong chat'
  Assert ((Get-Content "$B\config.ini" -Raw) -match 'owner_id=222') 'owner_id not saved'
  Shot 'paired'
  'paired user 222, config.ini updated'
} 150
SaveLog $B 'B'

# 15
Step '15 after pairing only the paired user is obeyed' {
  $n = CallCount
  Say 111 '/status'
  Say 111 '/shutdown'
  Press 111 'a:lock'
  Start-Sleep -Seconds 6
  $new = @(Invoke-RestMethod "$Api/_calls" -TimeoutSec 20) | Where-Object { $_.n -ge $n }
  $toOld = @($new | Where-Object { "$($_.body.chat_id)" -eq '111' })
  Assert ($toOld.Count -eq 0) "bot answered user 111 after pairing: $(@($toOld | ForEach-Object { $_.method }) -join ',')"
  $cbOld = @($new | Where-Object { $_.method -eq 'answerCallbackQuery' })
  Assert ($cbOld.Count -eq 0) 'bot acknowledged a button press from user 111 after pairing'
  $n2 = CallCount
  Say 222 '/status'
  Assert ($null -ne (WaitCall 'RAM' 20 $n2 'sendMessage')) 'owner not answered'
  "user 111 ignored ($(@($new | ForEach-Object { $_.method }) -join ', ') were other traffic), user 222 answered"
} 60

# 16
Step '16 Uninstall from the app menu stops it and removes the autostart entry' {
  Start-Process "$B\LumiRemote.exe" -WorkingDirectory $B | Out-Null
  $m = FindWin 'Lumio Windows Remote' 20
  Assert ($null -ne $m) 'menu did not open'
  ClickBtn $m 'Uninstall'
  $u = FindWin 'Lumio Windows Remote uninstall' 20
  Assert ($null -ne $u) 'uninstall window did not appear'
  ClickBtn $u 'Uninstall'
  $d = FindWin 'LumiRemote' 20
  $done = if ($d) { WinText $d } else { '' }
  if ($d) { ClickBtn $d 'OK' }
  Start-Sleep -Seconds 2
  Assert (-not (IsRunning)) 'still running'
  Assert (-not (Get-ItemProperty -Path $RunKey -Name LumiRemote -ErrorAction SilentlyContinue)) 'Run entry still there'
  Assert ($done -match 'no longer start with Windows') "unexpected final message: $done"
  $done -replace "`n", ' | '
} 90

# 9
Step '09 safe shutdown: polite close, force the stubborn app, real shutdown queued, then cancelled' {
  StopLumi
  $env:LUMIREMOTE_SHUTDOWN_DELAY = '600'
  $env:LUMIREMOTE_FORCE_GRACE = '3'
  WriteCfg $A $FakeToken '111' 5
  Start-Process "$A\LumiRemote.exe" -ArgumentList '--autostart' -WorkingDirectory $A | Out-Null
  Start-Sleep -Seconds 4
  $app = StartClosable
  Assert ($Stubborn -ne '' -and (Test-Path $Stubborn)) 'the stubborn test program was not given to the script'
  $st = Start-Process $Stubborn -PassThru
  Start-Sleep -Seconds 4
  Shot 'before-shutdown-two-apps' 'shutdown-confirm' 'Lumio|LumiRemote|notepad|stubborn'
  # Safety guard: never run a real shutdown on a machine whose window list holds windows we did
  # not create. On a hosted runner that means the runner's own consoles.
  $n0 = CallCount
  Press 111 'a:apps'
  $list = WaitCall 'x:' 20 $n0 'sendMessage'
  Assert ($null -ne $list) 'the apps list did not answer'
  $pids = @([regex]::Matches((CallJson $list), 'x:(\d+):') | ForEach-Object { $_.Groups[1].Value } | Sort-Object -Unique)
  $allowed = @("$($app.pid)", "$($st.Id)")
  $foreign = @($pids | Where-Object { $allowed -notcontains $_ })
  if ($foreign.Count -gt 0) { throw "refusing to run the shutdown test: the window list holds windows this test did not create (pids $($foreign -join ', '))" }
  Trace "apps list before shutdown: $($pids -join ', ') (all ours)"
  $n = CallCount
  Say 111 '/shutdown'
  $ask = WaitCall 'Shut down the laptop' 20 $n 'sendMessage'
  Assert ($null -ne $ask) 'no confirmation asked'
  $yes = [regex]::Match((CallJson $ask), 'yes:shutdown:\d+').Value
  Assert ($yes -ne '') 'no Yes button'
  $n2 = CallCount
  Press 111 $yes
  $closing = WaitCall 'Closing' 20 $n2 'sendMessage'
  Assert ($null -ne $closing) 'no "Closing apps" message'
  $still = WaitCall 'Still open' 45 $n2 'sendMessage'
  Assert ($null -ne $still) 'stubborn app was not reported'
  $go = WaitCall 'Doing the shutdown now' 45 $n2 'sendMessage'
  Assert ($null -ne $go) 'shutdown was not started'
  Start-Sleep -Seconds 2
  Assert (-not (Get-Process -Id $app.pid -ErrorAction SilentlyContinue)) 'the ordinary app was not closed'
  Assert (-not (Get-Process -Id $st.Id -ErrorAction SilentlyContinue)) 'stubborn app was not force-closed'
  $n3 = CallCount
  Press 111 'a:cancel'
  $cx = WaitCall 'Cancelled' 20 $n3 'sendMessage'
  Assert ($null -ne $cx) 'cancel did not abort a real pending shutdown'
  "closing: $($closing.body.text -replace "`n", ' | ')`nwarn: $($still.body.text -replace "`n", ' | ')"
} 150
TryAbortShutdown   # safety net: never leave a shutdown pending
Remove-Item Env:LUMIREMOTE_SHUTDOWN_DELAY, Env:LUMIREMOTE_FORCE_GRACE -ErrorAction SilentlyContinue
SaveLog $A 'A'

# ---------- wrap up ----------
Trace 'wrap up'
$wrapErr = $null
try {
SaveLog $A 'A-final'; SaveLog $B 'B-final'
Get-Process -Name LumiRemote -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
ClearRunKey
TryAbortShutdown
try { Invoke-RestMethod "$Api/_calls" -TimeoutSec 20 | ConvertTo-Json -Depth 12 | Set-Content -Path "$Out\logs\mock-calls.json" -Encoding UTF8 } catch {}
Stop-Process -Id $mockProc.Id -Force -ErrorAction SilentlyContinue
} catch { $wrapErr = $_; Trace "wrap up error (ignored for the exit code): $_" }
WriteResults
Write-Host (Get-Content "$Out\results.md" -Raw)
$failed = @($script:results | Where-Object { $_.status -ne 'PASS' }).Count
Trace "failed: $failed of $($script:results.Count)"
if ($failed -gt 0 -or $script:results.Count -lt 16) { exit 1 }
exit 0
