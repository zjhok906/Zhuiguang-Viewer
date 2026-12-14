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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func localVolume(p string) bool {
	v := filepath.VolumeName(p)
	if len(v) != 2 || v[1] != ':' || strings.Contains(p[2:], ":") {
		return false
	}
	ptr, _ := syscall.UTF16PtrFromString(v + `\`)
	x, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(ptr)))
	return x == 2 || x == 3 || x == 5 || x == 6
}
func volumes() []ent {
	m, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	v := []ent{}
	for i := 0; i < 26; i++ {
		if m&(1<<i) == 0 {
			continue
		}
		x := fmt.Sprintf("%c:\\", 'A'+i)
		if localVolume(x) {
			v = append(v, ent{Name: "磁盘 (" + x[:2] + ")", Path: x, Kind: "folder"})
		}
	}
	return v
}
func launch(url string) (*exec.Cmd, string, error) {
	for _, p := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if !filepath.IsAbs(p) {
			continue
		}
		b := filepath.Join(p, "Microsoft", "Edge", "Application", "msedge.exe")
		if s, e := os.Stat(b); e == nil && s.Mode().IsRegular() {
			dir, e := os.MkdirTemp("", "qinglan-edge-")
			if e != nil {
				return nil, "", e
			}
			c := exec.Command(b, "--app="+url, "--user-data-dir="+dir, "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions")
			if e = c.Start(); e == nil {
				return c, dir, nil
			}
			_ = os.RemoveAll(dir)
		}
	}
	return nil, "", errors.New("Edge not found")
}
func cliName(s string) bool { return strings.EqualFold(filepath.Base(s), "photocraft-cli.exe") }
func silent(c *exec.Cmd)    { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func problem(s string) {
	msg, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("轻览")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 16)
}
