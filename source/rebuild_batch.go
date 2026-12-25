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
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var be = binary.BigEndian

type rebuildBatchParams struct {
	Dir, Op, Format, Output, Destination, Token string
	Pattern, Casing                             string
	Start                                       int
	Transform                                   string
	Width, Height, Percent                      int
	Exact                                       bool
	Names                                       []string
 PickSHA []string
	Quality                                     int
}
type rebuildBatchItem struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Error string `json:"error,omitempty"`
	stamp time.Time
	size  int64
}
type rebuildBatchPlan struct {
	args    rebuildBatchParams
	dst     string
	expires time.Time
	items   []rebuildBatchItem
}
type rebuildBatchState struct {
	mu      sync.Mutex
	pending map[string]rebuildBatchPlan
}
type rebuildBatchResult struct {
	Token  string             `json:"token,omitempty"`
	Output string             `json:"output"`
	OK     int                `json:"ok"`
	Items  []rebuildBatchItem `json:"items"`
}

func safeLeaf(s string) bool {
	return s != "" && s != "." && s != ".." && s == filepath.Base(s) && !strings.ContainsAny(s, "/\\:\x00") && !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, " ")
}
func (state *rebuildBatchState) handle(w http.ResponseWriter, r *http.Request, origin string, run bool) {
	if r.Method != "POST" || r.Header.Get("Origin") != origin {
		http.Error(w, "仅允许本机软件提交", http.StatusForbidden)
		return
	}
	var p rebuildBatchParams
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10))
	if e := dec.Decode(&p); e != nil {
		http.Error(w, "请求内容无效", 400)
		return
	}
	if p.Op != "copy" && p.Op != "move" && p.Op != "rename" && ((p.Op != "convert" && p.Op != "resize" && p.Op != "rotate") || (p.Format != "jpg" && p.Format != "jpeg" && p.Format != "png" && !rebuildExtraFormat(p.Format) && !(p.Format == "same" && p.Op != "convert"))) {
		http.Error(w, "此操作还未恢复", 400)
		return
	}
	if len(p.Names) < 1 || len(p.Names) > 300 || (p.Op != "copy" && p.Op != "move" && p.Op != "rename" && (!safeLeaf(p.Output) || p.Quality < 1 || p.Quality > 100)) || !local(p.Dir) || !filepath.IsAbs(p.Dir) {
		http.Error(w, "路径、数量或质量不正确", 400)
		return
	}
 if len(p.PickSHA)>0 {
  if p.Op!="copy" || len(p.PickSHA)!=len(p.Names){ http.Error(w,"无效选片凭据",400);return }
  for _,digest:=range p.PickSHA { if x,e:=hex.DecodeString(digest);e!=nil || len(x)!=32 || digest!=strings.ToLower(digest){http.Error(w,"无效选片凭据",400);return} }
 }
	if !run {
		t := make([]byte, 18)
		if _, e := rand.Read(t); e != nil {
			http.Error(w, "不能生成预览", 500)
			return
		}
		token := hex.EncodeToString(t)
		plan, err := newRebuildBatchPlan(p)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		now := time.Now()
		state.mu.Lock()
		for k, v := range state.pending {
			if now.After(v.expires) {
				delete(state.pending, k)
			}
		}
		if len(state.pending) >= 24 {
			state.mu.Unlock()
			http.Error(w, "预览过多，请稍候", 429)
			return
		}
		state.pending[token] = plan
		state.mu.Unlock()
		replyBatchJSON(w, rebuildBatchResult{Token: token, Output: plan.dst, Items: plan.items})
		return
	}
	token := p.Token
	p.Token = ""
	state.mu.Lock()
	plan, ok := state.pending[token]
	delete(state.pending, token)
	state.mu.Unlock()
	a, _ := json.Marshal(p)
	b, _ := json.Marshal(plan.args)
	if !ok || time.Now().After(plan.expires) || !bytes.Equal(a, b) {
		http.Error(w, "预览已经失效", 409)
		return
	}
	if e := func() error {
		if p.Op == "copy" || p.Op == "move" || p.Op == "rename" {
			_, e := absoluteAppDir(plan.dst)
			return e
		}
		return os.Mkdir(plan.dst, 0700)
	}(); e != nil && !errors.Is(e, os.ErrExist) {
		http.Error(w, "无法创建输出目录", 400)
		return
	}
	if s, e := os.Lstat(plan.dst); e != nil || !s.IsDir() || s.Mode()&os.ModeSymlink != 0 {
		http.Error(w, "输出目录不是普通文件夹", 400)
		return
	}
	out := rebuildBatchResult{Items: plan.items, Output: plan.dst}
	for i := range out.Items {
		if e := r.Context().Err(); e != nil {
			break
		}
		row := &out.Items[i]
		if row.Error != "" {
			continue
		}
		path := filepath.Join(p.Dir, row.From)
		st, e := os.Lstat(path)
		if e != nil || !st.Mode().IsRegular() || !st.ModTime().Equal(row.stamp) || st.Size() != row.size {
			row.Error = "原图已变化，请重新预览"
			continue
		}
		if p.Op == "rename" {
			if e := renameRebuildNoReplace(path, filepath.Join(plan.dst, row.To)); e != nil {
				row.Error = e.Error()
			} else {
				out.OK++
			}
			continue
		}
		if p.Op == "copy" || p.Op == "move" {
			transfer := rebuildCopyVerified
			if p.Op == "move" {
                transfer = rebuildMoveVerified
            } else if len(p.PickSHA)>0 {
                // Plan rows preserve input order, including errors.
                transfer=func(src,dst string)error{return rebuildCopyPicked(src,dst,p.PickSHA[i])}
            }
			if e := transfer(path, filepath.Join(plan.dst, row.To)); e != nil {
				row.Error = e.Error()
			} else {
				out.OK++
			}
			continue
		}
		target := filepath.Join(plan.dst, row.To)
		if p.Op == "convert" && rebuildRAWBatchInput(path) {
			if e := writeRebuildRAWBatch(r.Context(), path, target, p.Format, p.Quality); e != nil {
				row.Error = e.Error()
			} else {
				out.OK++
			}
			continue
		}
		data, e := rebuildConvertImage(path, rebuildFormatFor(p.Format, row.From), p.Quality, p)
		if e != nil {
			row.Error = e.Error()
			continue
		}
		f, e := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			row.Error = "目标已存在或不可写，未覆盖"
			continue
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			_ = os.Remove(target)
			row.Error = "写入未完成"
			continue
		}
		out.OK++
	}
	replyBatchJSON(w, out)
}

