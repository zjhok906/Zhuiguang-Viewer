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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func localVolume(p string) bool { return filepath.IsAbs(p) }
func volumes() []ent            { return []ent{{Name: "本机文件", Path: "/", Kind: "folder"}} }
func launch(url string) (*exec.Cmd, string, error) {
	p, e := os.MkdirTemp("", "qinglan-chrome-")
	if e != nil {
		return nil, "", e
	}
	c := exec.Command("chromium", "--app="+url, "--user-data-dir="+p)
	e = c.Start()
	if e != nil {
		_ = os.RemoveAll(p)
	}
	return c, p, e
}
func cliName(s string) bool { return filepath.Base(s) == "photocraft-cli" }
func silent(c *exec.Cmd)    {}
func problem(s string)      { fmt.Fprintln(os.Stderr, s) }
