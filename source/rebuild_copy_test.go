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
