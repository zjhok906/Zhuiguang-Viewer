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

func TestCollectionsDoNotChangeImages(t *testing.T) {
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", t.TempDir())
	albumDir := t.TempDir()
	src := filepath.Join(albumDir, "a.jpg")
	if e := os.WriteFile(src, []byte("untouched"), 0600); e != nil {
		t.Fatal(e)
	}
	host := "127.0.0.1:7770"
	request := func(method, body string) map[string]any {
		h := routes(host, "abc", albumDir, nil)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://"+host+"/abc/api/collections", bytes.NewBufferString(body))
		r.Header.Set("Origin", "http://"+host)
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %d %s", method, w.Code, w.Body)
		}
		a := map[string]any{}
		if e := json.Unmarshal(w.Body.Bytes(), &a); e != nil {
			t.Fatal(e)
		}
		return a
	}
	send := func(args map[string]any) map[string]any {
		b, _ := json.Marshal(args)
		return request("POST", string(b))
	}
	send(map[string]any{"op": "favorite-add", "path": albumDir})
	send(map[string]any{"op": "album-create", "album": "样图"})
	send(map[string]any{"op": "album-add", "album": "样图", "paths": []string{src, src}})
	state := request("GET", "")
	fav, ok := state["favorites"].([]any)
	if !ok || len(fav) != 1 {
		t.Fatal(state)
	}
	a := state["albums"].([]any)[0].(map[string]any)["paths"].([]any)
	if len(a) != 1 || a[0] != src {
		t.Fatal(a)
	}
	send(map[string]any{"op": "album-remove", "album": "样图", "path": src})
	send(map[string]any{"op": "album-delete", "album": "样图"})
	state = request("GET", "")
	if len(state["albums"].([]any)) != 0 {
		t.Fatal(state)
	}
	b, e := os.ReadFile(src)
	if e != nil || string(b) != "untouched" {
		t.Fatal(e)
	}
}
