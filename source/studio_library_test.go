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
	"os"
	"path/filepath"
	"testing"
)

func TestStudioNamedJobsAndTemplates(t *testing.T) {
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", t.TempDir())
	a := studioNewDefaults()
	a.Name = "客户 A"
	a.Items = []studioAsset{{ID: "a", Name: "guarded.jpg", Path: filepath.Join(t.TempDir(), "guarded.jpg"), W: 88.9, H: 127, Rect: studioRect{3, 3, 88.9, 127}, Page: 0, Mode: "manual", DX: .21}}
	if e := studioLibrarySave("job", "第一单", a); e != nil {
		t.Fatal(e)
	}
	old, e := studioJobRead("第一单")
	if e != nil || len(old.Items) != 1 || old.Items[0].DX != .21 {
		t.Fatalf("job didn't reopen: %+v %v", old, e)
	}
	if e = studioLibrarySave("template", "团队照", a); e != nil {
		t.Fatal(e)
	}
	p, e := studioLibraryPath("template", "团队照")
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	if contains := len(b) > 0 && string(b) == ""; contains {
		t.Fatal("unreachable")
	}
	if string(b) == "" || bytesContains(b, "guarded.jpg") {
		t.Fatal("template leaked asset")
	}
	t2, e := studioTemplateRead("团队照")
	if e != nil || len(t2.Items) != 1 {
		t.Fatalf("template not there %v", e)
	}
	if _, e = studioLibraryPath("job", "../escape"); e == nil {
		t.Fatal("unsafe name accepted")
	}
}
func bytesContains(a []byte, b string) bool {
	for i := 0; i+len(b) <= len(a); i++ {
		if string(a[i:i+len(b)]) == b {
			return true
		}
	}
	return false
}
