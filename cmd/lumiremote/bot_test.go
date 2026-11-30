package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	owner = int64(111)
	token = "123456789:AAEsecretsecretsecretsecret12345"
)

// ---- fake Telegram server ----
type fakeTG struct {
	mu    sync.Mutex
	calls []string // "method|body"
	srv   *httptest.Server
}

func newFakeTG() *fakeTG {
	f := &fakeTG{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		f.mu.Lock()
		f.calls = append(f.calls, method+"|"+string(body))
		f.mu.Unlock()
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	return f
}
func (f *fakeTG) sent() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, "sendMessage|") {
			var m struct {
				ChatID int64  `json:"chat_id"`
				Text   string `json:"text"`
			}
			json.Unmarshal([]byte(strings.TrimPrefix(c, "sendMessage|")), &m)
			out = append(out, fmt.Sprintf("%d:%s", m.ChatID, m.Text))
		}
	}
	return out
}
func (f *fakeTG) lastKeyboardData() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if strings.HasPrefix(f.calls[i], "sendMessage|") {
			var m struct {
				RM struct {
					K [][]Button `json:"inline_keyboard"`
				} `json:"reply_markup"`
			}
			json.Unmarshal([]byte(strings.TrimPrefix(f.calls[i], "sendMessage|")), &m)
			var d []string
			for _, r := range m.RM.K {
				for _, b := range r {
					d = append(d, b.Data)
				}
			}
			return d
		}
	}
	return nil
}

// ---- fake computer ----
type fakePlat struct {
	mu       sync.Mutex
	events   []string
	apps     []App
	stubborn map[int]bool // apps that ignore the polite close
	uptime   int64
}

func (p *fakePlat) ev(s string)            { p.mu.Lock(); p.events = append(p.events, s); p.mu.Unlock() }
func (p *fakePlat) log() string            { p.mu.Lock(); defer p.mu.Unlock(); return strings.Join(p.events, ",") }
func (p *fakePlat) SetNeverClose([]string) {}
func (p *fakePlat) Lock() error            { p.ev("lock"); return nil }
func (p *fakePlat) Sleep() error           { p.ev("sleep"); return nil }
func (p *fakePlat) Hibernate() error       { p.ev("hibernate"); return nil }
func (p *fakePlat) ShutdownNow(r bool, d int) error {
	p.ev(fmt.Sprintf("shutdown(restart=%v)", r))
	return nil
}
func (p *fakePlat) AbortShutdown() error         { p.ev("abort"); return ErrNoShutdown }
func (p *fakePlat) Screenshot() ([]byte, error)  { p.ev("shot"); return []byte("jpg"), nil }
func (p *fakePlat) Volume(d string, n int) error { p.ev("vol-" + d); return nil }
func (p *fakePlat) Media(k string) error         { p.ev("media-" + k); return nil }
func (p *fakePlat) Status() (string, error)      { return "status ok", nil }
func (p *fakePlat) Battery() string              { return "80% (on battery)" }
func (p *fakePlat) UptimeSeconds() int64         { return p.uptime }
func (p *fakePlat) ListApps() ([]App, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]App(nil), p.apps...), nil
}
func (p *fakePlat) CloseApp(pid int) error {
	p.ev(fmt.Sprintf("close%d", pid))
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stubborn[pid] {
		return nil
	}
	p.remove(pid)
	return nil
}
func (p *fakePlat) KillApp(pid int) error {
	p.ev(fmt.Sprintf("kill%d", pid))
	p.mu.Lock()
	defer p.mu.Unlock()
	p.remove(pid)
	return nil
}
func (p *fakePlat) remove(pid int) {
	var keep []App
	for _, a := range p.apps {
		if a.PID != pid {
			keep = append(keep, a)
		}
	}
	p.apps = keep
}
func (p *fakePlat) OpenApp(n string) error    { p.ev("open-" + n); return nil }
func (p *fakePlat) Brightness() (int, error)  { return 50, nil }
func (p *fakePlat) SetBrightness(n int) error { p.ev(fmt.Sprintf("bright%d", n)); return nil }

