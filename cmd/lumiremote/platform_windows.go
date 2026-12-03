//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pKeybd       = user32.NewProc("keybd_event")
	pLockWS      = user32.NewProc("LockWorkStation")
	pMsgBox      = user32.NewProc("MessageBoxW")
	pCreateMutex = kernel32.NewProc("CreateMutexW")
	pPowerStatus = kernel32.NewProc("GetSystemPowerStatus")
	pMemStatus   = kernel32.NewProc("GlobalMemoryStatusEx")
	pTick64      = kernel32.NewProc("GetTickCount64")
	pDiskFree    = kernel32.NewProc("GetDiskFreeSpaceExW")
	pSysTimes    = kernel32.NewProc("GetSystemTimes")
)

const createNoWindow = 0x08000000

// hide runs a program with no console window. It deliberately does not set STARTF_USESHOWWINDOW
// with SW_HIDE: that would force the first window the child shows to stay hidden, and the token
// window is exactly such a window.
func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}

func notify(title, text string) {
	t, _ := syscall.UTF16PtrFromString(title)
	x, _ := syscall.UTF16PtrFromString(text)
	pMsgBox.Call(0, uintptr(unsafe.Pointer(x)), uintptr(unsafe.Pointer(t)), 0x40) // MB_ICONINFORMATION
}

func openInEditor(path string) {
	c := exec.Command("notepad.exe", path)
	_ = c.Start()
}

func startDetached(exe string) {
	c := exec.Command(exe)
	c.Dir = filepath.Dir(exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x00000008 | createNoWindow} // DETACHED_PROCESS
	_ = c.Start()
}

