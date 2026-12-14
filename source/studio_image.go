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
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type studioRect struct{ X, Y, W, H float64 }

func studioPX(mm float64, dpi int) int { return int(math.Round(mm * float64(dpi) / 25.4)) }
func studioPixelRect(r studioRect, dpi int) image.Rectangle {
	return image.Rect(studioPX(r.X, dpi), studioPX(r.Y, dpi), studioPX(r.X+r.W, dpi), studioPX(r.Y+r.H, dpi))
}
func studioClamp(a, b, c float64) float64 { return math.Min(c, math.Max(b, a)) }
func studioCrop(b image.Rectangle, ratio, dx, dy float64, manual bool, protect []image.Rectangle) (image.Rectangle, bool) {
	w, h := float64(b.Dx()), float64(b.Dy())
	if w/h > ratio {
		w = h * ratio
	} else {
		h = w / ratio
	}
	iw, ih := min(b.Dx(), max(1, int(math.Round(w)))), min(b.Dy(), max(1, int(math.Round(h))))
	xmax, ymax := b.Max.X-iw, b.Max.Y-ih
	x, y := float64(b.Min.X)+(float64(xmax-b.Min.X))*studioClamp(.5+dx, 0, 1), float64(b.Min.Y)+float64(ymax-b.Min.Y)*studioClamp(.5+dy, 0, 1)
	if manual {
		return image.Rect(int(math.Round(x)), int(math.Round(y)), int(math.Round(x))+iw, int(math.Round(y))+ih), false
	}
	if len(protect) == 0 {
		return image.Rect(int(x), int(y), int(x)+iw, int(y)+ih), false
	}
	f := protect[0].Intersect(b)
	for _, q := range protect[1:] {
		f = f.Union(q.Intersect(b))
	}
	xl, xh := max(b.Min.X, f.Max.X-iw), min(xmax, f.Min.X)
	yl, yh := max(b.Min.Y, f.Max.Y-ih), min(ymax, f.Min.Y)
	if xl > xh || yl > yh {
		return image.Rect(int(x), int(y), int(x)+iw, int(y)+ih), true
	}
	ix, iy := int(math.Round(studioClamp(x, float64(xl), float64(xh)))), int(math.Round(studioClamp(y, float64(yl), float64(yh))))
	return image.Rect(ix, iy, ix+iw, iy+ih), false
}

type studioAdjust struct {
	PhotoCraft bool       `json:"photoCraft"`
	Gain       [3]float64 `json:"gain"`
	Exposure   float64    `json:"exposure"`
	Contrast   float64    `json:"contrast"`
	Curve      float64    `json:"curve"`
	Y          int        `json:"yellow"`
	M          int        `json:"magenta"`
	C          int        `json:"cyan"`
	D          int        `json:"density"`
	Straight   float64    `json:"straight"`
	Angle      int        `json:"angle"`
}

func studioNeutral() studioAdjust { return studioAdjust{Gain: [3]float64{1, 1, 1}} }
func studioLinear(v float64) float64 {
	if v <= .04045 {
		return v / 12.92
	}
	return math.Pow((v+.055)/1.055, 2.4)
}
func studioSRGB(v float64) float64 {
	v = studioClamp(v, 0, 1)
	if v <= .0031308 {
		return 12.92 * v
	}
	return 1.055*math.Pow(v, 1./2.4) - .055
}
func studioAuto(im image.Image, at [2]float64, reference bool) (studioAdjust, bool) {
	a := studioNeutral()
	b := im.Bounds()
	if b.Empty() {
		return a, false
	}
	steps := 24
	vals := [3][]float64{}
	channel := func(r image.Rectangle) ([3]float64, bool) {
		var p [3]float64
		n := 0.
		for y := r.Min.Y; y < r.Max.Y; y += max(1, r.Dy()/5) {
			for x := r.Min.X; x < r.Max.X; x += max(1, r.Dx()/5) {
				c := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
				if c.A < 230 || max(c.R, c.G, c.B) > 248 || min(c.R, c.G, c.B) < 22 {
					continue
				}
				p[0] += studioLinear(float64(c.R) / 255)
				p[1] += studioLinear(float64(c.G) / 255)
				p[2] += studioLinear(float64(c.B) / 255)
				n++
			}
		}
		if n < 3 {
			return p, false
		}
		for i := range p {
			p[i] /= n
		}
		return p, true
	}
	add := func(p [3]float64) {
		for i := range p {
			vals[i] = append(vals[i], math.Log(p[i]/p[1]))
		}
	}
	if reference {
		x, y := b.Min.X+int(at[0]*float64(b.Dx())), b.Min.Y+int(at[1]*float64(b.Dy()))
		d := max(2, min(18, min(b.Dx(), b.Dy())/70))
		p, ok := channel(image.Rect(x-d, y-d, x+d+1, y+d+1).Intersect(b))
		if !ok {
			return a, false
		}
		add(p)
	} else {
		for iy := 0; iy < steps; iy++ {
			for ix := 0; ix < steps; ix++ {
				x, y := b.Min.X+ix*b.Dx()/steps, b.Min.Y+iy*b.Dy()/steps
				xx, yy := b.Min.X+(ix+1)*b.Dx()/steps, b.Min.Y+(iy+1)*b.Dy()/steps
				p, ok := channel(image.Rect(x, y, xx, yy))
				if !ok {
					continue
				}
				cmax, cmin := max(p[0], p[1], p[2]), min(p[0], p[1], p[2])
				if cmax-cmin > 0.53*cmax || p[1] < .075 || p[1] > .72 {
					continue
				}
				add(p)
			}
		}
		n := len(vals[0])
		if n < 12 {
			return a, false
		}
		for i := range vals {
			sort.Float64s(vals[i])
			if vals[i][n*3/4]-vals[i][n/4] > .24 {
				return a, false
			}
		}
	}
	for i := range vals {
		m := vals[i][len(vals[i])/2]
		if math.Abs(m) > .95 && !reference {
			return a, false
		}
		a.Gain[i] = studioClamp(math.Exp(-m), .43, 2.3)
	}
	return a, true
}
func studioTone(im image.Image, p studioAdjust) image.Image {
	var lut [3][256]uint8
	bias := [3]int{p.C, p.M, p.Y}
	for j := 0; j < 3; j++ {
		g := p.Gain[j]
		if g == 0 {
			g = 1
		}
		g *= math.Exp2(p.Exposure + float64(p.D-bias[j])*.09)
		for i := 0; i < 256; i++ {
			v := studioLinear(float64(i)/255) * g
			v = math.Pow(studioClamp(v, 0, 1), math.Exp2(-p.Curve))
			v = (v-.18)*math.Exp2(p.Contrast) + .18
			lut[j][i] = uint8(math.Round(255 * studioSRGB(v)))
		}
	}
	b := im.Bounds()
	o := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := color.NRGBAModel.Convert(im.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			o.SetNRGBA(x, y, color.NRGBA{lut[0][c.R], lut[1][c.G], lut[2][c.B], c.A})
		}
	}
	return o
}

