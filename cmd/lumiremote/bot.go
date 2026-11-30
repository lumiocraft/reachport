package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Bot struct {
	cfg Config
	tg  *Telegram
	p   Platform
	log *log.Logger

	closeTimeout time.Duration // how long apps get to close politely
	forceGrace   time.Duration // warning time before force-closing leftovers
	poll         time.Duration
	confirmTTL   time.Duration
	retryEvery   time.Duration // wait between attempts when the network is not up yet
	resumeTick   time.Duration
	wall         func() time.Time
	now          func() time.Time

	// Pairing (only while owner_id is not set): a code shown on the laptop screen proves
	// the person pairing is physically at the laptop.
	popup      func(title, text string) // shows a message on the laptop screen
	pairPopup  func(code string)        // branded pairing window; falls back to popup when nil
	onPair     func(id int64)           // saves owner_id and activates the bot
	pairCode   string
	pairExpiry time.Time
	pairTries  int
	pairFails  int

	announcePending bool // owner has not pressed Start in the bot yet, so Telegram refuses to deliver

	mu       sync.Mutex
	cancelOp context.CancelFunc
	wg       sync.WaitGroup
}

func NewBot(cfg Config, tg *Telegram, p Platform, l *log.Logger) *Bot {
	return &Bot{
		cfg: cfg, tg: tg, p: p, log: l,
		closeTimeout: time.Duration(cfg.CloseTimeoutSeconds) * time.Second,
		forceGrace:   10 * time.Second,
		poll:         time.Second,
		confirmTTL:   60 * time.Second,
		retryEvery:   10 * time.Second,
		resumeTick:   10 * time.Second,
		wall:         time.Now,
		now:          time.Now,
	}
}

func (b *Bot) say(ctx context.Context, text string, kb Keyboard) {
	if err := b.tg.Send(ctx, b.cfg.OwnerID, text, kb); err != nil {
		b.log.Printf("send failed: %v", err)
	}
}

// HandleUpdate is the only entry point for outside input. Authorization is decided here.
func (b *Bot) HandleUpdate(ctx context.Context, u Update) {
	if m := u.Message; m != nil {
		if m.From == nil || m.Chat.Type != "private" {
			return
		}
		if b.cfg.OwnerID == 0 {
			b.handlePairing(ctx, m)
			return
		}
		if m.From.ID != b.cfg.OwnerID || m.Chat.ID != b.cfg.OwnerID {
			b.log.Printf("ignored message from unauthorized user id %d", m.From.ID)
			return
		}
		if m.Date > 0 && b.now().Unix()-m.Date > 120 {
			return // stale command that sat in Telegram's queue while the laptop was off or asleep
		}
		if b.takePending() && commandOf(m.Text) == "/start" {
			b.Announce(ctx, "start")
			return
		}
		b.handleText(ctx, m.Text)
		return
	}
	if q := u.CallbackQuery; q != nil {
		if b.cfg.OwnerID == 0 || q.From.ID != b.cfg.OwnerID || q.Message == nil || q.Message.Chat.ID != b.cfg.OwnerID {
			b.log.Printf("ignored button press from unauthorized user id %d", q.From.ID)
			return
		}
		b.takePending()
		b.handleCallback(ctx, q)
	}
}

// takePending reports whether an announcement was waiting for the owner to press Start.
func (b *Bot) takePending() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	p := b.announcePending
	b.announcePending = false
	return p
}

func commandOf(text string) string {
	f := strings.Fields(text)
	if len(f) == 0 || !strings.HasPrefix(f[0], "/") {
		return ""
	}
	c, _, _ := strings.Cut(strings.ToLower(f[0]), "@")
	return c
}

