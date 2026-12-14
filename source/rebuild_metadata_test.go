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
	"image"
	"os"
	"testing"
)

func TestOriginalOrientedPortraitMetadata(t *testing.T) {
	path := os.Getenv("ZHUIGUANG_TEST_PORTRAIT")
	if path == "" {
		t.Skip("configured color/profile fixture required")
	}
	for _, fmt := range []string{"jpg", "png", "webp"} {
		dst, e := rebuildConvertImage(path, fmt, 95, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(dst))
		if e != nil || cfg.Width != 24 || cfg.Height != 40 {
			t.Fatalf("%s got %+v %v, should be normalized portrait", fmt, cfg, e)
		}
		if !bytes.Contains(dst, []byte("2024:04:05 06:07:08")) {
			t.Fatalf("%s lost photographed date", fmt)
		}
		if fmt == "jpg" && !bytes.Contains(dst, []byte("ICC_PROFILE")) || fmt == "png" && !bytes.Contains(dst, []byte("iCCP")) || fmt == "webp" && !bytes.Contains(dst, []byte("ICCP")) {
			t.Fatalf("%s lost original RGB profile", fmt)
		}
	}
}

func TestPortraitICCForTIFFAndBMP(t *testing.T) {
	path := os.Getenv("ZHUIGUANG_TEST_PORTRAIT")
	if path == "" {
		t.Skip("configured ICC fixture required")
	}
	original, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	profile := picMetadata(original, "jpeg").icc
	if len(profile) == 0 {
		t.Fatal("source is not tagged RGB")
	}
	for _, fmt := range []string{"tif", "bmp"} {
		dst, e := rebuildConvertImage(path, fmt, 95, rebuildBatchParams{Op: "convert"})
		if e != nil {
			t.Fatal(e)
		}
		cfg, kind, e := image.DecodeConfig(bytes.NewReader(dst))
		if e != nil || cfg.Width != 24 || cfg.Height != 40 {
			t.Fatalf("%s got %+v %v", fmt, cfg, e)
		}
		if !bytes.Equal(picMetadata(dst, kind).icc, profile) {
			t.Fatalf("%s ICC round trip not exact", fmt)
		}
		if fmt == "tif" && !bytes.Contains(dst, []byte("2024:04:05 06:07:08")) {
			t.Fatal("TIFF lost photographed date")
		}
	}
}
