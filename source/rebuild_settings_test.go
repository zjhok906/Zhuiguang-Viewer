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
	"testing"
)

func TestOriginalSettingsPersistAcrossOpens(t *testing.T) {
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", t.TempDir())
	host := "127.0.0.1:7770"
	send := func(hf func() bool, method, path, s string) map[string]any {
		t.Helper()
		h := routes(host, "abc", "", nil)
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "http://"+host+"/abc/api/"+path, bytes.NewBufferString(s))
		if hf() {
			r.Header.Set("Origin", "http://"+host)
		}
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d, %s", method, path, w.Code, w.Body)
		}
		ret := map[string]any{}
		if e := json.Unmarshal(w.Body.Bytes(), &ret); e != nil {
			t.Fatal(e)
		}
		return ret
	}
	origin := func() bool { return true }
	if theme := send(origin, "GET", "appearance", "")["theme"]; theme != "system" {
		t.Fatal(theme)
	}
	send(origin, "POST", "appearance", `{"theme":"dark"}`)
	send(origin, "POST", "appearance", `{"folderWidth":320}`)
	if a := send(origin, "GET", "appearance", ""); a["theme"] != "dark" || a["folderWidth"] != float64(320) {
		t.Fatal(a)
	}
	send(origin, "POST", "shortcuts", `{"zoom-plus":"ctrl+q"}`)
	if a := send(origin, "GET", "shortcuts", ""); a["zoom-plus"] != "ctrl+q" {
		t.Fatal(a)
	}
	send(origin, "POST", "shortcuts", `{}`)
	if a := send(origin, "GET", "shortcuts", ""); len(a) != 0 {
		t.Fatal(a)
	}
}