func (b *Bot) handleText(ctx context.Context, text string) {
	cmd := commandOf(text)
	if cmd == "" {
		b.menu(ctx)
		return
	}
	arg := ""
	if f := strings.Fields(text); len(f) > 1 {
		arg = strings.TrimSpace(strings.Join(f[1:], " "))
	}
	switch cmd {
	case "/start", "/menu", "/help":
		b.menu(ctx)
	case "/whoami":
		b.say(ctx, fmt.Sprintf("Your Telegram user id: %d", b.cfg.OwnerID), nil)
	case "/shutdown":
		b.ask(ctx, "shutdown")
	case "/restart":
		b.ask(ctx, "restart")
	case "/sleep":
		b.act(ctx, "sleep", "")
	case "/hibernate":
		b.act(ctx, "hibernate", "")
	case "/lock":
		b.act(ctx, "lock", "")
	case "/cancel":
		b.act(ctx, "cancel", "")
	case "/screenshot", "/shot":
		b.act(ctx, "shot", "")
	case "/status", "/battery":
		b.act(ctx, "status", "")
	case "/apps":
		b.act(ctx, "apps", "")
	case "/volup":
		b.act(ctx, "volup", "")
	case "/voldown":
		b.act(ctx, "voldown", "")
	case "/mute":
		b.act(ctx, "mute", "")
	case "/play", "/pause":
		b.act(ctx, "play", "")
	case "/next":
		b.act(ctx, "next", "")
	case "/prev":
		b.act(ctx, "prev", "")
	case "/brightness":
		b.act(ctx, "bright", arg)
	case "/open":
		if arg == "" {
			b.say(ctx, "Usage: /open notepad  (or chrome, calc, explorer, a program name)", nil)
		} else {
			b.act(ctx, "open", arg)
		}
	case "/close":
		if arg == "" {
			b.say(ctx, "Usage: /close chrome", nil)
		} else {
			b.act(ctx, "closename", arg)
		}
	case "/kill":
		if arg == "" {
			b.say(ctx, "Usage: /kill chrome  (force close, unsaved work is lost)", nil)
		} else {
			b.act(ctx, "killname", arg)
		}
	default:
		b.menu(ctx)
	}
}

func menuKeyboard() Keyboard {
	return Keyboard{
		{{"⏻ Shutdown", "ask:shutdown"}, {"🔄 Restart", "ask:restart"}},
		{{"😴 Sleep", "a:sleep"}, {"🌙 Hibernate", "a:hibernate"}, {"🔒 Lock", "a:lock"}},
		{{"🛑 Cancel shutdown", "a:cancel"}},
		{{"📸 Screenshot", "a:shot"}, {"🔋 Status", "a:status"}},
		{{"🔉 Vol -", "a:voldown"}, {"🔇 Mute", "a:mute"}, {"🔊 Vol +", "a:volup"}},
		{{"🔅 Bright -", "a:brdown"}, {"🔆 Bright +", "a:brup"}},
		{{"⏮", "a:prev"}, {"⏯ Play/Pause", "a:play"}, {"⏭", "a:next"}},
		{{"🪟 Running apps", "a:apps"}, {"🚀 Open app", "a:openmenu"}},
	}
}

func (b *Bot) menu(ctx context.Context) {
	b.say(ctx, "💻 Laptop control", menuKeyboard())
}

// Announce tells the owner the laptop is on, with the menu attached. kind is "start"
// (program started: boot or sign-in) or "resume" (woke from sleep). It retries for a
// couple of minutes because Wi-Fi is often not up yet right after boot or wake.
func (b *Bot) Announce(ctx context.Context, kind string) {
	var sb strings.Builder
	switch kind {
	case "resume":
		sb.WriteString("💻 Laptop is on now (woke up from sleep)\n")
	default:
		sb.WriteString("💻 Laptop is on now\n")
	}
	fmt.Fprintf(&sb, "🕒 %s\n", b.wall().Format("Mon 02 Jan, 15:04"))
	if bat := b.p.Battery(); bat != "" {
		fmt.Fprintf(&sb, "🔋 %s\n", bat)
	}
	if kind != "resume" {
		if up := b.p.UptimeSeconds(); up > 0 && up < 15*60 {
			sb.WriteString("⚡ Windows just started (booted a moment ago)\n")
		} else if up > 0 {
			sb.WriteString("👤 LumiRemote started: you signed in or it was launched while Windows was already running\n")
		}
	}
	sb.WriteString("\nTap a button:")
	for i := 0; i < 15; i++ {
		err := b.tg.Send(ctx, b.cfg.OwnerID, sb.String(), menuKeyboard())
		if err == nil {
			b.tg.SetCommands(ctx) // may have failed earlier if the network was not up yet
			return
		}
		b.log.Printf("announce attempt %d failed: %v", i+1, err)
		if strings.Contains(err.Error(), "Forbidden") || strings.Contains(err.Error(), "chat not found") {
			// The owner never pressed Start in the bot: Telegram does not let a bot write first.
			b.mu.Lock()
			b.announcePending = true
			b.mu.Unlock()
			if b.popup != nil {
				b.popup("LumiRemote", "LumiRemote is running, but Telegram will not let your bot message you yet.\n\nOpen your bot in Telegram and press Start. It will then message you right away.")
			}
			return
		}
		if !sleepCtx(ctx, b.retryEvery) {
			return
		}
	}
}

