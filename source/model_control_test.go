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
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelConnectionURLAndToolPrivacy(t *testing.T) {
	for _, a := range []string{"https://api.openai.com/v1", "https://api.deepseek.com/v1", "http://127.0.0.1:11434/v1", "http://[::1]:1234/v1"} {
		x, e := normalizeModelEndpoint(a)
		if e != nil || !strings.HasSuffix(x, "/chat/completions") {
			t.Fatalf("%s: %s %v", a, x, e)
		}
	}
	for _, a := range []string{"http://example.com/v1", "file:///tmp/a", "https://user:pass@host/v1", "https://host/?token=abc", "https://169.254.169.254/v1", "http://0.0.0.0:1234/v1"} {
		if _, e := normalizeModelEndpoint(a); e == nil {
			t.Fatalf("unsafe URL accepted %q", a)
		}
	}
	raw := json.RawMessage(`{"directory":"C:\\Users\\Name\\Family","name":"secret.jpg","id":"photo-1","dpi":300,"preview":{"data":"SECRET"},"status":"已保存 C:\\Users\\Name\\Family\\secret.jpg"}`)
	s := string(modelRedact(raw, false))
	for _, x := range []string{"Users", "secret.jpg", "SECRET"} {
		if strings.Contains(s, x) {
			t.Fatalf("disclosed %q: %s", x, s)
		}
	}
	if !strings.Contains(s, "photo-1") || !strings.Contains(s, "300") {
		t.Fatal(s)
	}
}
func TestModelProviderPerformsToolCallsAndDoesNotExposeKey(t *testing.T) {
	var count int
	var outputs []json.RawMessage
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count++
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-test-secret" {
			t.Error("bad routing or auth")
		}
		var o struct {
			Model    string
			Messages []json.RawMessage
			Tools    []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&o) != nil || o.Model != "local-test" || len(o.Tools) != 3 {
			t.Error("missing model/tools")
		}
		outputs = append(outputs, o.Messages...)
		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"read","type":"function","function":{"name":"zhuiguang_studio_state","arguments":"{}"}}]}}]}`))
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"完成核对"}}]}`))
	}))
	defer h.Close()
	p := modelPrefs{Endpoint: h.URL + "/v1", Model: "local-test"}
	calls := 0
	outcome, e := runConfiguredModel(t.Context(), p, "local-test-secret", "数一下照片", false, false, func(name string, p json.RawMessage) (json.RawMessage, error) {
		calls++
		if name != "zhuiguang_studio_state" {
			t.Fatalf("unexpected tool %s", name)
		}
		return json.RawMessage(`{"photoCount":2,"path":"C:\\Users\\Private","name":"private.jpg"}`), nil
	})
	if e != nil || outcome != "完成核对" || calls != 1 || count != 2 {
		t.Fatalf("%q %v %d %d", outcome, e, calls, count)
	}
	if b, _ := json.Marshal(outputs); strings.Contains(string(b), "private.jpg") || strings.Contains(string(b), "local-test-secret") {
		t.Fatal("unnecessary data leaked")
	}
}

func TestModelChatHistoryKeepsTurnsButIsolatesPrivate(t *testing.T) {
	h := []modelTurn{{Prompt: "第一轮", Answer: "好了", Status: "done"}, {Prompt: "私密轮次", Answer: "private.jpg", Status: "done", Private: true}, {Prompt: "未成功", Status: "error"}}
	msgs := modelHistoryForProvider(h, false)
	payload, _ := json.Marshal(msgs)
	s := string(payload)
	if !strings.Contains(s, "第一轮") || !strings.Contains(s, "好了") || strings.Contains(s, "私密") || strings.Contains(s, "未成功") {
		t.Fatalf("history leak or missing turns: %s", s)
	}
	msgs = modelHistoryForProvider(h, true)
	payload, _ = json.Marshal(msgs)
	if !strings.Contains(string(payload), "私密") {
		t.Fatal("explicit continuity omitted")
	}
}
