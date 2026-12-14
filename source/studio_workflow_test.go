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
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestMixedSizePackageAtomicAndUndoReady(t *testing.T) {
	s := studioNewDefaults()
	s.Items = []studioAsset{{ID: "a", Path: "a.jpg", Name: "a.jpg", W: 101.6, H: 152.4, Rect: studioRect{3, 3, 101.6, 152.4}, Adjust: studioNeutral()}}
	srv := &studioServer{state: s}
	ctx := context.Background()
	c := studioCommand{Op: "size-package", ID: "a", Sizes: []studioSizeCount{{101.6, 152.4, 2}, {127, 177.8, 1}}}
	got, e := srv.edit(ctx, c)
	if e != nil || len(got.Items) != 3 || got.Items[0].ID != "a" || got.Items[2].W != 127 || studioPageCount(got) < 2 {
		t.Fatalf("mixed package %+v %v", got, e)
	}
	c.Sizes[1].W = 500
	if _, e = srv.edit(ctx, c); e == nil || len(srv.state.Items) != 1 {
		t.Fatal("invalid size changed original job")
	}
	srv.state.Items[0].Locked = true
	if _, e = srv.edit(ctx, c); e == nil {
		t.Fatal("locked cell was changed")
	}
}

func TestRelinkMatchesAndDoesNotReplaceLiveOrAmbiguous(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "new")
	if e := os.MkdirAll(folder, 0700); e != nil {
		t.Fatal(e)
	}
	src := filepath.Join(root, "old.jpg")
	if e := os.WriteFile(src, []byte("old-content"), 0600); e != nil {
		t.Fatal(e)
	}
	st, _ := os.Stat(src)
	a := studioAsset{ID: "a", Path: src, Name: "old.jpg", Stamp: st.ModTime().UnixNano(), Size: st.Size(), Locked: true}
	b := a
	b.ID = "b"
	b.Path = filepath.Join(root, "elsewhere", "old.jpg")
	p := filepath.Join(folder, "old.jpg")
	copyMatching := func(dst string) {
		if e := os.WriteFile(dst, []byte("old-content"), 0600); e != nil {
			t.Fatal(e)
		}
		if e := os.Chtimes(dst, st.ModTime(), st.ModTime()); e != nil {
			t.Fatal(e)
		}
	}
	copyMatching(p)
	s := studioNewDefaults()
	s.Items = []studioAsset{a, b}
	got, e := studioRelink(context.Background(), s, folder)
	if e != nil || got.Items[0].Path != src || got.Items[1].Path != p || !got.Items[1].Locked {
		t.Fatalf("relink %+v %v", got, e)
	}
	d := filepath.Join(folder, "duplicate")
	if e := os.Mkdir(d, 0700); e != nil {
		t.Fatal(e)
	}
	copyMatching(filepath.Join(d, "old.jpg"))
	if _, e = studioRelink(context.Background(), s, folder); e == nil {
		t.Fatal("ambiguous match accepted")
	}
}

func TestExactProofMatchesOutputRaster(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := filepath.Join(dir, "photo.png")
	if e := os.WriteFile(p, mustProofPNG(t), 0600); e != nil {
		t.Fatal(e)
	}
	a, e := studioIncoming(ctx, p, false)
	if e != nil {
		t.Fatal(e)
	}
	a.ID = "proof"
	a.W = 25
	a.H = 30
	a.Rect = studioRect{86, 111, 25, 30}
	s := studioNewDefaults()
	s.DPI = 300
	s.Items = []studioAsset{a}
	full, _, e := studioRender(ctx, s, 0, s.DPI)
	if e != nil {
		t.Fatal(e)
	}
	crop, _, e := studioProof(ctx, s, 0, .5, .43)
	if e != nil || crop.Bounds().Dx() != min(1000, full.Bounds().Dx()) {
		t.Fatalf("proof %v %v", crop, e)
	}
	matchesPhoto := 0
	for y := crop.Bounds().Min.Y; y < crop.Bounds().Max.Y; y += 7 {
		for x := crop.Bounds().Min.X; x < crop.Bounds().Max.X; x += 11 {
			if full.NRGBAAt(x, y) != (color.NRGBA{255, 255, 255, 255}) {
				matchesPhoto++
			}
			if crop.NRGBAAt(x, y) != full.NRGBAAt(x, y) {
				t.Fatal("proof altered output pixels")
			}
		}
	}
	if matchesPhoto == 0 || crop.Bounds().Min.X == 0 || crop.Bounds().Min.Y == 0 {
		t.Fatal("test did not exercise image pixels at non-zero region")
	}
}

func mustProofPNG(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 60, 60))
	for i := 0; i < len(im.Pix); i += 4 {
		im.Pix[i] = uint8(70 + (i/4)%170)
		im.Pix[i+1] = uint8((i / 19) % 255)
		im.Pix[i+3] = 255
	}
	b, e := studioBytes(im, "png", 300)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestGuideSnapUsesMarginAndRespectsBounds(t *testing.T) {
	s := studioNewDefaults()
	if x := studioSnapCoordinate(18, 30, s.Margin, s.PaperW); x != 23 {
		t.Fatalf("got %g", x)
	}
	if x := studioSnapCoordinate(210, 30, s.Margin, s.PaperW); x != 177 {
		t.Fatalf("bounds %g", x)
	}
}

func TestStudioRelinkRejectsLinkedAncestor(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	nested := filepath.Join(real, "nested")
	if e := os.MkdirAll(nested, 0700); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(root, "alias")
	if e := os.Symlink(real, link); e != nil {
		t.Skipf("symlink unavailable: %v", e)
	}
	if appPathHasNoLinks(filepath.Join(link, "nested")) {
		t.Fatal("linked ancestor accepted")
	}
	if !appPathHasNoLinks(nested) {
		t.Fatal("ordinary path rejected")
	}
}
