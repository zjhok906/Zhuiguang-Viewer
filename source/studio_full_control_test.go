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
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestStudioAssistantControlInventory(t *testing.T) {
	for _, op := range []string{"step", "tone", "crop", "lock", "place", "paper", "reflow", "auto", "new", "add", "remove", "color", "reference-group", "size", "copies", "undo", "job-save", "job-load", "template-save", "template-load", "export"} {
		if !studioMCPAllowed(studioCommand{Op: op}) {
			t.Errorf("assistant cannot request %q", op)
		}
	}
	for _, op := range []string{"assistant", "shell", "unknown"} {
		if studioMCPAllowed(studioCommand{Op: op}) {
			t.Errorf("assistant can request forbidden %q", op)
		}
	}
}

func TestStudioBridgeApprovalBindsRequestAndSession(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", filepath.Join(dir, "config"))
	srv := routes("127.0.0.1:8092", "only", dir, nil)
	base := "http://127.0.0.1:8092"
	request := func(method, leaf, origin, token string, payload any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(payload)
		r := httptest.NewRequest(method, base+"/only/api/"+leaf, bytes.NewReader(b))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}
	expect := func(g *httptest.ResponseRecorder, code int) {
		t.Helper()
		if g.Code != code {
			t.Fatalf("wanted %d got %d %s", code, g.Code, g.Body.String())
		}
	}
	expect(request("POST", "studio", base, "", map[string]any{"op": "assistant", "enabled": true, "expected": 0, "request": "enable"}), 200)
	p, _ := studioBridgePath()
	var b studioBridge
	if e := readRebuildPrefs(p, &b); e != nil {
		t.Fatal(e)
	}
	payload := map[string]any{"op": "new", "expected": 1, "request": "ask"}
	expect(request("POST", "studio-bridge", "", b.Token, payload), 202)
	g := request("GET", "studio-approval", base, "", nil)
	expect(g, 200)
	var pending []struct{ ID string }
	if e := json.Unmarshal(g.Body.Bytes(), &pending); e != nil || len(pending) != 1 || pending[0].ID == "" {
		t.Fatalf("approval: %s", g.Body.String())
	}
	expect(request("POST", "studio-approval", "", b.Token, map[string]any{"id": pending[0].ID, "allow": true}), 403)
	expect(request("POST", "studio-approval", base, "", map[string]any{"id": pending[0].ID, "allow": true}), 200)
	payload["name"] = "not approved"
	expect(request("POST", "studio-bridge", "", b.Token, payload), 409)
	delete(payload, "name")
	expect(request("POST", "studio-bridge", "", b.Token, payload), 200)
	expect(request("POST", "studio-bridge", "", b.Token, payload), 200)
	expect(request("POST", "studio", base, "", map[string]any{"op": "assistant", "enabled": false, "expected": 2, "request": "disable"}), 200)
	expect(request("POST", "studio-bridge", "", b.Token, payload), 403)
}

