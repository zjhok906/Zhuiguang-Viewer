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
	_ "embed"
	"image"
	"image/color"
	"sync"

	pigo "github.com/esimov/pigo/core"
	xdraw "golang.org/x/image/draw"
)

//go:embed studio-assets/facefinder
var studioFaceModel []byte
var studioFaceOnce sync.Once
var studioDetector *pigo.Pigo

// studioFaceBoxes uses a local detector; it neither identifies people nor sends pixels out.
// Landmarks are padded to protect hair and headroom but not treated as full-body detections.
func studioFaceBoxes(im image.Image) [][4]float64 {
	studioFaceOnce.Do(func() { studioDetector, _ = pigo.NewPigo().Unpack(studioFaceModel) })
	if studioDetector == nil {
		return nil
	}
	b := im.Bounds()
	scale := min(1., 760./float64(max(b.Dx(), b.Dy())))
	w, h := max(1, int(float64(b.Dx())*scale)), max(1, int(float64(b.Dy())*scale))
	if min(w, h) < 24 {
		return nil
	}
	gray := image.NewGray(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(gray, gray.Bounds(), im, b, xdraw.Src, nil)
	pixels := gray.Pix
	if gray.Stride != w {
		pixels = make([]uint8, w*h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				pixels[y*w+x] = color.GrayModel.Convert(gray.At(x, y)).(color.Gray).Y
			}
		}
	}
	c := pigo.CascadeParams{MinSize: max(21, min(w, h)/20), MaxSize: min(w, h), ShiftFactor: .13, ScaleFactor: 1.16, ImageParams: pigo.ImageParams{Pixels: pixels, Rows: h, Cols: w, Dim: w}}
	found := studioDetector.ClusterDetections(studioDetector.RunCascade(c, 0), .2)
	var out [][4]float64
	for _, f := range found {
		if f.Q < 5 {
			continue
		}
		x, y, s := float64(f.Col), float64(f.Row), float64(f.Scale)
		out = append(out, [4]float64{studioClamp((x-.66*s)/float64(w), 0, 1), studioClamp((y-.83*s)/float64(h), 0, 1), studioClamp((x+.66*s)/float64(w), 0, 1), studioClamp((y+.74*s)/float64(h), 0, 1)})
	}
	return out
}
