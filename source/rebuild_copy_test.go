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
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceSelectedCopyAndCreateFolder(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "copies")
	for _, n := range []string{"one.jpg", "stay.jpg"} {
		if e := os.WriteFile(filepath.Join(dir, n), []byte(n+" data"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	post := func(path string, m map[string]any, want int) map[string]any {
		t.Helper()
		buf, _ := json.Marshal(m)
		r := httptest.NewRequest("POST", "http://"+host+"/abc/api/"+path, bytes.NewReader(buf))
		r.Header.Set("Origin", "http://"+host)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s status %d: %s", path, w.Code, w.Body)
		}
		a := map[string]any{}
		if want == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &a); e != nil {
				t.Fatal(e)
			}
		}
		return a
	}
	post("folder/create", map[string]any{"dir": dir, "name": "copies"}, 200)
	post("folder/create", map[string]any{"dir": dir, "name": "copies"}, 409)
	post("folder/create", map[string]any{"dir": dir, "name": "../oops"}, 400)
	if e := os.WriteFile(filepath.Join(folder, "stay.jpg"), []byte("original target"), 0600); e != nil {
		t.Fatal(e)
	}
	body := map[string]any{"op": "copy", "dir": dir, "names": []string{"one.jpg", "stay.jpg"}, "destination": folder}
	response := post("batch/plan", body, 200)
	body["token"] = response["token"]
	result := post("batch/run", body, 200)
	if result["ok"] != float64(1) {
		t.Fatalf("unexpected %+v", result)
	}
	post("batch/run", body, 409)
	for p, want := range map[string]string{filepath.Join(dir, "one.jpg"): "one.jpg data", filepath.Join(dir, "stay.jpg"): "stay.jpg data", filepath.Join(folder, "one.jpg"): "one.jpg data", filepath.Join(folder, "stay.jpg"): "original target"} {
		b, e := os.ReadFile(p)
		if e != nil || string(b) != want {
			t.Fatalf("bad data: %s %s %v", p, b, e)
		}
	}
	delete(body, "token")
	body["destination"] = dir
	post("batch/plan", body, 400)
}

func TestMoveOnlyDeletesVerifiedSources(t *testing.T) {
	d := t.TempDir()
	dest := filepath.Join(d, "destination")
	if e := os.Mkdir(dest, 0700); e != nil {
		t.Fatal(e)
	}
	files := map[string]string{filepath.Join(d, "one.jpg"): "copy me", filepath.Join(d, "occupied.jpg"): "keep source", filepath.Join(dest, "occupied.jpg"): "do not replace"}
	for n, v := range files {
		if e := os.WriteFile(n, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", d, nil)
	params := map[string]any{"op": "move", "dir": d, "names": []string{"one.jpg", "occupied.jpg"}, "destination": dest}
	for _, step := range []string{"plan", "run"} {
		b, _ := json.Marshal(params)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+step, bytes.NewReader(b))
		r.Header.Set("Origin", "http://"+host)
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("move %s: %d %s", step, w.Code, w.Body)
		}
		var x map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &x); e != nil {
			t.Fatal(e)
		}
		if step == "plan" {
			params["token"] = x["token"]
		} else if x["ok"] != float64(1) {
			t.Fatal(x)
		}
	}
	if _, e := os.Stat(filepath.Join(d, "one.jpg")); !os.IsNotExist(e) {
		t.Fatal("verified source not moved")
	}
	for n, v := range map[string]string{filepath.Join(dest, "one.jpg"): "copy me", filepath.Join(d, "occupied.jpg"): "keep source", filepath.Join(dest, "occupied.jpg"): "do not replace"} {
		b, e := os.ReadFile(n)
		if e != nil || string(b) != v {
			t.Fatal(n, e)
		}
	}
}
