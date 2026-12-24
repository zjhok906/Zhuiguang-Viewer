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
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed web/index.html web/app.css web/app.js web/shortcuts.js web/appearance.js web/collections.js web/logo.svg web/studio.html web/studio.css web/studio.js web/studio_entry.js web/control.js web/model.js web/deep-chat.bundle.js
var web embed.FS
var cli, initfile string
var bundled bool
var verifyOnce sync.Once
var verifyErr error

const trustedWindowsCodecBytes int64 = 150647160
const trustedWindowsCodecSHA = "d8f8418cd896618dda44d313d6ab6deaf95a17c90aaedcbfacebf10b586f5849"

func verifyBundled() error {
	if !bundled {
		return nil
	}
	verifyOnce.Do(func() {
		f, e := os.Open(cli)
		if e != nil {
			verifyErr = e
			return
		}
		defer f.Close()
		h := sha256.New()
		n, e := io.Copy(h, io.LimitReader(f, trustedWindowsCodecBytes+1))
		if e != nil || n != trustedWindowsCodecBytes || hex.EncodeToString(h.Sum(nil)) != trustedWindowsCodecSHA {
			verifyErr = errors.New("扩展解码器文件不完整或版本不匹配")
		}
	})
	return verifyErr
}

var raw = exts("dng cr2 cr3 crw nef nrw arw sr2 srf raf rw2 orf pef 3fr fff iiq x3f srw mrw erf mef rwl mos dcr kdc raw")
var simple = exts("jpg jpeg jpe jfif png apng gif webp bmp ico avif")
var extra = exts("psd psb psdt tif tiff heic heif hif dib tga icb vda vst pnm pbm pgm ppm pam pfm pcx xpm dds qoi exr hdr fits fit fts dpx cin dcm dicom dc3 iff lbm ilbm pcraft ora kra xcf xcfgz pdn af afphoto afdesign afpub svg svgz pdf ai")

func exts(s string) map[string]bool {
	m := map[string]bool{}
	for _, x := range strings.Fields(s) {
		m["."+x] = true
	}
	return m
}
func kind(x string) string {
	switch {
	case raw[x]:
		return "raw"
	case simple[x]:
		return "photo"
	case extra[x]:
		return "extra"
	}
	return ""
}
func nameLess(a, b string) bool {
	x, y := strings.ToLower(a), strings.ToLower(b)
	digit := func(v byte) bool { return v >= '0' && v <= '9' }
	for i, j := 0, 0; ; {
		if i == len(x) || j == len(y) {
			if i == len(x) && j == len(y) {
				return a < b
			}
			return i == len(x)
		}
		if digit(x[i]) && digit(y[j]) {
			l, k := i, j
			for l < len(x) && digit(x[l]) {
				l++
			}
			for k < len(y) && digit(y[k]) {
				k++
			}
			u, v := strings.TrimLeft(x[i:l], "0"), strings.TrimLeft(y[j:k], "0")
			if len(u) != len(v) {
				return len(u) < len(v)
			}
			if u != v {
				return u < v
			}
			if l-i != k-j {
				return l-i < k-j
			}
			i, j = l, k
		} else {
			if x[i] != y[j] {
				return x[i] < y[j]
			}
			i++
			j++
		}
	}
}

type ent struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Kind string `json:"kind"`
	Ext  string `json:"ext,omitempty"`
	Size int64  `json:"size,omitempty"`
	Mod  int64  `json:"mod,omitempty"`
}
type listing struct {
	Path   string `json:"path"`
	Parent string `json:"parent"`
	Dirs   []ent  `json:"dirs"`
	Photos []ent  `json:"photos"`
}