func setup(t *testing.T, ownerID int64) (*Bot, *fakeTG, *fakePlat, *strings.Builder) {
	f := newFakeTG()
	t.Cleanup(f.srv.Close)
	p := &fakePlat{stubborn: map[int]bool{}}
	var lb strings.Builder
	b := NewBot(Config{Token: token, OwnerID: ownerID, CloseTimeoutSeconds: 30}, NewTelegram(f.srv.URL, token), p, log.New(&lb, "", 0))
	b.closeTimeout = 150 * time.Millisecond
	b.forceGrace = 50 * time.Millisecond
	b.poll = 10 * time.Millisecond
	return b, f, p, &lb
}

func msg(from int64, text string) Update {
	return Update{Message: &Message{From: &User{ID: from}, Chat: Chat{ID: from, Type: "private"}, Date: time.Now().Unix(), Text: text}}
}
func press(from int64, data string) Update {
	return Update{CallbackQuery: &CallbackQuery{ID: "q", From: User{ID: from}, Data: data, Message: &Message{MessageID: 1, Chat: Chat{ID: from, Type: "private"}}}}
}

func TestStrangerIsIgnoredCompletely(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	for _, txt := range []string{"/shutdown", "/lock", "/whoami", "/screenshot", "hi"} {
		b.HandleUpdate(context.Background(), msg(999, txt))
	}
	b.HandleUpdate(context.Background(), press(999, "a:lock"))
	b.HandleUpdate(context.Background(), press(999, fmt.Sprintf("yes:shutdown:%d", time.Now().Unix())))
	b.wg.Wait()
	if len(f.calls) != 0 || p.log() != "" {
		t.Fatalf("stranger caused activity: calls=%v events=%s", f.calls, p.log())
	}
}

func TestStrangerInGroupWithOwnerIdIgnored(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	u := msg(owner, "/lock")
	u.Message.Chat = Chat{ID: -5, Type: "group"}
	b.HandleUpdate(context.Background(), u)
	if len(f.calls) != 0 || p.log() != "" {
		t.Fatal("group message was handled")
	}
}

func TestUnpairedBotNeverTouchesComputer(t *testing.T) {
	b, f, p, _ := setup(t, 0)
	for _, txt := range []string{"/shutdown", "/lock", "/screenshot", "/menu", "hello", "123456"} {
		b.HandleUpdate(context.Background(), msg(4242, txt))
	}
	b.HandleUpdate(context.Background(), press(4242, "a:lock"))
	if p.log() != "" || len(f.calls) != 0 {
		t.Fatalf("unpaired bot reacted: %v %s", f.calls, p.log())
	}
	b.HandleUpdate(context.Background(), msg(4242, "/whoami"))
	if s := f.sent(); len(s) != 1 || !strings.HasPrefix(s[0], "4242:") || !strings.Contains(s[0], "4242") {
		t.Fatalf("bad whoami reply: %v", s)
	}
}

func pairSetup(t *testing.T) (*Bot, *fakeTG, *[]string, *[]int64) {
	b, f, _, _ := setup(t, 0)
	var popups []string
	var paired []int64
	b.popup = func(title, text string) { popups = append(popups, text) }
	b.onPair = func(id int64) { paired = append(paired, id) }
	return b, f, &popups, &paired
}

func codeFrom(popups []string) string {
	s := popups[len(popups)-1]
	i := strings.Index(s, "Pairing code: ")
	return s[i+len("Pairing code: ") : i+len("Pairing code: ")+6]
}

