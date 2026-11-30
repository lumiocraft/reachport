package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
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
			_ = removeAutostart()
			notify("LumiRemote", "LumiRemote will no longer start with Windows.")
			return
		case "version", "--version":
			fmt.Println("LumiRemote", version)
			return
		}
	}

	if !singleInstance() {
		return // already running
	}

	cfg, ok := loadOrAsk(cfgPath)
	if !ok {
		return
	}

	logPath := filepath.Join(dir, "lumiremote.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() > 1<<20 {
		_ = os.Remove(logPath)
	}
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		lf = os.Stderr
	}
	logger := log.New(lf, "", log.LstdFlags)

	tg := NewTelegram(os.Getenv("LUMIREMOTE_API"), cfg.Token)
	bot := NewBot(cfg, tg, newPlatform(), logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	bot.popup = func(title, text string) { go notify(title, text) }
	bot.onPair = func(id int64) {
		if err := setKey(cfgPath, "owner_id", fmt.Sprint(id)); err != nil {
			logger.Printf("could not save owner_id: %v", err)
			bot.say(ctx, "⚠ Paired, but I could not save it to config.ini: "+err.Error(), nil)
			return
		}
		bot.cfg.OwnerID = id
		go bot.Announce(ctx, "start")
		go bot.WatchResume(ctx)
	}

	tg.SetCommands(ctx)
	if cfg.OwnerID == 0 {
		logger.Printf("started %s, waiting to be paired", version)
		go notify("LumiRemote", "LumiRemote is running.\n\nNow open your bot in Telegram and press Start. A pairing code will appear on this screen.")
	} else {
		logger.Printf("started %s", version)
		go bot.Announce(ctx, "start")
		go bot.WatchResume(ctx)
	}
	run(ctx, bot, logger)
}

// loadOrAsk reads config.ini; if the token is missing or wrong it asks for it in a small window.
func loadOrAsk(cfgPath string) (Config, bool) {
	msg := ""
	for {
		cfg, err := loadConfig(cfgPath)
		if err == nil {
			return cfg, true
		}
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
