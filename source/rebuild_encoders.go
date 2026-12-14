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
	"errors"
	"github.com/HugoSmits86/nativewebp"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"image"
	"math"
	"path/filepath"
	"strings"
)

type tiffInfo struct {
	order             binary.ByteOrder
	x, y, unit, extra int
	multi             bool
}

func inspectSimpleTiff(b []byte) tiffInfo {
	out := tiffInfo{x: -1, y: -1, unit: -1}
	if len(b) < 14 {
		return out
	}
	switch string(b[:2]) {
	case "II":
		out.order = binary.LittleEndian
	case "MM":
		out.order = binary.BigEndian
	default:
		return out
	}
	o := out.order
	if o.Uint16(b[2:4]) != 42 {
		return out
	}
	p := int(o.Uint32(b[4:8]))
	if p < 8 || p > len(b)-6 {
		return out
	}
	n := int(o.Uint16(b[p : p+2]))
	start := p + 2
	if n > (len(b)-start-4)/12 {
		return out
	}
	out.extra = start + 12*n
	out.multi = o.Uint32(b[out.extra:out.extra+4]) != 0
	for i := start; i < out.extra; i += 12 {
		tag, typ, count := o.Uint16(b[i:i+2]), o.Uint16(b[i+2:i+4]), o.Uint32(b[i+4:i+8])
		if (tag == 282 || tag == 283) && typ == 5 && count == 1 {
			q := int(o.Uint32(b[i+8 : i+12]))
			if q < 8 || q > len(b)-8 {
				continue
			}
			if tag == 282 {
				out.x = q
			} else {
				out.y = q
			}
		}
		if tag == 296 && typ == 3 && count == 1 {
			out.unit = i + 8
		}
	}
	return out
}
func tiffDPI(b []byte) (int, int, bool) {
	t := inspectSimpleTiff(b)
	if t.x < 0 || t.y < 0 || t.unit < 0 {
		return 0, 0, t.multi
	}
	o := t.order
	u := o.Uint16(b[t.unit : t.unit+2])
	if u != 2 && u != 3 {
		return 0, 0, t.multi
	}
	round := func(i int) int {
		d := o.Uint32(b[i+4 : i+8])
		if d == 0 {
			return 0
		}
		f := float64(o.Uint32(b[i:i+4])) / float64(d)
		if u == 3 {
			f *= 2.54
		}
		if f > 65535 {
			return 0
		}
		return int(math.Round(f))
	}
	return round(t.x), round(t.y), t.multi
}
func setTiffDPI(b []byte, x, y int) []byte {
	t := inspectSimpleTiff(b)
	if t.x < 0 || t.y < 0 || t.unit < 0 {
		return b
	}
	u := uint16(2)
	if x < 1 || y < 1 || x > 65535 || y > 65535 {
		x, y, u = 1, 1, 1
	}
	o := t.order
	o.PutUint32(b[t.x:t.x+4], uint32(x))
	o.PutUint32(b[t.x+4:t.x+8], 1)
	o.PutUint32(b[t.y:t.y+4], uint32(y))
	o.PutUint32(b[t.y+4:t.y+8], 1)
	o.PutUint16(b[t.unit:t.unit+2], u)
	return b
}
func bmpDPI(b []byte) (int, int) {
	if len(b) < 46 || string(b[:2]) != "BM" || binary.LittleEndian.Uint32(b[14:18]) < 40 {
		return 0, 0
	}
	f := func(i int) int {
		p := int64(int32(binary.LittleEndian.Uint32(b[i : i+4])))
		if p < 1 || p > 3_000_000 {
			return 0
		}
		return int((p*254 + 5000) / 10000)
	}
	return f(38), f(42)
}
func setBmpDPI(b []byte, x, y int) []byte {
	if len(b) < 46 {
		return b
	}
	write := func(i, d int) {
		if d < 1 || d > 65535 {
			d = 0
		}
		binary.LittleEndian.PutUint32(b[i:i+4], uint32((d*10000+127)/254))
	}
	write(38, x)
	write(42, y)
	return b
}
func isWebPAnimated(b []byte) bool {
	if len(b) < 20 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return false
	}
	for i := 12; i+8 < len(b); {
		typ := string(b[i : i+4])
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		if n < 0 || n > len(b)-i-8 {
			return false
		}
		if typ == "ANIM" || typ == "ANMF" || typ == "VP8X" && n > 0 && (b[i+8]&2) != 0 {
			return true
		}
		i += 8 + n + (n & 1)
	}
	return false
}
func rebuildExtraFormat(format string) bool {
	return format == "bmp" || format == "tif" || format == "webp"
}
func restoreExtraEncode(im image.Image, format string, x, y int, meta restoreMetadata) ([]byte, error) {
	var b bytes.Buffer
	switch format {
	case "bmp":
		if e := bmp.Encode(&b, im); e != nil {
			return nil, e
		}
		return addBMPProfile(setBmpDPI(b.Bytes(), x, y), meta.icc), nil
	case "tif":
		if e := tiff.Encode(&b, im, &tiff.Options{Compression: tiff.Deflate}); e != nil {
			return nil, e
		}
		return addTiffMeta(setTiffDPI(b.Bytes(), x, y), meta), nil
	case "webp":
		if e := nativewebp.Encode(&b, im, &nativewebp.Options{UseExtendedFormat: x > 0 && y > 0 || len(meta.exif)+len(meta.icc)+len(meta.xmp) > 0}); e != nil {
			return nil, e
		}
		return restoreMetadataOutput(b.Bytes(), format, meta, x, y), nil

	}
	return nil, errors.New("输出格式暂不支持")
}
func restoreFormatForFile(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "png"
	case ".bmp":
		return "bmp"
	case ".tif", ".tiff":
		return "tif"
	case ".webp":
		return "webp"
	case ".psd", ".psb", ".psdt":
		return ""
	default:
		return "jpg"
	}
}

func makeExifDPI(x, y int) []byte {
	if x < 1 || y < 1 || x > 65535 || y > 65535 {
		return nil
	}
	b := make([]byte, 66)
	o := binary.LittleEndian
	copy(b, "II")
	o.PutUint16(b[2:4], 42)
	o.PutUint32(b[4:8], 8)
	o.PutUint16(b[8:10], 3)
	for i, tag := range []uint16{282, 283, 296} {
		p := 10 + 12*i
		o.PutUint16(b[p:p+2], tag)
		o.PutUint32(b[p+4:p+8], 1)
		if i == 2 {
			o.PutUint16(b[p+2:p+4], 3)
			o.PutUint16(b[p+8:p+10], 2)
		} else {
			o.PutUint16(b[p+2:p+4], 5)
			o.PutUint32(b[p+8:p+12], uint32(50+i*8))
		}
	}
	o.PutUint32(b[50:54], uint32(x))
	o.PutUint32(b[54:58], 1)
	o.PutUint32(b[58:62], uint32(y))
	o.PutUint32(b[62:66], 1)
	return b
}
func readWebpDPI(b []byte) (int, int) {
	if len(b) < 20 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0
	}
	for i := 12; i+8 < len(b); {
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		if n < 0 || n > len(b)-i-8 {
			return 0, 0
		}
		if string(b[i:i+4]) == "EXIF" {
			raw := bytes.TrimPrefix(b[i+8:i+8+n], []byte("Exif\x00\x00"))
			x, y, _ := tiffDPI(raw)
			return x, y
		}
		i += 8 + n + (n & 1)
	}
	return 0, 0
}