func TestPairingWithCodeShownOnLaptop(t *testing.T) {
	b, f, popups, paired := pairSetup(t)
	ctx := context.Background()
	b.HandleUpdate(ctx, msg(4242, "/start"))
	if len(*popups) != 1 {
		t.Fatal("no code shown on the laptop")
	}
	for _, s := range f.sent() {
		if strings.Contains(s, codeFrom(*popups)) {
			t.Fatal("code leaked into Telegram")
		}
	}
	b.HandleUpdate(ctx, msg(4242, "000000x"))
	b.HandleUpdate(ctx, msg(4242, codeFrom(*popups)))
	if len(*paired) != 1 || (*paired)[0] != 4242 {
		t.Fatalf("not paired: %v", *paired)
	}
	// the same code cannot be used again
	b.HandleUpdate(ctx, msg(777, codeFrom(*popups)))
	if len(*paired) != 1 {
		t.Fatal("code reused")
	}
}

func TestPairingWrongCodesAndLockout(t *testing.T) {
	b, _, popups, paired := pairSetup(t)
	ctx := context.Background()
	for round := 0; round < 4; round++ {
		b.HandleUpdate(ctx, msg(666, "/start"))
		good := codeFrom(*popups)
		for i := 0; i < 5; i++ {
			guess := "999999"
			if guess == good {
				guess = "999998"
			}
			b.HandleUpdate(ctx, msg(666, guess))
		}
		// after 5 wrong tries the code is dead even if guessed right
		b.HandleUpdate(ctx, msg(666, good))
	}
	if len(*paired) != 0 {
		t.Fatal("attacker paired")
	}
	if b.pairFails < maxPairFails {
		t.Fatalf("fails %d", b.pairFails)
	}
	n := len(*popups)
	b.HandleUpdate(ctx, msg(666, "/start"))
	if len(*popups) != n {
		t.Fatal("locked pairing still created a code")
	}
}

func TestPairingCodeExpires(t *testing.T) {
	b, _, popups, paired := pairSetup(t)
	now := time.Now()
	b.now = func() time.Time { return now }
	b.HandleUpdate(context.Background(), msg(5, "/start"))
	code := codeFrom(*popups)
	now = now.Add(11 * time.Minute)
	b.HandleUpdate(context.Background(), msg(5, code))
	if len(*paired) != 0 {
		t.Fatal("expired code accepted")
	}
}