func newRebuildBatchPlan(p rebuildBatchParams) (rebuildBatchPlan, error) {
	dir, e := absoluteAppDir(p.Dir)
	if e != nil {
		return rebuildBatchPlan{}, errors.New("请选择实际文件夹")
	}
	dst := filepath.Join(dir, p.Output)
	if p.Op == "rename" {
		dst = dir
	}
	if p.Op == "copy" || p.Op == "move" {
		dst, e = absoluteAppDir(p.Destination)
		if e != nil {
			return rebuildBatchPlan{}, e
		}
		if equalAppPaths(dir, dst) {
			return rebuildBatchPlan{}, errors.New("不能复制到同一文件夹")
		}
	}
	if s, e := os.Lstat(dst); e == nil && (!s.IsDir() || s.Mode()&os.ModeSymlink != 0) {
		return rebuildBatchPlan{}, errors.New("输出目录无效")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return rebuildBatchPlan{}, errors.New("无法核对输出目录")
	}
	out := rebuildBatchPlan{args: p, dst: dst, expires: time.Now().Add(5 * time.Minute)}
	reserved := map[string]bool{}
	seen := map[string]bool{}
	if files, e := os.ReadDir(dst); e == nil {
		for _, f := range files {
			reserved[strings.ToLower(f.Name())] = true
		}
	}
	for index, n := range p.Names {
		row := rebuildBatchItem{From: n}
		if !safeLeaf(n) || (p.Op != "copy" && p.Op != "move" && p.Op != "rename" && !rebuildInputFormat(n) && !rebuildRAWBatchInput(n)) || seen[strings.ToLower(n)] {
			row.Error = "文件名不合法、重复或格式暂不支持"
			out.items = append(out.items, row)
			continue
		}
		seen[strings.ToLower(n)] = true
		if rebuildRAWBatchInput(n) && p.Op != "copy" && p.Op != "move" && p.Op != "rename" {
			switch {
			case p.Op != "convert" || !rebuildRAWBatchFormat(p.Format):
				row.Error = "NEF 请用批量转换（Ctrl+F），输出选择 JPG、PNG 或 TIFF"
			case rawRebuildHelper() == "":
				row.Error = "缺少经校验的 RAW 显影组件，未使用预览图"
			}
			if row.Error != "" {
				out.items = append(out.items, row)
				continue
			}
		}
		st, e := os.Lstat(filepath.Join(dir, n))
		if e != nil || !st.Mode().IsRegular() {
			row.Error = "原图不可读"
			out.items = append(out.items, row)
			continue
		}
		row.stamp, row.size = st.ModTime(), st.Size()
		if p.Op == "rename" {
			want, ok := makeRestoredName(n, p.Pattern, p.Casing, p.Start+index)
			row.To = want
			if !ok {
				row.Error = "生成的文件名无效"
			} else if want != n && reserved[strings.ToLower(want)] {
				row.Error = "目标已有同名文件，未覆盖"
			}
			if row.Error == "" {
				reserved[strings.ToLower(want)] = true
			}
			out.items = append(out.items, row)
			continue
		}
		if p.Op == "copy" || p.Op == "move" {
			row.To = n
			if reserved[strings.ToLower(n)] {
				row.Error = "目标已有同名文件，未覆盖"
			}
			reserved[strings.ToLower(n)] = true
			out.items = append(out.items, row)
			continue
		}
		format := rebuildFormatFor(p.Format, n)
		if format == "" {
			row.Error = "PSD 没有原格式保存支持，请选择 JPG 或 PNG"
			out.items = append(out.items, row)
			continue
		}
		stem := strings.TrimSuffix(n, filepath.Ext(n))
		row.To = stem + rebuildSuffix(format)
		for k := 2; reserved[strings.ToLower(row.To)]; k++ {
			row.To = fmt.Sprintf("%s-%d%s", stem, k, rebuildSuffix(format))
		}
		reserved[strings.ToLower(row.To)] = true
		out.items = append(out.items, row)
	}
	return out, nil
}
func replyBatchJSON(w http.ResponseWriter, x rebuildBatchResult) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(x)
}
func intPSD(f io.Reader, size int) (uint64, error) {
	var b [8]byte
	_, e := io.ReadFull(f, b[8-size:])
	return be.Uint64(b[:]), e
}
func encodePSDFile(path string, quality int) ([]byte, error) {
	b, _, e := encodePSDOriginal(path, quality)
	return b, e
}
func encodePSDOriginal(path string, quality int) ([]byte, string, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, "", e
	}
	defer f.Close()
	s, e := f.Stat()
	if e != nil || !s.Mode().IsRegular() {
		return nil, "", errors.New("原图不可读")
	}
	im, x, y, source, e := readPSDOriginal(f, s.Size())
	if e != nil {
		return nil, "", e
	}
	var out bytes.Buffer
	if e = jpeg.Encode(&out, im, &jpeg.Options{Quality: quality}); e != nil {
		return nil, "", e
	}
	return withJPEGDensity(out.Bytes(), x, y), source, nil
}
func readPSDComposite(f *os.File, size int64) (image.Image, int, int, error) {
	bad := errors.New("PSD 合成图损坏或不受支持，未使用缩略图充数")
	var hdr [26]byte
	if _, e := io.ReadFull(f, hdr[:]); e != nil || string(hdr[:4]) != "8BPS" || (be.Uint16(hdr[4:6]) != 1 && be.Uint16(hdr[4:6]) != 2) {
		return nil, 0, 0, bad
	}
	depth := be.Uint16(hdr[22:24])
	if depth != 8 && depth != 16 {
		return nil, 0, 0, bad
	}
	step := int(depth / 8)
	n := int(be.Uint16(hdr[12:14]))
	h, w := int(be.Uint32(hdr[14:18])), int(be.Uint32(hdr[18:22]))
	mode := be.Uint16(hdr[24:26])
	channels := 3
	if mode == 4 {
		channels = 4
	}
	if (mode != 3 && mode != 4) || n < channels || n > 16 || h < 1 || w < 1 || h > 30000 || w > 30000 || int64(h)*int64(w) > 100_000_000 {
		return nil, 0, 0, bad
	}
	seekN := func(k uint64) bool {
		p, e := f.Seek(0, io.SeekCurrent)
		if e != nil || p < 0 || k > uint64(size-p) {
			return false
		}
		_, e = f.Seek(int64(k), io.SeekCurrent)
		return e == nil
	}
	q, e := intPSD(f, 4)
	if e != nil || !seekN(q) {
		return nil, 0, 0, bad
	}
	dataLen, e := intPSD(f, 4)
	if e != nil {
		return nil, 0, 0, bad
	}
	resourceStart, _ := f.Seek(0, io.SeekCurrent)
	if dataLen > uint64(size-resourceStart) {
		return nil, 0, 0, bad
	}
	x, y := psdResolution(f, resourceStart, resourceStart+int64(dataLen))
	if missingPSDMerged(f, resourceStart, resourceStart+int64(dataLen)) {
		return nil, x, y, errNoRealPSDComposite
	}
	if _, e = f.Seek(resourceStart+int64(dataLen), io.SeekStart); e != nil {
		return nil, 0, 0, bad
	}
	layerLengthBytes, rowCountBytes := 4, 2
	if be.Uint16(hdr[4:6]) == 2 {
		layerLengthBytes, rowCountBytes = 8, 4
	}
	q, e = intPSD(f, layerLengthBytes)
	if e != nil {
		return nil, 0, 0, bad
	}
	layerStart, e := f.Seek(0, io.SeekCurrent)
	if e != nil || q > uint64(size-layerStart) {
		return nil, 0, 0, bad
	}
	transparent, err := psdMergedAlpha(io.NewSectionReader(f, layerStart, int64(q)), int64(q), layerLengthBytes)
	if err != nil {
		return nil, 0, 0, err
	}
	if transparent && (mode != 3 || n <= channels) {
		return nil, 0, 0, errors.New("PSD 合成透明通道缺失或不受支持")
	}
	if !seekN(q) {
		return nil, 0, 0, bad
	}
	kind, e := intPSD(f, 2)
	if e != nil || kind > 3 {
		return nil, 0, 0, bad
	}
	var rows []byte
	if kind == 1 {
		rows = make([]byte, rowCountBytes*h*n)
		if _, e = io.ReadFull(f, rows); e != nil {
			return nil, 0, 0, bad
		}
	}
	var pixels io.Reader = f
	var packed *bufio.Reader
	if kind == 2 || kind == 3 {
		packed = bufio.NewReader(f)
		z, e := zlib.NewReader(packed)
		if e != nil {
			return nil, 0, 0, bad
		}
		defer z.Close()
		pixels = z
	}
	// RGB composites with 16-bit channels must retain both bytes. CMYK's
	// existing 8-bit RGB approximation is a distinct, unchanged path.
	var im *image.RGBA
	var im16 *image.RGBA64
	if depth == 16 && mode == 3 {
		im16 = image.NewRGBA64(image.Rect(0, 0, w, h))
	} else {
		im = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	var cmyk []byte
	if channels == 4 {
		cmyk = im.Pix
	}
	row := make([]byte, w*step)
	var compressed []byte
	for c := 0; c < n; c++ {
		for yy := 0; yy < h; yy++ {
			if kind != 1 {
				if _, e = io.ReadFull(pixels, row); e != nil {
					return nil, 0, 0, bad
				}
				if kind == 3 {
					if step == 1 {
						for j := 1; j < len(row); j++ {
							row[j] += row[j-1]
						}
					} else {
						for j := 2; j < len(row); j += 2 {
							be.PutUint16(row[j:], be.Uint16(row[j:])+be.Uint16(row[j-2:]))
						}
					}
				}
			} else {
				offset := (c*h + yy) * rowCountBytes
				length := 0
				if rowCountBytes == 2 {
					length = int(be.Uint16(rows[offset:]))
				} else {
					length = int(be.Uint32(rows[offset:]))
				}
				if length < 0 || length > 8*len(row)+8192 {
					return nil, 0, 0, bad
				}
				if cap(compressed) < length {
					compressed = make([]byte, length)
				} else {
					compressed = compressed[:length]
				}
				if _, e = io.ReadFull(f, compressed); e != nil || !unpackPSDRow(compressed, row) {
					return nil, 0, 0, bad
				}
			}
			if c >= channels && !(transparent && c == channels) {
				continue
			}
			if im16 != nil {
				p := yy*im16.Stride + c*2
				for j := 0; j < len(row); j += 2 {
					copy(im16.Pix[p:p+2], row[j:j+2])
					p += 8
				}
				continue
			}
			p := yy*im.Stride + c
			if channels == 4 {
				for j := 0; j < len(row); j += step {
					cmyk[p] = 255 - row[j]
					p += 4
				}
			} else {
				for j := 0; j < len(row); j += step {
					im.Pix[p] = row[j]
					p += 4
				}
			}
		}
	}
	// Reading the final byte forces zlib checksum/EOF validation. All
	// declared planes (including saved selections) have been consumed.
	var tail [1]byte
	if _, err := io.ReadFull(pixels, tail[:]); err != io.EOF {
		return nil, 0, 0, bad
	}
	if packed != nil {
		if _, err := packed.Peek(1); err != io.EOF {
			return nil, 0, 0, bad
		}
	}
	if transparent {
		// Photoshop merged RGB is white-matted. Store straight RGB so PNG
		// and TIFF encoders can preserve the declared alpha rather than
		// premultiplying or silently painting white into the edges.
		if im16 != nil {
			for j := 0; j < len(im16.Pix); j += 8 {
				alpha := uint32(be.Uint16(im16.Pix[j+6:]))
				for c := 0; c < 6; c += 2 {
					be.PutUint16(im16.Pix[j+c:], uint16(psdUnmatte(uint32(be.Uint16(im16.Pix[j+c:])), alpha, 65535)))
				}
			}
			return &image.NRGBA64{Pix: im16.Pix, Stride: im16.Stride, Rect: im16.Rect}, x, y, nil
		}
		for j := 0; j < len(im.Pix); j += 4 {
			for c := 0; c < 3; c++ {
				im.Pix[j+c] = byte(psdUnmatte(uint32(im.Pix[j+c]), uint32(im.Pix[j+3]), 255))
			}
		}
		return &image.NRGBA{Pix: im.Pix, Stride: im.Stride, Rect: im.Rect}, x, y, nil
	}
	if im16 != nil {
		for j := 0; j < len(im16.Pix); j += 8 {
			im16.Pix[j+6], im16.Pix[j+7] = 255, 255
		}
		return im16, x, y, nil
	}
	for j := 0; j < len(im.Pix); j += 4 {
		if channels == 4 {
			r, g, b := color.CMYKToRGB(cmyk[j], cmyk[j+1], cmyk[j+2], cmyk[j+3])
			im.Pix[j], im.Pix[j+1], im.Pix[j+2] = r, g, b
		}
		im.Pix[j+3] = 255
	}
	return im, x, y, nil
}

// psdMergedAlpha reads only bounded layer-and-mask metadata. A positive
// layer count or a bare extra channel is not proof of merged transparency.
func psdMergedAlpha(r *io.SectionReader, size int64, lengthBytes int) (bool, error) {
	if size == 0 {
		return false, nil
	}
	bad := errors.New("PSD 图层与合成透明度元数据损坏或不受支持")
	remaining := func() int64 { p, _ := r.Seek(0, io.SeekCurrent); return size - p }
	skip := func(n uint64) bool {
		if n > uint64(remaining()) {
			return false
		}
		_, err := r.Seek(int64(n), io.SeekCurrent)
		return err == nil
	}
	merged := false
	count := func(n uint64) bool {
		if n == 0 {
			return true
		}
		if n < 2 || n > uint64(remaining()) {
			return false
		}
		v, err := intPSD(r, 2)
		if err != nil {
			return false
		}
		if int16(v) < 0 {
			merged = true
		}
		return skip(n - 2)
	}
	n, err := intPSD(r, lengthBytes)
	if err != nil || !count(n) {
		return false, bad
	}
	if remaining() == 0 {
		return merged, nil
	}
	// Some writers omit a zero global-mask-length field entirely. Only
	// skip that optional field if the next bytes are a valid tag signature.
	pos, _ := r.Seek(0, io.SeekCurrent)
	var signature [4]byte
	if _, err := r.ReadAt(signature[:], pos); err != nil {
		return false, bad
	}
	if string(signature[:]) != "8BIM" && string(signature[:]) != "8B64" {
		n, err = intPSD(r, 4)
		if err != nil || !skip(n) {
			return false, bad
		}
	}
	for blocks := 0; remaining() > 0; blocks++ {
		if blocks >= maxPSDResources {
			return false, bad
		}
		var hdr [8]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return false, bad
		}
		sig, key := string(hdr[:4]), string(hdr[4:])
		if sig != "8BIM" && sig != "8B64" {
			return false, bad
		}
		width := 4
		if sig == "8B64" {
			width = 8
		}
		if lengthBytes == 8 {
			switch key {
			case "LMsk", "Lr16", "Lr32", "Layr", "Mt16", "Mt32", "Mtrn", "Alph", "FMsk", "lnk2", "FEid", "FXid", "PxSD":
				width = 8
			}
		}
		n, err = intPSD(r, width)
		if err != nil || n > uint64(remaining()) {
			return false, bad
		}
		switch key {
		case "Layr", "Lr16", "Lr32":
			if !count(n) {
				return false, bad
			}
		case "Mtrn", "Mt16", "Mt32":
			if n != 0 {
				return false, bad
			}
			merged = true
		default:
			if !skip(n) {
				return false, bad
			}
		}
		if n%2 != 0 && !skip(1) {
			return false, bad
		}
		// Global tagged blocks in common PSD implementations also use
		// four-byte alignment. Accept the extra two zero bytes only when
		// followed by a recognized tag signature or exactly end-of-section.
		if ((n+1)&^uint64(1))%4 == 2 && remaining() >= 2 {
			pos, _ := r.Seek(0, io.SeekCurrent)
			var pad [6]byte
			if remaining() == 2 {
				if _, err := r.ReadAt(pad[:2], pos); err == nil && pad[0] == 0 && pad[1] == 0 {
					if !skip(2) {
						return false, bad
					}
				}
			} else if remaining() >= 6 {
				if _, err := r.ReadAt(pad[:], pos); err == nil && pad[0] == 0 && pad[1] == 0 &&
					(string(pad[2:]) == "8BIM" || string(pad[2:]) == "8B64") {
					if !skip(2) {
						return false, bad
					}
				}
			}
		}
	}
	return merged, nil
}

