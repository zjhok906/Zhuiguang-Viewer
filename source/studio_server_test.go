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
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioSingleRouteEndToEnd(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", filepath.Join(dir, "config"))
	im := image.NewNRGBA(image.Rect(0, 0, 100, 130))
	for y := 0; y < 130; y++ {
		for x := 0; x < 100; x++ {
			im.SetNRGBA(x, y, color.NRGBA{190, 155, 118, 255})
		}
	}
	photo := filepath.Join(dir, "a.png")
	f, e := os.Create(photo)
	if e != nil {
		t.Fatal(e)
	}
	png.Encode(f, im)
	f.Close()
	orig, _ := os.ReadFile(photo)
	srv := routes("127.0.0.1:8092", "only", dir, nil)
	call := func(h http.Handler, method, p string, input any, code int) *httptest.ResponseRecorder {
		bytesIn, _ := json.Marshal(input)
		r := httptest.NewRequest(method, "http://127.0.0.1:8092/only/"+p, bytes.NewReader(bytesIn))
		if method == "POST" {
			r.Header.Set("Origin", "http://127.0.0.1:8092")
		}
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		if rr.Code != code {
			t.Fatalf("%s %s: got %d wanted %d: %s", method, p, rr.Code, code, rr.Body.String())
		}
		return rr
	}
	type Snapshot struct {
		Revision  uint64
		Auto      bool
		Items     []struct{ ID string }
		PageCount int
	}
	state := func(rr *httptest.ResponseRecorder) Snapshot {
		var s Snapshot
		if err := json.Unmarshal(rr.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := state(call(srv, "GET", "api/studio", nil, 200))
	if s.Auto {
		t.Fatal("default auto should be off")
	}
	s = state(call(srv, "POST", "api/studio", map[string]any{"op": "auto", "enabled": true, "expected": s.Revision, "request": "test-auto"}, 200))
	s = state(call(srv, "POST", "api/studio", map[string]any{"op": "add", "paths": []string{photo}, "expected": s.Revision, "request": "add"}, 200))
	if len(s.Items) != 1 || s.PageCount != 1 {
		t.Fatalf("bad state: %+v", s)
	}
	srv = routes("127.0.0.1:8092", "only", dir, nil)
	s = state(call(srv, "GET", "api/studio", nil, 200))
	if !s.Auto || len(s.Items) != 1 {
		t.Fatalf("state did not survive restart: %+v", s)
	}
	call(srv, "POST", "api/studio", map[string]any{"op": "paper", "expected": 0, "request": "stale", "w": 210, "h": 297}, 409)
	eBody := map[string]any{"op": "export", "dir": dir, "name": "job", "format": "png", "expected": s.Revision, "request": "export"}
	a := call(srv, "POST", "api/studio", eBody, 200)
	b := call(srv, "POST", "api/studio", eBody, 200)
	if a.Body.String() != b.Body.String() {
		t.Fatal("idempotent export did not return original receipt")
	}
	q, e := os.Open(filepath.Join(dir, "job-001.png"))
	if e != nil {
		t.Fatal(e)
	}
	defer q.Close()
	cfg, e := png.DecodeConfig(q)
	if e != nil || cfg.Width != 2480 || cfg.Height != 3508 {
		t.Fatalf("wrong export: %v %v", cfg, e)
	}
	raw, _ := os.ReadFile(photo)
	if !bytes.Equal(orig, raw) {
		t.Fatal("original modified")
	}
	pv := call(srv, "GET", fmt.Sprintf("api/studio/preview?id=%s", s.Items[0].ID), nil, 200)
	if _, e := io.Copy(io.Discard, pv.Body); e != nil {
		t.Fatal(e)
	}
}