// WatchResume notices the laptop waking from sleep: the loop's wall-clock jumps far past
// its own tick while the machine was suspended.
func (b *Bot) WatchResume(ctx context.Context) {
	last := b.wall()
	t := time.NewTicker(b.resumeTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := b.wall()
		gap := now.Sub(last)
		last = now
		if gap > 5*b.resumeTick+30*time.Second {
			b.log.Printf("resume from sleep detected (gap %s)", gap.Round(time.Second))
			b.Announce(ctx, "resume")
		}
	}
}

func (b *Bot) ask(ctx context.Context, what string) {
	verb := map[string]string{"shutdown": "Shut down", "restart": "Restart"}[what]
	ts := b.now().Unix()
	kb := Keyboard{{
		{"✅ Yes, " + strings.ToLower(verb) + " safely", fmt.Sprintf("yes:%s:%d", what, ts)},
		{"❌ No", "no"},
	}}
	b.say(ctx, fmt.Sprintf("%s the laptop?\n\nI will ask every open app to close first (%ds). Apps that still refuse (for example waiting on a \"Save changes?\" box) are force-closed after a short warning, so unsaved work in them can be lost. Press 🛑 Cancel any time before it finishes.", verb, int(b.closeTimeout.Seconds())), kb)
}

func (b *Bot) handleCallback(ctx context.Context, q *CallbackQuery) {
	b.tg.Answer(ctx, q.ID, "")
	parts := strings.Split(q.Data, ":")
	switch parts[0] {
	case "menu":
		b.menu(ctx)
	case "ask":
		if len(parts) == 2 && (parts[1] == "shutdown" || parts[1] == "restart") {
			b.ask(ctx, parts[1])
		}
	case "no":
		b.tg.ClearButtons(ctx, q.Message.Chat.ID, q.Message.MessageID)
		b.say(ctx, "Okay, nothing done.", nil)
	case "yes":
		b.tg.ClearButtons(ctx, q.Message.Chat.ID, q.Message.MessageID)
		if len(parts) != 3 || (parts[1] != "shutdown" && parts[1] != "restart") {
			return
		}
		ts, err := strconv.ParseInt(parts[2], 10, 64)
		if err != nil || b.now().Sub(time.Unix(ts, 0)) > b.confirmTTL || b.now().Before(time.Unix(ts-5, 0)) {
			b.say(ctx, "That confirmation expired. Ask again.", nil)
			return
		}
		b.startSafePower(parts[1] == "restart")
	case "a":
		if len(parts) == 2 {
			b.act(ctx, parts[1], "")
		}
	case "x": // close app from the list: x:<pid>:<name>
		if len(parts) >= 3 {
			pid, _ := strconv.Atoi(parts[1])
			b.closePID(ctx, pid, strings.Join(parts[2:], ":"))
		}
	case "o": // open preset
		if len(parts) >= 2 {
			b.act(ctx, "open", strings.Join(parts[1:], ":"))
		}
	}
}

var openPresets = [][2]string{
	{"🌐 Chrome", "chrome"}, {"🧭 Edge", "msedge"}, {"📝 Notepad", "notepad"},
	{"🧮 Calculator", "calc"}, {"📁 Explorer", "explorer"}, {"⚙ Settings", "settings"},
	{"📊 Task Manager", "taskmgr"}, {"🎵 Spotify", "spotify"},
}