func local(p string) bool {
	return len(p) > 0 && len(p) < 32760 && filepath.IsAbs(p) && !strings.HasPrefix(p, `\\`) && !strings.HasPrefix(p, "//") && !strings.ContainsRune(p, 0) && localVolume(p)
}
func ls(p string) (listing, error) {
	v := listing{p, "", []ent{}, []ent{}}
	if p == "" {
		v.Dirs = volumes()
		return v, nil
	}
	if !local(p) {
		return v, errors.New("请输入本机磁盘上的完整路径")
	}
	p = filepath.Clean(p)
	v.Path = p
	par := filepath.Dir(p)
	if par != p {
		v.Parent = par
	}
	ds, e := os.ReadDir(p)
	if e != nil {
		return v, errors.New("文件夹打不开，请检查路径和读取权限")
	}
	for _, d := range ds {
		n := d.Name()
		if strings.HasPrefix(n, ".") {
			continue
		}
		x := ent{Name: n, Path: filepath.Join(p, n), Kind: "folder"}
		if d.IsDir() {
			v.Dirs = append(v.Dirs, x)
			continue
		}
		x.Ext = strings.ToLower(filepath.Ext(n))
		if x.Ext == ".gz" && strings.HasSuffix(strings.ToLower(n), ".xcf.gz") {
			x.Ext = ".xcfgz"
		}
		x.Kind = kind(x.Ext)
		if x.Kind == "" {
			continue
		}
		info, e := d.Info()
		if e != nil || !info.Mode().IsRegular() {
			continue
		}
		x.Size = info.Size()
		x.Mod = info.ModTime().UnixMilli()
		v.Photos = append(v.Photos, x)
	}
	sort.Slice(v.Dirs, func(i, j int) bool { return nameLess(v.Dirs[i].Name, v.Dirs[j].Name) })
	sort.Slice(v.Photos, func(i, j int) bool { return nameLess(v.Photos[i].Name, v.Photos[j].Name) })
	return v, nil
}
func jpegLength(b []byte) int {
	if len(b) < 4 || b[0] != 255 || b[1] != 216 {
		return 0
	}
	for i, inside := 2, false; i < len(b); {
		if inside {
			l := bytes.IndexByte(b[i:], 255)
			if l < 0 {
				return 0
			}
			i += l
		}
		if b[i] != 255 {
			return 0
		}
		for i < len(b) && b[i] == 255 {
			i++
		}
		if i >= len(b) {
			return 0
		}
		m := b[i]
		i++
		if inside && (m == 0 || m >= 208 && m <= 215) {
			continue
		}
		if m == 217 {
			return i
		}
		if m < 192 || m == 216 || i+2 > len(b) {
			return 0
		}
		n := int(b[i])*256 + int(b[i+1])
		if n < 2 || i+n > len(b) {
			return 0
		}
		i += n
		inside = m == 218
	}
	return 0
}
func preview(r io.Reader) ([]byte, error) {
	b, e := io.ReadAll(io.LimitReader(r, 96<<20))
	if e != nil {
		return nil, e
	}
	var best []byte
	score := 0
	for off, tries := 0, 0; off+4 < len(b) && tries < 8192; tries++ {
		i := bytes.Index(b[off:], []byte{255, 216, 255})
		if i < 0 {
			break
		}
		i += off
		off = i + 3
		seg := b[i:min(len(b), i+36<<20)]
		c, e := jpeg.DecodeConfig(bytes.NewReader(seg))
		if e != nil || c.Width < 48 || c.Height < 48 || int64(c.Width)*int64(c.Height) > 160000000 || c.Width*c.Height < score {
			continue
		}
		if n := jpegLength(seg); n > 0 {
			if c.Width*c.Height > score || n > len(best) {
				best = seg[:n]
				score = c.Width * c.Height
			}
			off = i + n
		}
	}
	if best == nil {
		return nil, errors.New("没有可读的内嵌 JPEG 预览")
	}
	return append([]byte(nil), best...), nil
}

type pic struct {
	b            []byte
	mime, source string
}

var cache = struct {
	sync.Mutex
	m    map[string]pic
	keys []string
	n    int
}{m: map[string]pic{}}

