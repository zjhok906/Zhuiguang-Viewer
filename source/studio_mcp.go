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
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type studioBridge struct{ URL, Token string }

func studioBridgePath() (string, error) {
	dir, e := settingsFolder()
	return filepath.Join(dir, "studio-mcp-v1.json"), e
}
func (s *studioServer) bridgeToggle(enabled bool) error {
	s.approvals = nil
	s.uiJobs = nil
	p, e := studioBridgePath()
	if e != nil {
		return e
	}
	if !enabled {
		s.asyncSession("")
		s.assistantToken = ""
		if e = os.Remove(p); e != nil && !errors.Is(e, os.ErrNotExist) {
			return e
		}
		return nil
	}
	var b [32]byte
	if _, e = rand.Read(b[:]); e != nil {
		return e
	}
	token := hex.EncodeToString(b[:])
	if e = writeRebuildPrefs(p, studioBridge{s.endpoint, token}); e != nil {
		return e
	}
	s.assistantToken = token
	s.asyncSession(token)
	return nil
}
func studioMCPAllowed(c studioCommand) bool {
	switch c.Op {
	case "step", "tone", "crop", "lock", "place", "paper", "reflow", "auto", "new", "add", "replace", "remove", "color", "pro-color", "pro-batch", "reference-group", "size", "copies", "size-package", "guides", "relink", "undo", "job-save", "job-load", "template-save", "template-load", "export":
		return true
	}
	return false
}
func (s *studioServer) bridgeCheck(r *http.Request) bool {
	t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return s.state.Assistant && s.assistantToken != "" && r.Header.Get("Origin") == "" && subtle.ConstantTimeCompare([]byte(s.assistantToken), []byte(t)) == 1
}
func verifiedStudioEndpoint(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "http" || u.User != nil || u.Fragment != "" || u.RawQuery != "" {
		return false
	}
	host, port, e := net.SplitHostPort(u.Host)
	if e != nil || host != "127.0.0.1" || port == "" {
		return false
	}
	seg := strings.Split(u.Path, "/")
	if len(seg) != 4 || seg[0] != "" || len(seg[1]) != 48 || seg[2] != "api" || seg[3] != "studio-bridge" {
		return false
	}
	_, e = hex.DecodeString(seg[1])
	return e == nil
}
func studioMCPHTTP(method string, payload []byte) (json.RawMessage, error) {
	return studioMCPHTTPTool(method, "", payload)
}
func studioMCPHTTPTool(method, tool string, payload []byte) (json.RawMessage, error) {
	p, e := studioBridgePath()
	if e != nil {
		return nil, e
	}
	var b studioBridge
	if e = readRebuildPrefs(p, &b); e != nil || !verifiedStudioEndpoint(b.URL) || len(b.Token) != 64 {
		return nil, errors.New("请先在已打开的追光工作台开启「助手接口」")
	}
	endpoint := b.URL
	if tool != "" {
		endpoint += "?" + tool
	}
	req, e := http.NewRequest(method, endpoint, bytes.NewReader(payload))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+b.Token)
	req.Header.Set("Content-Type", "application/json")
	tr := &http.Transport{Proxy: nil, DisableKeepAlives: true}
	cl := http.Client{Timeout: 5 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := cl.Do(req)
	if e != nil {
		return nil, errors.New("正在运行的追光工作台未连接")
	}
	defer res.Body.Close()
	d, e := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if e != nil {
		return nil, e
	}
	if res.StatusCode != 200 && res.StatusCode != 202 {
		return nil, fmt.Errorf("工作台拒绝：%s", strings.TrimSpace(string(d)))
	}
	return d, nil
}
func studioRunMCP(in io.Reader, out io.Writer) {
	enc := json.NewEncoder(out)
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 64<<10), 2<<20)
	tools := studioMCPTools()
	for scan.Scan() {
		var r struct {
			ID     json.RawMessage
			Method string
			Params json.RawMessage
		}
		if json.Unmarshal(scan.Bytes(), &r) != nil || len(r.ID) == 0 {
			continue
		}
		res := map[string]any{"jsonrpc": "2.0", "id": r.ID}
		switch r.Method {
		case "initialize":
			var p struct{ ProtocolVersion string }
			_ = json.Unmarshal(r.Params, &p)
			switch p.ProtocolVersion {
			case "2024-11-05", "2025-03-26", "2025-06-18", "2025-11-25":
			default:
				p.ProtocolVersion = "2025-11-25"
			}
			res["result"] = map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "zhuiguang", "version": "0.28.0"}}
		case "tools/list":
			res["result"] = map[string]any{"tools": tools}
		case "ping":
			res["result"] = map[string]any{}
		case "tools/call":
			var t struct {
				Name      string
				Arguments json.RawMessage
			}
			_ = json.Unmarshal(r.Params, &t)
			var p json.RawMessage
			var e error
			switch t.Name {
			case "zhuiguang_studio_state":
				p, e = studioMCPHTTP("GET", nil)
			case "zhuiguang_window":
				for i := 0; i < 12; i++ {
					p, e = studioMCPHTTPTool("POST", "tool=ui", t.Arguments)
					if e != nil || !bytes.Contains(p, []byte(`"status":"waiting_for_app_window"`)) {
						break
					}
					time.Sleep(180 * time.Millisecond)
				}
			case "zhuiguang_studio_adjust":
				for i := 0; i < 14; i++ {
					p, e = studioMCPHTTPTool("POST", "tool=async", t.Arguments)
					if e != nil || !bytes.Contains(p, []byte(`"status":"processing"`)) {
						break
					}
					time.Sleep(180 * time.Millisecond)
				}
			default:
				e = errors.New("未知工具")
			}
			text := string(p)
			if e != nil {
				text = e.Error()
			}
			content := []map[string]string{{"type": "text", "text": text}}
			var view struct {
				OK     bool
				Result struct {
					Preview struct{ Data, MimeType string }
				}
			}
			if e == nil && json.Unmarshal(p, &view) == nil && view.OK && view.Result.Preview.Data != "" {
				content = []map[string]string{{"type": "image", "data": view.Result.Preview.Data, "mimeType": view.Result.Preview.MimeType}}
			}
			res["result"] = map[string]any{"isError": e != nil, "content": content}
		default:
			res["error"] = map[string]any{"code": -32601, "message": "method not found"}
		}
		if enc.Encode(res) != nil {
			return
		}
	}
}

