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
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"time"
)

type studioApproval struct {
	ID       string        `json:"id"`
	Command  studioCommand `json:"command"`
	Hash     [32]byte      `json:"-"`
	Expires  time.Time     `json:"expires"`
	Decision int           `json:"-"`
}

func studioNeedsApproval(op string) bool {
	switch op {
	case "new", "add", "replace", "relink", "export", "job-load", "job-save", "template-save", "template-load":
		return true
	}
	return false
}

// Called with s.mu held. An approval belongs to the current token and exact bytes.
func (s *studioServer) awaitApproval(w http.ResponseWriter, c studioCommand, hash [32]byte) bool {
	if s.approvals == nil {
		s.approvals = map[string]studioApproval{}
	}
	now := time.Now()
	for k, v := range s.approvals {
		if now.After(v.Expires) {
			delete(s.approvals, k)
		}
	}
	p, ok := s.approvals[c.Request]
	if ok {
		if p.Hash != hash {
			http.Error(w, "该请求编号已绑定其他参数", 409)
			return false
		}
		if p.Decision < 0 {
			http.Error(w, "本机用户拒绝了这项操作", 403)
			return false
		}
		if p.Decision > 0 {
			delete(s.approvals, c.Request)
			return true
		}
	} else {
		if len(s.approvals) >= 12 {
			http.Error(w, "待确认操作过多", 429)
			return false
		}
		var nonce [16]byte
		if _, e := rand.Read(nonce[:]); e != nil {
			http.Error(w, "无法生成确认编号", 500)
			return false
		}
		p = studioApproval{ID: hex.EncodeToString(nonce[:]), Command: c, Hash: hash, Expires: now.Add(3 * time.Minute)}
		s.approvals[c.Request] = p
	}
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "local_confirmation_required", "approvalId": p.ID, "expires": p.Expires, "request": c.Request,
		"instruction": "在本机追光窗口核对后批准，再用原参数和同一个 request 重试。"})
	return false
}

func (s *studioServer) serveApprovals(w http.ResponseWriter, r *http.Request, origin string) {
	w.Header().Set("Content-Type", "application/json")
	if r.Header.Get("Authorization") != "" || (r.Method == "POST" && r.Header.Get("Origin") != origin) {
		http.Error(w, "只能在本机追光窗口确认", 403)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	switch r.Method {
	case "GET":
		out := []studioApproval{}
		for k, v := range s.approvals {
			if now.After(v.Expires) {
				delete(s.approvals, k)
			} else if v.Decision == 0 && v.Command.Expected != nil && *v.Command.Expected == s.state.Revision {
				out = append(out, v)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Expires.Before(out[j].Expires) })
		_ = json.NewEncoder(w).Encode(out)
	case "POST":
		var arg struct {
			ID    string
			Allow bool
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if d.Decode(&arg) != nil || len(arg.ID) != 32 {
			http.Error(w, "确认无效", 400)
			return
		}
		for k, v := range s.approvals {
			if v.ID != arg.ID || v.Decision != 0 || now.After(v.Expires) || v.Command.Expected == nil || *v.Command.Expected != s.state.Revision {
				continue
			}
			v.Decision = -1
			if arg.Allow {
				v.Decision = 1
			}
			s.approvals[k] = v
			_ = json.NewEncoder(w).Encode(map[string]bool{"approved": arg.Allow})
			return
		}
		http.Error(w, "确认已过期，或作业已更改", 409)
	default:
		http.Error(w, "不支持", 405)
	}
}