func TestSetKey(t *testing.T) {
	dir := t.TempDir()
	p := dir + "/config.ini"
	if err := setKey(p, "bot_token", token); err != nil {
		t.Fatal(err)
	}
	if err := setKey(p, "owner_id", "42"); err != nil {
		t.Fatal(err)
	}
	if err := setKey(p, "owner_id", "43"); err != nil {
		t.Fatal(err)
	}
	c, err := loadConfig(p)
	if err != nil || c.OwnerID != 43 || c.Token != token || c.CloseTimeoutSeconds != 30 {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := loadConfig(dir + "/nope.ini"); err == nil {
		t.Fatal("missing file must error")
	}
	if err := setKey(dir+"/empty.ini", "bot_token", "x"); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(dir + "/empty.ini"); err != ErrTokenBad {
		t.Fatalf("got %v", err)
	}
}

func TestShutdownNeedsConfirmation(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	b.HandleUpdate(context.Background(), msg(owner, "/shutdown"))
	b.wg.Wait()
	if strings.Contains(p.log(), "shutdown") {
		t.Fatal("shut down without confirmation")
	}
	data := f.lastKeyboardData()
	if len(data) != 2 || !strings.HasPrefix(data[0], "yes:shutdown:") || data[1] != "no" {
		t.Fatalf("bad confirm keyboard %v", data)
	}
	b.HandleUpdate(context.Background(), press(owner, "no"))
	b.wg.Wait()
	if p.log() != "" {
		t.Fatalf("'no' did something: %s", p.log())
	}
}

func TestExpiredConfirmationRejected(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	old := time.Now().Add(-5 * time.Minute).Unix()
	b.HandleUpdate(context.Background(), press(owner, fmt.Sprintf("yes:shutdown:%d", old)))
	b.wg.Wait()
	if p.log() != "" {
		t.Fatalf("expired confirmation executed: %s", p.log())
	}
	if s := f.sent(); len(s) == 0 || !strings.Contains(s[len(s)-1], "expired") {
		t.Fatalf("no expiry notice: %v", s)
	}
}

func TestSafeShutdownOrder(t *testing.T) {
	b, _, p, _ := setup(t, owner)
	p.apps = []App{{PID: 1, Name: "notepad", Title: "a"}, {PID: 2, Name: "chrome", Title: "b"}, {PID: 3, Name: "word", Title: "c"}}
	p.stubborn[3] = true // word is waiting on "Save changes?"
	b.HandleUpdate(context.Background(), press(owner, fmt.Sprintf("yes:shutdown:%d", time.Now().Unix())))
	b.wg.Wait()
	got := p.log()
	want := "close1,close2,close3,kill3,shutdown(restart=false)"
	if got != want {
		t.Fatalf("order\n got  %s\n want %s", got, want)
	}
}

func TestSafeRestartNoStubbornApps(t *testing.T) {
	b, _, p, _ := setup(t, owner)
	p.apps = []App{{PID: 1, Name: "notepad", Title: "a"}}
	b.HandleUpdate(context.Background(), press(owner, fmt.Sprintf("yes:restart:%d", time.Now().Unix())))
	b.wg.Wait()
	if got := p.log(); got != "close1,shutdown(restart=true)" {
		t.Fatalf("got %s", got)
	}
}

func TestCancelDuringCloseStopsShutdown(t *testing.T) {
	b, _, p, _ := setup(t, owner)
	b.closeTimeout = 5 * time.Second
	b.poll = 20 * time.Millisecond
	p.apps = []App{{PID: 3, Name: "word", Title: "c"}}
	p.stubborn[3] = true
	b.HandleUpdate(context.Background(), press(owner, fmt.Sprintf("yes:shutdown:%d", time.Now().Unix())))
	time.Sleep(100 * time.Millisecond)
	b.HandleUpdate(context.Background(), msg(owner, "/cancel"))
	b.wg.Wait()
	got := p.log()
	if strings.Contains(got, "shutdown(") || strings.Contains(got, "kill") {
		t.Fatalf("cancel did not stop the shutdown: %s", got)
	}
	if !strings.Contains(got, "abort") {
		t.Fatalf("abort not called: %s", got)
	}
}

func TestCancelWithNothingPending(t *testing.T) {
	b, f, _, _ := setup(t, owner)
	b.HandleUpdate(context.Background(), msg(owner, "/cancel"))
	if s := f.sent(); len(s) != 1 || !strings.Contains(s[0], "Nothing pending") {
		t.Fatalf("%v", s)
	}
}

func TestStaleMessageIgnored(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	u := msg(owner, "/lock")
	u.Message.Date = time.Now().Add(-10 * time.Minute).Unix()
	b.HandleUpdate(context.Background(), u)
	if len(f.calls) != 0 || p.log() != "" {
		t.Fatal("stale command ran")
	}
}

func TestSimpleActionsAndBrightnessClamp(t *testing.T) {
	b, _, p, _ := setup(t, owner)
	ctx := context.Background()
	for _, txt := range []string{"/lock", "/sleep", "/hibernate", "/volup", "/mute", "/play", "/next", "/brightness 250", "/open notepad", "/screenshot@MyBot"} {
		b.HandleUpdate(ctx, msg(owner, txt))
	}
	b.HandleUpdate(ctx, press(owner, "a:brdown"))
	want := "lock,sleep,hibernate,vol-up,vol-mute,media-playpause,media-next,bright100,open-notepad,shot,bright40"
	if got := p.log(); got != want {
		t.Fatalf("\n got  %s\n want %s", got, want)
	}
}

func TestCloseAppFromList(t *testing.T) {
	b, _, p, _ := setup(t, owner)
	p.apps = []App{{PID: 7, Name: "chrome", Title: "x"}}
	b.HandleUpdate(context.Background(), press(owner, "x:7:chrome"))
	b.HandleUpdate(context.Background(), press(owner, "x:8:chrome")) // wrong pid, must do nothing
	if got := p.log(); got != "close7" {
		t.Fatalf("got %s", got)
	}
}

func TestTokenNeverLeaks(t *testing.T) {
	// Server that is down: the Go http error would contain the URL with the token.
	f := newFakeTG()
	url := f.srv.URL
	f.srv.Close()
	tg := NewTelegram(url, token)
	_, err := tg.GetUpdates(context.Background(), 0)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "secretsecret") {
		t.Fatalf("token in error: %v", err)
	}
	b, _, _, lb := setup(t, owner)
	b.HandleUpdate(context.Background(), msg(999, "/lock"))
	b.HandleUpdate(context.Background(), msg(owner, "/lock"))
	if strings.Contains(lb.String(), "secretsecret") {
		t.Fatal("token in log")
	}
}