func psdUnmatte(value, alpha, max uint32) uint32 {
	if alpha == 0 || value <= max-alpha {
		return 0
	}
	return ((value-(max-alpha))*max + alpha/2) / alpha
}
func unpackPSDRow(src, dst []byte) bool {
	at := 0
	for i := 0; i < len(src); {
		c := int(int8(src[i]))
		i++
		if c >= 0 {
			n := c + 1
			if n > len(src)-i || n > len(dst)-at {
				return false
			}
			copy(dst[at:], src[i:i+n])
			i += n
			at += n
		} else if c != -128 {
			n := 1 - c
			if i >= len(src) || n > len(dst)-at {
				return false
			}
			for k := 0; k < n; k++ {
				dst[at+k] = src[i]
			}
			i++
			at += n
		}
	}
	return at == len(dst)
}
func psdResolution(f *os.File, p, end int64) (int, int) {
	for i := 0; i < 8192 && p+12 <= end; i++ {
		var b [7]byte
		if _, e := f.ReadAt(b[:], p); e != nil || string(b[:4]) != "8BIM" {
			break
		}
		id := be.Uint16(b[4:6])
		name := int64(b[6]) + 1
		p += 6 + (name+1)&^1
		if p+4 > end {
			break
		}
		var l [4]byte
		if _, e := f.ReadAt(l[:], p); e != nil {
			break
		}
		n := int64(be.Uint32(l[:]))
		p += 4
		if n > end-p {
			break
		}
		if id == 1005 && n >= 16 {
			var r [16]byte
			if _, e := f.ReadAt(r[:], p); e == nil {
				x := int(math.Round(float64(be.Uint32(r[0:4])) / 65536))
				y := int(math.Round(float64(be.Uint32(r[8:12])) / 65536))
				if x > 0 && y > 0 && x <= 65535 && y <= 65535 {
					return x, y
				}
			}
		}
		p += (n + 1) &^ 1
	}
	return 0, 0
}
func withJPEGDensity(b []byte, x, y int) []byte {
	if x <= 0 || y <= 0 || len(b) < 2 {
		return b
	}
	jfif := []byte{0xff, 0xe0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 1, 1, 0, 0, 0, 0, 0, 0}
	be.PutUint16(jfif[12:14], uint16(x))
	be.PutUint16(jfif[14:16], uint16(y))
	if len(b) >= 20 && bytes.Equal(b[6:11], []byte("JFIF\x00")) {
		b[13] = 1
		be.PutUint16(b[14:16], uint16(x))
		be.PutUint16(b[16:18], uint16(y))
		return b
	}
	out := make([]byte, 0, len(b)+len(jfif))
	out = append(out, b[:2]...)
	out = append(out, jfif...)
	return append(out, b[2:]...)
}
