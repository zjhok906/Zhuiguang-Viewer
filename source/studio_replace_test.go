package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioReplaceKeepsSlotButRecalculatesPhoto(t *testing.T) {
	p := filepath.Join(t.TempDir(), "vertical-new.png")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	im := image.NewNRGBA(image.Rect(0, 0, 27, 40))
	im.SetNRGBA(10, 10, color.NRGBA{50, 85, 120, 255})
	if e = png.Encode(f, im); e != nil {
		t.Fatal(e)
	}
	f.Close()
	s := studioNew()
	old := studioAsset{ID: "target", Name: "old.jpg", Path: "never touch this.jpg", Page: 2, W: 100, H: 40, Rect: studioRect{7, 110, 100, 40}, DX: .2, DY: .1, Zoom: 2, Mode: "manual", Hand: true, Adjust: studioAdjust{Y: 6, Angle: 90}}
	s.state.Items = []studioAsset{old, {ID: "another", Name: "not changed"}}
	newState, e := s.edit(t.Context(), studioCommand{Op: "replace", ID: old.ID, Paths: []string{p}})
	if e != nil {
		t.Fatal(e)
	}
	a := newState.Items[0]
	if a.ID != old.ID || a.Page != old.Page || a.Rect != old.Rect || a.W != old.W || a.H != old.H || len(newState.Items) != 2 {
		t.Fatalf("placement changed: %+v", a)
	}
	if a.Name != "vertical-new.png" || a.Path != p || a.DX != 0 || a.DY != 0 || a.Zoom != 0 || a.Mode != "fill" || a.Hand || a.Adjust.Y != 0 || a.Adjust.Angle != 0 || s.state.Items[0].Path != old.Path {
		t.Fatalf("old edits leaked or old item changed: %+v", a)
	}
	s.state.Items[0].Locked = true
	if _, e := s.edit(t.Context(), studioCommand{Op: "replace", ID: old.ID, Paths: []string{p}}); e == nil {
		t.Fatal("locked cell accepted replacement")
	}
	if !studioMCPAllowed(studioCommand{Op: "replace"}) || !studioNeedsApproval("replace") {
		t.Fatal("replacement missing safe MCP control")
	}
}
