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
	"os"
	"path/filepath"
)

type platformRebuildAssoc struct{}

func (platformRebuildAssoc) state() (rebuildAssociationState, error) {
	return associationState(false, "", nil, false), nil
}
func (platformRebuildAssoc) set([]string) error {
	return errors.New("只有 Windows 支持文件关联")
}
func (platformRebuildAssoc) settings() error { return errors.New("只有 Windows 支持文件关联") }
func openRebuildNetwork() error              { return errors.New("只有 Windows 支持网络位置") }
func userHomeForNavigation() (string, error) { return os.UserHomeDir() }
func existingLocalFolder(p, n string) (string, bool) {
	q := filepath.Join(p, n)
	s, e := os.Stat(q)
	return q, e == nil && s.IsDir()
}
