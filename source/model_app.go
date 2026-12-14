// The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.
//
// In addition, Exhibit B specifies the attribution information for the Original Developer.
//
// Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.
//
// The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
// The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type modelApp struct {
	studio  *studioServer
	mu      sync.Mutex
	key     string
	pref    modelPrefs
	run     *modelAppRun
	history []modelTurn
}
type modelAppRun struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Answer    string `json:"answer,omitempty"`
	Command   string `json:"currentTool,omitempty"`
	Completed int    `json:"completed"`
	Detail    string `json:"detail,omitempty"`
	cancel    context.CancelFunc
}

func modelPrefsFile() (string, error) {
	d, e := settingsFolder()
	return filepath.Join(d, "model-v1.json"), e
}
func makeModelApp(s *studioServer) *modelApp {
	m := &modelApp{studio: s}
	if f, e := modelPrefsFile(); e == nil {
		_ = readRebuildPrefs(f, &m.pref)
	}
	return m
}
func modelOrigin(r *http.Request, origin string) bool {
	return r.Header.Get("Authorization") == "" && (r.Method == "GET" || r.Method == "POST" && r.Header.Get("Origin") == origin)
}
func modelJSON(w http.ResponseWriter, status int, p any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(p)
}
func (m *modelApp) safeSettings() map[string]any {
	return map[string]any{"endpoint": m.pref.Endpoint, "model": m.pref.Model, "sessionKey": m.key != ""}
}
func deckInput(w http.ResponseWriter, r *http.Request, p any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 24<<10))
	dec.DisallowUnknownFields()
	if dec.Decode(p) != nil {
		http.Error(w, "表单格式不正确", 400)
		return false
	}
	if _, e := dec.Token(); e != io.EOF {
		http.Error(w, "表单以外还有多余内容", 400)
		return false
	}
	return true
}
func (m *modelApp) handle(w http.ResponseWriter, r *http.Request, origin, which string) {
	if !modelOrigin(r, origin) {
		http.Error(w, "只能在追光窗口进行模型设置或运行", 403)
		return
	}
	if which == "ide" && r.Method == "GET" {
		x, _ := os.Executable()
		modelJSON(w, 200, map[string]string{"executable": x})
		return
	}
	if which == "chat" {
		m.mu.Lock()
		defer m.mu.Unlock()
		if r.Method == "GET" {
			modelJSON(w, 200, map[string]any{"turns": m.history})
			return
		}
		if m.run != nil && (m.run.Status == "running" || m.run.Status == "stopping") {
			http.Error(w, "先停止正在进行的任务", 409)
			return
		}
		var op struct{ Clear bool }
		if !deckInput(w, r, &op) {
			return
		}
		if !op.Clear {
			http.Error(w, "需要明确开启新对话", 400)
			return
		}
		m.history = nil
		m.run = nil
		modelJSON(w, 200, map[string]any{"cleared": true})
		return
	}

	if which == "settings" {
		if r.Method == "GET" {
			m.mu.Lock()
			defer m.mu.Unlock()
			modelJSON(w, 200, m.safeSettings())
			return
		}
		var u struct {
			Endpoint, Model, Key string
			ClearKey             bool
		}
		if !deckInput(w, r, &u) {
			return
		}
		u.Endpoint = strings.TrimSpace(u.Endpoint)
		u.Model = strings.TrimSpace(u.Model)
		if _, e := normalizeModelEndpoint(u.Endpoint); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if !modelSafeIdent.MatchString(u.Model) || len(u.Key) > 2048 || strings.ContainsAny(u.Key, "\r\n\x00") {
			http.Error(w, "模型 ID 或 API 密钥无效", 400)
			return
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.run != nil && m.run.Status == "running" {
			http.Error(w, "先停止当前任务再更改模型配置", 409)
			return
		}
		p := modelPrefs{Endpoint: u.Endpoint, Model: u.Model}
		f, e := modelPrefsFile()
		if e == nil {
			e = writeRebuildPrefs(f, p)
		}
		if e != nil {
			http.Error(w, "模型设置未能保存", 500)
			return
		}
		if u.ClearKey || !strings.EqualFold(p.Endpoint, m.pref.Endpoint) {
			m.key = ""
		}
		if u.Key != "" && !u.ClearKey {
			m.key = u.Key
		}
		if !strings.EqualFold(m.pref.Endpoint, p.Endpoint) || m.pref.Model != p.Model {
			m.history = nil
			m.run = nil
		}
		m.pref = p
		modelJSON(w, 200, m.safeSettings())
		return
	}
	if which == "check" {
		if r.Method != "POST" {
			http.Error(w, "请点击测试连接", 405)
			return
		}
		m.mu.Lock()
		p, key := m.pref, m.key
		m.mu.Unlock()
		endpoint, e := normalizeModelEndpoint(p.Endpoint)
		if e != nil {
			http.Error(w, "先保存模型设置", 400)
			return
		}
		ts := []map[string]any{{"type": "function", "function": map[string]any{"name": "zhuiguang_connection_probe", "description": "无照片、无写入、无参数的连通测试。", "parameters": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}}}
		reply, e := modelCompletion(r.Context(), modelHTTPClient(endpoint), endpoint, key, p.Model, []modelMessage{{Role: "user", Content: "请调用 zhuiguang_connection_probe 做连接测试。不要回答文字，不读取任何数据。"}}, ts)
		if e != nil {
			http.Error(w, e.Error(), 422)
			return
		}
		if len(reply.ToolCalls) == 0 || reply.ToolCalls[0].Function.Name != "zhuiguang_connection_probe" {
			http.Error(w, "地址已能应答，但未验证该模型支持工具调用；请换支持 Tools 的型号", 422)
			return
		}
		modelJSON(w, 200, map[string]bool{"connected": true, "tools": true})
		return
	}
	if which != "run" {
		http.NotFound(w, r)
		return
	}
	if r.Method == "GET" {
		m.mu.Lock()
		defer m.mu.Unlock()
		modelJSON(w, 200, m.run)
		return
	}
	var input struct {
		Op, Prompt                          string
		ShareNames, SharePreview, Confirmed bool
	}
	if !deckInput(w, r, &input) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if input.Op == "stop" {
		if m.run != nil && m.run.cancel != nil && m.run.Status == "running" {
			m.run.cancel()
			m.run.Status = "stopping"
			m.run.Detail = "已停止新请求；正在收尾的文件操作不自动撤回。"
		}
		modelJSON(w, 200, m.run)
		return
	}
	if input.Op != "start" || !input.Confirmed || strings.TrimSpace(input.Prompt) == "" || len(input.Prompt) > 12000 {
		http.Error(w, "请明确确认模型服务和数据范围，并填写任务", 400)
		return
	}
	if m.run != nil && (m.run.Status == "running" || m.run.Status == "stopping") {
		http.Error(w, "已有一个操作任务在运行", 409)
		return
	}
	if _, e := normalizeModelEndpoint(m.pref.Endpoint); e != nil {
		http.Error(w, "请先保存模型设置", 400)
		return
	}
	token := m.studio.activeModelToken()
	if token == "" {
		http.Error(w, "先打开「助手控制」并授权本次应用会话", 403)
		return
	}
	var b [12]byte
	if _, e := rand.Read(b[:]); e != nil {
		http.Error(w, "无法启动任务", 500)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	job := &modelAppRun{ID: hex.EncodeToString(b[:]), Status: "running", cancel: cancel}
	m.run = job
	pc, secret := m.pref, m.key
	history := modelHistoryForProvider(m.history, false)
	m.history = append(m.history, modelTurn{ID: job.ID, Prompt: input.Prompt, Status: "running", Private: input.ShareNames || input.SharePreview})
	if len(m.history) > 32 {
		m.history = m.history[len(m.history)-32:]
	}
	go m.execute(ctx, job, pc, secret, token, input.Prompt, input.ShareNames, input.SharePreview, history)
	modelJSON(w, 202, job)
}
func (s *studioServer) activeModelToken() string {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	return s.jobsToken
}
func (m *modelApp) execute(ctx context.Context, job *modelAppRun, p modelPrefs, key, token, prompt string, shareNames, sharePreview bool, history []modelMessage) {
	defer job.cancel()
	invoke := func(name string, arg json.RawMessage) (json.RawMessage, error) {
		m.mu.Lock()
		if job.Status == "running" {
			job.Command = name
		}
		m.mu.Unlock()
		out, e := m.callApp(ctx, token, job.ID, name, arg, func(t string) {
			m.mu.Lock()
			if job.Status == "running" {
				job.Detail = t
			}
			m.mu.Unlock()
		})
		m.mu.Lock()
		if e == nil {
			job.Completed++
		}
		if job.Status == "running" {
			job.Detail = ""
		}
		m.mu.Unlock()
		return out, e
	}
	answer, e := runConfiguredModel(ctx, p, key, prompt, shareNames, sharePreview, invoke, history...)
	m.mu.Lock()
	defer m.mu.Unlock()
	defer func() {
		for i := range m.history {
			if m.history[i].ID == job.ID {
				m.history[i].Status, m.history[i].Answer, m.history[i].Detail, m.history[i].Completed = job.Status, job.Answer, job.Detail, job.Completed
			}
		}
	}()
	if ctx.Err() != nil || job.Status == "stopping" {
		job.Status = "stopped"
		job.Detail = "已停止；之前执行成功的操作没有自动撤回。"
		return
	}
	if e != nil {
		job.Status = "error"
		job.Detail = e.Error()
		return
	}
	job.Status = "done"
	job.Answer = answer
}
func (m *modelApp) callApp(ctx context.Context, token, run, name string, arg json.RawMessage, notice func(string)) (json.RawMessage, error) {
	if m.studio.activeModelToken() != token || !verifiedStudioEndpoint(m.studio.endpoint) {
		return nil, errors.New("本机助手权限已撤销")
	}
	var q string
	method := "POST"
	switch name {
	case "zhuiguang_studio_state":
		method = "GET"
		arg = nil
	case "zhuiguang_window":
		q = "?tool=ui"
	case "zhuiguang_studio_adjust":
		q = "?tool=async"
	default:
		return nil, errors.New("没有此本机工具")
	}
	if method == "POST" {
		var v map[string]json.RawMessage
		if json.Unmarshal(arg, &v) != nil {
			return nil, errors.New("工具参数无效")
		}
		var id string
		_ = json.Unmarshal(v["request"], &id)
		if !studioRequest.MatchString(id) || len(id) > 58 {
			return nil, errors.New("请提供不超过 58 字符且不含空格的 request")
		}
		v["request"], _ = json.Marshal("model-" + run + "-" + id)
		arg, _ = json.Marshal(v)
	}
	cl := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 160; i++ {
		if m.studio.activeModelToken() != token || ctx.Err() != nil {
			return nil, errors.New("本机助手权限已撤销或指令停止")
		}
		r, e := http.NewRequestWithContext(ctx, method, m.studio.endpoint+q, bytes.NewReader(arg))
		if e != nil {
			return nil, e
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		res, e := cl.Do(r)
		if e != nil {
			return nil, errors.New("追光窗口没能返回操作状态，先核对当前作业")
		}
		data, e := io.ReadAll(io.LimitReader(res.Body, 1024<<10))
		res.Body.Close()
		if e != nil {
			return nil, errors.New("没有收到完整操作回执")
		}
		if res.StatusCode == 200 {
			var a struct {
				OK    *bool
				Error string
			}
			_ = json.Unmarshal(data, &a)
			if a.OK != nil && !*a.OK {
				return nil, errors.New(a.Error)
			}
			return data, nil
		}
		if res.StatusCode != 202 {
			return nil, errors.New(strings.TrimSpace(string(data)))
		}
		var a struct{ Status string }
		_ = json.Unmarshal(data, &a)
		if a.Status == "local_confirmation_required" || a.Status == "waiting_for_app_window" {
			notice("等待本机追光窗口；涉及文件时，请核对弹出的操作再决定。")
		} else {
			notice("正在执行：" + name)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(780 * time.Millisecond):
		}
	}
	return nil, errors.New("本机操作仍未回执；不要盲目重新执行，先看窗口状态")
}