func singleInstance() bool {
	name, _ := syscall.UTF16PtrFromString(`Local\LumiRemoteSingleInstance`)
	h, _, err := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	_ = h
	return err != syscall.ERROR_ALREADY_EXISTS
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`

func installAutostart(exe string) error {
	c := exec.Command("reg", "add", runKey, "/v", "LumiRemote", "/t", "REG_SZ", "/d", `"`+exe+`" --autostart`, "/f")
	hide(c)
	out, err := c.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func removeAutostart() error {
	c := exec.Command("reg", "delete", runKey, "/v", "LumiRemote", "/f")
	hide(c)
	return c.Run()
}

type winPlatform struct {
	self  string
	never []string
}

func (p *winPlatform) SetNeverClose(names []string) { p.never = names }

func newPlatform() Platform {
	exe, _ := os.Executable()
	return &winPlatform{self: strings.TrimSuffix(filepath.Base(exe), filepath.Ext(exe))}
}

// ps runs a PowerShell script (passed encoded, so no quoting problems). Values that come from
// outside are handed over through environment variables, never pasted into the script.
func ps(script string, env ...string) (string, error) {
	return psRun(60*time.Second, script, env...)
}

func psRun(timeout time.Duration, script string, env ...string) (string, error) {
	pre := "$ErrorActionPreference='Stop';$ProgressPreference='SilentlyContinue';try{[Console]::OutputEncoding=[Text.Encoding]::UTF8}catch{};"
	u := utf16.Encode([]rune(pre + script))
	b := make([]byte, 0, len(u)*2)
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	c := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(b))
	c.Env = append(os.Environ(), env...)
	hide(c)
	var out, er bytes.Buffer
	c.Stdout, c.Stderr = &out, &er
	if err := c.Run(); err != nil {
		msg := strings.TrimSpace(er.String())
		if msg == "" {
			msg = err.Error()
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(strings.TrimPrefix(out.String(), "\ufeff")), nil
}

func runCmd(name string, args ...string) (string, error) {
	c := exec.Command(name, args...)
	hide(c)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// Test hooks (used only by the automated tests): LUMIREMOTE_DRYRUN=1 makes lock, sleep and
// hibernate do nothing, and LUMIREMOTE_SHUTDOWN_DELAY overrides the shutdown delay in seconds.
func dryRun() bool { return os.Getenv("LUMIREMOTE_DRYRUN") == "1" }

func (winPlatform) Lock() error {
	if dryRun() {
		return nil
	}
	r, _, err := pLockWS.Call()
	if r == 0 {
		return err
	}
	return nil
}

func (winPlatform) Sleep() error {
	if dryRun() {
		return nil
	}
	// Started and left running: it only returns after the PC wakes up.
	c := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command",
		"Add-Type -AssemblyName System.Windows.Forms; [void][System.Windows.Forms.Application]::SetSuspendState([System.Windows.Forms.PowerState]::Suspend,$false,$false)")
	hide(c)
	return c.Start()
}

func (winPlatform) Hibernate() error {
	if dryRun() {
		return nil
	}
	out, err := runCmd("shutdown", "/h")
	if err != nil {
		return fmt.Errorf("%s (is hibernation enabled? run \"powercfg /hibernate on\" as admin)", out)
	}
	return nil
}

func (winPlatform) ShutdownNow(restart bool, delay int) error {
	if v, err := strconv.Atoi(os.Getenv("LUMIREMOTE_SHUTDOWN_DELAY")); err == nil && v > 0 {
		delay = v
	}
	flag := "/s"
	if restart {
		flag = "/r"
	}
	out, err := runCmd("shutdown", flag, "/f", "/t", strconv.Itoa(delay), "/c", "LumiRemote")
	if err != nil {
		return errors.New(out)
	}
	return nil
}

func (winPlatform) AbortShutdown() error {
	out, err := runCmd("shutdown", "/a")
	if err != nil {
		if strings.Contains(out, "1116") {
			return ErrNoShutdown
		}
		return errors.New(out)
	}
	return nil
}

func (winPlatform) Screenshot() ([]byte, error) {
	f, err := os.CreateTemp("", "lr-*.jpg")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	f.Close()
	defer os.Remove(path)
	_, err = ps(`
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrDpi { [DllImport("user32.dll")] public static extern bool SetProcessDPIAware(); }'
[void][LrDpi]::SetProcessDPIAware()
$b=[System.Windows.Forms.SystemInformation]::VirtualScreen
$bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height
$g=[System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($b.Left,$b.Top,0,0,$bmp.Size)
$bmp.Save($env:LR_ARG,[System.Drawing.Imaging.ImageFormat]::Jpeg)
$g.Dispose();$bmp.Dispose()`, "LR_ARG="+path)
	if err != nil {
		return nil, fmt.Errorf("%v (a locked screen cannot be captured)", err)
	}
	return os.ReadFile(path)
}

func key(vk byte) {
	pKeybd.Call(uintptr(vk), 0, 0, 0)
	pKeybd.Call(uintptr(vk), 0, 2, 0) // KEYEVENTF_KEYUP
}

func (winPlatform) Volume(dir string, steps int) error {
	switch dir {
	case "up":
		for i := 0; i < steps; i++ {
			key(0xAF)
		}
	case "down":
		for i := 0; i < steps; i++ {
			key(0xAE)
		}
	case "mute":
		key(0xAD)
	default:
		return errors.New("unknown volume action")
	}
	return nil
}

func (winPlatform) Media(k string) error {
	switch k {
	case "playpause":
		key(0xB3)
	case "next":
		key(0xB0)
	case "prev":
		key(0xB1)
	default:
		return errors.New("unknown media key")
	}
	return nil
}

func (p winPlatform) ListApps() ([]App, error) {
	out, err := ps(`
$ex=@('explorer','TextInputHost','SearchHost','StartMenuExperienceHost','ShellExperienceHost','LockApp','NVIDIA Overlay','NVIDIA Share','nvsphelper','nvsphelper64',$env:LR_SELF)
if ($env:LR_NEVER) { $ex += ($env:LR_NEVER -split ',' | Where-Object { $_ -ne '' }) }
$r=@(Get-Process | Where-Object { $_.MainWindowHandle -ne 0 -and $_.MainWindowTitle -ne '' -and ($ex -notcontains $_.ProcessName) } | Select-Object Id,ProcessName,MainWindowTitle)
ConvertTo-Json -InputObject $r -Compress`, "LR_SELF="+p.self, "LR_NEVER="+strings.Join(p.never, ","))
	if err != nil {
		return nil, err
	}
	var apps []App
	if err := json.Unmarshal([]byte(out), &apps); err != nil {
		var one App
		if err2 := json.Unmarshal([]byte(out), &one); err2 != nil {
			return nil, fmt.Errorf("could not read app list")
		}
		apps = []App{one}
	}
	return apps, nil
}

func (winPlatform) CloseApp(pid int) error {
	_, err := ps(`$p=Get-Process -Id ([int]$env:LR_ARG); [void]$p.CloseMainWindow()`, "LR_ARG="+strconv.Itoa(pid))
	return err
}

func (winPlatform) KillApp(pid int) error {
	_, err := ps(`Stop-Process -Id ([int]$env:LR_ARG) -Force`, "LR_ARG="+strconv.Itoa(pid))
	return err
}

func (winPlatform) OpenApp(name string) error {
	_, err := ps(`Start-Process -FilePath $env:LR_ARG`, "LR_ARG="+name)
	return err
}

func (winPlatform) Brightness() (int, error) {
	out, err := ps(`(Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightness | Select-Object -First 1).CurrentBrightness`)
	if err != nil {
		return 0, errors.New("this screen does not support software brightness (laptop panels do, many external monitors don't)")
	}
	return strconv.Atoi(out)
}

func (winPlatform) SetBrightness(pct int) error {
	_, err := ps(`Get-CimInstance -Namespace root/WMI -ClassName WmiMonitorBrightnessMethods | Invoke-CimMethod -MethodName WmiSetBrightness -Arguments @{Timeout=[uint32]1;Brightness=[byte]([int]$env:LR_ARG)} | Out-Null`, "LR_ARG="+strconv.Itoa(pct))
	return err
}

type powerStatus struct {
	ACLine, Flag, Percent, Saver byte
	LifeTime, FullLifeTime       uint32
}
type memStatus struct {
	Length, Load                                                               uint32
	TotalPhys, AvailPhys, TotalPage, AvailPage, TotalVirt, AvailVirt, AvailExt uint64
}
type filetime struct{ Lo, Hi uint32 }

func (f filetime) v() uint64 { return uint64(f.Hi)<<32 | uint64(f.Lo) }

func cpuPercent() int {
	var i1, k1, u1, i2, k2, u2 filetime
	pSysTimes.Call(uintptr(unsafe.Pointer(&i1)), uintptr(unsafe.Pointer(&k1)), uintptr(unsafe.Pointer(&u1)))
	time.Sleep(500 * time.Millisecond)
	pSysTimes.Call(uintptr(unsafe.Pointer(&i2)), uintptr(unsafe.Pointer(&k2)), uintptr(unsafe.Pointer(&u2)))
	idle := i2.v() - i1.v()
	total := (k2.v() - k1.v()) + (u2.v() - u1.v()) // kernel time includes idle
	if total == 0 {
		return 0
	}
	return int(math.Round(100 * float64(total-idle) / float64(total)))
}

func (winPlatform) Status() (string, error) {
	var sb strings.Builder
	host, _ := os.Hostname()
	fmt.Fprintf(&sb, "💻 %s\n", host)

	var pst powerStatus
	if r, _, _ := pPowerStatus.Call(uintptr(unsafe.Pointer(&pst))); r != 0 {
		switch {
		case pst.Flag == 128 || pst.Percent == 255:
			sb.WriteString("🔌 No battery (plugged in)\n")
		default:
			src := "on battery"
			if pst.ACLine == 1 {
				src = "charging / plugged in"
			}
			fmt.Fprintf(&sb, "🔋 Battery %d%% (%s)", pst.Percent, src)
			if pst.ACLine != 1 && pst.LifeTime != 0xFFFFFFFF {
				fmt.Fprintf(&sb, ", about %dh %dm left", pst.LifeTime/3600, pst.LifeTime%3600/60)
			}
			sb.WriteString("\n")
		}
	}
	fmt.Fprintf(&sb, "🧠 CPU %d%%\n", cpuPercent())
	ms := memStatus{}
	ms.Length = uint32(unsafe.Sizeof(ms))
	if r, _, _ := pMemStatus.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		fmt.Fprintf(&sb, "🧮 RAM %d%% used (%.1f of %.1f GB)\n", ms.Load, float64(ms.TotalPhys-ms.AvailPhys)/1e9, float64(ms.TotalPhys)/1e9)
	}
	var free, total, tf uint64
	drive, _ := syscall.UTF16PtrFromString(`C:\`)
	if r, _, _ := pDiskFree.Call(uintptr(unsafe.Pointer(drive)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&tf))); r != 0 {
		fmt.Fprintf(&sb, "💾 C: %.0f GB free of %.0f GB\n", float64(free)/1e9, float64(total)/1e9)
	}
	up, _, _ := pTick64.Call()
	d := time.Duration(up) * time.Millisecond
	fmt.Fprintf(&sb, "⏱ Up %dd %dh %dm", int(d.Hours())/24, int(d.Hours())%24, int(d.Minutes())%60)
	return sb.String(), nil
}

func (winPlatform) Battery() string {
	var pst powerStatus
	if r, _, _ := pPowerStatus.Call(uintptr(unsafe.Pointer(&pst))); r == 0 || pst.Flag == 128 || pst.Percent == 255 {
		return ""
	}
	src := "on battery"
	if pst.ACLine == 1 {
		src = "plugged in"
	}
	return fmt.Sprintf("%d%% (%s)", pst.Percent, src)
}

func (winPlatform) UptimeSeconds() int64 {
	up, _, _ := pTick64.Call()
	return int64(up / 1000)
}

// promptToken shows a small window asking for the bot token. ok is false if the user cancels.
func promptToken(msg string) (string, bool) {
	out, err := psRun(30*time.Minute, `
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$f = New-Object System.Windows.Forms.Form
$f.Text = 'LumiRemote setup'
$f.ClientSize = New-Object System.Drawing.Size(540, 330)
$f.StartPosition = 'CenterScreen'
$f.FormBorderStyle = 'FixedDialog'
$f.MaximizeBox = $false
$f.MinimizeBox = $false
$f.TopMost = $true
$f.Font = New-Object System.Drawing.Font('Segoe UI', 10)
$h = New-Object System.Windows.Forms.Label
$h.Location = New-Object System.Drawing.Point(20, 15)
$h.Size = New-Object System.Drawing.Size(500, 190)
$h.Text = "Welcome! Create your own free Telegram bot first (1 minute):" + [Environment]::NewLine + [Environment]::NewLine + "1. In Telegram, open @BotFather and send /newbot" + [Environment]::NewLine + "2. Choose a name, then a username that ends with bot" + [Environment]::NewLine + "3. BotFather sends a token like 123456789:AAE... Copy it" + [Environment]::NewLine + [Environment]::NewLine + "Then paste the token here and click OK."
$f.Controls.Add($h)
$e = New-Object System.Windows.Forms.Label
$e.Location = New-Object System.Drawing.Point(20, 205)
$e.Size = New-Object System.Drawing.Size(500, 24)
$e.ForeColor = [System.Drawing.Color]::Firebrick
$e.Text = $env:LR_ARG
$f.Controls.Add($e)
$t = New-Object System.Windows.Forms.TextBox
$t.Location = New-Object System.Drawing.Point(20, 235)
$t.Size = New-Object System.Drawing.Size(500, 26)
$f.Controls.Add($t)
$ok = New-Object System.Windows.Forms.Button
$ok.Text = 'OK'
$ok.Location = New-Object System.Drawing.Point(330, 280)
$ok.Size = New-Object System.Drawing.Size(90, 30)
$ok.DialogResult = [System.Windows.Forms.DialogResult]::OK
$f.AcceptButton = $ok
$f.Controls.Add($ok)
$c = New-Object System.Windows.Forms.Button
$c.Text = 'Cancel'
$c.Location = New-Object System.Drawing.Point(430, 280)
$c.Size = New-Object System.Drawing.Size(90, 30)
$c.DialogResult = [System.Windows.Forms.DialogResult]::Cancel
$f.CancelButton = $c
$f.Controls.Add($c)
Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class LrShowWin { [DllImport("user32.dll")] public static extern bool ShowWindow(System.IntPtr h, int c); }'
$tm = New-Object System.Windows.Forms.Timer
$tm.Interval = 250
$tm.Add_Tick({ try { [void][LrShowWin]::ShowWindow($f.Handle, 5) } catch {}; $tm.Stop() })
$tm.Start()
$f.Add_Shown({ [void][LrShowWin]::ShowWindow($f.Handle, 5); $t.Focus() })
if ($f.ShowDialog() -eq [System.Windows.Forms.DialogResult]::OK) { $t.Text.Trim() }
`, "LR_ARG="+msg)
	out = strings.TrimSpace(out)
	return out, err == nil && out != ""
}
