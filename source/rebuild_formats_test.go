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
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestReferenceCommonFormatConversion(t *testing.T) {
	src := t.TempDir()
	rgba := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	rgba.SetNRGBA(2, 2, color.NRGBA{237, 12, 16, 255})
	var b bytes.Buffer
	if e := png.Encode(&b, rgba); e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(src, "alpha.png")
	pngData := testPNGPhysical(b.Bytes(), 11811, 11811)
	if e := os.WriteFile(p, pngData, 0600); e != nil {
		t.Fatal(e)
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", src, nil)
	request := func(conf map[string]any) {
		for _, step := range []string{"plan", "run"} {
			b, _ := json.Marshal(conf)
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+step, bytes.NewReader(b))
			r.Header.Set("Origin", "http://"+host)
			h.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("%s got %d: %s", step, w.Code, w.Body)
			}
			var result map[string]any
			json.Unmarshal(w.Body.Bytes(), &result)
			if step == "plan" {
				conf["token"] = result["token"]
			}
			if step == "run" && result["ok"] != float64(1) {
				t.Fatalf("%+v", result)
			}
		}
	}
	request(map[string]any{"op": "convert", "dir": src, "names": []string{"alpha.png"}, "format": "jpg", "output": "made-jpg", "quality": 100})
	p2 := filepath.Join(src, "made-jpg", "alpha.jpg")
	jd, e := os.ReadFile(p2)
	if e != nil {
		t.Fatal(e)
	}
	im, e := jpeg.Decode(bytes.NewReader(jd))
	if e != nil || im.Bounds() != rgba.Bounds() {
		t.Fatal("JPEG dimensions", e)
	}
	at := bytes.Index(jd, []byte("JFIF\x00"))
	if at < 0 || jd[at+7] != 1 || be.Uint16(jd[at+8:at+10]) != 300 {
		t.Fatal("JPEG DPI not kept")
	}
	rr, gg, bb, _ := im.At(0, 0).RGBA()
	if rr < 50000 || gg < 50000 || bb < 50000 {
		t.Fatalf("transparent pixels should flatten to white: %d,%d,%d", rr, gg, bb)
	}
	jsrc := filepath.Join(src, "back.jpg")
	if e = os.WriteFile(jsrc, jd, 0600); e != nil {
		t.Fatal(e)
	}
	request(map[string]any{"op": "convert", "dir": src, "names": []string{"back.jpg"}, "format": "png", "output": "made-png", "quality": 95})
	out, e := os.ReadFile(filepath.Join(src, "made-png", "back.png"))
	if e != nil {
		t.Fatal(e)
	}
	q := bytes.Index(out, []byte("pHYs"))
	if q < 0 || be.Uint32(out[q+4:q+8]) != 11811 {
		t.Fatal("PNG DPI not kept")
	}
	same, e := os.ReadFile(p)
	if e != nil || !bytes.Equal(same, pngData) {
		t.Fatal("source was changed")
	}
}

// PNG physical-resolution sample for 300 DPI; encoded CRC for a known fixture.
func testPNGPhysical(base []byte, x, y uint32) []byte {
	p := []byte{0, 0, 0, 9, 'p', 'H', 'Y', 's', 0, 0, 46, 35, 0, 0, 46, 35, 1, 120, 165, 63, 118}
	return append(append(append([]byte{}, base[:33]...), p...), base[33:]...)
}

func TestPSDWithoutEmbeddedThumbCanBrowse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "photo.psd")
	testCompositePSD(t, path, [][]byte{{10, 20, 30, 40, 50, 60}, {90, 80, 70, 60, 50, 40}, {15, 30, 15, 30, 15, 30}}, 3)
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/abc/api/image?p="+url.QueryEscape(path)+"&s=240", nil))
	if w.Code != 200 || w.Header().Get("X-Image-Source") != "psd-merged-thumb" {
		t.Fatalf("thumb %d, source %q", w.Code, w.Header().Get("X-Image-Source"))
	}
}