func cached(k string) (pic, bool) {
	cache.Lock()
	defer cache.Unlock()
	p, ok := cache.m[k]
	return p, ok
}
func remember(k string, p pic) {
	if len(p.b) > 16<<20 {
		return
	}
	cache.Lock()
	defer cache.Unlock()
	if _, ok := cache.m[k]; ok {
		return
	}
	cache.keys = append(cache.keys, k)
	cache.m[k] = p
	cache.n += len(p.b)
	for cache.n > 48<<20 || len(cache.keys) > 800 {
		a := cache.keys[0]
		cache.keys = cache.keys[1:]
		cache.n -= len(cache.m[a].b)
		delete(cache.m, a)
	}
}

// Grid work cannot occupy the slot reserved for the selected/full image.
var thumbnailSlots = make(chan struct{}, 2)
var viewedSlots = make(chan struct{}, 1)

type issue struct {
	status  int
	message string
	at      time.Time
}

var unreadable = struct {
	sync.Mutex
	s map[string]issue
}{s: make(map[string]issue)}

func getsIssue(k string) (issue, bool) {
	unreadable.Lock()
	defer unreadable.Unlock()
	fail, ok := unreadable.s[k]
	if ok && time.Since(fail.at) >= time.Minute {
		delete(unreadable.s, k)
		return issue{}, false
	}
	return fail, ok
}
func keepIssue(k string, status int, message string) {
	unreadable.Lock()
	defer unreadable.Unlock()
	if len(unreadable.s) >= 768 {
		var key string
		var first time.Time
		for k, v := range unreadable.s {
			if first.IsZero() || v.at.Before(first) {
				key = k
				first = v.at
			}
		}
		delete(unreadable.s, key)
	}
	unreadable.s[k] = issue{status, message, time.Now()}
}

type cancelledReader struct {
	ctx context.Context
	r   io.Reader
}

func (p cancelledReader) Read(b []byte) (int, error) {
	if err := p.ctx.Err(); err != nil {
		return 0, err
	}
	return p.r.Read(b)
}

