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
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestIndReviewTransparentPSD(t *testing.T) {
	data, err := os.ReadFile("../transparent.psd")
	if err != nil {
		t.Fatal(err)
	}
	// Existing independent real-writer fixture, negative layer count.
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	if int16(be.Uint16(data[p+8:p+10])) != -1 {
		t.Fatal("fixture does not identify merged transparency")
	}
	for _, fmt := range []string{"png", "tif"} {
		b, e := rebuildConvertImage("../transparent.psd", fmt, 95, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		im, kind, e := image.Decode(bytes.NewReader(b))
		if e != nil {
			t.Fatal(e)
		}
		// ImageMagick reads the white-matted merged composite as unassociated color.
		expected := color.NRGBA64{R: 38235, G: 9695, B: 3490, A: 53247}
		actual := color.NRGBA64Model.Convert(im.At(7, 0)).(color.NRGBA64)
		t.Logf("unassociated RGB/A: actual=%v reference=%v", actual, expected)
		for _, pair := range [][2]uint16{{actual.R, expected.R}, {actual.G, expected.G}, {actual.B, expected.B}, {actual.A, expected.A}} {
			delta := int(pair[0]) - int(pair[1])
			if delta > 2 || delta < -2 {
				t.Errorf("merged RGB/alpha differs from independent reader: %v", pair)
			}
		}
		if dir := os.Getenv("ZHUIGUANG_PSD_PROOF_DIR"); dir != "" {
			if err := os.WriteFile(filepath.Join(dir, "transparent."+fmt), b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		a1 := uint32(0)
		a2 := uint32(0)
		_, _, _, a1 = im.At(0, 0).RGBA()
		_, _, _, a2 = im.At(7, 5).RGBA()
		// Read the original actual merged 4th sample directly (raw 16-bit planar).
		off := p + 4 + int(be.Uint32(data[p:p+4])) + 2
		alpha := off + 3*8*6*2
		want1 := uint32(be.Uint16(data[alpha : alpha+2]))
		want2 := uint32(be.Uint16(data[alpha+(8*6-1)*2:]))
		t.Logf("format=%s decoded=%s alpha1=%04x alpha2=%04x expected=%04x/%04x bytes=%d", fmt, kind, a1, a2, want1, want2, len(b))
		if a1 != want1 || a2 != want2 {
			t.Errorf("merged transparency dropped")
		}
	}
}

func indPSD(t *testing.T, n, mode, depth, compression uint16, w, h uint32, resources []byte, raw []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	put := func(v any) {
		if e := binary.Write(&b, binary.BigEndian, v); e != nil {
			t.Fatal(e)
		}
	}
	b.WriteString("8BPS")
	put(uint16(1))
	b.Write(make([]byte, 6))
	put(n)
	put(h)
	put(w)
	put(depth)
	put(mode)
	put(uint32(0))
	put(uint32(len(resources)))
	b.Write(resources)
	put(uint32(0))
	put(compression)
	if compression >= 2 {
		z := zlib.NewWriter(&b)
		if _, e := z.Write(raw); e != nil {
			t.Fatal(e)
		}
		if e := z.Close(); e != nil {
			t.Fatal(e)
		}
	} else {
		b.Write(raw)
	}
	return b.Bytes()
}
func indTag(id uint16, body []byte) []byte {
	var b bytes.Buffer
	b.WriteString("8BIM")
	binary.Write(&b, binary.BigEndian, id)
	b.Write([]byte{0, 0})
	binary.Write(&b, binary.BigEndian, uint32(len(body)))
	b.Write(body)
	if len(body)%2 != 0 {
		b.WriteByte(0)
	}
	return b.Bytes()
}
func indConvert(t *testing.T, b []byte) ([]byte, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ind.psd")
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	return rebuildConvertImage(p, "png", 95, rebuildBatchParams{Op: "convert"})
}
func TestIndReviewZipStreaming(t *testing.T) {
	// Three 2-pixel 16-bit channels (12 bytes, all valid values).
	raw := []byte{0x12, 0x34, 0x56, 0x78, 0x11, 0x22, 0x33, 0x44, 0xFF, 0x21, 0x22, 0xAB}
	valid := indPSD(t, 3, 3, 16, 2, 2, 1, nil, raw)
	out, e := indConvert(t, valid)
	if e != nil {
		t.Fatal(e)
	}
	im, _, e := image.Decode(bytes.NewReader(out))
	if e != nil {
		t.Fatal(e)
	}
	r, g, b, a := im.At(0, 0).RGBA()
	if r != 0x1234 || g != 0x1122 || b != 0xff21 || a != 0xffff {
		t.Fatalf("positive control invalid %04x/%04x/%04x/%04x", r, g, b, a)
	}
	crcBad := bytes.Clone(valid)
	crcBad[len(crcBad)-1] ^= 0x80
	extra := indPSD(t, 3, 3, 16, 2, 2, 1, nil, append(bytes.Clone(raw), 0x11, 0x22))
	shortAlpha := indPSD(t, 4, 3, 16, 2, 2, 1, nil, raw)
	for _, x := range []struct {
		name string
		val  []byte
	}{
		{"adler32_mutated", crcBad}, {"truncated_zlib_checksum", valid[:len(valid)-2]}, {"extra_decompressed_samples", extra}, {"four_channels_declared_but_three_present", shortAlpha},
	} {
		t.Run(x.name, func(t *testing.T) {
			b, e := indConvert(t, x.val)
			t.Logf("error=%v output_bytes=%d", e, len(b))
			if e == nil {
				t.Errorf("malformed composite accepted")
			}
		})
	}
}
func TestIndReviewICCStructure(t *testing.T) {
	profile, e := os.ReadFile("studio-assets/test/lcms-srgb.icc")
	if e != nil {
		t.Fatal(e)
	}
	raw := []byte{0x12, 0x34, 0x56, 0x78, 0x11, 0x22, 0x33, 0x44, 0xFF, 0x21, 0x22, 0xAB}
	valid := indTag(1039, profile)
	b, e := indConvert(t, indPSD(t, 3, 3, 16, 0, 2, 1, valid, raw))
	if e != nil || !bytes.Equal(picMetadata(b, "png").icc, profile) {
		t.Fatalf("positive control %v", e)
	}
	// Internal ICC tag count and offset: magic/header still plausible, tags impossible.
	count := bytes.Clone(profile)
	be.PutUint32(count[128:132], 0xffffffff)
	offset := bytes.Clone(profile)
	be.PutUint32(offset[136:140], uint32(len(profile)-1))
	be.PutUint32(offset[140:144], 1000)
	wrongPCS := bytes.Clone(profile)
	copy(wrongPCS[20:24], "ABCD")
	cmyk := bytes.Clone(profile)
	copy(cmyk[16:20], "CMYK")
	wrongsize := bytes.Clone(profile)
	be.PutUint32(wrongsize[:4], uint32(len(profile)+1))
	// Resource blocks scan: malformed unknown first block prevents seeing later valid 1039.
	invalidPrefix := indTag(1000, nil)
	copy(invalidPrefix[:4], "NOPE")
	badLenPrefix := indTag(1000, nil)
	be.PutUint32(badLenPrefix[8:12], 0x80000000)
	bad1039 := bytes.Clone(valid)
	be.PutUint32(bad1039[8:12], 0x80000000)
	for _, x := range []struct {
		name string
		res  []byte
	}{
		{"icc_count_overflow", indTag(1039, count)}, {"icc_tag_oob", indTag(1039, offset)}, {"icc_invalid_PCS", indTag(1039, wrongPCS)}, {"icc_wrong_color_model", indTag(1039, cmyk)}, {"icc_wrong_size", indTag(1039, wrongsize)}, {"bad_resource_signature_before_valid_icc", append(invalidPrefix, valid...)}, {"bad_resource_length_before_valid_icc", append(badLenPrefix, valid...)}, {"bad_icc_resource_length", bad1039},
	} {
		t.Run(x.name, func(t *testing.T) {
			b, e := indConvert(t, indPSD(t, 3, 3, 16, 0, 2, 1, x.res, raw))
			n := 0
			if e == nil {
				n = len(picMetadata(b, "png").icc)
			}
			t.Logf("error=%v output_bytes=%d icc_bytes=%d", e, len(b), n)
			if e == nil {
				t.Errorf("bad ICC/resource accepted silently")
			}
		})
	}
	// Real CMYK 8-bit raw and deliberately mismatched RGB ICC must never attach to converted RGB.
	cmykPix := []byte{0xff, 0xff, 0xfe, 0xfd, 0xfc, 0xfb, 0xfa, 0xf9}
	b, e = indConvert(t, indPSD(t, 4, 4, 8, 0, 2, 1, valid, cmykPix))
	if e != nil {
		t.Fatal(e)
	}
	if n := len(picMetadata(b, "png").icc); n != 0 {
		t.Errorf("CMYK profile misattached as RGB, n=%d", n)
	} else {
		t.Log("CMYK→RGB approximation output contains no source profile; not color-accurate claim")
	}
}
func TestIndReviewSizeBounds(t *testing.T) {
	for _, x := range []struct{ w, h uint32 }{{0, 1}, {1, 0}, {30001, 1}, {1, 30001}, {10001, 10000}, {30000, 30000}, {0xffffffff, 1}} {
		b, e := indConvert(t, indPSD(t, 3, 3, 16, 0, x.w, x.h, nil, nil))
		if e == nil {
			t.Errorf("unsafe dimensions %dx%d accepted (%d bytes)", x.w, x.h, len(b))
		} else {
			t.Logf("%dx%d rejected: %v", x.w, x.h, e)
		}
	}
	b, e := indConvert(t, indPSD(t, 3, 3, 8, 0, 1, 1, nil, []byte{0x12, 0xa5, 0x7f}))
	if e != nil {
		t.Fatal(e)
	}
	i, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	r, g, z, a := i.At(0, 0).RGBA()
	if r != 0x1212 || g != 0xa5a5 || z != 0x7f7f || a != 0xffff {
		t.Errorf("8-bit tiny image incorrect")
	}
}
