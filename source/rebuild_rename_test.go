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