func (b *Bot) act(ctx context.Context, act, arg string) {
	fail := func(what string, err error) {
		b.log.Printf("%s failed: %v", what, err)
		b.say(ctx, fmt.Sprintf("⚠ %s failed: %v", what, err), nil)
	}
	b.log.Printf("action: %s", act)
	switch act {
	case "lock":
		if err := b.p.Lock(); err != nil {
			fail("Lock", err)
			return
		}
		b.say(ctx, "🔒 Locked.", nil)
	case "sleep":
		b.say(ctx, "😴 Going to sleep. I can't hear you until it wakes up.", nil)
		if err := b.p.Sleep(); err != nil {
			fail("Sleep", err)
		}
	case "hibernate":
		b.say(ctx, "🌙 Hibernating. I can't hear you until it is turned on again.", nil)
		if err := b.p.Hibernate(); err != nil {
			fail("Hibernate", err)
		}
	case "cancel":
		b.cancelPending(ctx)
	case "shot":
		img, err := b.p.Screenshot()
		if err != nil {
			fail("Screenshot", err)
			return
		}
		if err := b.tg.SendImage(ctx, b.cfg.OwnerID, "screenshot.jpg", img, "📸 "+b.now().Format("15:04:05")); err != nil {
			fail("Sending screenshot", err)
		}
	case "status":
		s, err := b.p.Status()
		if err != nil {
			fail("Status", err)
			return
		}
		b.say(ctx, s, nil)
	case "volup", "voldown", "mute":
		dir := strings.TrimPrefix(act, "vol")
		steps := 5
		if err := b.p.Volume(dir, steps); err != nil {
			fail("Volume", err)
			return
		}
		b.say(ctx, map[string]string{"up": "🔊 Volume up", "down": "🔉 Volume down", "mute": "🔇 Mute toggled"}[dir], nil)
	case "play", "next", "prev":
		key := map[string]string{"play": "playpause", "next": "next", "prev": "prev"}[act]
		if err := b.p.Media(key); err != nil {
			fail("Media key", err)
			return
		}
		b.say(ctx, map[string]string{"play": "⏯ Play/Pause sent", "next": "⏭ Next track", "prev": "⏮ Previous track"}[act], nil)
	case "brup", "brdown", "bright":
		cur, err := b.p.Brightness()
		if err != nil {
			fail("Brightness (laptop screen only)", err)
			return
		}
		target := cur
		switch {
		case act == "brup":
			target = cur + 10
		case act == "brdown":
			target = cur - 10
		default:
			n, err := strconv.Atoi(strings.TrimSuffix(arg, "%"))
			if err != nil {
				b.say(ctx, fmt.Sprintf("Brightness is %d%%. Use /brightness 0-100 or the buttons.", cur), nil)
				return
			}
			target = n
		}
		target = max(0, min(100, target))
		if err := b.p.SetBrightness(target); err != nil {
			fail("Brightness", err)
			return
		}
		b.say(ctx, fmt.Sprintf("🔆 Brightness %d%%", target), nil)
	case "apps":
		b.listApps(ctx)
	case "openmenu":
		var kb Keyboard
		var row []Button
		for _, p := range openPresets {
			row = append(row, Button{p[0], "o:" + p[1]})
			if len(row) == 2 {
				kb = append(kb, row)
				row = nil
			}
		}
		if len(row) > 0 {
			kb = append(kb, row)
		}
		b.say(ctx, "🚀 Open which app? Or type /open <program name>", kb)
	case "open":
		name := arg
		if name == "settings" {
			name = "ms-settings:"
		}
		if err := b.p.OpenApp(name); err != nil {
			fail("Open "+arg, err)
			return
		}
		b.say(ctx, "🚀 Opened "+arg, nil)
	case "closename", "killname":
		b.byName(ctx, act == "killname", arg)
	}
}

