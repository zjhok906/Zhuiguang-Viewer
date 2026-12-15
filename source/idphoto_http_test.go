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
	"image/color"
	"image/jpeg"
	"net/http/httptest"
	"testing"
)

func idFixture(w, h int) []byte {
	i := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i.SetRGBA(x, y, color.RGBA{uint8(x*17 + y*7), uint8(y*19 + x*3), uint8(x * y), 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, i, &jpeg.Options{Quality: 95})
	return b.Bytes()
}
func TestIDHTTP(t *testing.T) {
	const origin = "http://127.0.0.1:1234"
	imageBytes := idFixture(1100, 1100)
	req := func(path, o string, data []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", origin+"/key/api/id-photo/"+path, bytes.NewReader(data))
		r.Header.Set("Origin", o)
		w := httptest.NewRecorder()
		routes("127.0.0.1:1234", "key", "", nil).ServeHTTP(w, r)
		return w
	}
	a := req("analyze", origin, imageBytes)
	var got idAnalysis
	if a.Code != 200 || json.Unmarshal(a.Body.Bytes(), &got) != nil || got.Width != 1100 || got.Height != 1100 || got.Kind != "jpeg" || len(got.Faces) != 0 {
		t.Fatalf("analyze: %d %.300s", a.Code, a.Body.String())
	}
	if q := req("analyze", "https://other.invalid", imageBytes); q.Code != 403 {
		t.Fatal(q.Code)
	}
	if q := req("export?id=uk-digital&kind=photo&unit=px&w=600&h=750&dpi=300&x=100&y=100&cw=720&ch=900", origin, imageBytes); q.Code != 200 {
		t.Fatalf("geometry-only export failed: %d %s", q.Code, q.Body.String())
	}
	q := req("export?id=custom&kind=sheet&paper=4x6&dpi=300&count=3&w=33&h=48&x=100&y=100&cw=594&ch=864", origin, imageBytes)
	if q.Code != 200 {
		t.Fatalf("sheet: %d %s", q.Code, q.Body.String())
	}
	c, typ, e := image.DecodeConfig(bytes.NewReader(q.Body.Bytes()))
	if e != nil || typ != "jpeg" || c.Width != 1200 || c.Height != 1800 {
		t.Fatalf("sheet: %+v %s %v", c, typ, e)
	}
	for _, tc := range []struct {
		name, query   string
		width, height int
		dpi           uint16
	}{
		{"A4 rounding at 150 dpi", "paper=a4&unit=mm&dpi=150&count=5&w=40.4&h=48&x=100&y=100&cw=606&ch=720", 1240, 1754, 150},
		{"A4 rounding at 300 dpi", "paper=a4&unit=mm&dpi=300&count=10&w=19.2&h=48&x=100&y=50&cw=384&ch=960", 2480, 3508, 300},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := req("export?id=custom&kind=sheet&"+tc.query, origin, imageBytes)
			b := r.Body.Bytes()
			if r.Code != 200 {
				t.Fatalf("expected exported sheet; HTTP %d %.180s", r.Code, b)
			}
			got, err := jpeg.Decode(bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds().Dx() != tc.width || got.Bounds().Dy() != tc.height {
				t.Fatalf("sheet dimensions=%v, want %dx%d", got.Bounds(), tc.width, tc.height)
			}
			if len(b) < 20 || !bytes.Equal(b[2:11], []byte{0xff, 0xe0, 0, 16, 'J', 'F', 'I', 'F', 0}) || b[13] != 1 ||
				binary.BigEndian.Uint16(b[14:16]) != tc.dpi || binary.BigEndian.Uint16(b[16:18]) != tc.dpi {
				t.Fatalf("expected embedded JFIF density %d dpi", tc.dpi)
			}
		})
	}

	if u := req("export?id=sg-digital&kind=photo&unit=px&w=400&h=514&dpi=300&x=60&y=80&cw=600&ch=771&color=1", origin, imageBytes); u.Code != 200 {
		t.Fatalf("valid Singapore crop failed: %d %s", u.Code, u.Body.String())
	}
	if u := req("export?id=us-visa&kind=photo&x=0&y=0&cw=600&ch=600", origin, idFixture(300, 300)); u.Code != 422 {
		t.Fatalf("low-res or out-of-bounds passed %d", u.Code)
	}
}

func TestIDTemplateStore(t *testing.T) {
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", t.TempDir())
	const origin = "http://127.0.0.1:1234"
	req := func(method, path, data string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, origin+"/k/api/id-photo/templates"+path, bytes.NewBufferString(data))
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		// Freshly constructed application each time: localhost can restart/change, disk survives.
		routes("127.0.0.1:1234", "k", "", nil).ServeHTTP(w, r)
		return w
	}
	const good = `{"Name":"摄影棚证件照","Unit":"px","W":600,"H":800,"DPI":300,"HeadMin":450,"HeadMax":525,"TopMin":60,"TopMax":92,"Center":50}`
	if r := req("POST", "", good); r.Code != 200 {
		t.Fatalf("save: %d %s", r.Code, r.Body.String())
	}
	r := req("GET", "", "")
	var templates []idTemplate
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &templates) != nil || len(templates) != 1 || templates[0].H != 800 || templates[0].TopMin != 60 {
		t.Fatalf("reopen: %d %s", r.Code, r.Body.String())
	}
	const bad = `{"Name":"坏规范","Unit":"px","W":600,"H":800,"DPI":300,"HeadMin":500,"HeadMax":500,"TopMin":320,"TopMax":350,"Center":50}`
	if r := req("POST", "", bad); r.Code != 422 {
		t.Fatalf("invalid geometry accepted: %d %s", r.Code, r.Body.String())
	}
}

func TestIDEXIFAndDigitalSize(t *testing.T) {
	orig := idFixture(640, 880)
	// EXIF orientation 6 (display 90 degrees clockwise).
	exif := []byte{'E', 'x', 'i', 'f', 0, 0, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 18, 1, 3, 0, 1, 0, 0, 0, 6, 0, 0, 0, 0, 0, 0, 0}
	segment := append([]byte{255, 225, 0, byte(len(exif) + 2)}, exif...)
	raw := make([]byte, 0, len(orig)+len(segment))
	raw = append(raw, orig[:2]...)
	raw = append(raw, segment...)
	raw = append(raw, orig[2:]...)
	im, k, e := idReadSource(t.Context(), raw)
	if e != nil || k != "jpeg" || im.Bounds().Dx() != 880 || im.Bounds().Dy() != 640 {
		t.Fatalf("EXIF normalization: %v %v", im.Bounds(), e)
	}
	tile := idScale(im, image.Rect(0, 0, 630, 630), 600, 600)
	b, e := studioBytes(tile, "jpeg", 300)
	if e != nil {
		t.Fatalf("unexpected digital output size %d: %v", len(b), e)
	}
	c, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || c.Width != 600 || c.Height != 600 {
		t.Fatalf("unexpected output size %+v: %v", c, e)
	}
	if m := picMetadataICC(b, "jpeg", true); m.orientation != 1 || len(m.icc) == 0 {
		t.Fatalf("JPEG not normalized or no sRGB profile")
	}
}
