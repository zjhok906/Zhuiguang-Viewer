package main

import (
	"errors"
	"image"
	"image/color"
	"math"
)

func geometryImage(im image.Image, p rebuildBatchParams) (image.Image, error) {
	switch p.Op {
	case "resize":
		return fitRebuildImage(im, p)
	case "rotate":
		return rotateRebuildImage(im, p.Transform)
	default:
		return im, nil
	}
}
func fitRebuildImage(src image.Image, p rebuildBatchParams) (image.Image, error) {
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	w, h := p.Width, p.Height
	switch {
	case p.Percent != 0:
		if p.Percent < 1 || p.Percent > 400 {
			return nil, errors.New("缩放百分比不在 1–400")
		}
		w, h = max(1, (sw*p.Percent+50)/100), max(1, (sh*p.Percent+50)/100)
	case w <= 0 && h <= 0:
		return nil, errors.New("请填写宽度或高度")
	case w < 0 || h < 0:
		return nil, errors.New("尺寸不能为负")
	case !(p.Exact && w > 0 && h > 0):
		factor := math.Inf(1)
		if w > 0 {
			factor = float64(w) / float64(sw)
		}
		if h > 0 {
			factor = math.Min(factor, float64(h)/float64(sh))
		}
		w, h = max(1, int(math.Round(float64(sw)*factor))), max(1, int(math.Round(float64(sh)*factor)))
	}
	if w > 12000 || h > 12000 || int64(w)*int64(h) > 100_000_000 {
		return nil, errors.New("目标尺寸超过处理范围")
	}
	if w == sw && h == sh {
		return src, nil
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	clamp := func(v, limit float64) float64 { return math.Max(0, math.Min(v, limit)) }
	for y := 0; y < h; y++ {
		sy := clamp((float64(y)+.5)*float64(sh)/float64(h)-.5, float64(sh-1))
		iy := int(sy)
		fy := sy - float64(iy)
		for x := 0; x < w; x++ {
			sx := clamp((float64(x)+.5)*float64(sw)/float64(w)-.5, float64(sw-1))
			ix := int(sx)
			fx := sx - float64(ix)
			sample := [4]color.Color{src.At(bounds.Min.X+ix, bounds.Min.Y+iy), src.At(bounds.Min.X+min(ix+1, sw-1), bounds.Min.Y+iy), src.At(bounds.Min.X+ix, bounds.Min.Y+min(iy+1, sh-1)), src.At(bounds.Min.X+min(ix+1, sw-1), bounds.Min.Y+min(iy+1, sh-1))}
			weights := [4]float64{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy}
			var channels [4]float64
			for j, s := range sample {
				r, g, b, a := s.RGBA()
				channels[0] += float64(r) * weights[j]
				channels[1] += float64(g) * weights[j]
				channels[2] += float64(b) * weights[j]
				channels[3] += float64(a) * weights[j]
			}
			at := dst.PixOffset(x, y)
			for j, c := range channels {
				dst.Pix[at+j] = uint8(math.Round(c / 257))
			}
		}
	}
	return dst, nil
}
func rotateRebuildImage(src image.Image, kind string) (image.Image, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	switch kind {
	case "rotate90", "rotate270", "transpose", "transverse":
		dw, dh = h, w
	case "rotate180", "flip-horizontal", "flip-vertical":
	default:
		return nil, errors.New("不支持该旋转／翻转方式")
	}
	out := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			sx, sy := x, y
			switch kind {
			case "rotate90":
				sx, sy = y, h-1-x
			case "rotate270":
				sx, sy = w-1-y, x
			case "rotate180":
				sx, sy = w-1-x, h-1-y
			case "flip-horizontal":
				sx, sy = w-1-x, y
			case "flip-vertical":
				sx, sy = x, h-1-y
			case "transpose":
				sx, sy = y, x
			case "transverse":
				sx, sy = w-1-y, h-1-x
			}
			out.Set(x, y, src.At(b.Min.X+sx, b.Min.Y+sy))
		}
	}
	return out, nil
}
