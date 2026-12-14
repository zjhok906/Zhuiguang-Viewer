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
	"image"
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func testThumb(t *testing.T) []byte {
	t.Helper()
	b := new(bytes.Buffer)
	im := image.NewRGBA(image.Rect(0, 0, 80, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 80; x++ {
			im.Set(x, y, color.NRGBA{uint8(x * 2), uint8(y * 3), 80, 255})
		}
	}
	if e := jpeg.Encode(b, im, nil); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func fixturePSD(t *testing.T, name string, large bool) {
	t.Helper()
	thumb := testThumb(t)
	f, e := os.Create(name)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	wr := func(b []byte) {
		t.Helper()
		if _, e := f.Write(b); e != nil {
			t.Fatal(e)
		}
	}
	u32 := func(n uint32) { var q [4]byte; binary.BigEndian.PutUint32(q[:], n); wr(q[:]) }
	stub := make([]byte, 26)
	copy(stub, []byte("8BPS"))
	stub[5] = 1
	wr(stub)
	u32(0)
	skip := uint32(80 << 20)
	size := uint32(28 + len(thumb))
	all := uint32(12) + (size+1)&^1
	if large {
		all += 12 + skip
	}
	u32(all)
	if large {
		wr([]byte{'8', 'B', 'I', 'M', 0x04, 0x1c, 0, 0})
		u32(skip)
		if _, e = f.Seek(int64(skip), 1); e != nil {
			t.Fatal(e)
		}
	}
	wr([]byte{'8', 'B', 'I', 'M', 0x04, 0x0c, 0, 0})
	u32(size)
	head := make([]byte, 28)
	binary.BigEndian.PutUint32(head, 1)
	binary.BigEndian.PutUint32(head[20:], uint32(len(thumb)))
	wr(head)
	wr(thumb)
	if size%2 != 0 {
		wr([]byte{0})
	}
	if large {
		if e = f.Truncate(820 << 20); e != nil {
			t.Fatal(e)
		}
	}
}
func TestHugePSDAndBadNeighbor(t *testing.T) {
	dir := t.TempDir()
	big := filepath.Join(dir, "02-有预览的大图.psd")
	broken := filepath.Join(dir, "01-坏.psd")
	good := filepath.Join(dir, "03-好.psd")
	fixturePSD(t, big, true)
	fixturePSD(t, good, false)
	if e := os.WriteFile(broken, []byte("not a PSD"), 0600); e != nil {
		t.Fatal(e)
	}
	h := routes("127.0.0.1:7770", "abc", dir, nil)
	status := func(p string) (int, string) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1:7770/abc/api/image?"+url.Values{"p": {p}}.Encode(), nil)
		h.ServeHTTP(w, r)
		return w.Code, w.Header().Get("X-Image-Source")
	}
	for repeat := 0; repeat < 2; repeat++ {
		if n, _ := status(broken); n != 415 {
			t.Fatalf("bad PSD returned %d", n)
		}
	}
	if got, src := status(big); got != 200 || src != "preview" {
		t.Fatalf("valid 820MiB PSD: %d, %q", got, src)
	}
	if got, src := status(good); got != 200 || src != "preview" {
		t.Fatalf("healthy neighbor PSD: %d, %q", got, src)
	}
	fixturePSD(t, broken, false)
	if got, src := status(broken); got != 200 || src != "preview" {
		t.Fatalf("repaired PSD: %d, %q", got, src)
	}
}
