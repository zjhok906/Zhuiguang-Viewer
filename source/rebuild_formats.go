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
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

func rebuildInputFormat(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".psd", ".psb", ".psdt", ".jpg", ".jpeg", ".png", ".bmp", ".tif", ".tiff", ".webp":
		return true
	}
	return false
}
func rebuildFormatFor(format, path string) string {
	if format != "same" {
		return format
	}
	return restoreFormatForFile(path)
}
func rebuildSuffix(format string) string {
	if format == "jpeg" {
		return ".jpg"
	}
	return "." + format
}

// ICC structure check before preserving the original RGB profile. Shared
// payload offsets are allowed; tag offsets cannot address the header/table.
func validPSDRGBICC(profile []byte) bool {
	if len(profile) < 132 || len(profile) > 2<<20 || int(be.Uint32(profile[:4])) != len(profile) || string(profile[16:20]) != "RGB " || string(profile[36:40]) != "acsp" {
		return false
	}
	if pcs := string(profile[20:24]); pcs != "XYZ " && pcs != "Lab " {
		return false
	}
	n := uint64(be.Uint32(profile[128:132]))
	if n > uint64(len(profile)-132)/12 {
		return false
	}
	tableEnd := 132 + n*12
	for i := uint64(0); i < n; i++ {
		p := 132 + i*12
		off, size := uint64(be.Uint32(profile[p+4:p+8])), uint64(be.Uint32(profile[p+8:p+12]))
		if off < tableEnd || off%4 != 0 || size < 8 || off > uint64(len(profile)) || size > uint64(len(profile))-off {
			return false
		}
	}
	return true
}