func studioFullSchema() map[string]any {
	props := map[string]any{}
	for _, k := range strings.Fields("request id dir name format mode") {
		props[k] = map[string]any{"type": "string"}
	}
	for _, k := range strings.Fields("expected dpi delta page copies") {
		props[k] = map[string]any{"type": "integer"}
	}
	for _, k := range strings.Fields("w h margin gap dx dy x y value") {
		props[k] = map[string]any{"type": "number"}
	}
	for _, k := range strings.Fields("enabled reference lock simpleFill") {
		props[k] = map[string]any{"type": "boolean"}
	}
	props["paths"] = map[string]any{"type": "array", "maxItems": 2000, "items": map[string]string{"type": "string"}}
	props["sizes"] = map[string]any{"type": "array", "minItems": 1, "maxItems": 12, "items": map[string]any{"type": "object", "required": []string{"w", "h", "count"}, "additionalProperties": false, "properties": map[string]any{"w": map[string]string{"type": "number"}, "h": map[string]string{"type": "number"}, "count": map[string]string{"type": "integer"}}}}
	props["op"] = map[string]any{"type": "string", "enum": strings.Fields("step tone crop lock place paper reflow auto new add replace remove color pro-color pro-batch reference-group size copies size-package guides relink undo job-save job-load template-save template-load export")}
	return map[string]any{"type": "object", "required": []string{"op", "expected", "request"}, "properties": props, "additionalProperties": false}
}

func studioMCPTools() []map[string]any {
	return []map[string]any{
		{"name": "zhuiguang_studio_state", "description": "读取本机追光工作台当前照片和排版，须在工作台授权。", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}},
		{"name": "zhuiguang_window", "description": "操作实时看图、修图排版和证件照窗口（id-photo）。打开相应窗口，先读 state 或 controls，按需调用具名操作；未完成请用同一 request 重试。不能执行代码或替用户批准。", "inputSchema": map[string]any{"type": "object", "required": []string{"target", "op", "request"}, "additionalProperties": false, "properties": map[string]any{"target": map[string]any{"type": "string", "enum": []string{"viewer", "studio", "id-photo"}}, "op": map[string]any{"type": "string", "enum": strings.Fields("state controls click set navigate select open view mark batch context window preview album shortcuts appearance select-photo paper-page compare studio-tab collection photo-crop photo-mark")}, "request": map[string]any{"type": "string"}, "id": map[string]any{"type": "string"}, "value": map[string]any{}}}},
		{"name": "zhuiguang_studio_adjust", "description": "操作实时作业。先读 state 的 revision，再传 expected 和唯一 request。纸张/位置/出片尺寸单位毫米；page 从 1 起，export page=0 表示全部。replace 原位换图：指定 id 和单个 paths，或 mode=from-tile 并在 name 传源格 id；size-package：指定 id 和 sizes [{w,h,count}]；relink：指定 dir，只找回旧作业中失联照片。add/replace/relink/open/new/export 等须在追光窗口确认，再重试原样请求。", "inputSchema": studioFullSchema()},
	}
}
