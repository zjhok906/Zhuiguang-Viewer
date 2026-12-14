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
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"
)

type studioAsset struct {
	Zoom   float64 `json:"zoom"`
	ID     string  `json:"id"`
	Path   string  `json:"path"`
	Name   string  `json:"name"`
	W, H   float64
	Page   int        `json:"page"`
	Rect   studioRect `json:"rect"`
	Mode   string     `json:"mode"`
	DX, DY float64
	Locked bool         `json:"locked"`
	Hand   bool         `json:"hand"`
	Review bool         `json:"review"`
	Adjust studioAdjust `json:"adjust"`
	Faces  [][4]float64 `json:"faces,omitempty"`
	Stamp  int64        `json:"stamp"`
	Size   int64        `json:"size"`
}
type studioSnapshot struct {
	Revision                    uint64        `json:"revision"`
	Auto                        bool          `json:"auto"`
	Items                       []studioAsset `json:"items"`
	PaperW, PaperH, Margin, Gap float64
	DPI                         int    `json:"dpi"`
	PageCount                   int    `json:"pageCount"`
	Name                        string `json:"name"`
	Assistant                   bool   `json:"assistant"`
	Grid, Snap                  bool
	Notice                      string `json:"notice,omitempty"`
}
type studioCommand struct {
	Op, Request, ID, Dir, Name, Format, Mode string
	Expected                                 *uint64
	Enabled                                  bool
	Paths                                    []string
	W, H, Margin, Gap, DX, DY, X, Y, Value   float64
	DPI, Delta, Page, Copies                 int
	Reference, Lock, SimpleFill              bool
	Sizes                                    []studioSizeCount
}
type studioReceipt struct {
	Files  []string `json:"files"`
	Failed []string `json:"failed"`
}
type studioCached struct {
	Hash [32]byte
	Data []byte
}
type studioServer struct {
	jobsMu         sync.Mutex
	jobsToken      string
	jobs           map[string]*studioAsyncResult
	uiWindows      map[string]time.Time
	uiJobs         map[string]*appUIJob
	endpoint       string
	assistantToken string
	approvals      map[string]studioApproval
	mu             sync.Mutex
	state          studioSnapshot
	hist           []studioSnapshot
	receipt        map[string]studioCached
	seq            uint64
	prefWarn       string
}

var studioRequest = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func studioNew() *studioServer {
	s := &studioServer{state: studioSnapshot{Items: []studioAsset{}, PaperW: 210, PaperH: 297, Margin: 3, Gap: 2, DPI: 300, Name: "追光出片"}, receipt: map[string]studioCached{}}
	if p, e := settingsFolder(); e == nil {
		f, e := os.Open(filepath.Join(p, "studio-v1.json"))
		if e == nil {
			defer f.Close()
			var snap studioSnapshot
			if e = json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(&snap); e == nil && studioPaperCheck(snap) == nil && len(snap.Items) <= 2000 {
				s.state = snap
				if s.state.Items == nil {
					s.state.Items = []studioAsset{}
				}
				s.state.Assistant = false
			} else {
				s.prefWarn = "旧工作台状态无法读取，保留原记录；可另开始新作业。"
			}
		}
	}
	return s
}
func studioPaperCheck(s studioSnapshot) error {
	if s.PaperW < 22 || s.PaperH < 22 || s.PaperW > 800 || s.PaperH > 800 || s.Margin < 0 || s.Margin > min(s.PaperW, s.PaperH)/3 || s.Gap < 0 || s.Gap > 40 || s.DPI < 72 || s.DPI > 600 ||
		int64(studioPX(s.PaperW, s.DPI))*int64(studioPX(s.PaperH, s.DPI)) > 80_000_000 || math.IsNaN(s.PaperW+s.PaperH+s.Margin+s.Gap) {
		return errors.New("纸张、边距或 DPI 超出安全范围")
	}
	return nil
}
func studioSave(s studioSnapshot) error {
	dir, e := settingsFolder()
	if e != nil {
		return e
	}
	return writeRebuildPrefs(filepath.Join(dir, "studio-v1.json"), s)
}
func studioClone(s studioSnapshot) studioSnapshot {
	s.Items = append([]studioAsset{}, s.Items...)
	return s
}
func studioPageCount(s studioSnapshot) int {
	n := 0
	for _, p := range s.Items {
		n = max(n, p.Page+1)
	}
	return n
}
func studioBound(s studioSnapshot, a studioAsset) bool {
	r := a.Rect
	return a.Page >= 0 && r.X >= s.Margin-0.0001 && r.Y >= s.Margin-0.0001 && r.X+r.W <= s.PaperW-s.Margin+.0001 && r.Y+r.H <= s.PaperH-s.Margin+.0001 && r.W >= 1 && r.H >= 1
}
func studioClash(a, b studioRect, g float64) bool {
	return a.X < b.X+b.W+g-.00001 && a.X+a.W+g > b.X+.00001 && a.Y < b.Y+b.H+g-.00001 && a.Y+a.H+g > b.Y+.00001
}
func studioPlace(s studioSnapshot, a *studioAsset) error {
	W, H := a.W, a.H
	M, G := s.Margin, s.Gap
	if W <= 0 || H <= 0 || W > s.PaperW-2*M || H > s.PaperH-2*M {
		return errors.New("单张出片尺寸超出纸面可用范围")
	}
	pmax := studioPageCount(s)
	for p := 0; p <= pmax; p++ {
		XY := [][2]float64{{M, M}}
		var entries []studioRect
		for _, e := range s.Items {
			if e.Page == p {
				entries = append(entries, e.Rect)
				XY = append(XY, [2]float64{e.Rect.X + e.Rect.W + G, e.Rect.Y}, [2]float64{M, e.Rect.Y + e.Rect.H + G}, [2]float64{e.Rect.X, e.Rect.Y + e.Rect.H + G})
			}
		}
		for _, v := range XY {
			r := studioRect{v[0], v[1], W, H}
			if r.X+W > s.PaperW-M+.0001 || r.Y+H > s.PaperH-M+.0001 {
				continue
			}
			good := true
			for _, e := range entries {
				if studioClash(e, r, G) {
					good = false
					break
				}
			}
			if good {
				a.Page = p
				a.Rect = r
				return nil
			}
		}
	}
	return errors.New("无法放置出片")
}
func studioAddID(p string, rev uint64, n int) string {
	h := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", p, rev, n)))
	return hex.EncodeToString(h[:10])
}
func studioIncoming(ctx context.Context, p string, auto bool) (studioAsset, error) {
	p = filepath.Clean(p)
	q, e := os.Lstat(p)
	if e != nil || !q.Mode().IsRegular() || !local(p) || kind(strings.ToLower(filepath.Ext(p))) == "" {
		return studioAsset{}, fmt.Errorf("%s 不是可读取照片", filepath.Base(p))
	}
	a := studioAsset{Path: p, Name: filepath.Base(p), W: 101.6, H: 152.4, Mode: "fill", Stamp: q.ModTime().UnixNano(), Size: q.Size(), Adjust: studioNeutral()}
	if e = studioProbe(ctx, &a, auto); e != nil {
		return studioAsset{}, fmt.Errorf("%s：%w", a.Name, e)
	}
	return a, nil
}

