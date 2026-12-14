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
	"errors"
	"image/jpeg"
	"io"
)

var errPSDPreview = errors.New("此 PSD / PSB 没有可读的合成缩览")

const maxPSDJPEG = 16 << 20
const maxPSDResources = 8192

// Photoshop resource ID 1036 is a 28-byte header followed by an RGB JPEG.
// Seeking through unrelated resources keeps layers and image data out of RAM.
func psdPreview(r io.ReadSeeker) ([]byte, error) {
	be := binary.BigEndian
	eof, e := r.Seek(0, io.SeekEnd)
	if e != nil || eof < 34 {
		return nil, errPSDPreview
	}
	if _, e = r.Seek(0, io.SeekStart); e != nil {
		return nil, errPSDPreview
	}
	var start [30]byte
	if _, e = io.ReadFull(r, start[:]); e != nil || string(start[:4]) != "8BPS" || (be.Uint16(start[4:6]) != 1 && be.Uint16(start[4:6]) != 2) {
		return nil, errPSDPreview
	}
	pos := int64(30) + int64(be.Uint32(start[26:30]))
	if pos > eof-4 {
		return nil, errPSDPreview
	}
	var lenBuf [4]byte
	readAt := func(off int64, p []byte) bool {
		if _, e := r.Seek(off, io.SeekStart); e != nil {
			return false
		}
		_, e := io.ReadFull(r, p)
		return e == nil
	}
	if !readAt(pos, lenBuf[:]) {
		return nil, errPSDPreview
	}
	pos += 4
	limit := pos + int64(be.Uint32(lenBuf[:]))
	if limit > eof {
		return nil, errPSDPreview
	}
	var sig [7]byte
	var hdr [28]byte
	for block := 0; block < maxPSDResources && pos+12 <= limit; block++ {
		if !readAt(pos, sig[:]) || string(sig[:4]) != "8BIM" {
			break
		}
		id := be.Uint16(sig[4:6])
		nameLen := int64(sig[6]) + 1
		pos += 6 + (nameLen+1)&^1
		if pos > limit-4 || !readAt(pos, lenBuf[:]) {
			break
		}
		pos += 4
		resource := int64(be.Uint32(lenBuf[:]))
		padded := (resource + 1) &^ 1
		if padded > limit-pos {
			break
		}
		if id == 1036 && resource >= 32 && readAt(pos, hdr[:]) && be.Uint32(hdr[:4]) == 1 {
			n := int64(be.Uint32(hdr[20:24]))
			if n >= 4 && n <= resource-28 && n <= maxPSDJPEG {
				buf := make([]byte, int(n))
				if readAt(pos+28, buf) {
					if c, e := jpeg.DecodeConfig(bytes.NewReader(buf)); e == nil && c.Width > 0 && c.Height > 0 && int64(c.Width)*int64(c.Height) <= 72_000_000 && jpegLength(buf) > 0 {
						return buf, nil
					}
				}
			}
		}
		pos += padded
	}
	return nil, errPSDPreview
}

var errNoRealPSDComposite = errors.New("此 PSD 明确未存真实合成图，不能用占位图代替原图")

// Photoshop image resource 1057 includes hasRealMergedData after its version.
func missingPSDMerged(f io.ReaderAt, p, end int64) bool {
	for i := 0; i < maxPSDResources && p+12 <= end; i++ {
		var hdr [7]byte
		if _, e := f.ReadAt(hdr[:], p); e != nil || string(hdr[:4]) != "8BIM" {
			break
		}
		id := be.Uint16(hdr[4:6])
		p += 6 + (int64(hdr[6])+2)&^1
		var lb [4]byte
		if p+4 > end {
			break
		}
		if _, e := f.ReadAt(lb[:], p); e != nil {
			break
		}
		p += 4
		n := int64(be.Uint32(lb[:]))
		if n > end-p {
			break
		}
		if id == 1057 && n >= 5 {
			var v [5]byte
			if _, e := f.ReadAt(v[:], p); e == nil && be.Uint32(v[:4]) == 1 && v[4] == 0 {
				return true
			}
		}
		p += (n + 1) &^ 1
	}
	return false
}
