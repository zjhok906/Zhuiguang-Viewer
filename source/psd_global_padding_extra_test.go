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

func TestIndReviewGlobalTagPadding(t *testing.T) {
	data, e := os.ReadFile("../transparent.psd")
	if e != nil {
		t.Fatal(e)
	}
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	off := p + 4 + int(be.Uint32(data[p:p+4]))
	comp := data[off:]
	for _, tc := range []struct {
		n, pad int
		name   string
	}{{1, 1, "odd_2_align"}, {1, 3, "odd_4_align"}, {2, 0, "even_2_align"}, {2, 2, "even_4_align"}} {
		t.Run(tc.name, func(t *testing.T) {
			sec := make([]byte, 8)
			sec = append(sec, []byte("8BIMzzzz")...)
			n := make([]byte, 4)
			be.PutUint32(n, uint32(tc.n))
			sec = append(sec, n...)
			sec = append(sec, bytes.Repeat([]byte{0x7f}, tc.n)...)
			sec = append(sec, make([]byte, tc.pad)...)
			sec = append(sec, []byte("8BIMMt16")...)
			sec = append(sec, 0, 0, 0, 0)
			f := bytes.Clone(data[:p])
			be.PutUint32(n, uint32(len(sec)))
			f = append(f, n...)
			f = append(f, sec...)
			f = append(f, comp...)
			b, e := indConvert(t, f)
			if e != nil {
				t.Fatal(e)
			}
			im, _, e := image.Decode(bytes.NewReader(b))
			if e != nil {
				t.Fatal(e)
			}
			_, _, _, a := im.At(0, 0).RGBA()
			if a != 16384 {
				t.Errorf("alpha=%d want 16384", a)
			}
		})
	}
}

// A four-byte aligned global tag may only have zero filler, never arbitrary
// two bytes which conceal a corrupt tag signature.
func TestIndReviewGlobalTagPaddingInvalid(t *testing.T) {
	data, e := os.ReadFile("../transparent.psd")
	if e != nil {
		t.Fatal(e)
	}
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	off := p + 4 + int(be.Uint32(data[p:p+4]))
	comp := data[off:]
	for _, tc := range []struct {
		name      string
		filler    []byte
		signature string
	}{
		{"nonzero_padding", []byte{0, 1}, "8BIM"},
		{"invalid_next_signature", []byte{0, 0}, "NOPE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sec := make([]byte, 8)
			sec = append(sec, []byte("8BIMzzzz")...)
			n := make([]byte, 4)
			be.PutUint32(n, 2)
			sec = append(sec, n...)
			sec = append(sec, 0x7f, 0x7f)
			sec = append(sec, tc.filler...)
			sec = append(sec, []byte(tc.signature+"Mt16")...)
			sec = append(sec, 0, 0, 0, 0)
			f := bytes.Clone(data[:p])
			be.PutUint32(n, uint32(len(sec)))
			f = append(f, n...)
			f = append(f, sec...)
			f = append(f, comp...)
			b, e := indConvert(t, f)
			if e == nil {
				t.Fatalf("invalid global tag accepted, output %d bytes", len(b))
			}
		})
	}
}
func TestIndReviewGlobalMaskOmitted(t *testing.T) {
	data, e := os.ReadFile("../transparent.psd")
	if e != nil {
		t.Fatal(e)
	}
	p := 26
	p += 4 + int(be.Uint32(data[p:p+4]))
	p += 4 + int(be.Uint32(data[p:p+4]))
	off := p + 4 + int(be.Uint32(data[p:p+4]))
	sec := make([]byte, 4)
	sec = append(sec, []byte("8BIMMt16")...)
	sec = append(sec, 0, 0, 0, 0)
	f := bytes.Clone(data[:p])
	n := make([]byte, 4)
	be.PutUint32(n, uint32(len(sec)))
	f = append(f, n...)
	f = append(f, sec...)
	f = append(f, data[off:]...)
	b, e := indConvert(t, f)
	if e != nil {
		t.Fatal(e)
	}
	im, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	_, _, _, a := im.At(0, 0).RGBA()
	if a != 16384 {
		t.Errorf("alpha=%d want 16384", a)
	}
}