func studioProbe(ctx context.Context, a *studioAsset, auto bool) error {
	im, e := studioSource(ctx, a.Path)
	if e != nil {
		return e
	}
	if auto {
		v, ok := studioAuto(im, [2]float64{}, false)
		a.Adjust.Gain = v.Gain
		a.Review = !ok
	}
	a.Faces = studioFaceBoxes(im)
	return nil
}
func (s *studioServer) readAsset(id string) (studioAsset, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.state.Items {
		if a.ID == id {
			return a, true
		}
	}
	return studioAsset{}, false
}
func studioLoad(ctx context.Context, a studioAsset, original bool) (image.Image, error) {
	d, e := os.Lstat(a.Path)
	if e != nil || !d.Mode().IsRegular() || d.Size() != a.Size || d.ModTime().UnixNano() != a.Stamp {
		return nil, fmt.Errorf("%s 已移动或替换，请重新导入", a.Name)
	}
	i, e := studioSource(ctx, a.Path)
	if e != nil {
		return nil, e
	}
	if !original {
		if a.Adjust.PhotoCraft {
			key := fmt.Sprintf("%s:%d:%d:%s", a.Path, a.Size, a.Stamp, cli)
			i, e = studioPhotoCraftCached(ctx, key, i)
			if e != nil {
				return nil, e
			}
		}
		switch a.Adjust.Angle {
		case 90:
			i, e = rotateRebuildImage(i, "rotate90")
		case 180:
			i, e = rotateRebuildImage(i, "rotate180")
		case 270:
			i, e = rotateRebuildImage(i, "rotate270")
		}
		if e == nil {
			i = studioTone(studioStraighten(i, a.Adjust.Straight), a.Adjust)
		}
	}
	return i, e
}
func studioDisplayFaces(a studioAsset, b image.Rectangle) []image.Rectangle {
	if a.Adjust.Straight != 0 {
		return nil
	}
	f := make([]image.Rectangle, 0, len(a.Faces))
	for _, r := range a.Faces {
		switch a.Adjust.Angle {
		case 90:
			r = [4]float64{1 - r[3], r[0], 1 - r[1], r[2]}
		case 180:
			r = [4]float64{1 - r[2], 1 - r[3], 1 - r[0], 1 - r[1]}
		case 270:
			r = [4]float64{r[1], 1 - r[2], r[3], 1 - r[0]}
		}
		f = append(f, image.Rect(int(r[0]*float64(b.Dx())), int(r[1]*float64(b.Dy())), int(math.Ceil(r[2]*float64(b.Dx()))), int(math.Ceil(r[3]*float64(b.Dy())))).Add(b.Min))
	}
	return f
}
func studioDraw(dst *image.NRGBA, dr image.Rectangle, im image.Image, a studioAsset) bool {
	src := im.Bounds()
	warning := false
	if dr.Empty() {
		return false
	}
	if a.Mode == "fit" {
		k := min(float64(dr.Dx())/float64(src.Dx()), float64(dr.Dy())/float64(src.Dy()))
		w, h := max(1, int(math.Round(k*float64(src.Dx())))), max(1, int(math.Round(k*float64(src.Dy()))))
		o := dr.Min.Add(image.Pt((dr.Dx()-w)/2, (dr.Dy()-h)/2))
		dr = image.Rectangle{Min: o, Max: o.Add(image.Pt(w, h))}
	} else {
		src, warning = studioCrop(src, float64(dr.Dx())/float64(dr.Dy()), a.DX, a.DY, a.Mode == "manual", studioDisplayFaces(a, src))
		if a.Mode == "manual" && a.Zoom > 1 {
			w, h := max(1, int(float64(src.Dx())/a.Zoom)), max(1, int(float64(src.Dy())/a.Zoom))
			all := im.Bounds()
			x := all.Min.X + int(float64(all.Dx()-w)*studioClamp(.5+a.DX, 0, 1))
			y := all.Min.Y + int(float64(all.Dy()-h)*studioClamp(.5+a.DY, 0, 1))
			src = image.Rect(x, y, x+w, y+h)
		}
		if warning && a.Mode == "fill-bg" && studioFillBG(dst, dr, im) {
			return false
		}
	}
	xdraw.CatmullRom.Scale(dst, dr, im, src, xdraw.Over, nil)
	return warning
}
func studioFillBG(dst *image.NRGBA, dr image.Rectangle, im image.Image) bool {
	b := im.Bounds()
	k := min(float64(dr.Dx())/float64(b.Dx()), float64(dr.Dy())/float64(b.Dy()))
	w, h := int(math.Round(k*float64(b.Dx()))), int(math.Round(k*float64(b.Dy())))
	if w < 1 || h < 1 || float64(dr.Dx()-w) > float64(dr.Dx())*.2 || float64(dr.Dy()-h) > float64(dr.Dy())*.2 {
		return false
	}
	colors := [2]color.NRGBA{}
	// Extend only flat image edges, never guess foreground.
	for side := 0; side < 2; side++ {
		var base color.NRGBA
		for j := 0; j < 33; j++ {
			for depth := 0; depth < 3; depth++ {
				x, y := b.Min.X+j*(b.Dx()-1)/32, b.Min.Y+j*(b.Dy()-1)/32
				if w < dr.Dx() {
					x = b.Min.X + min(depth, b.Dx()-1)
					if side == 1 {
						x = b.Max.X - 1 - min(depth, b.Dx()-1)
					}
				} else {
					y = b.Min.Y + min(depth, b.Dy()-1)
					if side == 1 {
						y = b.Max.Y - 1 - min(depth, b.Dy()-1)
					}
				}
				c := color.NRGBAModel.Convert(im.At(x, y)).(color.NRGBA)
				if j == 0 && depth == 0 {
					base = c
				}
				if c.A < 245 || absStudio(int(c.R)-int(base.R))+absStudio(int(c.G)-int(base.G))+absStudio(int(c.B)-int(base.B)) > 24 {
					return false
				}
			}
		}
		colors[side] = base
	}
	o := dr.Min.Add(image.Pt((dr.Dx()-w)/2, (dr.Dy()-h)/2))
	mid := image.Rectangle{Min: o, Max: o.Add(image.Pt(w, h))}
	r1, r2 := image.Rect(dr.Min.X, dr.Min.Y, mid.Min.X, dr.Max.Y), image.Rect(mid.Max.X, dr.Min.Y, dr.Max.X, dr.Max.Y)
	if w == dr.Dx() {
		r1 = image.Rect(dr.Min.X, dr.Min.Y, dr.Max.X, mid.Min.Y)
		r2 = image.Rect(dr.Min.X, mid.Max.Y, dr.Max.X, dr.Max.Y)
	}
	xdraw.Draw(dst, r1, image.NewUniform(colors[0]), image.Point{}, xdraw.Src)
	xdraw.Draw(dst, r2, image.NewUniform(colors[1]), image.Point{}, xdraw.Src)
	xdraw.CatmullRom.Scale(dst, mid, im, b, xdraw.Over, nil)
	return true
}
func absStudio(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func studioRender(ctx context.Context, s studioSnapshot, page, dpi int) (*image.NRGBA, []string, error) {
	return studioRenderRect(ctx, s, page, dpi, image.Rect(0, 0, studioPX(s.PaperW, dpi), studioPX(s.PaperH, dpi)))
}

func studioRenderRect(ctx context.Context, s studioSnapshot, page, dpi int, area image.Rectangle) (*image.NRGBA, []string, error) {
	if page < 0 || page >= studioPageCount(s) {
		return nil, nil, errors.New("没有这个页面")
	}
	p := image.NewNRGBA(area)
	xdraw.Draw(p, p.Bounds(), image.NewUniform(color.White), image.Point{}, xdraw.Src)
	var issues []string
	var last string
	var lastAdjust studioAdjust
	var im image.Image
	var e error
	for _, a := range s.Items {
		if a.Page != page {
			continue
		}
		if q := ctx.Err(); q != nil {
			return nil, issues, q
		}
		if !studioBound(s, a) {
			return nil, issues, fmt.Errorf("%s 超出纸面；请调整位置或纸张", a.Name)
		}
		rect := studioPixelRect(a.Rect, dpi)
		if !rect.Overlaps(area) {
			continue
		}
		if last != a.Path || lastAdjust != a.Adjust {
			im, e = studioLoad(ctx, a, false)
			if e != nil {
				return nil, issues, e
			}
			last = a.Path
			lastAdjust = a.Adjust
		}
		if studioDraw(p, rect, im, a) {
			issues = append(issues, a.Name+"：裁切可能挡住人物")
		}
	}
	return p, issues, nil
}

//go:embed studio-assets/test/lcms-srgb.icc
var studioOutputICC []byte

func studioBytes(im image.Image, format string, dpi int) ([]byte, error) {
	var b bytes.Buffer
	if format == "png" {
		e := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, im)
		if e != nil {
			return nil, e
		}
		return restoreMetadataOutput(pngWithDensity(b.Bytes(), dpi, dpi), "png", restoreMetadata{icc: studioOutputICC}, dpi, dpi), nil
	}
	if e := jpeg.Encode(&b, im, &jpeg.Options{Quality: 94}); e != nil {
		return nil, e
	}
	return restoreMetadataOutput(withJPEGDensity(b.Bytes(), dpi, dpi), "jpeg", restoreMetadata{icc: studioOutputICC}, dpi, dpi), nil
}
func studioExport(ctx context.Context, s studioSnapshot, c studioCommand) (studioReceipt, error) {
	res := studioReceipt{Files: []string{}, Failed: []string{}}
	if c.Dir == "" || !local(c.Dir) {
		return res, errors.New("请指定本机导出目录")
	}
	st, e := os.Lstat(c.Dir)
	if e != nil || !st.IsDir() {
		return res, errors.New("导出目录不存在或不可写")
	}
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = "追光出片"
	}
	if !validStudioName(name) {
		return res, errors.New("文件基本名称无效")
	}
	format := strings.ToLower(c.Format)
	if format != "png" && format != "jpeg" && format != "jpg" {
		return res, errors.New("请选择 JPEG 或 PNG")
	}
	if err := studioPaperCheck(s); err != nil {
		return res, err
	}
	n := studioPageCount(s)
	if n == 0 {
		return res, errors.New("没有待导出照片")
	}
	for p := 0; p < n; p++ {
		if c.Page > 0 && c.Page != p+1 {
			continue
		}
		target := filepath.Join(c.Dir, fmt.Sprintf("%s-%03d%s", name, p+1, rebuildSuffix(format)))
		if _, e := os.Lstat(target); !errors.Is(e, os.ErrNotExist) {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 页：同名文件已存在，不覆盖", p+1))
			continue
		}
		im, issues, e := studioRender(ctx, s, p, s.DPI)
		if e == nil && len(issues) > 0 {
			e = errors.New(strings.Join(issues, "；") + "，请先检查裁切")
		}
		var raw []byte
		if e == nil {
			raw, e = studioBytes(im, format, s.DPI)
		}
		if e == nil {
			f, err := os.CreateTemp(c.Dir, "zhuiguang-page-*")
			e = err
			if f != nil {
				path := f.Name()
				if e == nil {
					_, e = f.Write(raw)
				}
				if se := f.Sync(); e == nil {
					e = se
				}
				if ce := f.Close(); e == nil {
					e = ce
				}
				if e == nil {
					e = studioCommit(path, target)
				}
				_ = os.Remove(path)
			}
		}
		if e != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("第 %d 页：%s", p+1, e))
			continue
		}
		res.Files = append(res.Files, target)
	}
	return res, nil
}
func studioCommit(tmp, dst string) error { return renameRebuildNoReplace(tmp, dst) }
func validStudioName(n string) bool {
	if strings.ContainsAny(n, "/\\<>:\"|?*") || len(n) > 165 || !strings.EqualFold(strings.Trim(n, " ."), n) || n == "." || n == ".." {
		return false
	}
	for _, c := range n {
		if c < 32 {
			return false
		}
	}
	u := strings.ToUpper(strings.Split(n, ".")[0])
	if u == "NUL" || u == "AUX" || u == "PRN" || u == "CON" {
		return false
	}
	return !regexp.MustCompile(`^(COM|LPT)[1-9]$`).MatchString(u)
}
func (s *studioServer) edit(ctx context.Context, c studioCommand) (studioSnapshot, error) {
	next := studioClone(s.state)
	next.Notice = ""
	switch c.Op {
	case "guides":
		switch c.Mode {
		case "grid":
			next.Grid = c.Enabled
		case "snap":
			next.Snap = c.Enabled
		default:
			return next, errors.New("未识别的辅助线设置")
		}
	case "size-package":
		return studioApplyPackage(next, c)
	case "relink":
		return studioRelink(ctx, next, c.Dir)
	case "job-save":
		if e := studioLibrarySave("job", c.Name, next); e != nil {
			return next, e
		}
		next.Name = c.Name
	case "job-load":
		snap, e := studioJobRead(c.Name)
		if e != nil {
			return next, e
		}
		snap.Auto, snap.Assistant = next.Auto, next.Assistant
		next = snap
	case "template-save":
		if len(next.Items) == 0 {
			return next, errors.New("先排好照片位置再保存模板")
		}
		if e := studioLibrarySave("template", c.Name, next); e != nil {
			return next, e
		}
	case "template-load":
		if len(next.Items) == 0 {
			return next, errors.New("先添加照片再套模板")
		}
		t, e := studioTemplateRead(c.Name)
		if e != nil {
			return next, e
		}
		return studioUseTemplate(next, t)
	case "auto":
		previous := next.Auto
		next.Auto = c.Enabled
		if c.Enabled && !previous {
			for i, a := range next.Items {
				if a.Hand || a.Locked || a.Adjust.PhotoCraft {
					continue
				}
				if e := studioProbe(ctx, &a, true); e != nil {
					a.Review = true
				}
				next.Items[i] = a
			}
		}
	case "pro-batch":
		if cli == "" {
			return next, errors.New("未连接 PhotoCraft 专业校色引擎")
		}
		if e := verifyBundled(); e != nil {
			return next, e
		}
		done, failed := 0, 0
		for i, a := range next.Items {
			if e := ctx.Err(); e != nil {
				return next, errors.New("专业批次取消，未改变原作业")
			}
			if a.Locked || a.Hand || a.Adjust.PhotoCraft {
				continue
			}
			im, e := studioSource(ctx, a.Path)
			if e == nil {
				_, e = studioPhotoCraftCached(ctx, fmt.Sprintf("%s:%d:%d:%s", a.Path, a.Size, a.Stamp, cli), im)
			}
			if e != nil {
				next.Items[i].Review = true
				failed++
				continue
			}
			next.Items[i].Adjust.PhotoCraft = true
			next.Items[i].Adjust.Gain = [3]float64{1, 1, 1}
			next.Items[i].Review = false
			done++
		}
		if done == 0 && failed > 0 {
			return next, errors.New("本批候选照片均未能专业校正，未改变当前作业")
		}
	case "new":
		preference, assistant, grid, snap := next.Auto, next.Assistant, next.Grid, next.Snap
		next = studioNewDefaults()
		next.Auto = preference
		next.Assistant, next.Grid, next.Snap = assistant, grid, snap
	case "paper":
		next.PaperW, next.PaperH, next.Margin, next.Gap, next.DPI = c.W, c.H, c.Margin, c.Gap, c.DPI
		if e := studioPaperCheck(next); e != nil {
			return next, e
		}
		for _, a := range next.Items {
			if !studioBound(next, a) {
				return next, errors.New("更换纸张会使照片越界；先改放置或重新排版")
			}
		}
	case "assistant":
		next.Assistant = c.Enabled
	case "reflow":
		old := next.Items
		next.Items = []studioAsset{}
		for _, a := range old {
			if a.Locked {
				next.Items = append(next.Items, a)
			}
		}
		for _, a := range old {
			if !a.Locked {
				if e := studioPlace(next, &a); e != nil {
					return next, e
				}
				next.Items = append(next.Items, a)
			}
		}
	case "add":
		if len(c.Paths) == 0 || len(c.Paths) > 2000 || len(c.Paths)+len(next.Items) > 2000 {
			return next, errors.New("请选择适量图片（单作业最多 2000 个出片项）")
		}
		known := map[string]bool{}
		for _, a := range next.Items {
			known[a.Path] = true
		}
		for _, p := range c.Paths {
			p = filepath.Clean(p)
			if known[p] {
				continue
			}
			known[p] = true
			a, e := studioIncoming(ctx, p, next.Auto)
			if e != nil {
				return next, e
			}
			a.ID = studioAddID(p, s.state.Revision, len(next.Items))

			if e := studioPlace(next, &a); e != nil {
				return next, e
			}
			next.Items = append(next.Items, a)
		}
	default:
		i := -1
		for j, a := range next.Items {
			if a.ID == c.ID {
				i = j
				break
			}
		}
		if i < 0 {
			return next, errors.New("没有这张照片")
		}
		a := next.Items[i]
		switch c.Op {
		case "replace":
			if a.Locked {
				return next, errors.New("出片格已锁定，请先解除锁定")
			}
			var path string
			if c.Mode == "from-tile" && len(c.Paths) == 0 {
				for _, source := range next.Items {
					if source.ID == c.Name && source.ID != a.ID {
						path = source.Path
						break
					}
				}
			} else if len(c.Paths) == 1 {
				path = c.Paths[0]
			}
			if path == "" {
				return next, errors.New("请选择一张替换用的照片")
			}
			fresh, e := studioIncoming(ctx, path, next.Auto)
			if e != nil {
				return next, e
			}
			fresh.ID, fresh.Page, fresh.Rect, fresh.W, fresh.H = a.ID, a.Page, a.Rect, a.W, a.H
			a = fresh
		case "remove":
			next.Items = append(next.Items[:i], next.Items[i+1:]...)
			return next, nil
		case "lock":
			a.Locked = c.Enabled
		case "step":
			if a.Locked {
				return next, errors.New("照片已锁定")
			}
			d := c.Delta
			if d != 1 && d != -1 && d != 5 && d != -5 {
				return next, errors.New("无效步长")
			}
			change := func(p *int) { *p = max(-22, min(22, *p+d)) }
			switch c.Mode {
			case "y":
				change(&a.Adjust.Y)
			case "m":
				change(&a.Adjust.M)
			case "c":
				change(&a.Adjust.C)
			case "d":
				change(&a.Adjust.D)
			default:
				return next, errors.New("无效调色通道")
			}
			a.Hand = true
		case "tone":
			if a.Locked || math.IsNaN(c.Value) || math.Abs(c.Value) > 20 || c.Mode != "straight" && math.Abs(c.Value) > 3 {
				return next, errors.New("调整不可用")
			}
			switch c.Mode {
			case "exp":
				a.Adjust.Exposure = c.Value
			case "curve":
				a.Adjust.Curve = c.Value
			case "contrast":
				a.Adjust.Contrast = c.Value
			case "straight":
				a.Adjust.Straight = c.Value
			case "rotate":
				a.Adjust.Angle = (a.Adjust.Angle + 90) % 360
			case "reset-tone":
				angle, straight := a.Adjust.Angle, a.Adjust.Straight
				a.Adjust = studioNeutral()
				a.Adjust.Angle, a.Adjust.Straight = angle, straight
				a.Hand = false
				a.Review = false
			default:
				return next, errors.New("无效调整")
			}
			if c.Mode != "reset-tone" {
				a.Hand = true
			}
		case "pro-color":
			if a.Locked {
				return next, errors.New("照片已锁定")
			}
			if c.Enabled {
				src, e := studioSource(ctx, a.Path)
				if e != nil {
					return next, e
				}
				if _, e = studioPhotoCraftCached(ctx, fmt.Sprintf("%s:%d:%d:%s", a.Path, a.Size, a.Stamp, cli), src); e != nil {
					return next, e
				}
				a.Adjust.Gain = [3]float64{1, 1, 1}
			}
			a.Adjust.PhotoCraft = c.Enabled
			a.Hand = true
			a.Review = false
		case "color":
			if a.Locked {
				return next, errors.New("照片已锁定")
			}
			im, e := studioSource(ctx, a.Path)
			if e != nil {
				return next, e
			}
			got, ok := studioAuto(im, studioOriginalPoint(a.Adjust.Angle, c.X, c.Y), c.Reference)
			a.Review = !ok
			if ok {
				a.Adjust.PhotoCraft = false
				a.Adjust.Gain = got.Gain
			}
		case "reference-group":
			if a.Locked {
				return next, errors.New("参考照片已锁定")
			}
			im, e := studioSource(ctx, a.Path)
			if e != nil {
				return next, e
			}
			got, ok := studioAuto(im, studioOriginalPoint(a.Adjust.Angle, c.X, c.Y), true)
			if !ok {
				return next, errors.New("参考区域不可靠")
			}
			for j := range next.Items {
				if !next.Items[j].Hand && !next.Items[j].Locked {
					next.Items[j].Adjust.Gain = got.Gain
					next.Items[j].Review = false
				}
			}
			return next, nil
		case "crop":
			mode := c.Mode
			if mode != "fit" && mode != "manual" && mode != "fill" && mode != "fill-bg" {
				return next, errors.New("无效裁切方式")
			}
			if a.Locked {
				return next, errors.New("照片已锁定")
			}
			a.Mode, a.DX, a.DY = mode, studioClamp(c.DX, -.5, .5), studioClamp(c.DY, -.5, .5)
			a.Zoom = studioClamp(c.Value, 1, 3)
		case "place":
			if a.Locked || c.Page < 1 || c.Page > studioPageCount(next)+1 || math.IsNaN(c.X+c.Y) {
				return next, errors.New("无效位置或照片已锁定")
			}
			a.Page = c.Page - 1
			a.Rect.X = c.X
			a.Rect.Y = c.Y
			if next.Snap && c.Enabled {
				a.Rect.X = studioSnapCoordinate(c.X, a.W, next.Margin, next.PaperW)
				a.Rect.Y = studioSnapCoordinate(c.Y, a.H, next.Margin, next.PaperH)
			}
			if !studioBound(next, a) {
				return next, errors.New("超出纸面")
			}
			for _, b := range next.Items {
				if b.ID != a.ID && b.Page == a.Page && studioClash(a.Rect, b.Rect, next.Gap) {
					return next, errors.New("会压住别的照片")
				}
			}
		case "size":
			if a.Locked || math.IsNaN(c.W+c.H) {
				return next, errors.New("照片已锁定或尺寸无效")
			}
			a.W, a.H = c.W, c.H
			a.Rect.W, a.Rect.H = a.W, a.H
			if !studioBound(next, a) {
				return next, errors.New("新尺寸超出纸面")
			}
			for _, b := range next.Items {
				if b.ID != a.ID && b.Page == a.Page && studioClash(a.Rect, b.Rect, next.Gap) {
					return next, errors.New("新尺寸会压住别的照片；请先移动")
				}
			}
		case "copies":
			if c.Copies < 1 || c.Copies > 100 || len(next.Items)+c.Copies > 2000 {
				return next, errors.New("份数或总量超出范围")
			}
			for j := 0; j < c.Copies; j++ {
				b := a
				b.Locked = false
				b.ID = studioAddID(b.Path, s.state.Revision, len(next.Items))
				if e := studioPlace(next, &b); e != nil {
					return next, e
				}
				next.Items = append(next.Items, b)
			}
			return next, nil
		default:
			return next, errors.New("没有此工作台命令")
		}
		next.Items[i] = a
	}
	return next, nil
}
func studioNewDefaults() studioSnapshot {
	return studioSnapshot{Items: []studioAsset{}, PaperW: 210, PaperH: 297, Margin: 3, Gap: 2, DPI: 300, Name: "追光出片"}
}
func (s *studioServer) handle(w http.ResponseWriter, r *http.Request, which, origin string) {
	if which == "api/studio/library" {
		if r.Method != "GET" {
			http.Error(w, "只读", 405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(studioLibraryList())
		return
	}

	if which == "api/studio/preview" || which == "api/studio/page" || which == "api/studio/proof" {
		if r.Method != "GET" {
			http.Error(w, "只允许读取预览", 405)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		var im image.Image
		var e error
		var warning []string
		if which == "api/studio/page" || which == "api/studio/proof" {
			page, _ := strconv.Atoi(r.URL.Query().Get("p"))
			s.mu.Lock()
			z := studioClone(s.state)
			s.mu.Unlock()
			if which == "api/studio/proof" {
				v, ev := strconv.ParseUint(r.URL.Query().Get("v"), 10, 64)
				x, ex := strconv.ParseFloat(r.URL.Query().Get("x"), 64)
				y, ey := strconv.ParseFloat(r.URL.Query().Get("y"), 64)
				if ev != nil || ex != nil || ey != nil || v != z.Revision {
					http.Error(w, "请选择当前作业的检查区域", 409)
					return
				}
				im, warning, e = studioProof(r.Context(), z, page, x, y)
				if e == nil {
					b := im.Bounds()
					compact := r.URL.Query().Get("compact") == "1"
					if compact {
						rw, rh := min(500, b.Dx()), min(350, b.Dy())
						sx, sy := b.Min.X+(b.Dx()-rw)/2, b.Min.Y+(b.Dy()-rh)/2
						b = image.Rect(sx, sy, sx+rw, sy+rh)
						im = im.(*image.NRGBA).SubImage(b)
					} else {
						w.Header().Set("Content-Type", "image/png")
					}
					w.Header().Set("Cache-Control", "no-store")
					w.Header().Set("X-Zhuiguang-Region", fmt.Sprintf("%d,%d,%d,%d", b.Min.X, b.Min.Y, b.Dx(), b.Dy()))
					w.Header().Set("X-Zhuiguang-Review", strconv.Itoa(len(warning)))
					if compact {
						_ = jpeg.Encode(w, im, &jpeg.Options{Quality: 72})
					} else {
						_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(w, im)
					}
					return
				}
			} else {
				im, warning, e = studioRender(r.Context(), z, page, 72)
			}
		} else {
			a, ok := s.readAsset(r.URL.Query().Get("id"))
			if !ok {
				http.NotFound(w, r)
				return
			}
			im, e = studioLoad(r.Context(), a, r.URL.Query().Get("original") == "1")
			if e == nil {
				b := im.Bounds()
				k := min(1., 1200./float64(max(b.Dx(), b.Dy())))
				if k < 1 {
					thumb := image.NewNRGBA(image.Rect(0, 0, max(1, int(float64(b.Dx())*k)), max(1, int(float64(b.Dy())*k))))
					xdraw.ApproxBiLinear.Scale(thumb, thumb.Bounds(), im, b, xdraw.Over, nil)
					im = thumb
				}
			}
		}
		if e != nil {
			http.Error(w, e.Error(), 422)
			return
		}
		w.Header().Set("X-Zhuiguang-Review", strconv.Itoa(len(warning)))
		_ = jpeg.Encode(w, im, &jpeg.Options{Quality: 84})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	s.mu.Lock()
	defer s.mu.Unlock()
	bridge := which == "api/studio-bridge"
	if bridge && !s.bridgeCheck(r) {
		http.Error(w, "本机助手尚未授权或授权已关闭", 403)
		return
	}
	if r.Method == "GET" {
		snap := s.state
		if bridge {
			snap = studioClone(snap)
			for i := range snap.Items {
				snap.Items[i].Path = ""
			}
		}
		_ = json.NewEncoder(w).Encode(snap)
		return
	}
	if r.Method != "POST" || (r.Header.Get("Origin") != origin && !bridge) {
		http.Error(w, "只允许当前工作台写入", 403)
		return
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if e != nil {
		http.Error(w, "请求太大", 413)
		return
	}
	var c studioCommand
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil || !studioRequest.MatchString(c.Request) || c.Expected == nil {
		http.Error(w, "无效操作、版本或请求编号", 400)
		return
	}
	if bridge && !studioMCPAllowed(c) {
		http.Error(w, "此动作没有授权", 403)
		return
	}
	if bridge {
		c.Request = "mcp-" + c.Request
	}
	h := sha256.Sum256(raw)
	if a, ok := s.receipt[c.Request]; ok {
		if h != a.Hash {
			http.Error(w, "请求编号已使用", 409)
			return
		}
		w.Write(a.Data)
		return
	}
	if *c.Expected != s.state.Revision {
		http.Error(w, "作业已更新，请刷新后再试", 409)
		return
	}
	var out any
	if bridge && studioNeedsApproval(c.Op) && !s.awaitApproval(w, c, h) {
		return
	}
	if c.Op == "export" {
		// Lock keeps the exported revision exact. Browser can still browse other routes.
		res, err := studioExport(r.Context(), s.state, c)
		if err != nil {
			http.Error(w, err.Error(), 422)
			return
		}
		out = res
	} else {
		var next studioSnapshot
		if c.Op == "undo" {
			if len(s.hist) == 0 {
				http.Error(w, "没有可撤销的操作", 422)
				return
			}
			next = studioClone(s.hist[len(s.hist)-1])
			next.Auto = s.state.Auto
			next.Assistant = s.state.Assistant
		} else {
			var err error
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
			defer cancel()
			next, err = s.edit(ctx, c)
			if err != nil {
				http.Error(w, err.Error(), 422)
				return
			}
		}
		if c.Op == "assistant" {
			if err := s.bridgeToggle(next.Assistant); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
		}
		next.Revision = s.state.Revision + 1
		next.PageCount = studioPageCount(next)
		if e = studioSave(next); e != nil {
			http.Error(w, "无法保存工作台状态："+e.Error(), 500)
			return
		}
		if c.Op == "undo" {
			s.hist = s.hist[:len(s.hist)-1]
		} else if c.Op != "auto" && c.Op != "assistant" {
			s.hist = append(s.hist, s.state)
			if len(s.hist) > 24 {
				s.hist = s.hist[1:]
			}
		}
		s.state = next
		out = next
		if bridge {
			unc := studioClone(next)
			for i := range unc.Items {
				unc.Items[i].Path = ""
			}
			out = unc
		}
	}
	data, _ := json.Marshal(out)
	data = append(data, '\n')
	if len(s.receipt) >= 256 {
		for k := range s.receipt {
			delete(s.receipt, k)
			break
		}
	}
	s.receipt[c.Request] = studioCached{h, data}
	w.Write(data)
}
