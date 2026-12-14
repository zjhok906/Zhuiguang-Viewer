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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"bytes"
	"golang.org/x/image/tiff"
)

var bundleRawOnce sync.Once
var checkedBundledRaw string

func rawRebuildHelper() string {
	if runtime.GOOS != "windows" {
		p := os.Getenv("ZHUIGUANG_REBUILD_RAW_HELPER")
		if filepath.IsAbs(p) && filepath.Base(p) == "dcraw_emu" {
			if st, e := os.Lstat(p); e == nil && st.Mode().IsRegular() {
				return p
			}
		}
		return ""
	}
	bundleRawOnce.Do(func() {
		exe, e := os.Executable()
		if e != nil {
			return
		}
		dir := filepath.Join(filepath.Dir(exe), "codecs", "raw")
		for n, sum := range map[string]string{"dcraw_emu.exe": "e616f9d176b7abf20c1046e79da86c10ad65c6a56500052c0e43bbfe85c6ad55", "libraw.dll": "94b2ad5ea4a4080dbb07b7ab644e1ddccbb9911166ea35fac71276454f608434"} {
			p := filepath.Join(dir, n)
			s, e := os.Lstat(p)
			if e != nil || !s.Mode().IsRegular() || s.Size() > 10<<20 {
				return
			}
			b, e := os.ReadFile(p)
			if e != nil {
				return
			}
			h := sha256.Sum256(b)
			if hex.EncodeToString(h[:]) != sum {
				return
			}
		}
		checkedBundledRaw = filepath.Join(dir, "dcraw_emu.exe")
	})
	return checkedBundledRaw
}

type rawOutputCap struct {
	dst       io.Writer
	remaining int64
}

func (c *rawOutputCap) Write(b []byte) (int, error) {
	if int64(len(b)) > c.remaining {
		return 0, errors.New("RAW 输出超过测试版限制")
	}
	n, e := c.dst.Write(b)
	c.remaining -= int64(n)
	return n, e
}

var rawFullSlot = make(chan struct{}, 1)

// withDevelopedRebuildRAW holds the one RAW slot through encoding, not only until the helper exits.
func withDevelopedRebuildRAW(parent context.Context, path string, consume func(context.Context, *os.File, image.Config) error) error {
	helper := rawRebuildHelper()
	if helper == "" {
		return errors.New("未找到经过校验的原版 RAW 显影组件，未改用缩略图")
	}
	if !filepath.IsAbs(path) {
		return errors.New("RAW 路径无效")
	}
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 512<<20 {
		return errors.New("RAW 文件不可读取或太大")
	}
	ctx, cancel := context.WithTimeout(parent, 90*time.Second)
	defer cancel()
	select {
	case rawFullSlot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-rawFullSlot }()
	f, e := os.CreateTemp("", "zhuiguang-raw-*.tiff")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	input, cwd := path, filepath.Dir(helper)
	// The bundled Win32 decoder uses ANSI argv; let Go open Unicode paths and
	// give the decoder a private ASCII relative filename in its working dir.
	if runtime.GOOS == "windows" && strings.IndexFunc(path, func(r rune) bool { return r > 127 }) >= 0 {
		cwd, e = os.MkdirTemp("", "zhuiguang-raw-in-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(cwd)
		input = "source.raw"
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		out, e := os.OpenFile(filepath.Join(cwd, input), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		_, copyErr := io.CopyBuffer(rawContextWriter{ctx: ctx, w: out}, in, make([]byte, 256<<10))
		closeErr := out.Close()
		_ = in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	c := exec.CommandContext(ctx, helper, "-w", "-o", "1", "-6", "-T", "-Z", "-", input)
	c.Dir = cwd
	c.Stderr = io.Discard
	c.Stdout = &rawOutputCap{dst: f, remaining: 600 << 20}
	if e = c.Run(); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("这张 RAW 无法显影，未改用缩略图")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return e
	}
	cfg, e := tiff.DecodeConfig(f)
	if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 100_000_000 {
		return errors.New("RAW 显影结果无效或太大")
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return e
	}
	if cfg.ColorModel != color.RGBA64Model && cfg.ColorModel != color.NRGBA64Model {
		return errors.New("RAW 显影组件没有输出 16 位 RGB，未使用预览图")
	}
	return consume(ctx, f, cfg)
}

func developRebuildRAW(parent context.Context, path string) ([]byte, error) {
	var output bytes.Buffer
	err := withDevelopedRebuildRAW(parent, path, func(ctx context.Context, f *os.File, _ image.Config) error {
		im, e := tiff.Decode(f)
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		return jpeg.Encode(&output, im, &jpeg.Options{Quality: 95})
	})
	if err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