func resize(r io.ReadSeeker, n int) ([]byte, string, error) {
	c, m, e := image.DecodeConfig(r)
	if e != nil || c.Width < 1 || c.Height < 1 || int64(c.Width)*int64(c.Height) > 36000000 {
		return nil, "", errors.New("缩略图不可用")
	}
	_, _ = r.Seek(0, io.SeekStart)
	in, _, e := image.Decode(r)
	if e != nil {
		return nil, "", e
	}
	w, h := c.Width, c.Height
	if hi := max(w, h); hi > n {
		w = max(1, w*n/hi)
		h = max(1, h*n/hi)
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, in.At((2*x+1)*c.Width/(2*w), (2*y+1)*c.Height/(2*h)))
		}
	}
	var b bytes.Buffer
	if m == "png" && !im.Opaque() {
		e = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, im)
		return b.Bytes(), "image/png", e
	}
	e = jpeg.Encode(&b, im, &jpeg.Options{Quality: 84})
	return b.Bytes(), "image/jpeg", e
}
func decode(ctx context.Context, path string) ([]byte, error) {
	if err := verifyBundled(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "qinglan-decode-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "read.jpg")
	args := []string{"convert", "--no-gpu", "--quality", "90"}
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".pdf" || ext == ".ai" {
		args = append(args, "--pdf-pages", "1", "--pdf-dpi", "120")
	}
	args = append(args, path, out)
	c := exec.CommandContext(ctx, cli, args...)
	silent(c)
	if e := c.Run(); e != nil {
		return nil, errors.New("PhotoCraft 未能读取这张图")
	}
	f, e := os.Open(out)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (48<<20)+1))
	if e != nil || len(b) > 48<<20 || jpegLength(b) == 0 {
		return nil, errors.New("PhotoCraft 输出无效")
	}
	return b, nil
}
func sendImage(w http.ResponseWriter, r *http.Request, p string, n int, mode string) {
	x := strings.ToLower(filepath.Ext(p))
	if x == ".gz" && strings.HasSuffix(strings.ToLower(p), ".xcf.gz") {
		x = ".xcfgz"
	}
	k := kind(x)
	if !local(p) || k == "" {
		http.Error(w, "图片路径或格式不支持", 415)
		return
	}
	st, e := os.Lstat(p)
	if e != nil || !st.Mode().IsRegular() {
		http.Error(w, "文件不存在或不可读取", 404)
		return
	}
	psd := x == ".psd" || x == ".psb" || x == ".psdt"
	quickPSD := psd && mode != "decode"
	full := fmt.Sprintf("%s|%d|%d|%s", p, st.Size(), st.ModTime().UnixNano(), mode)
	key := full
	if n > 0 {
		key += fmt.Sprint("|", n)
	}
	fail := func(k string, status int, message string) {
		if r.Context().Err() != nil {
			return
		}
		keepIssue(k, status, message)
		http.Error(w, message, status)
	}
	memoFull := full
	if n > 0 && psd {
		memoFull = full + "|quick"
	}
	if f, ok := getsIssue(memoFull); ok {
		http.Error(w, f.message, f.status)
		return
	}
	if key != full {
		if f, ok := getsIssue(key); ok {
			http.Error(w, f.message, f.status)
			return
		}
	}
	// Big Photoshop documents can still supply the small thumbnail in their header.
	if st.Size() > 256<<20 && !quickPSD && k != "raw" {
		fail(full, 413, "文件过大，未读取整张；仍可继续浏览")
		return
	}
	// Don't launch a full editor subprocess just to populate thumbnail cards.
	if k == "extra" && !psd && n > 0 && n < 384 {
		http.Error(w, "请打开单张图片再读取此格式", 415)
		return
	}

	send := func(a pic) {
		w.Header().Set("Content-Type", a.mime)
		w.Header().Set("X-Image-Source", a.source)
		if r.Method != "HEAD" {
			_, _ = w.Write(a.b)
		}
	}
	if a, ok := cached(key); ok {
		send(a)
		return
	}
	slots := viewedSlots
	if n > 0 && n < 384 {
		slots = thumbnailSlots
	}
	select {
	case slots <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	defer func() { <-slots }()
	if r.Context().Err() != nil {
		return
	}
	if f, ok := getsIssue(memoFull); ok {
		http.Error(w, f.message, f.status)
		return
	}
	if key != full {
		if f, ok := getsIssue(key); ok {
			http.Error(w, f.message, f.status)
			return
		}
	}
	if a, ok := cached(key); ok {
		send(a)
		return
	}
	f, e := os.Open(p)
	if e != nil {
		http.Error(w, "文件无法读取", 404)
		return
	}
	defer f.Close()
	if k == "raw" && mode == "raw-full" {
		body, e := developRebuildRAW(r.Context(), p)
		if e != nil {
			if r.Context().Err() == nil {
				http.Error(w, e.Error(), 415)
			}
			return
		}
		item := pic{b: body, mime: "image/jpeg", source: "raw-full"}
		remember(key, item)
		send(item)
		return
	}
	if psd && n == 0 && mode != "decode" {
		body, source, err := encodePSDOriginal(p, 95)
		if err == nil {
			image := pic{b: body, mime: "image/jpeg", source: source}
			remember(key, image)
			send(image)
			return
		}
		if cli != "" && st.Size() <= 256<<20 && !errors.Is(err, errNoRealPSDComposite) {
			hdr := make([]byte, 22)
			if _, readErr := f.ReadAt(hdr, 0); readErr == nil && string(hdr[:4]) == "8BPS" {
				if body, decErr := decode(r.Context(), p); decErr == nil {
					if cfg, cfgErr := jpeg.DecodeConfig(bytes.NewReader(body)); cfgErr == nil &&
						cfg.Width > 0 && cfg.Height > 0 && uint64(cfg.Width)*uint64(cfg.Height) <= 100_000_000 &&
						uint32(cfg.Width) == be.Uint32(hdr[18:22]) && uint32(cfg.Height) == be.Uint32(hdr[14:18]) {
						item := pic{b: body, mime: "image/jpeg", source: "photocraft"}
						remember(key, item)
						send(item)
						return
					}
				}
			}
		}
	}
	var a pic
	if k == "photo" {
		z := make([]byte, 32)
		count, _ := f.Read(z)
		z = z[:count]
		_, _ = f.Seek(0, io.SeekStart)
		m := http.DetectContentType(z)
		if len(z) >= 12 && string(z[4:8]) == "ftyp" && (string(z[8:12]) == "avif" || string(z[8:12]) == "avis") {
			m = "image/avif"
		}
		if !strings.HasPrefix(m, "image/") {
			fail(full, 415, "这张不是可读的图片")
			return
		}
		// Keep JPEG orientation when the original announces EXIF; browser preserves it.
		exif := m == "image/jpeg" && bytes.Contains(z, []byte("Exif"))
		if n <= 0 || (m != "image/jpeg" && m != "image/png") || exif {
			w.Header().Set("Content-Type", m)
			w.Header().Set("X-Image-Source", "original")
			http.ServeContent(w, r, st.Name(), st.ModTime(), f)
			return
		}
		a.b, a.mime, e = resize(f, n)
		a.source = "original"
	} else {
		a, _ = cached(memoFull)
		if a.b == nil {
			a.mime = "image/jpeg"
			switch {
			case mode == "decode" || k == "extra" && !psd:
				if cli == "" {
					e = errors.New("此格式需配置 PhotoCraft 解码器")
				} else {
					a.b, e = decode(r.Context(), p)
					a.source = "photocraft"
				}
			case k == "extra":
				a.b, e = psdPreview(f)
				a.source = "preview"
				if e != nil && psd && n > 0 && st.Size() <= 96<<20 {
					var h [22]byte
					if _, he := f.ReadAt(h[:], 0); he == nil && string(h[:4]) == "8BPS" {
						w := uint64(h[18])<<24 | uint64(h[19])<<16 | uint64(h[20])<<8 | uint64(h[21])
						y := uint64(h[14])<<24 | uint64(h[15])<<16 | uint64(h[16])<<8 | uint64(h[17])
						if w != 0 && y != 0 && w <= 30000 && y <= 30000 && w*y <= 16_000_000 {
							if data, renderErr := encodePSDFile(p, 83); renderErr == nil {
								if b, m, shrinkErr := resize(bytes.NewReader(data), n); shrinkErr == nil {
									a.b, a.mime, a.source, e = b, m, "psd-merged-thumb", nil
								}
							}
						}
					}
				}
			default:
				a.b, e = preview(cancelledReader{r.Context(), f})
				a.source = "preview"
			}
			if e == nil {
				remember(memoFull, a)
			} else if mode != "decode" && (k == "raw" || quickPSD) {
				if quickPSD && a.source == "photocraft" {
					if r.Context().Err() == nil {
						http.Error(w, e.Error(), 415)
					}
					return
				}
				fail(memoFull, 415, e.Error())
				return
			}
		}
		if e == nil && n > 0 && a.source != "psd-merged-thumb" {
			if b, m, v := resize(bytes.NewReader(a.b), n); v == nil {
				a.b, a.mime = b, m
			}
		}
	}
	if e != nil {
		if mode == "decode" {
			if r.Context().Err() == nil {
				http.Error(w, e.Error(), 415)
			}
		} else {
			fail(key, 415, e.Error())
		}
		return
	}
	remember(key, a)
	send(a)
}
func routes(host, key, home string, stop func()) http.Handler {
	base := "/" + key + "/"
	origin := "http://" + host
	rebuiltBatch := rebuildBatchState{pending: make(map[string]rebuildBatchPlan)}
	studio := studioNew()
	studio.endpoint = origin + base + "api/studio-bridge"
	model := makeModelApp(studio)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for k, v := range map[string]string{"Cache-Control": "no-store", "X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Cross-Origin-Resource-Policy": "same-origin", "Cross-Origin-Opener-Policy": "same-origin", "Content-Security-Policy": "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob:; connect-src 'self'; frame-ancestors 'none'; form-action 'none'; base-uri 'none'"} {
			w.Header().Set(k, v)
		}
		if r.Host != host || r.Header.Get("Sec-Fetch-Site") == "cross-site" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.Error(w, "禁止访问", 403)
			return
		}
		if !strings.HasPrefix(r.URL.Path, base) {
			http.NotFound(w, r)
			return
		}
		q := strings.TrimPrefix(r.URL.Path, base)
		if serveIDPhoto(w, r, q, origin) {
			return
		}
		if strings.HasPrefix(q, "api/model/") {
			model.handle(w, r, origin, strings.TrimPrefix(q, "api/model/"))
			return
		}
		if q == "api/studio-bridge" && r.URL.Query().Get("tool") == "async" {
			studio.serveAsyncStudio(w, r, origin)
			return
		}
		if q == "api/studio-bridge" && r.URL.Query().Get("tool") == "ui" {
			w.Header().Set("Content-Type", "application/json")
			studio.serveUIRequest(w, r)
			return
		}
		if q == "api/app-status" {
			studio.serveAppStatus(w, r)
			return
		}
		if q == "api/app-ui" {
			studio.serveAppUI(w, r, origin)
			return
		}
		if q == "api/studio-approval" {
			studio.serveApprovals(w, r, origin)
			return
		}
		if q == "api/studio" || q == "api/studio-bridge" || q == "api/studio/preview" || q == "api/studio/page" || q == "api/studio/proof" || q == "api/studio/library" {
			studio.handle(w, r, q, origin)
			return
		}
		if q == "api/associations" {
			serveRebuildAssociation(w, r, origin, platformRebuildAssoc{})
			return
		}
		if q == "api/navigation/network" {
			if r.Method != "POST" || r.Header.Get("Origin") != origin {
				http.Error(w, "只允许当前窗口打开网络位置", 403)
				return
			}
			if e := openRebuildNetwork(); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			w.WriteHeader(204)
			return
		}
		if q == "api/collections" {
			rebuildCollections(w, r, origin)
			return
		}
		if q == "api/folder/create" {
			rebuildCreateFolder(w, r, origin)
			return
		}
		if q == "api/appearance" || q == "api/shortcuts" {
			rebuildSetting(w, r, origin, strings.TrimPrefix(q, "api/"))
			return
		}
        if q=="api/pick/identity" { servePickIdentity(w,r,origin); return }
		if q == "api/batch/plan" || q == "api/batch/run" {
			rebuiltBatch.handle(w, r, origin, q == "api/batch/run")
			return
		}
		if q == "api/quit" {
			if r.Method != "POST" || r.Header.Get("Origin") != origin {
				http.Error(w, "禁止退出请求", 403)
				return
			}
			w.WriteHeader(204)
			if stop != nil {
				go stop()
			}
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "不支持", 405)
			return
		}
		switch q {
		case "", "app.css", "app.js", "shortcuts.js", "appearance.js", "collections.js", "logo.svg", "studio.html", "studio.css", "studio.js", "studio_entry.js", "control.js", "model.js", "deep-chat.bundle.js":
			if q == "" {
				q = "index.html"
			}
			w.Header().Set("Content-Type", map[string]string{"index.html": "text/html; charset=utf-8", "app.css": "text/css; charset=utf-8", "app.js": "text/javascript; charset=utf-8", "shortcuts.js": "text/javascript; charset=utf-8", "appearance.js": "text/javascript; charset=utf-8", "collections.js": "text/javascript; charset=utf-8", "logo.svg": "image/svg+xml", "studio.html": "text/html; charset=utf-8", "studio.css": "text/css; charset=utf-8", "studio.js": "text/javascript; charset=utf-8", "studio_entry.js": "text/javascript; charset=utf-8", "control.js": "text/javascript; charset=utf-8", "model.js": "text/javascript; charset=utf-8", "deep-chat.bundle.js": "text/javascript; charset=utf-8"}[q])
			b, _ := web.ReadFile("web/" + q)
			_, _ = w.Write(b)
		case "api/start":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"home": home, "file": initfile, "codec": cli != "", "rawFull": rawRebuildHelper() != "", "navigation": rebuildNavigation(home)})
		case "api/list":
			a, e := ls(r.URL.Query().Get("p"))
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(a)
		case "api/image":
			n, _ := strconv.Atoi(r.URL.Query().Get("s"))
			sendImage(w, r, r.URL.Query().Get("p"), max(0, min(n, 1200)), r.URL.Query().Get("mode"))
		default:
			http.NotFound(w, r)
		}
	})
}
func main() {
	folder := flag.String("folder", "", "起始文件夹")
	serve := flag.Bool("serve", false, "只打开本机测试服务")
	flag.StringVar(&cli, "photocraft", "", "官方 PhotoCraft CLI 的完整路径")
	studioMCP := flag.Bool("studio-mcp", false, "通过标准输入输出连接同机已授权工作台")
	flag.Parse()
	if *studioMCP {
		studioRunMCP(os.Stdin, os.Stdout)
		return
	}
	if cli == "" && runtime.GOOS == "windows" {
		if me, e := os.Executable(); e == nil {
			candidate := filepath.Join(filepath.Dir(me), "codecs", "photocraft-cli.exe")
			if q, e := os.Lstat(candidate); e == nil && q.Mode().IsRegular() && q.Size() == trustedWindowsCodecBytes {
				cli = candidate
				bundled = true
			}
		}
	}
	if cli != "" {
		cli = filepath.Clean(cli)
		if !local(cli) || !cliName(cli) {
			problem("请指定官方 PhotoCraft CLI 的完整路径。")
			return
		}
		if s, e := os.Lstat(cli); e != nil || !s.Mode().IsRegular() {
			problem("找不到 PhotoCraft CLI。")
			return
		}
	}
	if a := flag.Arg(0); a != "" {
		if b, e := filepath.Abs(a); e == nil && local(b) {
			if s, e := os.Stat(b); e == nil {
				if s.IsDir() {
					*folder = b
				} else if s.Mode().IsRegular() && kind(strings.ToLower(filepath.Ext(b))) != "" {
					*folder = filepath.Dir(b)
					initfile = b
				}
			}
		}
	}
	if *folder == "" {
		if x, e := os.UserHomeDir(); e == nil {
			*folder = x
			b := filepath.Join(x, "Pictures")
			if s, e := os.Stat(b); e == nil && s.IsDir() {
				*folder = b
			}
		}
	}
	if !local(*folder) {
		*folder = ""
	}
	var t [24]byte
	if _, e := rand.Read(t[:]); e != nil {
		problem("不能启动本地会话。")
		return
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		problem("本机窗口启动失败。")
		return
	}
	host, key := l.Addr().String(), hex.EncodeToString(t[:])
	url := "http://" + host + "/" + key + "/"
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 25 * time.Second, MaxHeaderBytes: 16384}
	halt := func() { time.Sleep(150 * time.Millisecond); _ = srv.Close() }
	srv.Handler = routes(host, key, *folder, halt)
	if *serve {
		fmt.Println(url)
	} else {
		proc, profile, e := launch(url)
		if e != nil {
			_ = l.Close()
			problem("未能打开 Microsoft Edge 的独立窗口。请确认 Edge 已安装。")
			return
		}
		defer func() { _ = proc.Process.Kill(); _ = os.RemoveAll(profile) }()
		go func() { _ = proc.Wait(); halt() }()
	}
	_ = srv.Serve(l)
}