func TestConfigParsing(t *testing.T) {
	ok := "# c\nbot_token=" + token + "\nowner_id=42\nclose_timeout_seconds=45\n"
	c, err := parseConfig(bufio.NewScanner(strings.NewReader(ok)))
	if err != nil || c.OwnerID != 42 || c.CloseTimeoutSeconds != 45 || c.Token != token {
		t.Fatalf("%+v %v", c, err)
	}
	c, err = parseConfig(bufio.NewScanner(strings.NewReader(configTemplate)))
	if err != ErrTokenMissing {
		t.Fatal("empty token must be ErrTokenMissing")
	}
	for _, bad := range []string{"bot_token=abc\n", "bot_token=" + token + "\nowner_id=abc\n", "bot_token=" + token + "\nclose_timeout_seconds=1\n"} {
		if _, err := parseConfig(bufio.NewScanner(strings.NewReader(bad))); err == nil {
			t.Fatalf("accepted bad config %q", bad)
		}
	}
	c, err = parseConfig(bufio.NewScanner(strings.NewReader("bot_token=" + token + "\nowner_id=\n")))
	if err != nil || c.OwnerID != 0 {
		t.Fatal("first-run config (empty owner_id) must parse")
	}
}

func TestPollLoopEndToEnd(t *testing.T) {
	// Telegram mock that serves one update then blocks.
	var mu sync.Mutex
	served := false
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		mu.Lock()
		defer mu.Unlock()
		if m == "getUpdates" {
			if !served {
				served = true
				fmt.Fprintf(w, `{"ok":true,"result":[{"update_id":5,"message":{"message_id":1,"from":{"id":%d},"chat":{"id":%d,"type":"private"},"date":%d,"text":"/lock"}}]}`, owner, owner, time.Now().Unix())
				return
			}
			time.Sleep(100 * time.Millisecond)
			fmt.Fprint(w, `{"ok":true,"result":[]}`)
			return
		}
		sent = append(sent, m+string(body))
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	defer srv.Close()
	p := &fakePlat{}
	b := NewBot(Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30}, NewTelegram(srv.URL, token), p, log.New(io.Discard, "", 0))
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	run(ctx, b, b.log)
	if p.log() != "lock" {
		t.Fatalf("poll loop did not execute /lock: %q", p.log())
	}
}

