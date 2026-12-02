package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var version = "dev"

func main() {
	exe, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	dir := filepath.Dir(exe)
	cfgPath := filepath.Join(dir, "config.ini")
	logger := openLog(dir)
	defer func() {
		if r := recover(); r != nil {
			logger.Printf("crashed: %v", r)
			os.Exit(1)
		}
	}()
	logger.Printf("LumiRemote %s starting (args %v, folder %s)", version, os.Args[1:], dir)

	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install":
			if err := installAutostart(exe); err != nil {
				notify("LumiRemote", "Could not turn on start with Windows: "+err.Error())
				os.Exit(1)
			}
			startDetached(exe)
			return
		case "uninstall":
			uninstallWindow()
			return
		case "settings":
			settingsWindow(cfgPath)
			return
		case "version", "--version":
			fmt.Println("LumiRemote", version)
			return
		}
	}

	quiet := len(os.Args) > 1 && os.Args[1] == "--autostart" // started by Windows at sign-in: no popups
	if len(os.Args) > 1 && os.Args[1] == "--after-setup" {
		// started by the Set up window: wait for it to exit and release the single-instance lock
		waitSetupExit()
		logger.Printf("continuing after setup")
	}
	if !singleInstance() {
		logger.Printf("another LumiRemote is already running, exiting")
		if len(os.Args) == 1 {
			switch appMenu() {
			case "about":
				aboutWindow()
			case "settings":
				settingsWindow(cfgPath)
			case "uninstall":
				uninstallWindow()
			}
		} else if !quiet {
			notify("LumiRemote", "LumiRemote is already running in the background.\n\nOpen your bot in Telegram and send /menu.")
		}
		return
	}

	if len(os.Args) == 1 && !autostartInstalled(exe) {
		switch welcomeChoice() {
		case "install":
			log.Printf("running setup")
			runSetup(exe) // the new copy continues with the token window
			return
		case "quit":
			return
		}
	}

	cfg, ok := loadOrAsk(cfgPath, logger)
	if !ok {
		logger.Printf("setup was not completed, exiting")
		return
	}

	tg := NewTelegram(os.Getenv("LUMIREMOTE_API"), cfg.Token)
	pl := newPlatform()
	pl.SetNeverClose(cfg.NeverClose)
	bot := NewBot(cfg, tg, pl, logger)
	if v, err := strconv.Atoi(os.Getenv("LUMIREMOTE_FORCE_GRACE")); err == nil && v > 0 { // test hook
		bot.forceGrace = time.Duration(v) * time.Second
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	bot.popup = func(title, text string) { go notify(title, text) }
	bot.pairPopup = showPairing
	bot.onPair = func(id int64) {
		pairingDone()
		if err := setKey(cfgPath, "owner_id", fmt.Sprint(id)); err != nil {
			logger.Printf("could not save owner_id: %v", err)
			bot.say(ctx, "⚠ Paired, but I could not save it to config.ini: "+err.Error(), nil)
			return
		}
		bot.cfg.OwnerID = id
		go bot.Announce(ctx, "start")
		go bot.WatchResume(ctx)
	}

	status := ""
	if name, err := tg.GetMe(ctx); err != nil {
		logger.Printf("Telegram check failed: %v", err)
		if strings.Contains(err.Error(), "Unauthorized") {
			notify("LumiRemote", "Telegram rejected the bot token in config.ini (wrong or revoked).\n\nGet a fresh token from @BotFather, put it after bot_token= in config.ini, and double-click LumiRemote.exe again.")
			return
		}
		status = "Could not reach Telegram yet (is the internet on?). It keeps trying in the background."
	} else {
		logger.Printf("connected to Telegram as @%s", name)
		status = "Connected to your bot @" + name + "."
	}
	tg.SetCommands(ctx)
	if cfg.OwnerID == 0 {
		logger.Printf("started %s, waiting to be paired", version)
		if !quiet {
			go notify("LumiRemote", "LumiRemote is running in the background.\n"+status+"\n\nNow open your bot in Telegram and press Start. A pairing code will appear on this screen.")
		}
	} else {
		logger.Printf("started %s", version)
		if !quiet {
			go notify("LumiRemote", "LumiRemote is running in the background.\n"+status+"\n\nYou should get \"Laptop is on now\" in Telegram within a minute. If not, open your bot and press Start.")
		}
		go bot.Announce(ctx, "start")
		go bot.WatchResume(ctx)
	}
	run(ctx, bot, logger)
}

// loadOrAsk reads config.ini; if the token is missing or wrong it asks for it in a small window.
func loadOrAsk(cfgPath string, logger *log.Logger) (Config, bool) {
	msg := ""
	for {
		cfg, err := loadConfig(cfgPath)
		if err == nil {
			return cfg, true
		}
		logger.Printf("config problem: %v", err)
		if err != ErrTokenMissing && err != ErrTokenBad && !os.IsNotExist(unwrap(err)) {
			notify("LumiRemote", "There is a problem in config.ini: "+err.Error()+"\n\nFile: "+cfgPath)
			openInEditor(cfgPath)
			return Config{}, false
		}
		if err == ErrTokenBad {
			msg = "That does not look like a bot token. It looks like 123456789:AAE... Please copy it again from BotFather."
		}
		tok, ok := promptToken(msg)
		if !ok {
			return Config{}, false
		}
		if !tokenRe.MatchString(tok) {
			msg = "That does not look like a bot token. It looks like 123456789:AAE... Please copy it again from BotFather."
			continue
		}
		if err := setKey(cfgPath, "bot_token", tok); err != nil {
			notify("LumiRemote", "Could not save config.ini: "+err.Error())
			return Config{}, false
		}
		msg = ""
	}
}

func unwrap(err error) error {
	if u, ok := err.(interface{ Unwrap() error }); ok {
		return u.Unwrap()
	}
	return err
}

// run long-polls Telegram (outbound HTTPS only, no open port).
func run(ctx context.Context, bot *Bot, logger *log.Logger) {
	var offset int64
	backoff := 2 * time.Second
	for ctx.Err() == nil {
		ups, err := bot.tg.GetUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Printf("poll error: %v (retry in %s)", err, backoff)
			sleepCtx(ctx, backoff)
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}
		backoff = 2 * time.Second
		for _, u := range ups {
			offset = u.UpdateID + 1
			bot.HandleUpdate(ctx, u)
		}
	}
}

// openLog opens lumiremote.log next to the program (or in the temp folder if that is not writable).
func openLog(dir string) *log.Logger {
	for _, d := range []string{dir, os.TempDir()} {
		p := filepath.Join(d, "lumiremote.log")
		if st, err := os.Stat(p); err == nil && st.Size() > 1<<20 {
			_ = os.Remove(p)
		}
		if f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			return log.New(f, "", log.LstdFlags)
		}
	}
	return log.New(os.Stderr, "", log.LstdFlags)
}
