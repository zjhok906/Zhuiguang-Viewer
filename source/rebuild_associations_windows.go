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
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

type platformRebuildAssoc struct{}

var rebuildAssocMu sync.Mutex

const associationBase = `Software\Zhuiguang-Rebuild\Capabilities`
const associationName = "追光看图（复原版）"
const associationProg = `Software\Classes\Zhuiguang.Rebuild.Image`

var shellExecuteRebuild = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
var notifyAssociationsRebuild = syscall.NewLazyDLL("shell32.dll").NewProc("SHChangeNotify")

func (platformRebuildAssoc) state() (rebuildAssociationState, error) {
	exe, e := os.Executable()
	if e != nil {
		return associationState(false, "", nil, false), e
	}
	r := registry.CURRENT_USER
	a, err := registry.OpenKey(r, associationBase+`\FileAssociations`, registry.QUERY_VALUE)
	var registered []string
	if err == nil {
		registered, _ = a.ReadValueNames(-1)
		a.Close()
	} else if !errors.Is(err, registry.ErrNotExist) {
		return associationState(false, exe, nil, false), err
	}
	moved := false
	if k, e := registry.OpenKey(r, associationProg+`\shell\open\command`, registry.QUERY_VALUE); e == nil {
		text, _, _ := k.GetStringValue("")
		k.Close()
		moved = len(registered) > 0 && !strings.HasPrefix(strings.ToLower(text), strings.ToLower("\""+exe+"\" "))
	}
	return associationState(true, exe, registered, moved), nil
}
func (platformRebuildAssoc) set(types []string) error {
	rebuildAssocMu.Lock()
	defer rebuildAssocMu.Unlock()
	exe, e := os.Executable()
	if e != nil || !filepath.IsAbs(exe) || strings.ContainsRune(exe, '"') {
		return errors.New("不能取得复原版程序的位置")
	}
	root := registry.CURRENT_USER
	open := func(path string) (registry.Key, error) {
		k, _, e := registry.CreateKey(root, path, registry.SET_VALUE|registry.QUERY_VALUE)
		return k, e
	}
	set := func(path, name, value string) error {
		k, e := open(path)
		if e != nil {
			return e
		}
		defer k.Close()
		return k.SetStringValue(name, value)
	}
	if len(types) > 0 {
		if e = set(associationProg, "", associationName); e != nil {
			return e
		}
		if e = set(associationProg+`\shell\open\command`, "", "\""+exe+"\" \"%1\""); e != nil {
			return e
		}
		if e = set(associationBase, "ApplicationName", associationName); e != nil {
			return e
		}
		if e = set(associationBase, "ApplicationDescription", "本机图片浏览和选片"); e != nil {
			return e
		}
	}
	a, e := open(associationBase + `\FileAssociations`)
	if e != nil {
		return e
	}
	defer a.Close()
	prev, e := a.ReadValueNames(-1)
	if e != nil {
		return e
	}
	want := map[string]bool{}
	for _, ext := range types {
		want[ext] = true
		if e = a.SetStringValue(ext, "Zhuiguang.Rebuild.Image"); e != nil {
			return e
		}
	}
	for _, x := range prev {
		if !want[x] {
			if e = a.DeleteValue(x); e != nil && !errors.Is(e, registry.ErrNotExist) {
				return e
			}
		}
	}
	k, e := open(`Software\RegisteredApplications`)
	if e != nil {
		return e
	}
	defer k.Close()
	if len(types) == 0 {
		e = k.DeleteValue(associationName)
		if errors.Is(e, registry.ErrNotExist) {
			e = nil
		}
	} else {
		e = k.SetStringValue(associationName, associationBase)
	}
	if e != nil {
		return e
	}
	notifyAssociationsRebuild.Call(0x08000000, 0, 0, 0)
	return nil
}
func (platformRebuildAssoc) settings() error {
	action, _ := syscall.UTF16PtrFromString("open")
	ur, _ := syscall.UTF16PtrFromString("ms-settings:defaultapps")
	ret, _, _ := shellExecuteRebuild.Call(0, uintptr(unsafe.Pointer(action)), uintptr(unsafe.Pointer(ur)), 0, 0, 1)
	if ret <= 32 {
		return errors.New("无法打开 Windows 默认应用设置")
	}
	return nil
}
func openRebuildNetwork() error {
	c := exec.Command(filepath.Join(os.Getenv("WINDIR"), "explorer.exe"), "shell:NetworkPlacesFolder")
	if e := c.Start(); e != nil {
		return e
	}
	go c.Wait()
	return nil
}
func userHomeForNavigation() (string, error) { return os.UserHomeDir() }
func existingLocalFolder(p, n string) (string, bool) {
	root := registry.CURRENT_USER
	if k, e := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Folders`, registry.QUERY_VALUE); e == nil {
		key := n
		switch n {
		case "Downloads":
			key = "{374DE290-123F-4565-9164-39C4925E467B}"
		case "Documents":
			key = "Personal"
		case "Pictures":
			key = "My Pictures"
		}
		val, _, _ := k.GetStringValue(key)
		k.Close()
		if val != "" && local(val) {
			if fi, e := os.Stat(val); e == nil && fi.IsDir() {
				return val, true
			}
		}
	}
	path := filepath.Join(p, n)
	s, e := os.Stat(path)
	return path, e == nil && s.IsDir()
}
