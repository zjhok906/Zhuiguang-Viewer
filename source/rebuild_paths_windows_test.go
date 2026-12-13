//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAbsoluteAppDirAcceptsActualWindowsShortAliases(t *testing.T) {
	root := t.TempDir()
	long := filepath.Join(root, "A very long name for the directory")
	if e := os.Mkdir(long, 0700); e != nil {
		t.Fatal(e)
	}
	ptr, e := syscall.UTF16PtrFromString(long)
	if e != nil {
		t.Fatal(e)
	}
	out := make([]uint16, 32768)
	n, e := syscall.GetShortPathName(ptr, &out[0], uint32(len(out)))
	if e != nil || n == 0 || n >= uint32(len(out)) {
		t.Skipf("short paths not available: %v", e)
	}
	short := syscall.UTF16ToString(out)
	longResolved, e := filepath.EvalSymlinks(long)
	if e != nil {
		t.Fatal(e)
	}
	if equalAppPaths(short, longResolved) {
		t.Skip("file system does not allocate Windows short aliases")
	}
	got, e := absoluteAppDir(short)
	if e != nil || !equalAppPaths(got, longResolved) {
		t.Fatalf("real folder through short alias should resolve to %q, got %q (%v)", longResolved, got, e)
	}
}
