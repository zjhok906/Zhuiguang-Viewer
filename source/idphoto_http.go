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
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	xdraw "golang.org/x/image/draw"
	"image"
	"image/color"
	"image/draw"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
)

// This page and its image requests stay on the app's random-token localhost origin.
//
//go:embed web/idphoto.html web/idphoto.css web/idphoto.js web/id-matte-worker.js
var idWeb embed.FS
var idRenderSlots = make(chan struct{}, 2)
var idMaxBytes int64 = 28 << 20

type idAnalysis struct {
	Width, Height, Bytes int
	Kind                 string
	Faces                []idFace
}

var idDetectionMu sync.Mutex

func idAnalyze(im image.Image, k string, n int) idAnalysis {
	b := im.Bounds()
	out := idAnalysis{b.Dx(), b.Dy(), n, k, []idFace{}}
	idDetectionMu.Lock()
	f := studioFaceBoxes(im)
	idDetectionMu.Unlock()
	for _, v := range f {
		out.Faces = append(out.Faces, idFace{X: (v[0] + v[2]) * float64(b.Dx()) / 2, Crown: v[1] * float64(b.Dy()), Chin: v[3] * float64(b.Dy()), Width: (v[2] - v[0]) * float64(b.Dx()) * .76, Clipped: v[0] <= .001 || v[1] <= .001 || v[2] >= .999 || v[3] >= .999})
	}
	return out
}
func idReadSource(ctx context.Context, b []byte) (image.Image, string, error) {
	cfg, k, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || (k != "jpeg" && k != "png") {
		return nil, k, errors.New("请选择静态 JPEG 或 PNG 照片")
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 38_000_000 {
		return nil, k, errors.New("图片像素过多（上限 3800 万）")
	}
	if k == "png" {
		_, _, multi := readPNGPhysical(b)
		if multi {
			return nil, k, errors.New("动画不能用作证件照片")
		}
	}
	// Same EXIF-aware orientation and ICC / PhotoCraft conversion as the edit & layout studio.
	f, e := os.CreateTemp("", "zhuiguang-idphoto-*."+k)
	if e != nil {
		return nil, k, e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		_ = f.Close()
		return nil, k, e
	}
	if e = f.Close(); e != nil {
		return nil, k, e
	}
	im, e := studioSource(ctx, f.Name())
	if e != nil {
		return nil, k, e
	}
	// Keep the output deterministic: do not silently synthesize a background.
	if k == "png" {
		type opaque interface{ Opaque() bool }
		if v, ok := im.(opaque); !ok || !v.Opaque() {
			return nil, k, errors.New("照片有透明区域，请用实拍、不透明的照片")
		}
	}
	return im, k, nil
}
func idScale(im image.Image, r image.Rectangle, w, h int) *image.NRGBA {
	d := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(d, d.Bounds(), im, r, draw.Src, nil)
	return d
}
func idRender(r *http.Request, im image.Image, mask *image.Gray) ([]byte, string, error) {
	q := r.URL.Query()
	p := idPresetByID(q.Get("id"))
	mode := q.Get("kind")
	errMsg := func(s string) ([]byte, string, error) { return nil, "", errors.New(s) }
	intArg := func(k string) (int, error) {
		value, e := strconv.Atoi(q.Get(k))
		if e != nil || value < 0 || value > 100000 {
			return 0, fmt.Errorf("参数 %s 无效", k)
		}
		return value, nil
	}
	if p.ID == "" {
		return errMsg("未知照片规格")
	}

	if mode != "photo" && mode != "sheet" {
		return errMsg("未知导出方式")
	}
	src := im.Bounds()
	dpi, e := intArg("dpi")
	if e != nil || dpi < 150 || dpi > 600 {
		return errMsg("DPI 须在 150–600 之间")
	}
	unit := "mm"
	if p.Unit != "" {
		unit = p.Unit
	}
	if q.Get("unit") != "" {
		unit = q.Get("unit")
	}
	w, h := p.W, p.H
	if q.Has("w") || q.Has("h") {
		var ew, eh error
		w, ew = strconv.ParseFloat(q.Get("w"), 64)
		h, eh = strconv.ParseFloat(q.Get("h"), 64)
		if ew != nil || eh != nil {
			return errMsg("无效尺寸")
		}
	}
	template := idTemplate{Name: "临时证件照", Unit: unit, W: w, H: h, DPI: dpi, Center: 50}
	if e := idValidateTemplate(template); e != nil {
		return errMsg(e.Error())
	}
	p.W, p.H = w, h
	if unit == "px" {
		p.W = w * 25.4 / float64(dpi)
		p.H = h * 25.4 / float64(dpi)
	}
	x, ex := intArg("x")
	y, ey := intArg("y")
	cw, ew := intArg("cw")
	ch, eh := intArg("ch")
	c := image.Rect(x, y, x+cw, y+ch)
	if ex != nil || ey != nil || ew != nil || eh != nil || cw < 2 || ch < 2 || !c.In(src) || math.Abs(float64(cw)-float64(ch)*p.W/p.H) > 1.01 {
		return errMsg("裁切在图片外或长宽比不符；请重新调整")
	}

	pw, ph := p.W, p.H
	pixW, pixH := studioPX(pw, dpi), studioPX(ph, dpi)
	if cw < pixW || ch < pixH {
		return errMsg("裁切内不足目标像素。请放宽取景、用更大的照片，或调低尺寸 / DPI。")
	}
	tile := idScale(im, c, pixW, pixH)
	var output image.Image = tile
	if q.Get("color") == "1" {
		if adjust, ok := studioAuto(tile, [2]float64{}, false); ok {
			output = studioTone(tile, adjust)
		}
	}

	if mask != nil {
		if r.URL.Query().Get("background") == "transparent" && mode != "photo" {
			return errMsg("透明底只用于单张 PNG；整版请选底色")
		}
		mh, mw := float64(mask.Bounds().Dy()), float64(mask.Bounds().Dx())
		// Input resize is capped and rounded to 32-pixel blocks; allow that rounding, not a rotated mask.
		if math.Abs(mw-mh*float64(src.Dx())/float64(src.Dy())) > 64 {
			return errMsg("抠图比例与原照不匹配，请重试")
		}
		toned := idScale(output, output.Bounds(), pixW, pixH)
		mounted, e := idApplyMatter(toned, src, c, mask, q.Get("background"))
		if e != nil {
			return errMsg(e.Error())
		}
		output = mounted
	}
	if mode == "photo" {
		if mask != nil && q.Get("background") == "transparent" {
			data, e := studioBytes(output, "png", dpi)
			return data, "证件照-透明底.png", e
		}
		data, e := studioBytes(output, "jpeg", dpi)
		return data, "证件照-单张.jpg", e
	}
	pw, ph = 101.6, 152.4
	switch q.Get("paper") {
	case "4x6":
	case "5x7":
		pw, ph = 127, 177.8
	case "a4":
		pw, ph = 210, 297
	default:
		return errMsg("未知纸张规格")
	}
	copies, ec := intArg("count")
	if ec != nil {
		return errMsg("份数必须是整数")
	}
	plan, e := idPagePlan(pw, ph, p.W, p.H, dpi, copies)
	if e != nil {
		return nil, "", e
	}
	if len(plan.Tiles) < copies {
		return errMsg(fmt.Sprintf("这张纸只能放 %d 份；请减少份数或换张更大的纸", len(plan.Tiles)))
	}
	d := image.NewNRGBA(image.Rect(0, 0, plan.W, plan.H))
	draw.Draw(d, d.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	for _, a := range plan.Tiles {
		draw.Draw(d, a, output, image.Point{}, draw.Src)
	}
	data, e := studioBytes(d, "jpeg", dpi)
	return data, "证件照-排版.jpg", e
}
func serveIDPhoto(w http.ResponseWriter, r *http.Request, q, origin string) bool {
	if serveIDMatteAsset(w, r, q) {
		return true
	}
	if q == "idphoto.html" || q == "id-matte-worker.js" {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; worker-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'")
	}

	switch q {
	case "idphoto.html", "idphoto.js", "idphoto.css", "id-matte-worker.js":
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "只支持读取", 405)
			return true
		}
		t := map[string]string{"idphoto.html": "text/html; charset=utf-8", "idphoto.js": "text/javascript; charset=utf-8", "idphoto.css": "text/css; charset=utf-8", "id-matte-worker.js": "text/javascript; charset=utf-8"}[q]
		w.Header().Set("Content-Type", t)
		b, e := idWeb.ReadFile("web/" + q)
		if e != nil {
			http.NotFound(w, r)
			return true
		}
		_, _ = w.Write(b)
		return true
	case "api/id-photo/templates":
		idTemplateAPI(w, r, origin)
		return true
	case "api/id-photo/presets":
		if r.Method != "GET" {
			http.Error(w, "只支持读取", 405)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(idPresets)
		return true
	case "api/id-photo/analyze", "api/id-photo/export":
		if r.Method != "POST" || r.Header.Get("Origin") != origin {
			http.Error(w, "只允许本机窗口", 403)
			return true
		}
		select {
		case idRenderSlots <- struct{}{}:
			defer func() { <-idRenderSlots }()
		default:
			http.Error(w, "证件照工具忙，请稍后重试", 429)
			return true
		}
		b, mask, e := idReadExportBody(w, r, q == "api/id-photo/export")
		if e != nil {
			http.Error(w, e.Error(), 422)
			return true
		}
		im, k, e := idReadSource(r.Context(), b)
		if e != nil {
			http.Error(w, e.Error(), 422)
			return true
		}
		if q == "api/id-photo/analyze" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(idAnalyze(im, k, len(b)))
			return true
		}
		data, name, e := idRender(r, im, mask)
		if e != nil {
			http.Error(w, e.Error(), 422)
			return true
		}
		media := "image/jpeg"
		if strings.HasSuffix(name, ".png") {
			media = "image/png"
		}
		w.Header().Set("Content-Type", media)
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", url.PathEscape(name)))
		_, _ = w.Write(data)
		return true
	}
	return false
}
