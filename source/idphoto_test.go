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
