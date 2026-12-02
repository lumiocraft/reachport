//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

// Non-Windows build exists only so the logic can be developed and tested anywhere.

var errUnsupported = errors.New("LumiRemote controls Windows only")

type stub struct{}

func newPlatform() Platform                     { return stub{} }
func (stub) SetNeverClose([]string)             {}
func singleInstance() bool                      { return true }
func notify(title, text string)                 { fmt.Fprintln(os.Stderr, title+": "+text) }
func showPairing(code string)                   {}
func pairingDone()                              {}
func welcomeChoice() string                     { return "once" }
func settingsWindow(string)                     {}
func uninstallWindow()                          {}
func autostartInstalled(string) bool            { return false }
func openInEditor(path string)                  {}
func installAutostart(exe string) error         { return errUnsupported }
func removeAutostart() error                    { return errUnsupported }
func (stub) Lock() error                        { return errUnsupported }
func (stub) Sleep() error                       { return errUnsupported }
func (stub) Hibernate() error                   { return errUnsupported }
func (stub) ShutdownNow(bool, int) error        { return errUnsupported }
func (stub) AbortShutdown() error               { return errUnsupported }
func (stub) Screenshot() ([]byte, error)        { return nil, errUnsupported }
func (stub) Volume(string, int) error           { return errUnsupported }
func (stub) Media(string) error                 { return errUnsupported }
func (stub) Status() (string, error)            { return "", errUnsupported }
func (stub) ListApps() ([]App, error)           { return nil, errUnsupported }
func (stub) CloseApp(int) error                 { return errUnsupported }
func (stub) KillApp(int) error                  { return errUnsupported }
func (stub) OpenApp(string) error               { return errUnsupported }
func (stub) Brightness() (int, error)           { return 0, errUnsupported }
func (stub) SetBrightness(int) error            { return errUnsupported }
func startDetached(exe string)                  {}
func startDetachedArgs(exe string, a ...string) {}
func waitSetupExit()                            {}
func appMenu() string                           { return "" }
func aboutWindow()                              {}
func runSetup(exe string) bool                  { return false }
func (stub) Battery() string                    { return "" }
func (stub) UptimeSeconds() int64               { return 0 }
func promptToken(msg string) (string, bool)     { return "", false }