func TestViewerControlUsesLiveWindowAndCannotApproveItself(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", filepath.Join(dir, "config"))
	base := "http://127.0.0.1:8092"
	h := routes("127.0.0.1:8092", "only", dir, nil)
	run := func(method, route, origin, token string, p any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(p)
		r := httptest.NewRequest(method, base+"/only/api/"+route, bytes.NewReader(b))
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	check := func(w *httptest.ResponseRecorder, n int) {
		t.Helper()
		if w.Code != n {
			t.Fatalf("wanted %d got %d %s", n, w.Code, w.Body.String())
		}
	}
	check(run("POST", "studio", base, "", map[string]any{"op": "assistant", "enabled": true, "expected": 0, "request": "enable"}), 200)
	p, _ := studioBridgePath()
	var b studioBridge
	if e := readRebuildPrefs(p, &b); e != nil {
		t.Fatal(e)
	}
	check(run("GET", "app-ui?target=viewer", "", "", nil), 200)
	input := map[string]any{"target": "viewer", "op": "state", "request": "state1"}
	check(run("POST", "studio-bridge?tool=ui", "", b.Token, input), 202)
	g := run("GET", "app-ui?target=viewer", "", "", nil)
	check(g, 200)
	var job struct {
		ID      string
		Command map[string]any
	}
	if e := json.Unmarshal(g.Body.Bytes(), &job); e != nil || job.Command["op"] != "state" {
		t.Fatalf("job: %s", g.Body.String())
	}
	check(run("POST", "app-ui", "", b.Token, map[string]any{"id": job.ID, "result": "spoof"}), 403)
	check(run("POST", "app-ui", base, "", map[string]any{"id": job.ID, "result": map[string]string{"active": "合影.psd"}}), 200)
	g = run("POST", "studio-bridge?tool=ui", "", b.Token, input)
	check(g, 200)
	if !bytes.Contains(g.Body.Bytes(), []byte("合影.psd")) {
		t.Fatal(g.Body.String())
	}
	check(run("POST", "studio-bridge?tool=ui", "", b.Token, map[string]any{"target": "viewer", "op": "evaluate", "request": "arbitrary"}), 400)
	check(run("POST", "studio-bridge?tool=ui", "", b.Token, map[string]any{"target": "viewer", "op": "click", "id": "assistantFull", "request": "privileged"}), 400)
}

func TestStudioAsyncRouteKeepsSameCommandResult(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", filepath.Join(dir, "config"))
	base := "http://127.0.0.1:8092"
	h := routes("127.0.0.1:8092", "only", dir, nil)
	req := func(q, token string, data any) *httptest.ResponseRecorder {
		b, _ := json.Marshal(data)
		r := httptest.NewRequest("POST", base+"/only/api/"+q, bytes.NewReader(b))
		if token == "" {
			r.Header.Set("Origin", base)
		} else {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if a := req("studio", "", map[string]any{"op": "assistant", "enabled": true, "expected": 0, "request": "enable"}); a.Code != 200 {
		t.Fatal(a.Body.String())
	}
	p, _ := studioBridgePath()
	var k studioBridge
	_ = readRebuildPrefs(p, &k)
	cmd := map[string]any{"op": "paper", "w": 210, "h": 297, "dpi": 150, "expected": 1, "request": "long"}
	url := "studio-bridge?tool=async"
	a := req(url, k.Token, cmd)
	if a.Code != 202 || !bytes.Contains(a.Body.Bytes(), []byte("processing")) {
		t.Fatalf("start: %d %s", a.Code, a.Body)
	}
	for i := 0; i < 75 && a.Code == 202; i++ {
		time.Sleep(10 * time.Millisecond)
		a = req(url, k.Token, cmd)
	}
	if a.Code != 200 {
		t.Fatalf("end: %d %s", a.Code, a.Body)
	}
	b := req(url, k.Token, cmd)
	if b.Code != 200 || a.Body.String() != b.Body.String() {
		t.Fatalf("retry differs: %d %s", b.Code, b.Body)
	}
	cmd["dpi"] = 600
	if z := req(url, k.Token, cmd); z.Code != 409 {
		t.Fatalf("changed duplicate: %d %s", z.Code, z.Body)
	}
}

func TestStudioFineAngleAndColorResetDoNotUndoGeometry(t *testing.T) {
	s := studioNew()
	s.state.Items = []studioAsset{{ID: "photo-1", Adjust: studioNeutral()}}
	state, e := s.edit(t.Context(), studioCommand{Op: "tone", ID: "photo-1", Mode: "straight", Value: 2.5})
	if e != nil || state.Items[0].Adjust.Straight != 2.5 {
		t.Fatalf("fine rotation not applied: %v %v", state.Items[0].Adjust.Straight, e)
	}
	s.state = state
	state, e = s.edit(t.Context(), studioCommand{Op: "tone", ID: "photo-1", Mode: "rotate"})
	if e != nil {
		t.Fatal(e)
	}
	s.state = state
	s.state.Items[0].Adjust.Y = 3
	state, e = s.edit(t.Context(), studioCommand{Op: "tone", ID: "photo-1", Mode: "reset-tone"})
	if e != nil || state.Items[0].Adjust.Straight != 2.5 || state.Items[0].Adjust.Angle != 90 || state.Items[0].Adjust.Y != 0 {
		t.Fatalf("reset color changed geometry: %+v %v", state.Items[0].Adjust, e)
	}
}
