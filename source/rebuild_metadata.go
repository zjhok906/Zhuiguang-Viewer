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
	"hash/crc32"
	"image"
	"io"
	"sort"
)

type restoreMetadata struct {
	exif, icc, xmp []byte
	orientation    uint16
}

func visitJPEGHeader(b []byte, fn func(byte, []byte)) {
	if len(b) < 4 || b[0] != 255 || b[1] != 216 {
		return
	}
	for i := 2; i+4 <= len(b) && b[i] == 255; {
		m := b[i+1]
		if m == 218 || m == 217 {
			return
		}
		n := int(be.Uint16(b[i+2 : i+4]))
		if n < 2 || n > len(b)-i-2 {
			return
		}
		fn(m, b[i+4:i+2+n])
		i += n + 2
	}
}

var exifJPEGHeader = []byte("Exif\x00\x00")
var iccJPEGHeader = []byte("ICC_PROFILE\x00")
var xmpJPEGHeader = []byte("http://ns.adobe.com/xap/1.0/\x00")
var xmpPNGHeader = []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00")

func walkImageChunks(b []byte, kind string, fn func(string, []byte)) {
	i := 8
	if kind == "webp" {
		i = 12
	}
	for i+12 <= len(b) {
		var n, start int
		var tag string
		if kind == "webp" {
			n = int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
			start = i + 8
			tag = string(b[i : i+4])
		} else {
			n = int(be.Uint32(b[i : i+4]))
			start = i + 8
			tag = string(b[i+4 : i+8])
			if n > len(b)-start-4 {
				return
			}
		}
		if n < 0 || n > len(b)-start {
			return
		}
		fn(tag, b[start:start+n])
		if kind == "webp" {
			i = start + n + (n & 1)
		} else {
			i = start + n + 4
		}
	}
}
func picMetadata(b []byte, kind string) restoreMetadata { return picMetadataICC(b, kind, false) }
func picMetadataICC(b []byte, kind string, acceptCMYK bool) restoreMetadata {
	m := restoreMetadata{orientation: 1}
	switch kind {
	case "jpeg":
		parts := map[int][]byte{}
		partCount := 0
		consistent := true
		visitJPEGHeader(b, func(tag byte, d []byte) {
			switch {
			case tag == 225 && bytes.HasPrefix(d, exifJPEGHeader) && m.exif == nil:
				m.exif = d[len(exifJPEGHeader):]
			case tag == 225 && bytes.HasPrefix(d, xmpJPEGHeader) && m.xmp == nil:
				m.xmp = d[len(xmpJPEGHeader):]
			case tag == 226 && bytes.HasPrefix(d, iccJPEGHeader) && len(d) > 14:
				seq, count := int(d[12]), int(d[13])
				if seq < 1 || seq > count || count > 40 || partCount != 0 && count != partCount || parts[seq] != nil {
					consistent = false
					return
				}
				parts[seq] = d[14:]
				partCount = count
			}
		})
		if consistent && partCount == len(parts) && partCount > 0 {
			for i := 1; i <= partCount; i++ {
				m.icc = append(m.icc, parts[i]...)
			}
		}
	case "tiff":
		m.icc = tiffField(b, 34675, 1)
		m.xmp = tiffField(b, 700, 1)
		if o, at, _ := exifOrientation(b); o != nil && at > 0 {
			v := o.Uint16(b[at : at+2])
			if v >= 1 && v <= 8 {
				m.orientation = v
			}
		}
	case "bmp":
		m.icc = bmpEmbeddedProfile(b)
	case "png", "webp":
		walkImageChunks(b, kind, func(tag string, d []byte) {
			switch tag {
			case "eXIf", "EXIF":
				if m.exif == nil {
					m.exif = bytes.TrimPrefix(d, exifJPEGHeader)
				}
			case "ICCP":
				if m.icc == nil {
					m.icc = d
				}
			case "XMP ":
				if m.xmp == nil {
					m.xmp = d
				}
			case "iTXt":
				if m.xmp == nil && bytes.HasPrefix(d, xmpPNGHeader) {
					m.xmp = d[len(xmpPNGHeader):]
				}
			case "iCCP":
				k := bytes.IndexByte(d, 0)
				if m.icc == nil && k >= 0 && k+2 < len(d) && d[k+1] == 0 {
					if r, e := zlib.NewReader(bytes.NewReader(d[k+2:])); e == nil {
						z, e := io.ReadAll(io.LimitReader(r, (2<<20)+1))
						_ = r.Close()
						if e == nil {
							m.icc = z
						}
					}
				}
			}
		})
	}
	if len(m.exif) > 512<<10 {
		m.exif = nil
	}
	if len(m.xmp) > 1<<20 {
		m.xmp = nil
	}
	if len(m.icc) < 132 || len(m.icc) > 2<<20 || int(be.Uint32(m.icc[:4])) != len(m.icc) || (string(m.icc[16:20]) != "RGB " && (!acceptCMYK || string(m.icc[16:20]) != "CMYK")) || string(m.icc[36:40]) != "acsp" {
		m.icc = nil
	}
	if o, at, _ := exifOrientation(m.exif); at > 0 && o != nil {
		v := o.Uint16(m.exif[at : at+2])
		if v >= 1 && v <= 8 {
			m.orientation = v
		}
	}
	return m
}
func exifOrientation(b []byte) (binary.ByteOrder, int, int) {
	if len(b) < 14 {
		return nil, 0, 0
	}
	var o binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		o = binary.LittleEndian
	case "MM":
		o = binary.BigEndian
	default:
		return nil, 0, 0
	}
	if o.Uint16(b[2:4]) != 42 {
		return nil, 0, 0
	}
	head := int(o.Uint32(b[4:8]))
	if head < 8 || head > len(b)-6 {
		return nil, 0, 0
	}
	n := int(o.Uint16(b[head : head+2]))
	p := head + 2
	if n > (len(b)-p-4)/12 {
		return nil, 0, 0
	}
	end := p + 12*n
	for i := p; i < end; i += 12 {
		if o.Uint16(b[i:i+2]) == 274 && o.Uint16(b[i+2:i+4]) == 3 && o.Uint32(b[i+4:i+8]) == 1 {
			return o, i + 8, end
		}
	}
	return o, 0, end
}
func normalizeRestoredMetadata(im image.Image, m restoreMetadata) (image.Image, restoreMetadata, error) {
	values := map[uint16]string{2: "flip-horizontal", 3: "rotate180", 4: "flip-vertical", 5: "transpose", 6: "rotate90", 7: "transverse", 8: "rotate270"}
	if v, ok := values[m.orientation]; ok {
		turned, e := rotateRebuildImage(im, v)
		if e != nil {
			return nil, m, e
		}
		im = turned
	}
	if o, at, oldThumb := exifOrientation(m.exif); o != nil {
		m.exif = append([]byte(nil), m.exif...)
		if at > 0 {
			o.PutUint16(m.exif[at:at+2], 1)
		}
		if oldThumb > 0 {
			o.PutUint32(m.exif[oldThumb:oldThumb+4], 0)
		}
	} else {
		m.exif = nil
	}
	return im, m, nil
}
func restoreMetadataOutput(b []byte, format string, m restoreMetadata, x, y int) []byte {
	switch format {
	case "jpg", "jpeg":
		var blocks bytes.Buffer
		add := func(tag byte, pre, body []byte) {
			n := len(pre) + len(body) + 2
			if len(body) == 0 || n > 65535 {
				return
			}
			blocks.Write([]byte{255, tag, byte(n >> 8), byte(n)})
			blocks.Write(pre)
			blocks.Write(body)
		}
		add(225, exifJPEGHeader, m.exif)
		add(225, xmpJPEGHeader, m.xmp)
		if len(m.icc) > 0 {
			const part = 65519
			count := (len(m.icc) + part - 1) / part
			for i := 0; i < count; i++ {
				h := append(append([]byte(nil), iccJPEGHeader...), byte(i+1), byte(count))
				add(226, h, m.icc[i*part:min((i+1)*part, len(m.icc))])
			}
		}
		if blocks.Len() == 0 || len(b) < 2 {
			return b
		}
		at := 2
		if len(b) >= 20 && bytes.Equal(b[6:11], []byte("JFIF\x00")) {
			at = 4 + int(be.Uint16(b[4:6]))
			if at > len(b) {
				at = 2
			}
		}
		out := append([]byte(nil), b[:at]...)
		out = append(out, blocks.Bytes()...)
		return append(out, b[at:]...)
	case "png":
		if len(b) < 33 {
			return b
		}
		var blocks bytes.Buffer
		add := func(tag string, d []byte) {
			if len(d) == 0 {
				return
			}
			var l [4]byte
			be.PutUint32(l[:], uint32(len(d)))
			blocks.Write(l[:])
			blocks.WriteString(tag)
			blocks.Write(d)
			sum := crc32.NewIEEE()
			sum.Write([]byte(tag))
			sum.Write(d)
			be.PutUint32(l[:], sum.Sum32())
			blocks.Write(l[:])
		}
		if len(m.icc) > 0 {
			var profile bytes.Buffer
			profile.WriteString("Source RGB\x00\x00")
			z := zlib.NewWriter(&profile)
			z.Write(m.icc)
			z.Close()
			add("iCCP", profile.Bytes())
		}
		add("eXIf", m.exif)
		if len(m.xmp) > 0 {
			add("iTXt", append(append([]byte(nil), xmpPNGHeader...), m.xmp...))
		}
		if blocks.Len() == 0 {
			return b
		}
		out := append([]byte(nil), b[:33]...)
		out = append(out, blocks.Bytes()...)
		return append(out, b[33:]...)
	case "webp":
		if len(b) < 30 || string(b[12:16]) != "VP8X" {
			return b
		}
		appendChunk := func(dst []byte, tag string, d []byte) []byte {
			var n [4]byte
			binary.LittleEndian.PutUint32(n[:], uint32(len(d)))
			dst = append(dst, tag...)
			dst = append(dst, n[:]...)
			dst = append(dst, d...)
			if len(d)%2 == 1 {
				dst = append(dst, 0)
			}
			return dst
		}
		if len(m.icc) > 0 {
			out := append([]byte(nil), b[:30]...)
			out = appendChunk(out, "ICCP", m.icc)
			b = append(out, b[30:]...)
			b[20] |= 32
		}
		exif := m.exif
		if len(exif) == 0 {
			exif = makeExifDPI(x, y)
		}
		if len(exif) > 0 {
			b = appendChunk(b, "EXIF", exif)
			b[20] |= 8
		}
		if len(m.xmp) > 0 {
			b = appendChunk(b, "XMP ", m.xmp)
			b[20] |= 4
		}
		binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
		return b
	}
	return b
}

