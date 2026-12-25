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
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"math"
)

type studioTransfer func(float64) float64

func studioICCNum(b []byte) float64 { return float64(int32(binary.BigEndian.Uint32(b[:4]))) / 65536 }
func studioTRC(p []byte) (studioTransfer, error) {
	if len(p) < 12 {
		return nil, errors.New("ICC 色调曲线太短")
	}
	switch string(p[:4]) {
	case "curv":
		n := int(binary.BigEndian.Uint32(p[8:12]))
		if n < 0 || n > len(p[12:])/2 {
			return nil, errors.New("ICC 曲线无效")
		}
		if n == 0 {
			return func(v float64) float64 { return v }, nil
		}
		if n == 1 {
			g := float64(binary.BigEndian.Uint16(p[12:14])) / 256
			if g <= 0 {
				return nil, errors.New("ICC gamma 无效")
			}
			return func(v float64) float64 { return math.Pow(v, g) }, nil
		}
		return func(v float64) float64 {
			f := studioClamp(v, 0, 1) * float64(n-1)
			i := int(f)
			a := float64(binary.BigEndian.Uint16(p[12+2*i:]))
			b := float64(binary.BigEndian.Uint16(p[12+2*min(i+1, n-1):]))
			return (a + (b-a)*(f-float64(i))) / 65535
		}, nil
	case "para":
		k := int(binary.BigEndian.Uint16(p[8:10]))
		lengths := []int{1, 3, 4, 5, 7}
		if k < 0 || k >= len(lengths) || len(p) < 12+4*lengths[k] {
			return nil, errors.New("ICC 参数曲线无效")
		}
		var q [7]float64
		for i := 0; i < lengths[k]; i++ {
			q[i] = studioICCNum(p[12+4*i:])
		}
		if q[0] <= 0 || k > 0 && q[1] == 0 {
			return nil, errors.New("ICC 参数曲线无效")
		}
		return func(x float64) float64 {
			switch k {
			case 0:
				return math.Pow(x, q[0])
			case 1:
				if x >= -q[2]/q[1] {
					return math.Pow(max(0, q[1]*x+q[2]), q[0])
				}
				return 0
			case 2:
				if x >= -q[2]/q[1] {
					return math.Pow(max(0, q[1]*x+q[2]), q[0]) + q[3]
				}
				return q[3]
			case 3:
				if x >= q[4] {
					return math.Pow(max(0, q[1]*x+q[2]), q[0])
				}
				return q[3] * x
			default:
				if x >= q[4] {
					return math.Pow(max(0, q[1]*x+q[2]), q[0]) + q[5]
				}
				return q[3]*x + q[6]
			}
		}, nil
	}
	return nil, errors.New("不识别的 ICC 曲线")
}

// RGB matrix/TRC profiles such as common Adobe RGB and Display P3 are
// transformed into one D65 sRGB working space for mixed-source composition.
func studioICC(im image.Image, p []byte) (image.Image, error) {
	if len(p) == 0 {
		return im, nil
	}
	nope := errors.New("此照片的 ICC 不是支持的 RGB 矩阵配置；请先转换到 sRGB 后再排版")
	if len(p) < 132 || string(p[36:40]) != "acsp" || string(p[16:20]) != "RGB " || string(p[20:24]) != "XYZ " {
		return nil, nope
	}
	n := int(binary.BigEndian.Uint32(p[128:132]))
	if n < 0 || n > (len(p)-132)/12 {
		return nil, nope
	}
	tags := map[string][]byte{}
	for i := 0; i < n; i++ {
		row := p[132+12*i : 144+12*i]
		o, l := uint64(binary.BigEndian.Uint32(row[4:8])), uint64(binary.BigEndian.Uint32(row[8:12]))
		if o+l > uint64(len(p)) {
			return nil, nope
		}
		tags[string(row[:4])] = p[o : o+l]
	}
	var col [3][3]float64
	var lut [3][256]float64
	for i, ch := range []string{"r", "g", "b"} {
		xy, tr := tags[ch+"XYZ"], tags[ch+"TRC"]
		if len(xy) < 20 || string(xy[:4]) != "XYZ " {
			return nil, nope
		}
		f, e := studioTRC(tr)
		if e != nil {
			return nil, nope
		}
		for j := 0; j < 3; j++ {
			col[i][j] = studioICCNum(xy[8+4*j:])
		}
		for j := 0; j < 256; j++ {
			v := f(float64(j) / 255)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, nope
			}
			lut[i][j] = v
		}
	}
	// A single product of Bradford D50→D65 and XYZ→linear sRGB matrices.
	// Matrix convention here is row-major. Source colors can lie beyond sRGB.
	mat := [3][3]float64{
		{3.1338561, -1.6168667, -0.4906146},
		{-0.9787684, 1.9161415, 0.0334540},
		{0.0719453, -0.2289914, 1.4052427},
	}
	var mix [3][3]float64
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				mix[i][j] += mat[i][k] * col[j][k]
			}
		}
	}
	b := im.Bounds()
	o := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			l, m, n := lut[0][c.R], lut[1][c.G], lut[2][c.B]
			get := func(i int) uint8 { return uint8(math.Round(255 * studioSRGB(mix[i][0]*l+mix[i][1]*m+mix[i][2]*n))) }
			o.SetNRGBA(x, y, color.NRGBA{get(0), get(1), get(2), c.A})
		}
	}
	return o, nil
}

func studioPSDProfile(r io.ReaderAt, size int64) ([]byte, error) {
	var b [30]byte
	if size < 34 {
		return nil, nil
	}
	if _, e := r.ReadAt(b[:], 0); e != nil {
		return nil, e
	}
	if string(b[:4]) != "8BPS" {
		return nil, nil
	}

	p := int64(30) + int64(binary.BigEndian.Uint32(b[26:30]))
	var z [4]byte
	if p > size-4 {
		return nil, errors.New("PSD 资源边界无效")
	}
	if _, e := r.ReadAt(z[:], p); e != nil {
		return nil, e
	}
	end := p + 4 + int64(binary.BigEndian.Uint32(z[:]))
	if end > size {
		return nil, errors.New("PSD 资源边界无效")
	}
	p += 4
	var profile []byte
	bad := errors.New("PSD 资源结构损坏，未默默丢弃颜色配置")
	for i := 0; p < end; i++ {
		if i >= maxPSDResources || end-p < 12 {
			return nil, bad
		}
		var a [7]byte
		if _, e := r.ReadAt(a[:], p); e != nil || string(a[:4]) != "8BIM" {
			return nil, bad
		}
		p += 6 + (int64(a[6])+2)&^1
		if p+4 > end {
			return nil, bad
		}
		if _, e := r.ReadAt(z[:], p); e != nil {
			return nil, e
		}
		p += 4
		n := int64(binary.BigEndian.Uint32(z[:]))
		if n+(n%2) > end-p {
			return nil, bad
		}
		if binary.BigEndian.Uint16(a[4:6]) == 1039 {
			if profile != nil || n < 132 || n > 4<<20 {
				return nil, errors.New("PSD ICC 资源长度无效")
			}
			profile = make([]byte, n)
			if _, e := r.ReadAt(profile, p); e != nil {
				return nil, e
			}
		}
		p += (n + 1) &^ 1
	}
	return profile, nil
}
