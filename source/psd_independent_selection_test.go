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
	"os"
	"testing"
)

func TestIndReviewSavedSelectionNotTransparency(t *testing.T) {
	data, e := os.ReadFile("../transparent.psd")
	if e != nil {
		t.Fatal(e)
	}
	// Structural control changes only signed layer count, same four planes.
	// Positive count has no merged-transparency marker; first extra plane is a
	// saved selection, not a merged alpha. No color claims about layer contents.
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	countOff := p + 8
	if int16(be.Uint16(data[countOff:countOff+2])) != -1 {
		t.Fatal("fixture drift")
	}
	be.PutUint16(data[countOff:countOff+2], 1)
	off := p + 4 + int(be.Uint32(data[p:p+4])) + 2
	if len(data) != off+4*8*6*2 {
		t.Fatal("fixture composite not four complete planes")
	}
	for _, f := range []struct {
		name string
		data []byte
	}{
		{"raw_4channel_selection", data},
		{"zip_4channel_selection", indPSD(t, 4, 3, 16, 2, 8, 6, nil, bytes.Clone(data[off:]))},
	} {
		t.Run(f.name, func(t *testing.T) {
			b, e := indConvert(t, f.data)
			if e != nil {
				t.Fatal(e)
			}
			im, _, e := image.Decode(bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			r, g, z, a := im.At(0, 0).RGBA()
			t.Logf("R/G/B/A=%04x/%04x/%04x/%04x", r, g, z, a)
			if r != 0x3333 || g != 0x6666 || z != 0x9999 || a != 0xffff {
				t.Errorf("saved selection incorrectly treated as visible alpha")
			}
		})
	}
}

// Ordinary 16-bit Photoshop may have no main LayerInfo and put count
// directly in the Lr16 tagged-block payload. Test both the relocated signed
// count and the explicit merged-transparency marker, with exact same
// composite bytes. For the fail-safe release scope, a clear error mentioning
// transparency is acceptable; never silently opaque.
func TestIndReviewMergedTransparencyMarkers(t *testing.T) {
	data, e := os.ReadFile("../transparent.psd")
	if e != nil {
		t.Fatal(e)
	}
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	oldSection := int(be.Uint32(data[p : p+4]))
	oldInfo := int(be.Uint32(data[p+4 : p+8]))
	body := bytes.Clone(data[p+8 : p+8+oldInfo])
	comp := data[p+4+oldSection:]
	if int16(be.Uint16(body[:2])) != -1 || be.Uint16(comp[:2]) != 0 {
		t.Fatal("fixture may have changed")
	}
	type tc struct {
		name, key string
		version   uint16
		payload   []byte
	}
	cases := []tc{{"Lr16_negative_count", "Lr16", 1, body}, {"PSD_Mt16_marker", "Mt16", 1, nil}, {"PSB_Mt16_marker", "Mt16", 2, nil}}
	for _, x := range cases {
		t.Run(x.name, func(t *testing.T) {
			hdr := bytes.Clone(data[:p])
			be.PutUint16(hdr[4:6], x.version)
			sizeField := 4
			if x.version == 2 {
				sizeField = 8
			}
			sec := make([]byte, sizeField+4)
			sec = append(sec, []byte("8BIM"+x.key)...)
			count := make([]byte, sizeField)
			if x.version == 2 {
				be.PutUint64(count, uint64(len(x.payload)))
			} else {
				be.PutUint32(count, uint32(len(x.payload)))
			}
			sec = append(sec, count...)
			sec = append(sec, x.payload...)
			count = make([]byte, sizeField)
			if x.version == 2 {
				be.PutUint64(count, uint64(len(sec)))
			} else {
				be.PutUint32(count, uint32(len(sec)))
			}
			f := append(hdr, count...)
			f = append(f, sec...)
			f = append(f, comp...)
			b, e := indConvert(t, f)
			if e != nil {
				t.Logf("error=%v", e)
				if !bytes.Contains([]byte(e.Error()), []byte("透明")) {
					t.Errorf("not a clear unsupported-transparency error")
				}
				return
			}
			im, _, e := image.Decode(bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			_, _, _, a := im.At(0, 0).RGBA()
			t.Logf("alpha=%04x expected=4000", a)
			if a != 0x4000 {
				t.Errorf("explicit merged transparency ignored")
			}
		})
	}
}
