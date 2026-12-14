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
	"encoding/binary"
	"encoding/json"
	"image"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func testCompositePSD(t *testing.T, p string, planes [][]byte, mode uint16) []byte {
	t.Helper()
	var b bytes.Buffer
	wr := func(v any) {
		if e := binary.Write(&b, binary.BigEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	b.WriteString("8BPS")
	wr(uint16(1))
	b.Write(make([]byte, 6))
	wr(uint16(len(planes)))
	wr(uint32(2))
	wr(uint32(3))
	wr(uint16(8))
	wr(mode)
	wr(uint32(0))
	wr(uint32(28))
	b.WriteString("8BIM")
	wr(uint16(1005))
	wr(uint16(0))
	wr(uint32(16))
	wr(uint32(300 << 16))
	wr(uint16(1))
	wr(uint16(1))
	wr(uint32(300 << 16))
	wr(uint16(1))
	wr(uint16(1))
	wr(uint32(0))
	wr(uint16(0))
	for _, s := range planes {
		b.Write(s)
	}
	data := b.Bytes()
	if e := os.WriteFile(p, data, 0600); e != nil {
		t.Fatal(e)
	}
	return data
}
func TestOriginalButtonPSDConversion(t *testing.T) {
	dir := t.TempDir()
	jpegDir := filepath.Join(dir, "out")
	if e := os.Mkdir(jpegDir, 0700); e != nil {
		t.Fatal(e)
	}
	bad := filepath.Join(dir, "bad.psd")
	if e := os.WriteFile(bad, []byte("broken"), 0600); e != nil {
		t.Fatal(e)
	}
	flat := func(n byte) []byte { return bytes.Repeat([]byte{n}, 6) }
	input := filepath.Join(dir, "red.psd")
	src := testCompositePSD(t, input, [][]byte{flat(245), flat(12), flat(19)}, 3)
	testCompositePSD(t, filepath.Join(dir, "cmyk.psd"), [][]byte{flat(255), flat(4), flat(4), flat(255)}, 4)
	sentinel := filepath.Join(jpegDir, "red.jpg")
	if e := os.WriteFile(sentinel, []byte("old"), 0600); e != nil {
		t.Fatal(e)
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	req := map[string]any{"op": "convert", "dir": dir, "names": []string{"bad.psd", "red.psd", "cmyk.psd"}, "format": "jpg", "quality": 95, "output": "out"}
	fire := func(endpoint string) map[string]any {
		t.Helper()
		b, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+endpoint, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://"+host)
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s status %d: %s", endpoint, w.Code, w.Body)
		}
		var ans map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &ans); e != nil {
			t.Fatal(e)
		}
		return ans
	}
	plan := fire("plan")
	req["token"] = plan["token"]
	run := fire("run")
	if run["ok"] != float64(2) {
		t.Fatalf("wanted 2 successes and a named bad file, got %+v", run)
	}
	outNames := map[string]bool{"red-2.jpg": true, "cmyk.jpg": true}
	for n := range outNames {
		b, e := os.ReadFile(filepath.Join(jpegDir, n))
		if e != nil {
			t.Fatal(e)
		}
		im, typ, e := image.Decode(bytes.NewReader(b))
		if e != nil || typ != "jpeg" || im.Bounds().Dx() != 3 || im.Bounds().Dy() != 2 {
			t.Fatalf("%s output not full-size JPEG: %v", n, e)
		}
		r, g, bv, _ := im.At(0, 0).RGBA()
		if r < 55000 || g > 9000 || bv > 9000 {
			t.Fatalf("%s red got %d,%d,%d", n, r, g, bv)
		}
		at := bytes.Index(b, []byte("JFIF\x00"))
		if at < 0 || b[at+7] != 1 || binary.BigEndian.Uint16(b[at+8:at+10]) != 300 || binary.BigEndian.Uint16(b[at+10:at+12]) != 300 {
			t.Fatalf("%s missing 300 DPI", n)
		}
	}
	b, e := os.ReadFile(input)
	if e != nil || !bytes.Equal(b, src) {
		t.Fatal("source touched")
	}
	b, e = os.ReadFile(sentinel)
	if e != nil || string(b) != "old" {
		t.Fatal("existing output overwritten")
	}
}
func TestReferenceInterfaceAssets(t *testing.T) {
	host := "127.0.0.1:7770"
	h := routes(host, "abc", "", nil)
	for _, name := range []string{"shortcuts.js", "appearance.js", "collections.js", "logo.svg"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/abc/"+name, nil))
		if w.Code != 200 || w.Body.Len() < 200 {
			t.Fatalf("%s missing: %d len %d", name, w.Code, w.Body.Len())
		}
	}
}
func TestViewReadsOriginalPSDComposite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.psd")
	testCompositePSD(t, path, [][]byte{{1, 50, 90, 100, 150, 190}, {10, 15, 20, 25, 30, 35}, {0, 30, 60, 80, 120, 180}}, 3)
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/abc/api/image?p="+url.QueryEscape(path)+"&s=0", nil))
	if w.Code != 200 || w.Header().Get("X-Image-Source") != "psd-merged" {
		t.Fatalf("full PSD result: %d %s", w.Code, w.Header().Get("X-Image-Source"))
	}
	im, _, err := image.Decode(w.Body)
	if err != nil || im.Bounds().Dx() != 3 || im.Bounds().Dy() != 2 {
		t.Fatalf("size or decode fails: %v", err)
	}
}
