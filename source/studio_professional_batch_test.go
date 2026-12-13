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
