package main

import "errors"

// App is a running program that has a visible window.
type App struct {
	PID   int    `json:"Id"`
	Name  string `json:"ProcessName"`
	Title string `json:"MainWindowTitle"`
}

var ErrNoShutdown = errors.New("no shutdown is pending")

// Platform is everything the bot does to the computer. Windows has the real
// implementation; tests use a fake one.
type Platform interface {
	Lock() error
	Sleep() error
	Hibernate() error
	ShutdownNow(restart bool, delaySec int) error
	AbortShutdown() error
	Screenshot() ([]byte, error)
	Volume(dir string, steps int) error // dir: up | down | mute
	Media(key string) error             // playpause | next | prev
	Status() (string, error)
	Battery() string      // e.g. "87% (charging)", empty if unknown or no battery
	UptimeSeconds() int64 // time since Windows started (0 if unknown)
	ListApps() ([]App, error)
	CloseApp(pid int) error // polite close request (like clicking the X)
	KillApp(pid int) error  // force
	OpenApp(name string) error
	Brightness() (int, error)
	SetBrightness(pct int) error
	SetNeverClose(names []string) // process names that must never be closed
}