func TestReferenceResizeRotatePreserveRecordedDPI(t *testing.T) {
	dir := t.TempDir()
	im := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 8; x++ {
			im.SetNRGBA(x, y, color.NRGBA{uint8(20 * x), uint8(50 * y), 200, 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "example.png"), testPNGPhysical(b.Bytes(), 11811, 11811), 0600); e != nil {
		t.Fatal(e)
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", dir, nil)
	examples := []struct {
		op, fmt string
		params  map[string]any
		dx, dy  int
	}{
		{"resize", "same", map[string]any{"percent": 50}, 4, 2},
		{"rotate", "same", map[string]any{"transform": "rotate90"}, 4, 8},
		{"resize", "png", map[string]any{"width": 4, "height": 4, "exact": true}, 4, 4},
	}
	for i, example := range examples {
		out := fmt.Sprintf("out-%d", i)
		args := map[string]any{"op": example.op, "dir": dir, "names": []string{"example.png"}, "format": example.fmt, "output": out, "quality": 95}
		for k, v := range example.params {
			args[k] = v
		}
		for _, step := range []string{"plan", "run"} {
			data, _ := json.Marshal(args)
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+step, bytes.NewReader(data))
			r.Header.Set("Origin", "http://"+host)
			h.ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("%s %s: %d %s", example.op, step, w.Code, w.Body)
			}
			var res map[string]any
			if e := json.Unmarshal(w.Body.Bytes(), &res); e != nil {
				t.Fatal(e)
			}
			if step == "plan" {
				args["token"] = res["token"]
			} else if res["ok"] != float64(1) {
				t.Fatal(res)
			}
		}
		result, e := os.ReadFile(filepath.Join(dir, out, "example.png"))
		if e != nil {
			t.Fatal(e)
		}
		im, e := png.Decode(bytes.NewReader(result))
		if e != nil || im.Bounds().Dx() != example.dx || im.Bounds().Dy() != example.dy {
			t.Fatalf("%s size: %v %v", example.op, im, e)
		}
		at := bytes.Index(result, []byte("pHYs"))
		if at < 0 || be.Uint32(result[at+4:at+8]) != 11811 {
			t.Fatal("print size setting lost")
		}
		if example.op == "rotate" {
			r, g, _, _ := im.At(3, 7).RGBA()
			if r != 140*257 || g != 0 {
				t.Fatal("not clockwise rotation", r, g)
			}
		}
	}
}
func TestRestoreBMPAndTIFFExport(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "fixture.psd")
	flat := func(n byte) []byte { return bytes.Repeat([]byte{n}, 6) }
	testCompositePSD(t, p, [][]byte{flat(245), flat(12), flat(19)}, 3)
	for _, format := range []string{"bmp", "tif", "webp"} {
		data, e := rebuildConvertImage(p, format, 92, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		if format == "bmp" {
			if string(data[:2]) != "BM" || binary.LittleEndian.Uint32(data[38:42]) != 11811 {
				t.Fatal("BMP format/DPI lost")
			}
		} else if format == "webp" {
			if !bytes.HasPrefix(data, []byte("RIFF")) || !bytes.Contains(data, []byte("EXIF")) {
				t.Fatal("WebP DPI absent")
			}
		} else {
			if !bytes.HasPrefix(data, []byte("II")) && !bytes.HasPrefix(data, []byte("MM")) {
				t.Fatal("TIFF format missing")
			}
		}
		im, _, e := image.Decode(bytes.NewReader(data))
		if e != nil || im.Bounds().Dx() != 3 || im.Bounds().Dy() != 2 {
			t.Fatalf("%s: %v", format, e)
		}
		dst := filepath.Join(dir, "again."+format)
		if e = os.WriteFile(dst, data, 0600); e != nil {
			t.Fatal(e)
		}
		jpegData, e := rebuildConvertImage(dst, "jpg", 92, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		at := bytes.Index(jpegData, []byte("JFIF\x00"))
		if at < 0 || be.Uint16(jpegData[at+8:at+10]) != 300 {
			t.Fatalf("%s DPI lost across round trip", format)
		}
	}
}

func TestCompressedPhotoshopComposite(t *testing.T) {
	for _, kind := range []uint16{2, 3} {
		d := t.TempDir()
		path := filepath.Join(d, "zip.psd")
		flat := func(n byte) []byte { return bytes.Repeat([]byte{n}, 6) }
		orig := testCompositePSD(t, path, [][]byte{flat(240), flat(10), flat(20)}, 3)
		data := append([]byte(nil), orig[:len(orig)-20]...)
		data = append(data, 0, byte(kind))
		var encoded bytes.Buffer
		z := zlib.NewWriter(&encoded)
		for _, value := range []byte{240, 10, 20} {
			for line := 0; line < 2; line++ {
				row := []byte{value, value, value}
				if kind == 3 {
					row[1], row[2] = 0, 0
				}
				if _, e := z.Write(row); e != nil {
					t.Fatal(e)
				}
			}
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
		data = append(data, encoded.Bytes()...)
		if e := os.WriteFile(path, data, 0600); e != nil {
			t.Fatal(e)
		}
		o, e := encodePSDFile(path, 95)
		if e != nil {
			t.Fatal(kind, e)
		}
		im, _, e := image.Decode(bytes.NewReader(o))
		if e != nil {
			t.Fatal(e)
		}
		r, g, b, a := im.At(2, 1).RGBA()
		if r < 58000 || g > 8000 || b > 8000 || a != 65535 {
			t.Fatal(kind, r, g, b, a)
		}
	}
}