const embeddedBMPProfile = 0x4d424544

func bmpEmbeddedProfile(b []byte) []byte {
	o := binary.LittleEndian
	if len(b) < 138 || string(b[:2]) != "BM" || o.Uint32(b[14:18]) != 124 || o.Uint32(b[70:74]) != embeddedBMPProfile {
		return nil
	}
	p, n := int(o.Uint32(b[126:130]))+14, int(o.Uint32(b[130:134]))
	if p < 138 || p > len(b) || n < 0 || n > len(b)-p {
		return nil
	}
	return b[p : p+n]
}
func addBMPProfile(b, icc []byte) []byte {
	o := binary.LittleEndian
	if len(icc) == 0 || len(b) < 54 || o.Uint32(b[14:18]) != 40 {
		return b
	}
	dest := make([]byte, 0, len(b)+len(icc)+87)
	dest = append(dest, b[:54]...)
	dest = append(dest, make([]byte, 84)...)
	dest = append(dest, b[54:]...)
	for (len(dest)-14)%4 != 0 {
		dest = append(dest, 0)
	}
	off := len(dest) - 14
	dest = append(dest, icc...)
	o.PutUint32(dest[2:6], uint32(len(dest)))
	o.PutUint32(dest[10:14], o.Uint32(b[10:14])+84)
	o.PutUint32(dest[14:18], 124)
	o.PutUint32(dest[70:74], embeddedBMPProfile)
	o.PutUint32(dest[122:126], 4)
	o.PutUint32(dest[126:130], uint32(off))
	o.PutUint32(dest[130:134], uint32(len(icc)))
	return dest
}
func tiffField(b []byte, tag uint16, elementSize int) []byte {
	info := inspectSimpleTiff(b)
	o := info.order
	if o == nil || info.extra == 0 {
		return nil
	}
	p := int(o.Uint32(b[4:8]))
	for i := p + 2; i < info.extra; i += 12 {
		if o.Uint16(b[i:i+2]) != tag {
			continue
		}
		n64 := uint64(o.Uint32(b[i+4:i+8])) * uint64(elementSize)
		if n64 > uint64(len(b)) {
			return nil
		}
		n := int(n64)
		if n <= 4 {
			return b[i+8 : i+8+n]
		}
		j := int(o.Uint32(b[i+8 : i+12]))
		if j < 8 || j > len(b)-n {
			return nil
		}
		return b[j : j+n]
	}
	return nil
}
func addTiffMeta(b []byte, m restoreMetadata) []byte {
	it := inspectSimpleTiff(b)
	o := it.order
	if o == nil || it.extra == 0 {
		return b
	}
	type field struct {
		tag, typ uint16
		data     []byte
	}
	fields := []field{}
	if len(m.icc) > 0 {
		fields = append(fields, field{34675, 7, m.icc})
	}
	if len(m.xmp) > 0 {
		fields = append(fields, field{700, 1, m.xmp})
	}
	if date := tiffField(m.exif, 306, 1); len(date) == 20 {
		fields = append(fields, field{306, 2, date})
	}
	if len(fields) == 0 {
		return b
	}
	head := int(o.Uint32(b[4:8]))
	entries := make([][]byte, 0, 32)
	for i := head + 2; i < it.extra; i += 12 {
		tag := o.Uint16(b[i : i+2])
		replace := false
		for _, f := range fields {
			if f.tag == tag {
				replace = true
			}
		}
		if !replace {
			entries = append(entries, b[i:i+12])
		}
	}
	start := len(b) + (len(b) % 2)
	b = append(b, make([]byte, start-len(b))...)
	at := start + 2 + 12*(len(entries)+len(fields)) + 4
	for _, field := range fields {
		e := make([]byte, 12)
		o.PutUint16(e[:2], field.tag)
		o.PutUint16(e[2:4], field.typ)
		o.PutUint32(e[4:8], uint32(len(field.data)))
		o.PutUint32(e[8:12], uint32(at))
		entries = append(entries, e)
		at += (len(field.data) + 1) &^ 1
	}
	sort.Slice(entries, func(i, j int) bool { return o.Uint16(entries[i][:2]) < o.Uint16(entries[j][:2]) })
	o.PutUint32(b[4:8], uint32(start))
	var hdr [2]byte
	o.PutUint16(hdr[:], uint16(len(entries)))
	b = append(b, hdr[:]...)
	for _, e := range entries {
		b = append(b, e...)
	}
	b = append(b, 0, 0, 0, 0)
	for _, f := range fields {
		b = append(b, f.data...)
		if len(f.data)%2 == 1 {
			b = append(b, 0)
		}
	}
	return b
}
