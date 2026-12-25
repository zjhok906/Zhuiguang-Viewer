// The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.
//
// In addition, Exhibit B specifies the attribution information for the Original Developer.
//
// Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.
//

package main

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"image"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Synthetic uncompressed / ZIP / ZIP-prediction RGB composites are deliberately
// separated only by their low byte. The ICC is the repo's known real sRGB fixture.
func makePSDColorPrecision(t *testing.T, path string, depth, compression uint16, profile []byte) []byte {
	t.Helper()
	var resource, file, pixel bytes.Buffer
	put := func(b *bytes.Buffer, v any) {
		if e := binary.Write(b, binary.BigEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	tag := func(id uint16, body []byte) {
		resource.WriteString("8BIM")
		put(&resource, id)
		put(&resource, uint16(0))
		put(&resource, uint32(len(body)))
		resource.Write(body)
		if len(body)%2 != 0 {
			resource.WriteByte(0)
		}
	}
	if profile != nil {
		tag(1039, profile)
	}
	var density bytes.Buffer
	put(&density, uint32(300<<16))
	put(&density, uint16(1))
	put(&density, uint16(1))
	put(&density, uint32(150<<16))
	put(&density, uint16(1))
	put(&density, uint16(1))
	tag(1005, density.Bytes())
	file.WriteString("8BPS")
	put(&file, uint16(1))
	file.Write(make([]byte, 6))
	put(&file, uint16(3))
	put(&file, uint32(2))
	put(&file, uint32(4))
	put(&file, depth)
	put(&file, uint16(3))
	put(&file, uint32(0))
	put(&file, uint32(resource.Len()))
	file.Write(resource.Bytes())
	put(&file, uint32(0))
	put(&file, compression)
	for c := 0; c < 3; c++ {
		for y := 0; y < 2; y++ {
			var prev uint16
			for x := 0; x < 4; x++ {
				v := [3]uint16{0x89a1, 0x3142, 0xaff4}[c]
				if c == 0 && x >= 2 {
					v = 0x89f0
				}
				if depth == 8 {
					pixel.WriteByte(byte(v >> 8))
					continue
				}
				if compression == 3 {
					v, prev = v-prev, v
				}
				put(&pixel, v)
			}
		}
	}
	if compression == 0 {
		file.Write(pixel.Bytes())
	} else {
		z := zlib.NewWriter(&file)
		_, e := z.Write(pixel.Bytes())
		if e != nil {
			t.Fatal(e)
		}
		if e = z.Close(); e != nil {
			t.Fatal(e)
		}
	}
	data := file.Bytes()
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	return data
}
func checkPSDColorPixels(t *testing.T, data, profile []byte, depth int, kind string, w, h int) {
	t.Helper()
	im, k, e := image.Decode(bytes.NewReader(data))
	if e != nil || k != kind {
		t.Fatalf("decode %v kind=%q", e, k)
	}
	if im.Bounds().Dx() != w || im.Bounds().Dy() != h {
		t.Fatalf("dimensions=%v", im.Bounds())
	}
	outICC := picMetadata(data, kind).icc
	r1, g1, b1, a1 := im.At(0, 0).RGBA()
	r2, _, _, _ := im.At(w-1, h-1).RGBA()
	if depth == 16 {
		if kind == "png" && data[24] != 16 {
			t.Errorf("actual PNG depth %d, expected 16", data[24])
		}
		if r1 != 0x89a1 || r2 != 0x89f0 || g1 != 0x3142 || b1 != 0xaff4 || a1 != 65535 {
			t.Errorf("low byte lost R=%04x/%04x G=%04x B=%04x A=%04x", r1, r2, g1, b1, a1)
		}
	} else if r1 != 0x8989 || r2 != 0x8989 {
		t.Errorf("8-bit values changed R=%04x/%04x", r1, r2)
	}
	if !bytes.Equal(outICC, profile) {
		t.Errorf("ICC bytes expected=%d got=%d", len(profile), len(outICC))
	}
	if kind == "png" {
		x, y, _ := readPNGPhysical(data)
		if x != 300 || y != 150 {
			t.Errorf("DPI=%d/%d", x, y)
		}
	}
}

func TestPSD16RGBExactBatchProfile(t *testing.T) {
	profile, e := os.ReadFile("studio-assets/test/lcms-srgb.icc")
	if e != nil {
		t.Fatal(e)
	}
	// Test a real native batch HTTP plan/run, including the exact production conversion pipeline.
	d := t.TempDir()
	paths := []string{"raw.psd", "zip.psd", "prediction.psd", "untagged.psd", "tagged8.psd"}
	originals := map[string][]byte{}
	for i, n := range paths {
		compression := []uint16{0, 2, 3, 0, 0}[i]
		depth := uint16(16)
		p := profile
		if i == 3 {
			p = nil
		}
		if i == 4 {
			depth = 8
		}
		originals[n] = makePSDColorPrecision(t, filepath.Join(d, n), depth, compression, p)
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", d, nil)
	req := map[string]any{"op": "convert", "dir": d, "names": paths, "format": "png", "quality": 95, "output": "output"}
	fire := func(end string) rebuildBatchResult {
		b, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://"+host+"/abc/api/batch/"+end, bytes.NewReader(b))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("%s status=%d body=%s", end, w.Code, w.Body)
		}
		var out rebuildBatchResult
		if e := json.Unmarshal(w.Body.Bytes(), &out); e != nil {
			t.Fatal(e)
		}
		return out
	}
	plan := fire("plan")
	req["token"] = plan.Token
	out := fire("run")
	if out.OK != len(paths) {
		t.Fatalf("batch results %+v", out)
	}
	for i, row := range out.Items {
		b, e := os.ReadFile(filepath.Join(d, "output", row.To))
		if e != nil {
			t.Fatal(e)
		}
		p := profile
		depth := 16
		if i == 3 {
			p = nil
		}
		if i == 4 {
			depth = 8
		}
		t.Run(row.From, func(t *testing.T) { checkPSDColorPixels(t, b, p, depth, "png", 4, 2) })
		raw, e := os.ReadFile(filepath.Join(d, row.From))
		if e != nil || !bytes.Equal(raw, originals[row.From]) {
			t.Fatal("source mutated")
		}
	}
}
func TestPSD16RGBExactTIFF(t *testing.T) {
	profile, e := os.ReadFile("studio-assets/test/lcms-srgb.icc")
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "raw.psd")
	makePSDColorPrecision(t, path, 16, 0, profile)
	data, e := rebuildConvertImage(path, "tif", 95, rebuildBatchParams{Op: "convert"})
	if e != nil {
		t.Fatal(e)
	}
	checkPSDColorPixels(t, data, profile, 16, "tiff", 4, 2)
	x, y, _ := tiffDPI(data)
	if x != 300 || y != 150 {
		t.Errorf("TIFF dpi=%d/%d", x, y)
	}
}
func TestPSD16MalformedICCExplicitFailure(t *testing.T) {
	profile, e := os.ReadFile("studio-assets/test/lcms-srgb.icc")
	if e != nil {
		t.Fatal(e)
	}
	profile[36] = 'X'
	path := filepath.Join(t.TempDir(), "bad-profile.psd")
	makePSDColorPrecision(t, path, 16, 0, profile)
	if _, e := rebuildConvertImage(path, "png", 95, rebuildBatchParams{Op: "convert"}); e == nil {
		t.Fatal("malformed profile accepted silently")
	}
}

// A separate, user-supplied synthetic Display P3 fixture independently captures
// an actual output artifact for external PNG/ICC/16-bit pixel verification.
func TestPSD16ExternalDisplayP3Fixture(t *testing.T) {
	path := os.Getenv("ZHUIGUANG_TEST_P3_PSD")
	if path == "" {
		t.Skip("optional external synthetic Display P3 fixture")
	}
	profile, e := os.ReadFile(os.Getenv("ZHUIGUANG_TEST_P3_ICC"))
	if e != nil {
		t.Fatal(e)
	}
	source, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	for _, format := range []string{"png", "tif"} {
		d, e := rebuildConvertImage(path, format, 95, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		if out := os.Getenv("ZHUIGUANG_PSD_PROOF_DIR"); out != "" {
			if e = os.WriteFile(filepath.Join(out, "display-p3."+format), d, 0600); e != nil {
				t.Fatal(e)
			}
		}
		kind := format
		if kind == "tif" {
			kind = "tiff"
		}
		im, k, e := image.Decode(bytes.NewReader(d))
		if e != nil || k != kind || im.Bounds().Dx() != 320 || im.Bounds().Dy() != 240 {
			t.Fatalf("%s decode/dimensions %v", format, e)
		}
		r1, g1, b1, _ := im.At(80, 120).RGBA()
		r2, g2, b2, _ := im.At(240, 120).RGBA()
		exact := r1 == 0x89a1 && r2 == 0x89f0 && g1 == 0x3142 && g2 == 0x3142 && b1 == 0xaff4 && b2 == 0xaff4
		if !exact {
			t.Errorf("%s channel low bits lost: %04x %04x %04x %04x", format, r1, r2, g1, b1)
		}
		if format == "png" && d[24] != 16 {
			t.Errorf("PNG actual depth %d", d[24])
		}
		if !bytes.Equal(picMetadata(d, kind).icc, profile) {
			t.Errorf("%s Display P3 ICC missing or changed", format)
		}
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(source, after) {
		t.Fatal("fixture changed")
	}
}
