// The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.
//
// In addition, Exhibit B specifies the attribution information for the Original Developer.
//
// Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.
//
// The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
// The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.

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