func shortName(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func (b *Bot) listApps(ctx context.Context) {
	apps, err := b.p.ListApps()
	if err != nil {
		b.say(ctx, "⚠ Could not list apps: "+err.Error(), nil)
		return
	}
	if len(apps) == 0 {
		b.say(ctx, "No open app windows.", nil)
		return
	}
	var sb strings.Builder
	sb.WriteString("🪟 Open apps (tap ✖ to close one politely):\n")
	var kb Keyboard
	var row []Button
	for i, a := range apps {
		if i >= 16 {
			sb.WriteString("…and more\n")
			break
		}
		fmt.Fprintf(&sb, "• %s — %s\n", a.Name, shortName(a.Title, 40))
		row = append(row, Button{"✖ " + shortName(a.Name, 14), fmt.Sprintf("x:%d:%s", a.PID, shortName(a.Name, 30))})
		if len(row) == 2 {
			kb = append(kb, row)
			row = nil
		}
	}
	if len(row) > 0 {
		kb = append(kb, row)
	}
	b.say(ctx, sb.String(), kb)
}

func (b *Bot) closePID(ctx context.Context, pid int, name string) {
	apps, err := b.p.ListApps()
	if err != nil {
		b.say(ctx, "⚠ "+err.Error(), nil)
		return
	}
	for _, a := range apps {
		if a.PID == pid && strings.HasPrefix(a.Name, strings.TrimSuffix(name, "…")) {
			if err := b.p.CloseApp(pid); err != nil {
				b.say(ctx, "⚠ Close failed: "+err.Error(), nil)
				return
			}
			b.say(ctx, "✖ Asked "+a.Name+" to close. If it is still there it may be waiting on a Save box.", nil)
			return
		}
	}
	b.say(ctx, "That app is already gone.", nil)
}

func (b *Bot) byName(ctx context.Context, force bool, name string) {
	apps, err := b.p.ListApps()
	if err != nil {
		b.say(ctx, "⚠ "+err.Error(), nil)
		return
	}
	n := 0
	for _, a := range apps {
		if strings.Contains(strings.ToLower(a.Name), strings.ToLower(name)) {
			if force {
				_ = b.p.KillApp(a.PID)
			} else {
				_ = b.p.CloseApp(a.PID)
			}
			n++
		}
	}
	switch {
	case n == 0:
		b.say(ctx, "No open window found for \""+name+"\". See /apps.", nil)
	case force:
		b.say(ctx, fmt.Sprintf("☠ Force-closed %d process(es) matching %q.", n, name), nil)
	default:
		b.say(ctx, fmt.Sprintf("✖ Asked %d app(s) matching %q to close.", n, name), nil)
	}
}

// ---- safe shutdown / restart ----

func (b *Bot) startSafePower(restart bool) {
	b.mu.Lock()
	if b.cancelOp != nil {
		b.mu.Unlock()
		b.say(context.Background(), "A shutdown is already in progress. Press 🛑 Cancel to stop it.", nil)
		return
	}
	opCtx, cancel := context.WithCancel(context.Background())
	b.cancelOp = cancel
	b.mu.Unlock()
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer func() {
			b.mu.Lock()
			b.cancelOp = nil
			b.mu.Unlock()
			cancel()
		}()
		b.safePower(opCtx, restart)
	}()
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func names(apps []App) string {
	seen := map[string]bool{}
	var out []string
	for _, a := range apps {
		if !seen[a.Name] {
			seen[a.Name] = true
			out = append(out, a.Name)
		}
	}
	return strings.Join(out, ", ")
}

func (b *Bot) safePower(ctx context.Context, restart bool) {
	word := "shutdown"
	if restart {
		word = "restart"
	}
	cancelKB := Keyboard{{{"🛑 Cancel", "a:cancel"}}}
	bg := context.Background()
	b.log.Printf("safe %s started", word)
	apps, err := b.p.ListApps()
	if err != nil {
		b.log.Printf("list apps failed: %v", err)
	}
	if len(apps) > 0 {
		b.say(bg, fmt.Sprintf("Closing %d app(s) before %s: %s", len(apps), word, names(apps)), cancelKB)
		for _, a := range apps {
			_ = b.p.CloseApp(a.PID)
		}
		deadline := b.now().Add(b.closeTimeout)
		for {
			if !sleepCtx(ctx, b.poll) {
				return
			}
			apps, _ = b.p.ListApps()
			if len(apps) == 0 || b.now().After(deadline) {
				break
			}
		}
		if len(apps) > 0 {
			b.say(bg, fmt.Sprintf("⚠ Still open: %s\nProbably waiting on \"Save changes?\". Force-closing in %ds, unsaved work in these will be lost.", names(apps), int(b.forceGrace.Seconds())), cancelKB)
			if !sleepCtx(ctx, b.forceGrace) {
				return
			}
			apps, _ = b.p.ListApps()
			for _, a := range apps {
				_ = b.p.KillApp(a.PID)
			}
		}
	}
	if ctx.Err() != nil {
		return
	}
	b.say(bg, "👋 Doing the "+word+" now.", nil)
	if err := b.p.ShutdownNow(restart, 5); err != nil {
		b.say(bg, "⚠ The "+word+" command failed: "+err.Error(), nil)
	}
}

func (b *Bot) cancelPending(ctx context.Context) {
	b.mu.Lock()
	c := b.cancelOp
	b.cancelOp = nil
	b.mu.Unlock()
	stopped := false
	if c != nil {
		c()
		stopped = true
	}
	err := b.p.AbortShutdown()
	switch {
	case err == nil:
		stopped = true
	case err != ErrNoShutdown:
		b.log.Printf("abort failed: %v", err)
	}
	if stopped {
		b.say(ctx, "🛑 Cancelled. Nothing will shut down.\n(Apps that were already closed stay closed.)", nil)
	} else {
		b.say(ctx, "Nothing pending to cancel.", nil)
	}
}

const maxPairFails = 15

func (b *Bot) newCode() string {
	var n [4]byte
	_, _ = rand.Read(n[:])
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(n[:])%1000000)
}

