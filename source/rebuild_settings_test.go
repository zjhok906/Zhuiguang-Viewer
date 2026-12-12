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
