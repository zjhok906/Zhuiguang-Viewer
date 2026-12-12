package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestOriginalRenameWithoutLateOverwrite(t *testing.T) {
	dir := t.TempDir()
	n := []string{"alpha.png", "beta.jpg"}
	for i, s := range n {
		if e := os.WriteFile(filepath.Join(dir, s), []byte{byte(80 + i)}, 0600); e != nil {
			t.Fatal(e)
		}
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	args := map[string]any{"op": "rename", "dir": dir, "names": n, "pattern": "photo-###-*", "start": 9, "casing": "upper"}
	ask := func(step string) map[string]any {
		t.Helper()
		b, _ := json.Marshal(args)
		r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+step, bytes.NewReader(b))
		r.Header.Set("Origin", "http://"+host)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s %d %s", step, w.Code, w.Body)
		}
		m := map[string]any{}
		if e := json.Unmarshal(w.Body.Bytes(), &m); e != nil {
			t.Fatal(e)
		}
		return m
	}
	plan := ask("plan")
	args["token"] = plan["token"]
	goal := filepath.Join(dir, "PHOTO-009-ALPHA.png")
	occupied := filepath.Join(dir, "PHOTO-010-BETA.jpg")
	if e := os.WriteFile(occupied, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	out := ask("run")
	if out["ok"] != float64(1) {
		t.Fatal(out)
	}
	if _, e := os.Stat(filepath.Join(dir, n[0])); !os.IsNotExist(e) {
		t.Fatal("renamed source left behind", e)
	}
	for path, want := range map[string]string{goal: "P", occupied: "existing", filepath.Join(dir, n[1]): "Q"} {
		b, e := os.ReadFile(path)
		if e != nil || string(b) != want {
			t.Fatalf("%s: %q, %v", path, b, e)
		}
	}
}
