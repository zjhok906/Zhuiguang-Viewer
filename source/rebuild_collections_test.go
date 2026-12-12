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
