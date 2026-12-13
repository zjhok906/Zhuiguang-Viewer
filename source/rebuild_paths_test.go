package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAbsoluteAppDirAllowsRealDirectoryButRejectsLinkedAncestor(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	nested := filepath.Join(real, "nested")
	if e := os.MkdirAll(nested, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := absoluteAppDir(nested); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(root, "alias")
	if e := os.Symlink(real, link); e != nil {
		t.Skipf("symlink unavailable: %v", e)
	}
	if _, e := absoluteAppDir(filepath.Join(link, "nested")); e == nil {
		t.Fatal("linked ancestor accepted")
	}
}
