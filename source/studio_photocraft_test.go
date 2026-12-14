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
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioPhotoCraftRealEngine(t *testing.T) {
	path := os.Getenv("ZG_TEST_PHOTOCRAFT")
	if path == "" {
		t.Skip("set ZG_TEST_PHOTOCRAFT to the verified native PhotoCraft CLI")
	}
	old, was := cli, bundled
	cli, bundled = path, false
	defer func() { cli, bundled = old, was }()
	im := image.NewNRGBA(image.Rect(0, 0, 120, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 120; x++ {
			v := uint8((x+y)*150/238 + 25)
			im.SetNRGBA(x, y, color.NRGBA{v + 50, v + 14, v, 255})
		}
	}
	p := filepath.Join(t.TempDir(), "warm cast.png")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
	f.Close()
	before, _ := os.ReadFile(p)
	raw, e := studioSource(context.Background(), p)
	if e != nil {
		t.Fatal(e)
	}
	adjusted, e := studioPhotoCraftAuto(context.Background(), raw)
	if e != nil {
		t.Fatal(e)
	}
	a := color.NRGBAModel.Convert(raw.At(60, 60)).(color.NRGBA)
	b := color.NRGBAModel.Convert(adjusted.At(60, 60)).(color.NRGBA)
	t.Logf("neutral midpoint before %v, engine %v", a, b)
	if adjusted.Bounds() != im.Bounds() || math.Abs(float64(b.R)-float64(b.B)) >= math.Abs(float64(a.R)-float64(a.B))*.75 {
		t.Fatalf("strong warm cast did not improve: %v -> %v", a, b)
	}
	after, _ := os.ReadFile(p)
	if !bytes.Equal(before, after) {
		t.Fatal("original changed")
	}
}
func TestStudioPhotoCraftRealICC(t *testing.T) {
	path, p := os.Getenv("ZG_TEST_PHOTOCRAFT"), os.Getenv("ZG_TEST_CMYK_JPEG")
	if path == "" || p == "" {
		t.Skip("set verified PhotoCraft and tagged CMYK fixture")
	}
	old, was := cli, bundled
	cli, bundled = path, false
	defer func() { cli, bundled = old, was }()
	im, e := studioSource(context.Background(), p)
	if e != nil {
		t.Fatal(e)
	}
	if im.Bounds().Dx() != 240 || im.Bounds().Dy() != 160 {
		t.Fatalf("unsupported dimensions %v", im.Bounds())
	}
	rr := color.NRGBAModel.Convert(im.At(40, 80)).(color.NRGBA)
	gg := color.NRGBAModel.Convert(im.At(120, 80)).(color.NRGBA)
	bb := color.NRGBAModel.Convert(im.At(200, 80)).(color.NRGBA)
	t.Logf("sRGB patches %v %v %v", rr, gg, bb)
	if rr.R < rr.G+35 || gg.G < gg.B+35 || bb.B < bb.R+35 {
		t.Fatal("profile conversion produced unexpected color")
	}
}