// handlePairing is the only thing the bot does until an owner is paired. It never touches the computer.
func (b *Bot) handlePairing(ctx context.Context, m *Message) {
	reply := func(s string) { _ = b.tg.Send(ctx, m.Chat.ID, s, nil) }
	text := strings.TrimSpace(m.Text)
	switch {
	case commandOf(text) == "/whoami":
		reply(fmt.Sprintf("Your Telegram user id is: %d\n\nSend /start to pair this bot with your account.", m.From.ID))
	case commandOf(text) == "/start":
		if b.pairFails >= maxPairFails {
			reply("Pairing is locked after too many wrong codes. Restart LumiRemote on the laptop to try again.")
			return
		}
		if b.pairCode == "" || b.now().After(b.pairExpiry) || b.pairTries >= 5 {
			b.pairCode, b.pairTries = b.newCode(), 0
			b.pairExpiry = b.now().Add(10 * time.Minute)
		}
		if b.pairPopup != nil {
			b.pairPopup(b.pairCode)
		} else if b.popup != nil {
			b.popup("LumiRemote pairing", "Pairing code: "+b.pairCode+"\n\nType this code in your bot in Telegram. It works for 10 minutes.\nIf you did not ask for this, ignore it.")
		}
		reply("🔐 To pair, type the 6-digit code shown on your laptop screen.")
	case b.pairCode != "" && len(text) == 6 && strings.Trim(text, "0123456789") == "":
		if b.pairFails >= maxPairFails {
			return
		}
		if b.now().After(b.pairExpiry) {
			b.pairCode = ""
			reply("That code expired. Send /start for a new one.")
			return
		}
		b.pairTries++
		if subtle.ConstantTimeCompare([]byte(text), []byte(b.pairCode)) == 1 {
			b.pairCode = ""
			b.log.Printf("paired with user id %d", m.From.ID)
			if b.onPair != nil {
				b.onPair(m.From.ID)
			}
			return
		}
		b.pairFails++
		if b.pairTries >= 5 {
			b.pairCode = ""
			reply("Wrong code. Send /start for a new one.")
		} else {
			reply("Wrong code, try again.")
		}
	}
}
