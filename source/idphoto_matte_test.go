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