func TestAnnounceBootAndResume(t *testing.T) {
	b, f, p, _ := setup(t, owner)
	p.uptime = 120
	b.Announce(context.Background(), "start")
	s := f.sent()
	if len(s) != 1 || !strings.HasPrefix(s[0], "111:") || !strings.Contains(s[0], "Laptop is on now") || !strings.Contains(s[0], "80% (on battery)") || !strings.Contains(s[0], "just started") {
		t.Fatalf("boot announce: %v", s)
	}
	if d := f.lastKeyboardData(); len(d) < 10 || d[0] != "ask:shutdown" {
		t.Fatalf("menu not attached: %v", d)
	}
	p.uptime = 86400
	b.Announce(context.Background(), "start")
	s = f.sent()
	if !strings.Contains(s[1], "signed in") || strings.Contains(s[1], "just started") {
		t.Fatalf("signin announce: %v", s[1])
	}
	b.Announce(context.Background(), "resume")
	s = f.sent()
	if !strings.Contains(s[2], "woke up from sleep") {
		t.Fatalf("resume announce: %v", s[2])
	}
}

func TestAnnounceRetriesUntilNetworkIsUp(t *testing.T) {
	var mu sync.Mutex
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		c := n
		mu.Unlock()
		if c < 3 {
			w.WriteHeader(502)
			return
		}
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	defer srv.Close()
	p := &fakePlat{}
	b := NewBot(Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30}, NewTelegram(srv.URL, token), p, log.New(io.Discard, "", 0))
	b.retryEvery = 5 * time.Millisecond
	b.Announce(context.Background(), "start")
	mu.Lock()
	defer mu.Unlock()
	if n != 4 { // 2 failures, the message, then setMyCommands
		t.Fatalf("expected 4 calls, got %d", n)
	}
}

func TestResumeWatcherDetectsGap(t *testing.T) {
	b, f, _, _ := setup(t, owner)
	var mu sync.Mutex
	clock := time.Now()
	b.wall = func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	b.resumeTick = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	go func() {
		time.Sleep(100 * time.Millisecond)
		mu.Lock()
		clock = clock.Add(10 * time.Minute) // laptop slept
		mu.Unlock()
	}()
	b.WatchResume(ctx)
	got := 0
	for _, s := range f.sent() {
		if strings.Contains(s, "woke up from sleep") {
			got++
		}
	}
	if got != 1 {
		t.Fatalf("expected exactly one wake announcement, got %d: %v", got, f.sent())
	}
}

func TestAnnounceForbiddenAsksOwnerToPressStart(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"ok":false,"error_code":403,"description":"Forbidden: bot can't initiate conversation with a user"}`)
	}))
	defer srv.Close()
	p := &fakePlat{}
	b := NewBot(Config{Token: token, OwnerID: owner, CloseTimeoutSeconds: 30}, NewTelegram(srv.URL, token), p, log.New(io.Discard, "", 0))
	b.retryEvery = time.Millisecond
	var pops []string
	b.popup = func(t, x string) { pops = append(pops, x) }
	b.Announce(context.Background(), "start")
	if len(pops) != 1 || !strings.Contains(pops[0], "press Start") {
		t.Fatalf("no popup: %v", pops)
	}
	if !b.announcePending {
		t.Fatal("not pending")
	}
	// once the owner presses Start the announcement is sent
	f := newFakeTG()
	defer f.srv.Close()
	b.tg = NewTelegram(f.srv.URL, token)
	b.HandleUpdate(context.Background(), msg(owner, "/start"))
	s := f.sent()
	if len(s) != 1 || !strings.Contains(s[0], "Laptop is on now") {
		t.Fatalf("pending announce not sent: %v", s)
	}
}

func TestParseConfigNeverClose(t *testing.T) {
	in := "bot_token=123456789:AAEabcdefghijklmnopqrstuvwxyz0123\nnever_close=AnyDesk, TeamViewer.exe,,Backup Tool\n"
	cfg, err := parseConfig(bufio.NewScanner(strings.NewReader(in)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"anydesk", "teamviewer", "backup tool"}
	if len(cfg.NeverClose) != len(want) {
		t.Fatalf("got %v, want %v", cfg.NeverClose, want)
	}
	for i := range want {
		if cfg.NeverClose[i] != want[i] {
			t.Fatalf("got %v, want %v", cfg.NeverClose, want)
		}
	}
}
