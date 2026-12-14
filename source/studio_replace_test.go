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
