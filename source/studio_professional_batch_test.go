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
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStudioProBatchSkipsHandTunedAndLocked(t *testing.T) {
	native, photo := os.Getenv("ZG_TEST_PHOTOCRAFT"), os.Getenv("ZG_TEST_PORTRAIT")
	if native == "" || photo == "" {
		t.Skip("set official native engine and portrait")
	}
	old, was := cli, bundled
	cli, bundled = native, false
	defer func() { cli, bundled = old, was }()
	t.Setenv("ZHUIGUANG_REBUILD_CONFIG", filepath.Join(t.TempDir(), "cfg"))
	st, e := os.Stat(photo)
	if e != nil {
		t.Fatal(e)
	}
	s := studioNew()
	for _, id := range []string{"locked", "corrected", "fresh"} {
		s.state.Items = append(s.state.Items, studioAsset{ID: id, Path: photo, Name: "portrait", Locked: id == "locked", Hand: id == "corrected", Size: st.Size(), Stamp: st.ModTime().UnixNano(), Adjust: studioNeutral()})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	got, e := s.edit(ctx, studioCommand{Op: "pro-batch"})
	if e != nil {
		t.Fatal(e)
	}
	if got.Items[0].Adjust.PhotoCraft || got.Items[1].Adjust.PhotoCraft || !got.Items[2].Adjust.PhotoCraft {
		t.Fatalf("incorrect batch selection: %+v", got.Items)
	}
	if got.Auto || s.state.Items[2].Adjust.PhotoCraft {
		t.Fatal("batch must not alter default or mutate before commit")
	}
}
