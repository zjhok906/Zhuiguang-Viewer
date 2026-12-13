package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

type appUICommand struct {
	Target  string          `json:"target"`
	Op      string          `json:"op"`
	Request string          `json:"request"`
	ID      string          `json:"id,omitempty"`
	Value   json.RawMessage `json:"value,omitempty"`
}
type appUIJob struct {
	ID      string       `json:"id"`
	Command appUICommand `json:"command"`
	hash    [32]byte
	created time.Time
	claimed bool
	done    json.RawMessage
}

var appControlID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,95}$`)

func validAppCommand(c appUICommand) bool {
	if (c.Target != "viewer" && c.Target != "studio" && c.Target != "id-photo") || !studioRequest.MatchString(c.Request) {
		return false
	}
	switch c.Op {
	case "state", "controls":
		return c.ID == ""
	case "click", "set":
		if strings.HasPrefix(c.ID, "model-") {
			return false
		}
		switch c.ID {
		case "assist", "assistantFull", "approveAssistant", "denyAssistant", "assoc-system", "quit":
			return false
		}
		return appControlID.MatchString(c.ID)
	case "photo-crop", "photo-mark":
		return c.Target == "id-photo" && c.ID == ""
	case "navigate", "select", "open", "view", "mark", "batch", "context", "window", "preview", "album", "shortcuts", "appearance", "select-photo", "paper-page", "compare", "studio-tab", "collection":
		return c.ID == ""
	default:
		return false
	}
}
func (s *studioServer) serveUIRequest(w http.ResponseWriter, r *http.Request) {
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 384<<10))
	var c appUICommand
	if r.Method != "POST" || e != nil || json.Unmarshal(raw, &c) != nil || !validAppCommand(c) {
		http.Error(w, "无效的应用控制指令", 400)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.bridgeCheck(r) {
		http.Error(w, "本机助手未授权", 403)
		return
	}
	if s.uiJobs == nil {
		s.uiJobs = map[string]*appUIJob{}
	}
	now := time.Now()
	for k, v := range s.uiJobs {
		if now.Sub(v.created) > 3*time.Minute {
			delete(s.uiJobs, k)
		}
	}
	hash := sha256.Sum256(raw)
	if j := s.uiJobs[c.Request]; j != nil {
		if j.hash != hash {
			http.Error(w, "同一 request 不能改参数", 409)
			return
		}
		if len(j.done) > 0 {
			_, _ = w.Write(j.done)
			return
		}
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "waiting_for_app_window", "request": c.Request})
		return
	}
	if len(s.uiJobs) >= 96 {
		http.Error(w, "指令队列已满，请稍后重试", 429)
		return
	}
	var nonce [16]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		http.Error(w, "无法生成指令编号", 500)
		return
	}
	s.uiJobs[c.Request] = &appUIJob{ID: hex.EncodeToString(nonce[:]), Command: c, hash: hash, created: now}
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "waiting_for_app_window", "request": c.Request})
}

func (s *studioServer) serveAppUI(w http.ResponseWriter, r *http.Request, origin string) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "" || (r.Method == "POST" && r.Header.Get("Origin") != origin) {
		http.Error(w, "必须来自同一追光窗口", 403)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == "GET" {
		var next *appUIJob
		for _, j := range s.uiJobs {
			if j.claimed || j.Command.Target != r.URL.Query().Get("target") || time.Since(j.created) > 3*time.Minute {
				continue
			}
			if next == nil || j.created.Before(next.created) {
				next = j
			}
		}
		if next != nil {
			next.claimed = true
		}
		_ = json.NewEncoder(w).Encode(next)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "不支持", 405)
		return
	}
	var a struct {
		ID     string
		Result json.RawMessage
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 768<<10)).Decode(&a) != nil || len(a.ID) != 32 || len(a.Result) == 0 {
		http.Error(w, "无效回执", 400)
		return
	}
	for _, j := range s.uiJobs {
		if j.ID == a.ID && j.claimed && time.Since(j.created) < 3*time.Minute {
			if len(j.done) == 0 {
				j.done = a.Result
			}
			_, _ = w.Write([]byte("{\"ok\":true}"))
			return
		}
	}
	http.Error(w, "指令无效或已撤销", 409)
}

func (s *studioServer) serveAppStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" {
		http.Error(w, "只读", 405)
		return
	}
	t := r.URL.Query().Get("target")
	w.Header().Set("Content-Type", "application/json")
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uiWindows == nil {
		s.uiWindows = map[string]time.Time{}
	}
	if t == "viewer" || t == "studio" || t == "id-photo" {
		s.uiWindows[t] = time.Now()
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"assistant": s.state.Assistant, "revision": s.state.Revision,
		"showsApprovals": t == "viewer" || time.Since(s.uiWindows["viewer"]) > 4*time.Second})
}
