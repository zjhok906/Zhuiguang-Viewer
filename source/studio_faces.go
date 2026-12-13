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