func rebuildConvertImage(path, format string, quality int, operation rebuildBatchParams) ([]byte, error) {
	var im image.Image
	var x, y int
	var metadata restoreMetadata
	var e error
	if ext := strings.ToLower(filepath.Ext(path)); ext == ".psd" || ext == ".psb" || ext == ".psdt" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil || !st.Mode().IsRegular() {
			return nil, errors.New("原图不可读")
		}
		im, x, y, _, e = readPSDOriginal(f, st.Size())
		if e != nil {
			return nil, e
		}
		// RGB pixel values are retained in their original color space. Attach
		// only the matching embedded RGB profile, never a guessed profile or a
		// CMYK profile to RGB data. Reject an invalid embedded RGB profile.
		var header [26]byte
		if _, err = f.ReadAt(header[:], 0); err != nil {
			return nil, err
		}
		if be.Uint16(header[24:26]) == 3 {
			profile, err := studioPSDProfile(f, st.Size())
			if err != nil {
				return nil, err
			}
			if len(profile) != 0 {
				if !validPSDRGBICC(profile) {
					return nil, errors.New("PSD RGB ICC 配置无效或不受支持，未默默丢弃颜色配置")
				}
				metadata.icc = profile
			}
		}
	} else {
		st, err := os.Lstat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 256<<20 {
			return nil, errors.New("原图不可读或太大")
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		cfg, kind, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 100_000_000 || kind != "png" && kind != "jpeg" && kind != "bmp" && kind != "tiff" && kind != "webp" {
			return nil, errors.New("图片格式或大小不支持")
		}
		if kind == "png" {
			var animated bool
			x, y, animated = readPNGPhysical(b)
			if animated {
				return nil, errors.New("不把 PNG 动画自动改为静态")
			}
		} else if kind == "jpeg" {
			x, y = readJPEGDensity(b)
		} else if kind == "tiff" {
			var multi bool
			x, y, multi = tiffDPI(b)
			if multi {
				return nil, errors.New("不把多页 TIFF 自动改为单张")
			}
		} else if kind == "bmp" {
			x, y = bmpDPI(b)
		} else if kind == "webp" {
			if isWebPAnimated(b) {
				return nil, errors.New("不把 WebP 动画自动改为静态")
			}
			x, y = readWebpDPI(b)
		}
		metadata = picMetadata(b, kind)
		im, _, e = image.Decode(bytes.NewReader(b))
		if e != nil {
			return nil, e
		}
	}
	if _, cmyk := im.(*image.CMYK); cmyk {
		metadata.icc = nil
	}
	if metadata.orientation >= 5 && metadata.orientation <= 8 {
		x, y = y, x
	}
	im, metadata, e = normalizeRestoredMetadata(im, metadata)
	if e != nil {
		return nil, e
	}
	im, e = geometryImage(im, operation)
	if e != nil {
		return nil, e
	}
	if operation.Op == "rotate" && (operation.Transform == "rotate90" || operation.Transform == "rotate270" || operation.Transform == "transpose" || operation.Transform == "transverse") {
		x, y = y, x
	}
	if format == "jpg" || format == "jpeg" || format == "bmp" {
		if t, ok := im.(interface{ Opaque() bool }); !ok || !t.Opaque() {
			rgb := image.NewRGBA(im.Bounds())
			draw.Draw(rgb, rgb.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
			draw.Draw(rgb, rgb.Bounds(), im, im.Bounds().Min, draw.Over)
			im = rgb
		}
	}
	if rebuildExtraFormat(format) {
		return restoreExtraEncode(im, format, x, y, metadata)
	}
	var out bytes.Buffer
	if format == "png" {
		if e = png.Encode(&out, im); e != nil {
			return nil, e
		}
		return restoreMetadataOutput(pngWithDensity(out.Bytes(), x, y), format, metadata, x, y), nil
	}
	if e = jpeg.Encode(&out, im, &jpeg.Options{Quality: quality}); e != nil {
		return nil, e
	}
	return restoreMetadataOutput(withJPEGDensity(out.Bytes(), x, y), format, metadata, x, y), nil
}
func readPNGPhysical(b []byte) (int, int, bool) {
	if len(b) < 33 || string(b[:8]) != "\x89PNG\r\n\x1a\n" {
		return 0, 0, false
	}
	x, y := 0, 0
	for i := 8; i+12 <= len(b); {
		n := int(be.Uint32(b[i : i+4]))
		if n < 0 || n > len(b)-i-12 {
			break
		}
		switch string(b[i+4 : i+8]) {
		case "pHYs":
			if n == 9 && b[i+16] == 1 {
				x = int((uint64(be.Uint32(b[i+8:i+12]))*254 + 5000) / 10000)
				y = int((uint64(be.Uint32(b[i+12:i+16]))*254 + 5000) / 10000)
			}
		case "acTL":
			return x, y, true
		case "IDAT":
			return x, y, false
		}
		i += 12 + n
	}
	return x, y, false
}
func readJPEGDensity(b []byte) (int, int) {
	if len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 {
		return 0, 0
	}
	for i := 2; i+4 <= len(b) && b[i] == 0xff; {
		marker := b[i+1]
		if marker == 0xda || marker == 0xd9 {
			break
		}
		n := int(be.Uint16(b[i+2 : i+4]))
		if n < 2 || n > len(b)-i-2 {
			break
		}
		if marker == 0xe0 && n >= 16 && string(b[i+4:i+9]) == "JFIF\x00" {
			x, y := int(be.Uint16(b[i+12:i+14])), int(be.Uint16(b[i+14:i+16]))
			if b[i+11] == 1 {
				return x, y
			}
			if b[i+11] == 2 {
				return (x*254 + 50) / 100, (y*254 + 50) / 100
			}
		}
		i += 2 + n
	}
	return 0, 0
}
func pngWithDensity(b []byte, x, y int) []byte {
	if x < 1 || y < 1 || x > 65535 || y > 65535 || len(b) < 33 {
		return b
	}
	var c [21]byte
	be.PutUint32(c[:4], 9)
	copy(c[4:8], "pHYs")
	be.PutUint32(c[8:12], uint32((x*10000+127)/254))
	be.PutUint32(c[12:16], uint32((y*10000+127)/254))
	c[16] = 1
	be.PutUint32(c[17:], crc32.ChecksumIEEE(c[4:17]))
	out := make([]byte, 0, len(b)+len(c))
	out = append(out, b[:33]...)
	out = append(out, c[:]...)
	return append(out, b[33:]...)
}
