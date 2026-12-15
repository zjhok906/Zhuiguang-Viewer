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
	"errors"
	"fmt"
	"image"
	"math"
)

type idPreset struct {
	ID, Label                                                           string
	W, H, HeadMin, HeadMax, TopMin, TopMax, BottomMin, FaceMin, FaceMax float64
	Unit                                                                string
}

var idPresets = []idPreset{
	{ID: "cn-paper", Label: "中国护照 · 驻芝加哥总领馆纸质规格", W: 33, H: 48, HeadMin: 28, HeadMax: 33, TopMin: 3, TopMax: 5, BottomMin: 7, FaceMin: 15, FaceMax: 22},
	{ID: "us-paper", Label: "美国护照 · 纸质", W: 50.8, H: 50.8, HeadMin: 25.4, HeadMax: 34.925},
	{ID: "us-visa", Unit: "px", Label: "美国签证 · 电子上传", W: 600, H: 600, HeadMin: 300, HeadMax: 414},
	{ID: "uk-paper", Label: "英国护照 · 纸质", W: 35, H: 45, HeadMin: 29, HeadMax: 34},
	{ID: "uk-digital", Unit: "px", Label: "英国护照 · 数字尺寸", W: 600, H: 750},
	{ID: "ca-paper", Label: "加拿大护照 · 纸质", W: 50, H: 70, HeadMin: 31, HeadMax: 36},
	{ID: "ca-digital", Unit: "px", Label: "加拿大护照 · 数字尺寸", W: 1200, H: 1800, HeadMin: 810, HeadMax: 900},
	{ID: "jp-paper", Label: "日本护照 · 纸质", W: 35, H: 45, HeadMin: 32, HeadMax: 36, TopMin: 2, TopMax: 6},
	{ID: "fr-visa", Label: "法国签证 · 纸质", W: 35, H: 45, HeadMin: 32, HeadMax: 36},
	{ID: "sg-digital", Unit: "px", Label: "新加坡 ICA · 在线申请照片", W: 400, H: 514},
	{ID: "de-digital", Label: "德国护照/身份证 · 排版参考", W: 35, H: 45},
	{ID: "custom", Label: "自定义证件照", W: 33, H: 48},
}

func idPresetByID(id string) idPreset {
	for _, p := range idPresets {
		if p.ID == id {
			return p
		}
	}
	return idPreset{}
}

type idFace struct {
	X, Crown, Chin, Width float64
	Clipped               bool
}

func idSuggestedCrop(b image.Rectangle, p idPreset, f idFace) (image.Rectangle, bool) {
	if b.Empty() || p.W <= 0 || p.H <= 0 || f.Clipped || f.Crown >= f.Chin || f.Crown < float64(b.Min.Y) || f.Chin > float64(b.Max.Y) {
		return image.Rectangle{}, false
	}
	head := f.Chin - f.Crown
	fill := .69
	top := .09
	if p.HeadMin > 0 && p.HeadMax >= p.HeadMin {
		fill = (p.HeadMin + p.HeadMax) / 2 / p.H
	}
	if p.TopMin > 0 {
		top = (p.TopMin + p.TopMax) / 2 / p.H
	}
	h := int(math.Round(head / fill))
	w := int(math.Round(float64(h) * p.W / p.H))
	if h > b.Dy() || w > b.Dx() || min(h, w) < 2 {
		return image.Rectangle{}, false
	}
	x := max(b.Min.X, min(b.Max.X-w, int(math.Round(f.X-float64(w)/2))))
	y := max(b.Min.Y, min(b.Max.Y-h, int(math.Round(f.Crown-float64(h)*top))))
	r := image.Rect(x, y, x+w, y+h)
	a := idHeadMetrics(r, p, f)
	if a.Crown < 0 || a.Bottom < 0 || math.Abs((f.X-float64(x))/float64(w)-.5) > .10 {
		return image.Rectangle{}, false
	}
	if p.TopMin > 0 && (a.Crown < p.TopMin-.03 || a.Crown > p.TopMax+.03) || p.BottomMin > 0 && a.Bottom < p.BottomMin-.03 {
		return image.Rectangle{}, false
	}
	return r, true
}

type idMetrics struct{ Head, Crown, Bottom, Face, Center float64 }

func idHeadMetrics(r image.Rectangle, p idPreset, f idFace) idMetrics {
	h, w := float64(r.Dy()), float64(r.Dx())
	return idMetrics{(f.Chin - f.Crown) / h * p.H, (f.Crown - float64(r.Min.Y)) / h * p.H, (float64(r.Max.Y) - f.Chin) / h * p.H, f.Width / w * p.W, (f.X - float64(r.Min.X)) / w}
}

type idPaper struct {
	W, H  int
	Tiles []image.Rectangle
}

func idPagePlan(pw, ph, tw, th float64, dpi, count int) (idPaper, error) {
	if !(pw > 0 && ph > 0 && tw > 0 && th > 0 && pw <= 300 && ph <= 310) || dpi < 150 || dpi > 600 || count < 1 || count > 100 {
		return idPaper{}, errors.New("纸张或尺寸不在安全范围")
	}
	// A 2 mm gap leaves an actual trimming gutter. Center the populated row/grid.
	// Grid positions use mm, with fixed raster tile pixel size on every row.
	const gap = 2.
	cols := int(math.Floor((pw + gap + 1e-9) / (tw + gap)))
	rows := int(math.Floor((ph + gap + 1e-9) / (th + gap)))
	if cols < 1 || rows < 1 {
		return idPaper{}, errors.New("所选纸张放不下此尺寸")
	}
	n := min(count, cols*rows)
	cols = min(n, cols)
	rows = (n + cols - 1) / cols
	if cols < 1 || rows < 1 {
		return idPaper{}, errors.New("没有排版位置")
	}
	x0 := (pw - float64(cols)*tw - float64(cols-1)*gap) / 2
	y0 := (ph - float64(rows)*th - float64(rows-1)*gap) / 2
	p := idPaper{W: studioPX(pw, dpi), H: studioPX(ph, dpi)}
	tileW, tileH := studioPX(tw, dpi), studioPX(th, dpi)
	for i := 0; i < n; i++ {
		// Round the tile once and adjust its origin if independent rounding would overrun the sheet.
		x := min(max(0, studioPX(x0+float64(i%cols)*(tw+gap), dpi)), p.W-tileW)
		y := min(max(0, studioPX(y0+float64(i/cols)*(th+gap), dpi)), p.H-tileH)
		r := image.Rect(x, y, x+tileW, y+tileH)
		if r.Empty() || !r.In(image.Rect(0, 0, p.W, p.H)) {
			return idPaper{}, fmt.Errorf("排版像素超出画纸：%v", r)
		}
		p.Tiles = append(p.Tiles, r)
	}
	return p, nil
}
