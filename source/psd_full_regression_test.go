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
	"image"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func fixturePSDPrecision(t *testing.T, name string, depth uint16, mergedFlag int, thumb bool) {
	t.Helper()
	data := new(bytes.Buffer)
	put16 := func(n uint16) { var b [2]byte; be.PutUint16(b[:], n); data.Write(b[:]) }
	put32 := func(n uint32) { var b [4]byte; be.PutUint32(b[:], n); data.Write(b[:]) }
	resource := func(id uint16, p []byte) {
		data.WriteString("8BIM")
		put16(id)
		put16(0)
		put32(uint32(len(p)))
		data.Write(p)
		if len(p)&1 != 0 {
			data.WriteByte(0)
		}
	}
	if thumb {
		j := testThumb(t)
		h := make([]byte, 28)
		be.PutUint32(h, 1)
		be.PutUint32(h[20:], uint32(len(j)))
		resource(1036, append(h, j...))
	}
	if mergedFlag >= 0 {
		resource(1057, []byte{0, 0, 0, 1, byte(mergedFlag), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1})
	}
	res := append([]byte(nil), data.Bytes()...)
	data.Reset()
	data.WriteString("8BPS")
	put16(1)
	data.Write(make([]byte, 6))
	put16(3)
	put32(240)
	put32(320)
	put16(depth)
	put16(3)
	put32(0)
	put32(uint32(len(res)))
	data.Write(res)
	put32(0)
	put16(0)
	for _, v := range []byte{235, 15, 30} {
		for p := 0; p < 320*240; p++ {
			data.WriteByte(v)
			if depth == 16 {
				data.WriteByte(0)
			}
		}
	}
	if e := os.WriteFile(name, data.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestRegressionPSDOriginalPrecisionAndNotPlaceholder(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "sixteen.psd")
	b := filepath.Join(dir, "placeholder.psd")
	fixturePSDPrecision(t, a, 16, 1, true)
	fixturePSDPrecision(t, b, 8, 0, true)
	h := routes("127.0.0.1:7770", "abc", dir, nil)
	get := func(p, s string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:7770/abc/api/image?"+url.Values{"p": {p}, "s": {s}}.Encode(), nil))
		return w
	}
	t.Run("thumbnail-first-then-full-16-bit", func(t *testing.T) {
		w := get(a, "192")
		if w.Code != 200 || w.Header().Get("X-Image-Source") != "preview" {
			t.Fatalf("grid: %d %s", w.Code, w.Header().Get("X-Image-Source"))
		}
		w = get(a, "0")
		im, _, e := image.Decode(w.Body)
		if e != nil || w.Code != 200 || w.Header().Get("X-Image-Source") != "psd-merged" || im.Bounds().Dx() != 320 || im.Bounds().Dy() != 240 {
			t.Fatalf("full browse used %d %q, decoded=%v, error=%v", w.Code, w.Header().Get("X-Image-Source"), im != nil, e)
		}
		r, g, bl, _ := im.At(160, 120).RGBA()
		if r>>8 < 220 || g>>8 > 30 || bl>>8 > 45 {
			t.Fatalf("incorrect image content: %d %d %d", r>>8, g>>8, bl>>8)
		}
	})
	t.Run("explicit-false-cannot-masquerade-as-original", func(t *testing.T) {
		if w := get(b, "0"); w.Code == 200 && w.Header().Get("X-Image-Source") != "preview" {
			t.Fatalf("placeholder mislabeled %s", w.Header().Get("X-Image-Source"))
		}
		if _, err := rebuildConvertImage(b, "jpg", 95, rebuildBatchParams{}); err == nil {
			t.Fatal("export accepted a placeholder")
		}
	})
}

func TestRegressionPSDRebuildSimpleRasterWithoutMerged(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "plain-layer.psd")
	fixturePSDPrecision(t, p, 8, 0, true)
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	// Independently generated top layer record: normal opacity RGB, no masks.
	var layer bytes.Buffer
	word := func(n uint16) { var b [2]byte; be.PutUint16(b[:], n); layer.Write(b[:]) }
	dword := func(n uint32) { var b [4]byte; be.PutUint32(b[:], n); layer.Write(b[:]) }
	const w, h = 320, 240
	word(1)
	for _, n := range []uint32{0, 0, h, w} {
		dword(n)
	}
	word(3)
	for _, id := range []uint16{0, 1, 2} {
		word(id)
		dword(w*h + 2)
	}
	layer.WriteString("8BIMnorm")
	layer.Write([]byte{255, 0, 0, 0})
	dword(12)
	dword(0)
	dword(0)
	layer.Write([]byte{1, 'L', 0, 0})
	for _, v := range []byte{200, 24, 40} {
		word(0)
		layer.Write(bytes.Repeat([]byte{v}, w*h))
	}
	index := 34 + int(be.Uint32(raw[30:34]))
	var section bytes.Buffer
	for _, n := range []uint32{uint32(layer.Len() + 8), uint32(layer.Len())} {
		var b [4]byte
		be.PutUint32(b[:], n)
		section.Write(b[:])
	}
	section.Write(layer.Bytes())
	section.Write([]byte{0, 0, 0, 0})
	merged := append([]byte(nil), raw[index+4:]...)
	for n := 2; n < len(merged); n++ {
		merged[n] = 255
	}
	p2 := append(append(append([]byte{}, raw[:index]...), section.Bytes()...), merged...)
	if err = os.WriteFile(p, p2, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := rebuildConvertImage(p, "jpg", 95, rebuildBatchParams{})
	if err != nil {
		t.Fatal(err)
	}
	check := func(b []byte) {
		i, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r, g, bl, _ := i.At(160, 120).RGBA()
		if i.Bounds().Dx() != w || i.Bounds().Dy() != h || r>>8 < 185 || g>>8 > 40 || bl>>8 > 60 {
			t.Fatalf("not real pixels: %s %d %d %d", i.Bounds(), r>>8, g>>8, bl>>8)
		}
	}
	check(b)
	route := routes("127.0.0.1:7770", "abc", dir, nil)
	q := url.Values{"p": {p}, "s": {"0"}}
	out := httptest.NewRecorder()
	route.ServeHTTP(out, httptest.NewRequest("GET", "http://127.0.0.1:7770/abc/api/image?"+q.Encode(), nil))
	if out.Code != 200 || out.Header().Get("X-Image-Source") != "psd-layers" {
		t.Fatalf("view: %d, %s", out.Code, out.Header().Get("X-Image-Source"))
	}
	check(out.Body.Bytes())
}
