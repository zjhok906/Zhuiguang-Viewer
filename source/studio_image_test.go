package main

import (
	"image"
	"image/color"
	"math"
	"os"
	"testing"
)

func TestStudioExactPageBoundaries(t *testing.T) {
	if studioPX(210, 300) != 2480 || studioPX(297, 300) != 3508 || studioPX(152.4, 300) != 1800 {
		t.Fatal("invalid exact scale")
	}
	for _, n := range []int{3, 7, 11} {
		covered := 0
		for i := 0; i < n; i++ {
			r := studioPixelRect(studioRect{X: 210 * float64(i) / float64(n), Y: 0, W: 210 / float64(n), H: 297}, 300)
			if r.Min.X != covered {
				t.Fatalf("gap at %d/%d", i, n)
			}
			covered = r.Max.X
		}
		if covered != 2480 {
			t.Fatalf("wrong page boundary %d", covered)
		}
	}
}
func TestStudioCropProtectsAllFacesOrSignalsReview(t *testing.T) {
	f := []image.Rectangle{image.Rect(20, 20, 50, 50), image.Rect(160, 25, 195, 60)}
	r, s := studioCrop(image.Rect(0, 0, 300, 100), 2, 0, 0, false, f)
	if s || !f[0].In(r) || !f[1].In(r) {
		t.Fatalf("did not preserve faces: %v %v", r, s)
	}
	_, s = studioCrop(image.Rect(0, 0, 300, 100), 1, 0, 0, false, f)
	if !s {
		t.Fatal("impossible protection was not flagged")
	}
}
func TestStudioTrustedNeutralVersusGreen(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			m.SetNRGBA(x, y, color.NRGBA{190, 155, 118, 255})
		}
	}
	a, ok := studioAuto(m, [2]float64{.5, .5}, true)
	if !ok {
		t.Fatal("trusted point rejected")
	}
	c := color.NRGBAModel.Convert(studioTone(m, a).At(30, 30)).(color.NRGBA)
	if max(c.R, c.G, c.B)-min(c.R, c.G, c.B) > 6 {
		t.Fatalf("neutral not restored: %#v", c)
	}
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			m.SetNRGBA(x, y, color.NRGBA{40, 150, 48, 255})
		}
	}
	a, ok = studioAuto(m, [2]float64{}, false)
	if ok || math.Abs(a.Gain[1]-1) > 1e-9 {
		t.Fatalf("green falsely neutralized: %#v", a)
	}
}

func TestStudioICCMatchesIdentityOnRealSRGBProfile(t *testing.T) {
	p, e := os.ReadFile("studio-assets/test/lcms-srgb.icc")
	if e != nil {
		t.Fatal(e)
	}
	f, e := os.Open("studio-assets/test/lcms-srgb.png")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	src, _, e := image.Decode(f)
	if e != nil {
		t.Fatal(e)
	}
	dst, e := studioICC(src, p)
	if e != nil {
		t.Fatal(e)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			a := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			b := color.NRGBAModel.Convert(dst.At(x, y)).(color.NRGBA)
			if absStudio(int(a.R)-int(b.R))+absStudio(int(a.G)-int(b.G))+absStudio(int(a.B)-int(b.B)) > 4 {
				t.Fatalf("fixture %d,%d incorrect: %v vs %v", x, y, a, b)
			}
		}
	}
}
func TestStudioFlatEdgeFillAndReview(t *testing.T) {
	const total = 100
	im := image.NewNRGBA(image.Rect(0, 0, total, total))
	dst := image.NewNRGBA(image.Rect(0, 0, 115, total))
	for y := 0; y < total; y++ {
		for x := 0; x < total; x++ {
			im.SetNRGBA(x, y, color.NRGBA{218, 208, 199, 255})
		}
	}
	if !studioFillBG(dst, dst.Bounds(), im) {
		t.Fatal("flat edge not filled")
	}
	if c := dst.NRGBAAt(0, 40); c.R != 218 || c.A != 255 {
		t.Fatal(c)
	}
	for y := 30; y < 80; y++ {
		im.SetNRGBA(0, y, color.NRGBA{33, 29, 19, 255})
	}
	if studioFillBG(dst, dst.Bounds(), im) {
		t.Fatal("unsafe subject edge was extended")
	}
}
func TestStudioWorkloadKeepsOriginalTilesAt1600(t *testing.T) {
	s := studioNewDefaults()
	a := studioAsset{W: 88.9, H: 127}
	if e := studioPlace(s, &a); e != nil {
		t.Fatal(e)
	}
	s.Items = append(s.Items, a)
	for i := 1; i < 1600; i++ {
		b := a
		if e := studioPlace(s, &b); e != nil {
			t.Fatal(e)
		}
		s.Items = append(s.Items, b)
	}
	if s.Items[0].Rect != a.Rect || studioPageCount(s) < 100 {
		t.Fatal("placement overwritten")
	}
	for _, r := range s.Items {
		if !studioBound(s, r) {
			t.Fatal("placed outside sheet")
		}
	}
}

func TestStudioExportEmbedsSRGBAndDPI(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for _, kind := range []string{"png", "jpeg"} {
		b, e := studioBytes(im, kind, 300)
		if e != nil {
			t.Fatal(e)
		}
		if len(picMetadata(b, kind).icc) == 0 {
			t.Errorf("%s missing output profile", kind)
		}
		if kind == "png" {
			x, y, _ := readPNGPhysical(b)
			if x != 300 || y != 300 {
				t.Errorf("bad PNG DPI %d %d", x, y)
			}
		} else {
			x, y := readJPEGDensity(b)
			if x != 300 || y != 300 {
				t.Errorf("bad JPEG DPI %d %d", x, y)
			}
		}
	}
}
