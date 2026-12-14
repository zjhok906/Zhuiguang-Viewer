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
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/tiff"
)

func rebuildRAWBatchInput(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".nef")
}
func rebuildRAWBatchFormat(format string) bool {
	return format == "jpeg" || format == "jpg" || format == "png" || format == "tif"
}

// Read the first IFD and its RGB profile without loading the raster.
func readDevelopedTIFFProfile(f *os.File) []byte {
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	var head [8]byte
	if _, err = f.ReadAt(head[:], 0); err != nil {
		return nil
	}
	var order binary.ByteOrder
	switch string(head[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return nil
	}
	if order.Uint16(head[2:]) != 42 {
		return nil
	}
	start := int64(order.Uint32(head[4:]))
	if start < 8 || start > st.Size()-6 {
		return nil
	}
	var count [2]byte
	if _, err = f.ReadAt(count[:], start); err != nil {
		return nil
	}
	n := int64(order.Uint16(count[:]))
	if n > 4096 || n > (st.Size()-start-6)/12 {
		return nil
	}
	entries := make([]byte, n*12)
	if _, err = f.ReadAt(entries, start+2); err != nil {
		return nil
	}
	for i := 0; i < len(entries); i += 12 {
		v := entries[i : i+12]
		if order.Uint16(v) != 34675 {
			continue
		}
		typ := order.Uint16(v[2:])
		size, offset := int64(order.Uint32(v[4:])), int64(order.Uint32(v[8:]))
		if (typ != 1 && typ != 7) || size < 132 || size > 2<<20 || offset < 8 || offset > st.Size()-size {
			return nil
		}
		icc := make([]byte, size)
		if _, err = f.ReadAt(icc, offset); err != nil {
			return nil
		}
		if int64(binary.BigEndian.Uint32(icc)) != size || string(icc[16:20]) != "RGB " || string(icc[36:40]) != "acsp" {
			return nil
		}
		return icc
	}
	return nil
}

type rawContextWriter struct {
	ctx context.Context
	w   io.Writer
}

func (w rawContextWriter) Write(b []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.w.Write(b)
}

func writeRebuildRAWBatch(ctx context.Context, path, target, format string, quality int) error {
	if !rebuildRAWBatchInput(path) || !rebuildRAWBatchFormat(format) {
		return errors.New("NEF 批量转换只导出 JPG、PNG 或 TIFF")
	}
	return withDevelopedRebuildRAW(ctx, path, func(active context.Context, developed *os.File, _ image.Config) error {
		f, err := os.CreateTemp(filepath.Dir(target), ".zhuiguang-raw-batch-*.partial")
		if err != nil {
			return errors.New("无法在输出目录创建临时文件")
		}
		defer os.Remove(f.Name())
		defer f.Close()
		dst := rawContextWriter{ctx: active, w: f}
		if format == "tif" {
			// Preserve the developed 16-bit TIFF and its ICC without a second raster allocation.
			if _, err = io.CopyBuffer(dst, developed, make([]byte, 256<<10)); err != nil {
				return err
			}
		} else {
			profile := readDevelopedTIFFProfile(developed)
			im, e := tiff.Decode(developed)
			if e != nil {
				return e
			}
			if len(profile) == 0 {
				// The known helper requests sRGB. Never use a profile from the preview.
				if format == "png" {
					err = png.Encode(dst, im)
				} else {
					err = jpeg.Encode(dst, im, &jpeg.Options{Quality: quality})
				}
			} else {
				var output bytes.Buffer
				encoder := rawContextWriter{ctx: active, w: &output}
				if format == "png" {
					err = png.Encode(encoder, im)
				} else {
					err = jpeg.Encode(encoder, im, &jpeg.Options{Quality: quality})
				}
				if err == nil {
					_, err = dst.Write(restoreMetadataOutput(output.Bytes(), format, restoreMetadata{icc: profile}, 0, 0))
				}
			}
			if err != nil {
				return err
			}
		}
		if err = f.Close(); err != nil {
			return err
		}
		if err = active.Err(); err != nil {
			return err
		}
		return renameRebuildNoReplace(f.Name(), target)
	})
}
