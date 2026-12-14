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
	"image"
	"math"
	"testing"
)

func TestIDCropAndPaper(t *testing.T) {
	b := image.Rect(0, 0, 3600, 2400)
	f := idFace{1800, 150, 1050, 600, false}
	r, ok := idSuggestedCrop(b, idPresetByID("cn-paper"), f)
	if !ok || !r.In(b) || math.Abs(float64(r.Dx())/float64(r.Dy())-33./48.) > .002 {
		t.Fatalf("bad framing %v %v", r, ok)
	}
	if f.Crown < float64(r.Min.Y) || f.Chin > float64(r.Max.Y) {
		t.Fatal("head clipped")
	}
	p, err := idPagePlan(101.6, 152.4, 50.8, 50.8, 300, 20)
	if err != nil || p.W != 1200 || p.H != 1800 || len(p.Tiles) != 2 {
		t.Fatalf("bad paper %+v %v", p, err)
	}
	for _, q := range p.Tiles {
		if q.Dx() != 600 || q.Dy() != 600 {
			t.Fatalf("wrong exact inch geometry %v", q)
		}
	}
}
func TestIDPresetGeometry(t *testing.T) {
	for _, tc := range []struct {
		ID, Unit       string
		W, H, Min, Max float64
	}{
		{"cn-paper", "", 33, 48, 28, 33}, {"uk-paper", "", 35, 45, 29, 34}, {"uk-digital", "px", 600, 750, 0, 0},
		{"us-visa", "px", 600, 600, 300, 414}, {"ca-paper", "", 50, 70, 31, 36}, {"sg-digital", "px", 400, 514, 0, 0},
	} {
		p := idPresetByID(tc.ID)
		if p.Unit != tc.Unit || p.W != tc.W || p.H != tc.H || p.HeadMin != tc.Min || p.HeadMax != tc.Max {
			t.Fatalf("geometry: %+v", p)
		}
	}
}
