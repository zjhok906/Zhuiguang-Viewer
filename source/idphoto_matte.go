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
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"mime"
	"net/http"
)

const idMaxAlpha = 2 << 20

// Read only local, single-plane 8-bit masks with an actual foreground and background.
func idDecodeMatte(b []byte) (*image.Gray, error) {
	bad := errors.New("抠图结果无效，已保留原图")
	if len(b) == 0 || len(b) > idMaxAlpha {
		return nil, bad
	}
	c, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || c.ColorModel != color.GrayModel || c.Width < 32 || c.Height < 32 || c.Width > 1024 || c.Height > 1024 {
		return nil, bad
	}
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, bad
	}
	g, ok := im.(*image.Gray)
	if !ok {
		return nil, bad
	}
	return idValidateMatte(g)
}

func idValidateMatte(g *image.Gray) (*image.Gray, error) {
	low, high := 0, 0
	for _, a := range g.Pix {
		if a <= 16 {
			low++
		}
		if a >= 192 {
			high++
		}
	}
	if low < len(g.Pix)/70 || high < len(g.Pix)/70 {
		return nil, errors.New("无法可靠区分人物和背景，已保留原图")
	}
	return g, nil
}

func idApplyMatter(tile *image.NRGBA, b, crop image.Rectangle, mask *image.Gray, bg string) (*image.NRGBA, error) {
	if tile == nil || mask == nil || b.Empty() || crop.Empty() || !crop.In(b) || tile.Bounds().Empty() || mask.Bounds().Empty() {
		return nil, errors.New("抠图尺寸与照片不匹配")
	}
	keepAlpha := bg == "transparent"
	var base []byte
	if !keepAlpha {
		var e error
		if len(bg) != 7 || bg[0] != '#' {
			return nil, errors.New("背景颜色无效")
		}
		base, e = hex.DecodeString(bg[1:])
		if e != nil || len(base) != 3 {
			return nil, errors.New("背景颜色无效")
		}
	}
	dst := image.NewNRGBA(tile.Bounds())
	mw, mh := mask.Bounds().Dx(), mask.Bounds().Dy()
	tw, th := tile.Bounds().Dx(), tile.Bounds().Dy()
	sampleX := float64(mw) / float64(b.Dx())
	sampleY := float64(mh) / float64(b.Dy())
	blend := func(a, b uint8, alpha int) uint8 { return uint8((int(a)*alpha + int(b)*(255-alpha) + 127) / 255) }
	for y := 0; y < th; y++ {
		sy := studioClamp((float64(crop.Min.Y-b.Min.Y)+(float64(y)+.5)*float64(crop.Dy())/float64(th))*sampleY-.5, 0., float64(mh-1))
		iy := int(sy)
		dy := sy - float64(iy)
		for x := 0; x < tw; x++ {
			sx := studioClamp((float64(crop.Min.X-b.Min.X)+(float64(x)+.5)*float64(crop.Dx())/float64(tw))*sampleX-.5, 0., float64(mw-1))
			ix := int(sx)
			dx := sx - float64(ix)
			ma := func(x, y int) float64 { return float64(mask.GrayAt(x+mask.Rect.Min.X, y+mask.Rect.Min.Y).Y) }
			a := int(math.Round((1-dy)*((1-dx)*ma(ix, iy)+dx*ma(min(ix+1, mw-1), iy)) + dy*((1-dx)*ma(ix, min(iy+1, mh-1))+dx*ma(min(ix+1, mw-1), min(iy+1, mh-1)))))
			p := tile.NRGBAAt(x+tile.Rect.Min.X, y+tile.Rect.Min.Y)
			if keepAlpha {
				p.A = uint8((int(p.A)*a + 127) / 255)
			} else {
				a = (int(p.A)*a + 127) / 255
				p = color.NRGBA{R: blend(p.R, base[0], a), G: blend(p.G, base[1], a), B: blend(p.B, base[2], a), A: 255}
			}
			dst.SetNRGBA(x+dst.Rect.Min.X, y+dst.Rect.Min.Y, p)
		}
	}
	return dst, nil
}

func idReadExportBody(w http.ResponseWriter, r *http.Request, allowMask bool) ([]byte, *image.Gray, error) {
	msg := errors.New("文件太大或读取失败：照片最多 28 MiB")
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if !allowMask || typ != "multipart/form-data" {
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, idMaxBytes))
		if e != nil {
			return nil, nil, msg
		}
		return b, nil, nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, idMaxBytes+idMaxAlpha+4096)
	m, e := r.MultipartReader()
	if e != nil {
		return nil, nil, msg
	}
	var photo []byte
	var mask *image.Gray
	for i := 0; i < 2; i++ {
		part, e := m.NextPart()
		if e != nil {
			return nil, nil, msg
		}
		if part.FormName() == "photo" && photo == nil {
			photo, e = io.ReadAll(io.LimitReader(part, idMaxBytes+1))
			if e != nil || int64(len(photo)) > idMaxBytes {
				return nil, nil, msg
			}
		} else if part.FormName() == "alpha" && mask == nil {
			b, e := io.ReadAll(io.LimitReader(part, idMaxAlpha+1))
			if e != nil || len(b) < 4 || len(b) > idMaxAlpha {
				return nil, nil, errors.New("抠图结果无效")
			}
			w, h := int(binary.BigEndian.Uint16(b[:2])), int(binary.BigEndian.Uint16(b[2:4]))
			if w < 32 || h < 32 || w > 1024 || h > 1024 || len(b) != 4+w*h {
				return nil, nil, errors.New("抠图尺寸无效")
			}
			mask, e = idValidateMatte(&image.Gray{Pix: b[4:], Stride: w, Rect: image.Rect(0, 0, w, h)})
			if e != nil {
				return nil, nil, e
			}
		} else {
			return nil, nil, errors.New("取景导出字段无效")
		}
		_ = part.Close()
	}
	if _, e := m.NextPart(); e != io.EOF || photo == nil || mask == nil {
		return nil, nil, errors.New("取景导出字段无效")
	}
	return photo, mask, nil
}
