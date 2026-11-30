// mocktg is a tiny fake of the Telegram Bot API used by the end-to-end tests.
// It records every call LumiRemote makes and lets a test script act as the Telegram user.
//
//	GET  /_say?from=ID&text=...      pretend the user sent a text message
//	GET  /_press?from=ID&data=...    pretend the user tapped an inline button
//	GET  /_wait?contains=TEXT&timeout=30[&method=sendMessage]   block until a matching call arrives
//	GET  /_calls                     all recorded calls as JSON
//	GET  /_mode?forbidden=1          make sendMessage fail like "user never pressed Start"
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type call struct {
	N      int             `json:"n"`
	Time   string          `json:"time"`
	Method string          `json:"method"`
	Token  string          `json:"token_prefix"`
	Body   json.RawMessage `json:"body,omitempty"`
	File   string          `json:"file,omitempty"`
}

type server struct {
	mu        sync.Mutex
	cond      *sync.Cond
	calls     []call
	updates   []map[string]any
	nextUp    int
	nextMsg   int
	forbidden bool
	outDir    string
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8081", "listen address")
	out := flag.String("out", "captured", "folder for uploaded files")
	flag.Parse()
	_ = os.MkdirAll(*out, 0o755)
	s := &server{outDir: *out, nextUp: 1000, nextMsg: 5000}
	s.cond = sync.NewCond(&s.mu)
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handle)
	log.Printf("mocktg listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *server) record(method, token string, body json.RawMessage, file string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tp := token
	if len(tp) > 6 {
		tp = tp[:6] + "..."
	}
	s.calls = append(s.calls, call{N: len(s.calls), Time: time.Now().Format("15:04:05.000"), Method: method, Token: tp, Body: body, File: file})
	s.cond.Broadcast()
}

func (s *server) handle(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/_say"), strings.HasPrefix(p, "/_press"):
		s.inject(w, r)
	case p == "/_wait":
		s.wait(w, r)
	case p == "/_calls":
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, 200, s.calls)
	case p == "/_mode":
		s.mu.Lock()
		s.forbidden = r.URL.Query().Get("forbidden") == "1"
		s.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	case p == "/_reset":
		s.mu.Lock()
		s.calls, s.updates = nil, nil
		s.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})
	case strings.HasPrefix(p, "/bot"):
		s.api(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *server) inject(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, _ := strconv.ParseInt(q.Get("from"), 10, 64)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextUp++
	s.nextMsg++
	u := map[string]any{"update_id": s.nextUp}
	msg := map[string]any{"message_id": s.nextMsg, "from": map[string]any{"id": from}, "chat": map[string]any{"id": from, "type": "private"}, "date": time.Now().Unix()}
	if strings.HasPrefix(r.URL.Path, "/_say") {
		msg["text"] = q.Get("text")
		u["message"] = msg
	} else {
		u["callback_query"] = map[string]any{"id": fmt.Sprint("cb", s.nextUp), "from": map[string]any{"id": from}, "data": q.Get("data"), "message": msg}
	}
	s.updates = append(s.updates, u)
	s.cond.Broadcast()
	writeJSON(w, 200, map[string]any{"ok": true, "update_id": s.nextUp})
}

func (s *server) wait(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	contains, method := q.Get("contains"), q.Get("method")
	since, _ := strconv.Atoi(q.Get("since"))
	to, _ := strconv.Atoi(q.Get("timeout"))
	if to == 0 {
		to = 30
	}
	deadline := time.Now().Add(time.Duration(to) * time.Second)
	go func() {
		time.Sleep(time.Until(deadline))
		s.cond.Broadcast()
	}()
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		for i := since; i < len(s.calls); i++ {
			c := s.calls[i]
			if (method == "" || c.Method == method) && (contains == "" || strings.Contains(string(c.Body)+c.File, contains)) {
				writeJSON(w, 200, c)
				return
			}
		}
		if time.Now().After(deadline) {
			writeJSON(w, 404, map[string]any{"ok": false, "calls_seen": len(s.calls)})
			return
		}
		s.cond.Wait()
	}
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/bot"), "/", 2)
	token, method := parts[0], ""
	if len(parts) == 2 {
		method = parts[1]
	}
	var body json.RawMessage
	file := ""
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/") {
		if err := r.ParseMultipartForm(32 << 20); err == nil {
			fields := map[string]string{}
			for k, v := range r.MultipartForm.Value {
				fields[k] = strings.Join(v, ",")
			}
			for k, hs := range r.MultipartForm.File {
				f, err := hs[0].Open()
				if err != nil {
					continue
				}
				data, _ := io.ReadAll(f)
				f.Close()
				s.mu.Lock()
				n := len(s.calls)
				s.mu.Unlock()
				file = filepath.Join(s.outDir, fmt.Sprintf("%03d-%s-%s", n, k, hs[0].Filename))
				_ = os.WriteFile(file, data, 0o644)
				fields[k+"_bytes"] = strconv.Itoa(len(data))
			}
			body, _ = json.Marshal(fields)
		}
	} else {
		b, _ := io.ReadAll(r.Body)
		if json.Valid(b) {
			body = b
		} else {
			body, _ = json.Marshal(string(b))
		}
	}
	if method != "getUpdates" {
		s.record(method, token, body, file)
	}
	switch method {
	case "getMe":
		if strings.HasPrefix(token, "000000000:") {
			writeJSON(w, 401, map[string]any{"ok": false, "error_code": 401, "description": "Unauthorized"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "result": map[string]any{"id": 1, "is_bot": true, "username": "LumiRemote_CI_bot"}})
	case "getUpdates":
		var req struct {
			Offset  int `json:"offset"`
			Timeout int `json:"timeout"`
		}
		_ = json.Unmarshal(body, &req)
		wait := time.Duration(min(req.Timeout, 2)) * time.Second
		deadline := time.Now().Add(wait)
		go func() { time.Sleep(wait); s.cond.Broadcast() }()
		s.mu.Lock()
		defer s.mu.Unlock()
		for {
			var out []map[string]any
			for _, u := range s.updates {
				if id, _ := u["update_id"].(int); id >= req.Offset {
					out = append(out, u)
				}
			}
			if len(out) > 0 || time.Now().After(deadline) {
				if out == nil {
					out = []map[string]any{}
				}
				writeJSON(w, 200, map[string]any{"ok": true, "result": out})
				return
			}
			s.cond.Wait()
		}
	case "sendMessage", "sendPhoto", "sendDocument":
		s.mu.Lock()
		f := s.forbidden
		s.nextMsg++
		id := s.nextMsg
		s.mu.Unlock()
		if f {
			writeJSON(w, 403, map[string]any{"ok": false, "error_code": 403, "description": "Forbidden: bot can't initiate conversation with a user"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "result": map[string]any{"message_id": id}})
	default:
		writeJSON(w, 200, map[string]any{"ok": true, "result": true})
	}
}
