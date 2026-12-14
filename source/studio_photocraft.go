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
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

var studioPhotoCraftLimit = make(chan struct{}, 2)
var studioPhotoCraftCache struct {
	sync.Mutex
	key   string
	image image.Image
}

// All operations are fixed application commands. Neither shell nor agent-supplied
// command text is delegated to the engine; the original is never used as output.
func studioPhotoCraftRun(ctx context.Context, source, op string, params string) (image.Image, error) {
	if cli == "" {
		return nil, errors.New("此操作需要随追光提供的 PhotoCraft 引擎")
	}
	if op != "image.autoColor" && op != "edit.convertToProfile" {
		return nil, errors.New("追光不支持该 PhotoCraft 操作")
	}
	if e := verifyBundled(); e != nil {
		return nil, e
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	select {
	case studioPhotoCraftLimit <- struct{}{}:
		defer func() { <-studioPhotoCraftLimit }()
	case <-ctx.Done():
		return nil, errors.New("专业图像操作已取消")
	}
	d, e := os.MkdirTemp("", "zhuiguang-pc-out-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(d)
	dst := filepath.Join(d, "proof.png")
	cmd := exec.CommandContext(ctx, cli, "run", source, "--cmd", op, "--params", params, "--out", dst, "--metadata", "scrub", "--no-gpu")
	silent(cmd)
	if e = cmd.Run(); e != nil {
		return nil, errors.New("PhotoCraft 本次没能完成处理；保留当前作业与原图")
	}
	f, e := os.Open(dst)
	if e != nil {
		return nil, errors.New("PhotoCraft 未生成图像")
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (300<<20)+1))
	if e != nil || len(b) > 300<<20 {
		return nil, errors.New("PhotoCraft 输出不可读或超出尺寸上限")
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || int64(cfg.Width)*int64(cfg.Height) > 70_000_000 {
		return nil, errors.New("PhotoCraft 输出不是有效的原尺寸图像")
	}
	return png.Decode(bytes.NewReader(b))
}
func studioPhotoCraftAuto(ctx context.Context, src image.Image) (image.Image, error) {
	d, e := os.MkdirTemp("", "zhuiguang-pc-in-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(d)
	srcp := filepath.Join(d, "source.png")
	f, e := os.OpenFile(srcp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return nil, e
	}
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	e = enc.Encode(f, src)
	closeErr := f.Close()
	if e != nil {
		return nil, e
	}
	if closeErr != nil {
		return nil, closeErr
	}
	im, e := studioPhotoCraftRun(ctx, srcp, "image.autoColor", "{}")
	if e != nil {
		return nil, e
	}
	if im.Bounds().Size() != src.Bounds().Size() {
		return nil, errors.New("专业校色结果尺寸与原图不同，未采用")
	}
	return studioPhotoCraftBlend(src, im), nil
}
func studioPhotoCraftSRGB(ctx context.Context, path string, w, h int, orientation uint16) (image.Image, error) {
	im, e := studioPhotoCraftRun(ctx, path, "edit.convertToProfile", `{"profile":"srgb","intent":"relative","bpc":true,"flatten":true}`)
	if e != nil {
		return nil, e
	}
	sw, sh := w, h
	if orientation >= 5 && orientation <= 8 {
		sw, sh = h, w
	}
	if im.Bounds().Dx() != sw || im.Bounds().Dy() != sh {
		if im.Bounds().Dx() != w || im.Bounds().Dy() != h {
			return nil, errors.New("ICC 转换后的尺寸不一致")
		}
		im, _, e = normalizeRestoredMetadata(im, restoreMetadata{orientation: orientation})
	}
	return im, e
}
func studioPhotoCraftCached(ctx context.Context, key string, im image.Image) (image.Image, error) {
	studioPhotoCraftCache.Lock()
	if studioPhotoCraftCache.key == key && studioPhotoCraftCache.image != nil {
		out := studioPhotoCraftCache.image
		studioPhotoCraftCache.Unlock()
		return out, nil
	}
	studioPhotoCraftCache.Unlock()
	out, e := studioPhotoCraftAuto(ctx, im)
	if e != nil {
		return nil, e
	}
	if int64(out.Bounds().Dx())*int64(out.Bounds().Dy()) <= 16_000_000 {
		studioPhotoCraftCache.Lock()
		studioPhotoCraftCache.key = key
		studioPhotoCraftCache.image = out
		studioPhotoCraftCache.Unlock()
	}
	return out, nil
}

// Estimate a conservative amount from midtone patches, rather than treating
// the engine's full Auto Color output as neutral evidence on every scene.
func studioPhotoCraftBlend(in, adjusted image.Image) image.Image {
	b := in.Bounds()
	ab := adjusted.Bounds()
	var weights []float64
	clipped, n := 0, 0
	for y := 0; y < b.Dy(); y += max(1, b.Dy()/55) {
		for x := 0; x < b.Dx(); x += max(1, b.Dx()/55) {
			a := color.NRGBAModel.Convert(in.At(x+b.Min.X, y+b.Min.Y)).(color.NRGBA)
			z := color.NRGBAModel.Convert(adjusted.At(x+ab.Min.X, y+ab.Min.Y)).(color.NRGBA)
			if a.A < 230 || a.G < 55 || a.G > 210 || min(a.R, a.G, a.B) < 35 || max(a.R, a.G, a.B) > 231 || int(max(a.R, a.G, a.B))-int(min(a.R, a.G, a.B)) > 95 {
				continue
			}
			n++
			if max(z.R, z.G, z.B) >= 252 || min(z.R, z.G, z.B) <= 5 {
				clipped++
			}
			ar, ab := float64(a.R)-float64(a.G), float64(a.B)-float64(a.G)
			dr, db := float64(z.R)-float64(z.G)-ar, float64(z.B)-float64(z.G)-ab
			dot := ar*dr + ab*db
			if dr*dr+db*db < 16 || dot >= 0 {
				continue
			}
			weights = append(weights, studioClamp(-dot/(dr*dr+db*db), 0., 1.))
		}
	}
	strength := .30
	if len(weights) >= max(12, n/3) {
		sort.Float64s(weights)
		median := weights[len(weights)/2]
		spread := weights[len(weights)*3/4] - weights[len(weights)/4]
		strength = studioClamp(median, .04, .90)
		if spread > .42 {
			strength = min(strength, .35)
		}
	}
	if n > 0 && float64(clipped)/float64(n) > .12 {
		strength = min(strength, .38)
	}
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	mix := func(a, z uint8) uint8 { return uint8(math.Round(float64(a)*(1-strength) + float64(z)*strength)) }
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			a := color.NRGBAModel.Convert(in.At(x+b.Min.X, y+b.Min.Y)).(color.NRGBA)
			z := color.NRGBAModel.Convert(adjusted.At(x+ab.Min.X, y+ab.Min.Y)).(color.NRGBA)
			out.SetNRGBA(x, y, color.NRGBA{mix(a.R, z.R), mix(a.G, z.G), mix(a.B, z.B), a.A})
		}
	}
	return out
}
