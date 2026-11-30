package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Config is read from config.ini that sits next to the exe.
type Config struct {
	Token               string
	OwnerID             int64
	CloseTimeoutSeconds int
	NeverClose          []string // process names that are never closed, even during a safe shutdown
}

const configTemplate = `# LumiRemote settings. Normally you never edit this file:
# the program asks for the bot token on first run, and you pair your Telegram
# account by pressing Start in your bot (a code appears on this laptop).

# Bot token from @BotFather (looks like 123456789:AAE...). Keep it private.
bot_token=

# Your Telegram user id. Filled in automatically when you pair. Only this account can control the laptop.
owner_id=

# Safe shutdown: seconds apps get to close politely before the force-close warning (5 to 600).
close_timeout_seconds=30

# Programs whose windows LumiRemote must never close or force-close, even during a safe
# shutdown (comma separated, without .exe). Useful for a backup tool or a remote-access
# program you do not want killed. Example: never_close=AnyDesk,TeamViewer
never_close=
`

var (
	ErrTokenMissing = errors.New("bot_token is empty in config.ini")
	ErrTokenBad     = errors.New("bot_token does not look right (expected something like 123456789:AAE...)")
)

var tokenRe = regexp.MustCompile(`^\d{6,}:[A-Za-z0-9_-]{20,}$`)

func parseConfig(r *bufio.Scanner) (Config, error) {
	c := Config{CloseTimeoutSeconds: 30}
	for r.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(r.Text(), "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "bot_token":
			c.Token = v
		case "owner_id":
			if v != "" {
				id, err := strconv.ParseInt(v, 10, 64)
				if err != nil || id <= 0 {
					return c, errors.New("owner_id must be a number (your Telegram user id)")
				}
				c.OwnerID = id
			}
		case "never_close":
			for _, n := range strings.Split(v, ",") {
				n = strings.ToLower(strings.TrimSpace(strings.TrimSuffix(n, ".exe")))
				if n != "" {
					c.NeverClose = append(c.NeverClose, n)
				}
			}
		case "close_timeout_seconds":
			n, err := strconv.Atoi(v)
			if err != nil || n < 5 || n > 600 {
				return c, errors.New("close_timeout_seconds must be between 5 and 600")
			}
			c.CloseTimeoutSeconds = n
		}
	}
	if c.Token == "" {
		return c, ErrTokenMissing
	}
	if !tokenRe.MatchString(c.Token) {
		return c, ErrTokenBad
	}
	return c, r.Err()
}

func loadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("cannot open %s: %w", path, err)
	}
	defer f.Close()
	return parseConfig(bufio.NewScanner(f))
}

// setKey updates (or adds) key=value in the config file, creating it from the template if needed.
func setKey(path, key, val string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		data = []byte(configTemplate)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	found := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if k, _, ok := strings.Cut(t, "="); ok && strings.EqualFold(strings.TrimSpace(k), key) {
			lines[i] = key + "=" + val
			found = true
			break
		}
	}
	if !found {
		lines = append(lines, key+"="+val)
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}
