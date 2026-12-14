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
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestIDMatteRespectsCropAndNonDestructiveBackground(t *testing.T) {
	original := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			original.SetNRGBA(x, y, color.NRGBA{200, 50, 20, 255})
		}
	}
	mask := image.NewGray(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		mask.SetGray(1, y, color.Gray{Y: 255})
		mask.SetGray(2, y, color.Gray{Y: 128})
	}
	tile := idScale(original, image.Rect(1, 0, 3, 2), 2, 2)
	imageWithBG, err := idApplyMatter(tile, original.Bounds(), image.Rect(1, 0, 3, 2), mask, "#0066ff")
	if err != nil {
		t.Fatal(err)
	}
	if p := imageWithBG.NRGBAAt(0, 0); p != (color.NRGBA{200, 50, 20, 255}) {
		t.Fatalf("opaque foreground changed: %v", p)
	}
	if p := imageWithBG.NRGBAAt(1, 0); p.R != 100 || p.B != 137 || p.A != 255 {
		t.Fatalf("soft edge not composited: %v", p)
	}
	if original.NRGBAAt(2, 0) != (color.NRGBA{200, 50, 20, 255}) {
		t.Fatal("source changed")
	}
	alpha, err := idApplyMatter(tile, original.Bounds(), image.Rect(1, 0, 3, 2), mask, "transparent")
	if err != nil {
		t.Fatal(err)
	}
	if p := alpha.NRGBAAt(1, 0); p.A != 128 || p.R != 200 {
		t.Fatalf("transparent output lost true alpha/foreground: %v", p)
	}
}
func TestIDMatteRejectsInvalidOrEmptyModelOutput(t *testing.T) {
	g := image.NewGray(image.Rect(0, 0, 64, 64))
	asPNG := func(im image.Image) []byte {
		var out bytes.Buffer
		if e := png.Encode(&out, im); e != nil {
			t.Fatal(e)
		}
		return out.Bytes()
	}
	if _, e := idDecodeMatte(asPNG(g)); e == nil {
		t.Fatal("empty alpha passed")
	}
	for i := 0; i < len(g.Pix)/2; i++ {
		g.Pix[i] = 255
	}
	if _, e := idDecodeMatte(asPNG(g)); e != nil {
		t.Fatal(e)
	}
	if _, e := idDecodeMatte([]byte("junk")); e == nil {
		t.Fatal("invalid file passed")
	}
}

func TestIDMatteExportThroughHTTP(t *testing.T) {
	const origin = "http://127.0.0.1:16804"
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	f, _ := mw.CreateFormFile("photo", "source.jpg")
	_, _ = f.Write(idFixture(900, 900))
	raw := make([]byte, 4+64*64)
	binary.BigEndian.PutUint16(raw[:2], 64)
	binary.BigEndian.PutUint16(raw[2:4], 64)
	for i := 4; i < len(raw)/2; i++ {
		raw[i] = 255
	}
	alpha, _ := mw.CreateFormFile("alpha", "mask.bin")
	_, _ = alpha.Write(raw)
	_ = mw.Close()
	req := httptest.NewRequest("POST", origin+"/key/api/id-photo/export?id=custom&kind=photo&unit=px&w=600&h=600&dpi=300&x=0&y=0&cw=900&ch=900&background=transparent", &body)
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	serveIDPhoto(w, req, "api/id-photo/export", origin)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("matte PNG export: %d %s", w.Code, w.Body.String())
	}
	im, _, e := image.Decode(bytes.NewReader(w.Body.Bytes()))
	if e != nil || im.Bounds().Dx() != 600 {
		t.Fatalf("decode %v", e)
	}
	_, _, _, top := im.At(300, 120).RGBA()
	_, _, _, bottom := im.At(300, 480).RGBA()
	if top != 65535 || bottom != 0 {
		t.Fatalf("mask direction mismatch: %d %d", top, bottom)
	}
}
