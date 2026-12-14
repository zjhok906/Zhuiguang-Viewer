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
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

type studioAsyncResult struct {
	Hash    [32]byte
	Code    int
	Data    []byte
	expires time.Time
	cancel  context.CancelFunc
}

func (s *studioServer) asyncSession(token string) {
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	for _, j := range s.jobs {
		if j.cancel != nil {
			j.cancel()
		}
	}
	s.jobs = map[string]*studioAsyncResult{}
	s.jobsToken = token
}
func (s *studioServer) serveAsyncStudio(w http.ResponseWriter, r *http.Request, origin string) {
	if r.Method != "POST" || r.Header.Get("Origin") != "" {
		http.Error(w, "不是受信的助手请求", 403)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	var c studioCommand
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e != nil || d.Decode(&c) != nil || !studioRequest.MatchString(c.Request) || c.Expected == nil || !studioMCPAllowed(c) {
		http.Error(w, "无效操作、作业版本或请求编号", 400)
		return
	}
	s.jobsMu.Lock()
	defer s.jobsMu.Unlock()
	if len(token) != 64 || subtle.ConstantTimeCompare([]byte(s.jobsToken), []byte(token)) != 1 {
		http.Error(w, "本机助手尚未授权或授权已关闭", 403)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	digest := sha256.Sum256(raw)
	now := time.Now()
	var busy bool
	for k, v := range s.jobs {
		if v.Code != 0 && now.After(v.expires) {
			delete(s.jobs, k)
		}
		if v.Code == 0 {
			busy = true
		}
	}
	if found := s.jobs[c.Request]; found != nil {
		if digest != found.Hash {
			http.Error(w, "同一 request 不能更改参数", 409)
			return
		}
		if found.Code != 0 {
			w.WriteHeader(found.Code)
			_, _ = w.Write(found.Data)
			if found.Code == 202 {
				delete(s.jobs, c.Request)
			}
			return
		}
	} else {
		if busy {
			w.WriteHeader(202)
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "another_studio_action_running", "instruction": "等作业完成再重试本指令。"})
			return
		}
		if len(s.jobs) >= 256 {
			http.Error(w, "作业回执暂时已满", 429)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		task := &studioAsyncResult{Hash: digest, cancel: cancel}
		s.jobs[c.Request] = task
		work := r.Clone(ctx)
		work.Body = io.NopCloser(bytes.NewReader(raw))
		go func() {
			defer cancel()
			result := httptest.NewRecorder()
			s.handle(result, work, "api/studio-bridge", origin)
			s.jobsMu.Lock()
			defer s.jobsMu.Unlock()
			if s.jobs[c.Request] != task {
				return
			}
			task.Code, task.Data = result.Code, result.Body.Bytes()
			task.expires = time.Now().Add(10 * time.Minute)
		}()
	}
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "processing", "request": c.Request, "instruction": "使用相同 request 和全部原参数查询结果；不要重新生成编号重复执行。"})
}
