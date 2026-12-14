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
	"image"
	"io"
	"os"
)

// Reconstruct a provably simple, opaque RGB pixel layer when the writer explicitly
// omitted the merged image. Do not approximate masks, clipping, effects, or text.
func readLayeredPSD(f *os.File, size int64) (image.Image, error) {
	bad := errors.New("此 PSD 没有真实合成图，且图层不能可靠重建：请在 Photoshop 保存兼容合成图")
	var h [26]byte
	if _, e := f.ReadAt(h[:], 0); e != nil || string(h[:4]) != "8BPS" || be.Uint16(h[12:14]) != 3 || be.Uint16(h[22:24]) != 8 || be.Uint16(h[24:26]) != 3 {
		return nil, bad
	}
	v := be.Uint16(h[4:6])
	w, ht := uint64(be.Uint32(h[18:22])), uint64(be.Uint32(h[14:18]))
	if (v != 1 && v != 2) || w == 0 || ht == 0 || w > 30000 || ht > 30000 || w*ht > 100_000_000 {
		return nil, bad
	}
	src := io.NewSectionReader(f, 26, size-26)
	skip := func(r *io.SectionReader, n uint64) bool {
		p, e := r.Seek(0, io.SeekCurrent)
		if e != nil || p < 0 || n > uint64(r.Size()-p) {
			return false
		}
		_, e = r.Seek(int64(n), io.SeekCurrent)
		return e == nil
	}
	for i := 0; i < 2; i++ {
		n, e := intPSD(src, 4)
		if e != nil || !skip(src, n) {
			return nil, bad
		}
	}
	ints, rowInts := 4, 2
	if v == 2 {
		ints, rowInts = 8, 4
	}
	sectionSize, e := intPSD(src, ints)
	if e != nil {
		return nil, bad
	}
	start, _ := src.Seek(0, io.SeekCurrent)
	if sectionSize > uint64(src.Size()-start) {
		return nil, bad
	}
	section := io.NewSectionReader(src, start, int64(sectionSize))
	infoSize, e := intPSD(section, ints)
	if e != nil || infoSize > sectionSize-uint64(ints) || infoSize < 34 {
		return nil, bad
	}
	info := io.NewSectionReader(section, int64(ints), int64(infoSize))
	var count uint64
	count, e = intPSD(info, 2)
	if e != nil || count != 1 {
		return nil, bad
	}
	var coords [16]byte
	if _, e = io.ReadFull(info, coords[:]); e != nil || be.Uint32(coords[:4]) != 0 || be.Uint32(coords[4:8]) != 0 || uint64(be.Uint32(coords[8:12])) != ht || uint64(be.Uint32(coords[12:16])) != w {
		return nil, bad
	}
	n, e := intPSD(info, 2)
	if e != nil || n != 3 {
		return nil, bad
	}
	var sizes [3]uint64
	var channels [3]uint64
	var seen [3]bool
	for q := range channels {
		id, e := intPSD(info, 2)
		if e != nil || id > 2 || seen[id] {
			return nil, bad
		}
		seen[id] = true
		channels[q] = id
		sz, e := intPSD(info, ints)
		if e != nil || sz < 2 || sz > infoSize {
			return nil, bad
		}
		sizes[q] = sz
	}
	var rules [12]byte
	if _, e = io.ReadFull(info, rules[:]); e != nil || string(rules[:8]) != "8BIMnorm" || rules[8] != 255 || rules[9] != 0 || rules[10]&0x12 != 0 {
		return nil, bad
	}
	x, e := intPSD(info, 4)
	if e != nil || x < 12 || x > 260 {
		return nil, bad
	}
	extras := make([]byte, x)
	if _, e = io.ReadFull(info, extras); e != nil || be.Uint32(extras[:4]) != 0 || be.Uint32(extras[4:8]) != 0 {
		return nil, bad
	}
	nameLen := (int(extras[8]) + 4) &^ 3
	if 8+nameLen != len(extras) {
		return nil, bad
	}
	// A nonempty global mask or extra layer structures could alter visible pixels.
	left := int64(sectionSize) - int64(ints) - int64(infoSize)
	if left != 4 {
		return nil, bad
	}
	var gm [4]byte
	if _, e = section.ReadAt(gm[:], int64(ints)+int64(infoSize)); e != nil || be.Uint32(gm[:]) != 0 {
		return nil, bad
	}
	pos, _ := info.Seek(0, io.SeekCurrent)
	need := sizes[0] + sizes[1] + sizes[2]
	if need > uint64(info.Size()-pos) || uint64(info.Size()-pos)-need > 1 {
		return nil, bad
	}
	out := image.NewRGBA(image.Rect(0, 0, int(w), int(ht)))
	row := make([]byte, int(w))
	for q, id := range channels {
		plane := io.NewSectionReader(info, pos, int64(sizes[q]))
		pos += int64(sizes[q])
		method, e := intPSD(plane, 2)
		if e != nil || method > 1 {
			return nil, bad
		}
		var lengths []uint64
		if method == 1 {
			lengths = make([]uint64, ht)
			for i := range lengths {
				l, e := intPSD(plane, rowInts)
				if e != nil || l == 0 || l > w*2+16 {
					return nil, bad
				}
				lengths[i] = l
			}
		} else if sizes[q] != 2+w*ht {
			return nil, bad
		}
		compressed := make([]byte, 2*w+16)
		for y := 0; y < int(ht); y++ {
			if method == 0 {
				if _, e = io.ReadFull(plane, row); e != nil {
					return nil, bad
				}
			} else if _, e = io.ReadFull(plane, compressed[:lengths[y]]); e != nil || !unpackPSDRow(compressed[:lengths[y]], row) {
				return nil, bad
			}
			at := y*out.Stride + int(id)
			for _, b := range row {
				out.Pix[at] = b
				at += 4
			}
		}
		consumed, _ := plane.Seek(0, io.SeekCurrent)
		if consumed != plane.Size() {
			return nil, bad
		}
	}
	for n := 3; n < len(out.Pix); n += 4 {
		out.Pix[n] = 255
	}
	return out, nil
}

// Both original-size viewing and export must use the same real picture.
func readPSDOriginal(f *os.File, size int64) (image.Image, int, int, string, error) {
	im, x, y, e := readPSDComposite(f, size)
	if e == nil {
		return im, x, y, "psd-merged", nil
	}
	if !errors.Is(e, errNoRealPSDComposite) {
		return nil, x, y, "", e
	}
	im, e = readLayeredPSD(f, size)
	if e != nil {
		return nil, x, y, "", errors.Join(errNoRealPSDComposite, e)
	}
	return im, x, y, "psd-layers", nil
}