func studioSource(ctx context.Context, path string) (image.Image, error) {
	st, e := os.Lstat(path)
	if e != nil || !local(path) || !st.Mode().IsRegular() || st.Size() > 256<<20 {
		return nil, errors.New("照片不可读、已移走或文件过大")
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".psd" || ext == ".psb" || ext == ".psdt" {
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		prof, err := studioPSDProfile(f, st.Size())
		if err != nil {
			return nil, err
		}
		if len(prof) >= 20 && string(prof[16:20]) == "CMYK" {
			var h [26]byte
			if _, e = f.ReadAt(h[:], 0); e != nil {
				return nil, e
			}
			return studioPhotoCraftSRGB(ctx, path, int(binary.BigEndian.Uint32(h[18:22])), int(binary.BigEndian.Uint32(h[14:18])), 1)
		}
		im, _, _, _, e := readPSDOriginal(f, st.Size())
		if e != nil {
			return nil, e
		}
		cv, err := studioICC(im, prof)
		if err != nil && cli != "" && len(prof) >= 132 {
			return studioPhotoCraftSRGB(ctx, path, im.Bounds().Dx(), im.Bounds().Dy(), 1)
		}
		return cv, err
	}
	if raw[ext] {
		data, err := developRebuildRAW(ctx, path)
		if err != nil {
			return nil, err
		}
		im, _, err := image.Decode(bytes.NewReader(data))
		return im, err
	}
	rawBytes, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	cfg, k, e := image.DecodeConfig(bytes.NewReader(rawBytes))
	if e != nil && cli != "" {
		rawBytes, e = decode(ctx, path)
		if e == nil {
			cfg, k, e = image.DecodeConfig(bytes.NewReader(rawBytes))
		}
	}
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 70_000_000 {
		return nil, errors.New("此图暂不能进入原尺寸修图")
	}
	if k == "png" {
		_, _, animated := readPNGPhysical(rawBytes)
		if animated {
			return nil, errors.New("此处不静默扁平化动画")
		}
	}
	if k == "tiff" {
		_, _, multi := tiffDPI(rawBytes)
		if multi {
			return nil, errors.New("此处不静默扁平化多页 TIFF")
		}
	}
	if k == "webp" && isWebPAnimated(rawBytes) || k == "gif" {
		return nil, errors.New("此处不静默扁平化动画")
	}
	im, _, e := image.Decode(bytes.NewReader(rawBytes))
	if e != nil {
		return nil, e
	}
	m := picMetadataICC(rawBytes, k, true)
	if _, isCMYK := im.(*image.CMYK); isCMYK {
		if len(m.icc) < 132 {
			return nil, errors.New("此 CMYK 图片没有可用 ICC，无法准确转成 sRGB")
		}
		return studioPhotoCraftSRGB(ctx, path, cfg.Width, cfg.Height, m.orientation)
	}
	im, _, e = normalizeRestoredMetadata(im, m)
	if e != nil {
		return nil, e
	}
	cv, err := studioICC(im, m.icc)
	if err != nil && cli != "" && len(m.icc) >= 132 {
		return studioPhotoCraftSRGB(ctx, path, cfg.Width, cfg.Height, m.orientation)
	}
	return cv, err
}

func studioOriginalPoint(angle int, x, y float64) [2]float64 {
	switch angle {
	case 90:
		return [2]float64{y, 1 - x}
	case 180:
		return [2]float64{1 - x, 1 - y}
	case 270:
		return [2]float64{1 - y, x}
	}
	return [2]float64{x, y}
}

func studioStraighten(src image.Image, degrees float64) image.Image {
	if degrees == 0 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	a := degrees * math.Pi / 180
	co, si := math.Cos(a), math.Sin(a)
	mw, mh := float64(w-1)/2, float64(h-1)/2
	z := math.Abs(co) + math.Abs(si)*max(float64(w)/float64(h), float64(h)/float64(w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			xx, yy := (float64(x)-mw)/z, (float64(y)-mh)/z
			ix, iy := int(math.Round(co*xx+si*yy+mw)), int(math.Round(-si*xx+co*yy+mh))
			out.Set(x, y, src.At(b.Min.X+max(0, min(w-1, ix)), b.Min.Y+max(0, min(h-1, iy))))
		}
	}
	return out
}
