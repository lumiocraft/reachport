package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

type User struct {
	ID int64 `json:"id"`
}
type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}
type Message struct {
	MessageID int    `json:"message_id"`
	From      *User  `json:"from"`
	Chat      Chat   `json:"chat"`
	Date      int64  `json:"date"`
	Text      string `json:"text"`
}
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

type Button struct {
	Text string `json:"text"`
	Data string `json:"callback_data"`
}
type Keyboard [][]Button

// Telegram is a tiny Bot API client. It only makes outbound HTTPS calls.
type Telegram struct {
	base  string
	token string
	hc    *http.Client
}

func NewTelegram(base, token string) *Telegram {
	if base == "" {
		base = "https://api.telegram.org"
	}
	return &Telegram{base: strings.TrimRight(base, "/"), token: token, hc: &http.Client{Timeout: 45 * time.Second}}
}

// scrub removes the token from any text so it can never reach a log or a message.
func (t *Telegram) scrub(s string) string {
	if t.token == "" {
		return s
	}
	return strings.ReplaceAll(s, t.token, "<token>")
}

func (t *Telegram) do(req *http.Request, out any) error {
	resp, err := t.hc.Do(req)
	if err != nil {
		return errors.New(t.scrub(err.Error()))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 20<<20))
	var env struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("telegram: bad response (HTTP %d)", resp.StatusCode)
	}
	if !env.OK {
		return fmt.Errorf("telegram: %s", t.scrub(env.Description))
	}
	if out != nil {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

func (t *Telegram) call(ctx context.Context, method string, params any, out any) error {
	b, _ := json.Marshal(params)
	req, err := http.NewRequestWithContext(ctx, "POST", t.base+"/bot"+t.token+"/"+method, bytes.NewReader(b))
	if err != nil {
		return errors.New(t.scrub(err.Error()))
	}
	req.Header.Set("Content-Type", "application/json")
	return t.do(req, out)
}

func (t *Telegram) GetUpdates(ctx context.Context, offset int64) ([]Update, error) {
	var ups []Update
	err := t.call(ctx, "getUpdates", map[string]any{
		"offset": offset, "timeout": 25,
		"allowed_updates": []string{"message", "callback_query"},
	}, &ups)
	return ups, err
}

// GetMe returns the bot's username; it fails if the token is wrong or revoked.
func (t *Telegram) GetMe(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	err := t.call(ctx, "getMe", map[string]any{}, &me)
	return me.Username, err
}

func (t *Telegram) Send(ctx context.Context, chat int64, text string, kb Keyboard) error {
	p := map[string]any{"chat_id": chat, "text": text}
	if kb != nil {
		p["reply_markup"] = map[string]any{"inline_keyboard": kb}
	}
	return t.call(ctx, "sendMessage", p, nil)
}

func (t *Telegram) Answer(ctx context.Context, id, text string) {
	_ = t.call(ctx, "answerCallbackQuery", map[string]any{"callback_query_id": id, "text": text}, nil)
}

// ClearButtons removes the inline buttons from a message so old buttons cannot be pressed twice.
func (t *Telegram) ClearButtons(ctx context.Context, chat int64, msgID int) {
	_ = t.call(ctx, "editMessageReplyMarkup", map[string]any{
		"chat_id": chat, "message_id": msgID,
		"reply_markup": map[string]any{"inline_keyboard": [][]Button{}},
	}, nil)
}

func (t *Telegram) SetCommands(ctx context.Context) {
	cmds := []map[string]string{
		{"command": "menu", "description": "Show the control buttons"},
		{"command": "status", "description": "Battery, memory, disk, uptime"},
		{"command": "screenshot", "description": "Take a screenshot"},
		{"command": "apps", "description": "Running apps"},
		{"command": "shutdown", "description": "Safe shutdown (asks first)"},
		{"command": "restart", "description": "Safe restart (asks first)"},
		{"command": "cancel", "description": "Cancel pending shutdown"},
		{"command": "whoami", "description": "Show your Telegram user id"},
	}
	_ = t.call(ctx, "setMyCommands", map[string]any{"commands": cmds}, nil)
}

// SendFile uploads an image (as a photo, falling back to a document).
func (t *Telegram) SendImage(ctx context.Context, chat int64, name string, data []byte, caption string) error {
	try := func(method, field string) error {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		_ = w.WriteField("chat_id", fmt.Sprint(chat))
		_ = w.WriteField("caption", caption)
		fw, _ := w.CreateFormFile(field, name)
		_, _ = fw.Write(data)
		_ = w.Close()
		req, err := http.NewRequestWithContext(ctx, "POST", t.base+"/bot"+t.token+"/"+method, &buf)
		if err != nil {
			return errors.New(t.scrub(err.Error()))
		}
		req.Header.Set("Content-Type", w.FormDataContentType())
		return t.do(req, nil)
	}
	if err := try("sendPhoto", "photo"); err != nil {
		return try("sendDocument", "document")
	}
	return nil
}
