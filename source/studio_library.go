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
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type studioTemplateItem struct {
	Rect studioRect
	Page int
	Mode string
}
type studioTemplate struct {
	PaperW, PaperH, Margin, Gap float64
	DPI                         int
	Items                       []studioTemplateItem
}
type studioLibraryIndex struct{ Jobs, Templates []string }

func studioLibraryPath(kind, name string) (string, error) {
	if kind != "job" && kind != "template" || !validStudioName(strings.TrimSpace(name)) || strings.TrimSpace(name) == "" {
		return "", errors.New("请填写有效名称，不可包含路径")
	}
	dir, e := settingsFolder()
	if e != nil {
		return "", e
	}
	return filepath.Join(dir, "studio-"+kind+"s", strings.TrimSpace(name)+".json"), nil
}
func studioLibrarySave(kind, name string, s studioSnapshot) error {
	p, e := studioLibraryPath(kind, name)
	if e != nil {
		return e
	}
	s.Assistant = false
	if kind == "job" {
		s.Name = strings.TrimSpace(name)
		return writeRebuildPrefs(p, s)
	}
	t := studioTemplate{PaperW: s.PaperW, PaperH: s.PaperH, Margin: s.Margin, Gap: s.Gap, DPI: s.DPI, Items: []studioTemplateItem{}}
	for _, a := range s.Items {
		mode := a.Mode
		if mode == "manual" {
			mode = "fill"
		}
		t.Items = append(t.Items, studioTemplateItem{Rect: a.Rect, Page: a.Page, Mode: mode})
	}
	return writeRebuildPrefs(p, t)
}
func studioLibraryRead(kind, name string, dst any) error {
	p, e := studioLibraryPath(kind, name)
	if e != nil {
		return e
	}
	f, e := os.Open(p)
	if e != nil {
		return e
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 8<<20)).Decode(dst)
}
func studioJobRead(name string) (studioSnapshot, error) {
	var s studioSnapshot
	e := studioLibraryRead("job", name, &s)
	if e == nil {
		e = studioPaperCheck(s)
	}
	if len(s.Items) > 2000 {
		return s, errors.New("作业出片项过多")
	}
	return s, e
}
func studioTemplateRead(name string) (studioTemplate, error) {
	var s studioTemplate
	e := studioLibraryRead("template", name, &s)
	if len(s.Items) > 2000 {
		return s, errors.New("模板项目过多")
	}
	return s, e
}
func studioLibraryList() studioLibraryIndex {
	index := studioLibraryIndex{Jobs: []string{}, Templates: []string{}}
	dir, e := settingsFolder()
	if e != nil {
		return index
	}
	for kind, res := range map[string]*[]string{"job": &index.Jobs, "template": &index.Templates} {
		ds, _ := os.ReadDir(filepath.Join(dir, "studio-"+kind+"s"))
		for _, d := range ds {
			if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".json") {
				continue
			}
			*res = append(*res, strings.TrimSuffix(d.Name(), ".json"))
		}
		sort.Strings(*res)
	}
	return index
}
func studioUseTemplate(s studioSnapshot, t studioTemplate) (studioSnapshot, error) {
	for _, a := range s.Items {
		if a.Locked {
			return s, errors.New("套模板会重新安排位置；请先处理锁定格")
		}
	}
	s.PaperW, s.PaperH, s.Margin, s.Gap, s.DPI = t.PaperW, t.PaperH, t.Margin, t.Gap, t.DPI
	if e := studioPaperCheck(s); e != nil {
		return s, e
	}
	queue := s.Items
	s.Items = []studioAsset{}
	for i, a := range queue {
		if i < len(t.Items) {
			v := t.Items[i]
			a.Rect, a.Page, a.W, a.H, a.Mode = v.Rect, v.Page, v.Rect.W, v.Rect.H, v.Mode
			a.DX, a.DY, a.Zoom = 0, 0, 1
			if !studioBound(s, a) {
				return s, errors.New("模板有越界的格子，请先修订模板")
			}
			for _, b := range s.Items {
				if a.Page == b.Page && studioClash(a.Rect, b.Rect, s.Gap) {
					return s, errors.New("模板中有重叠位置")
				}
			}
		} else if e := studioPlace(s, &a); e != nil {
			return s, e
		}
		s.Items = append(s.Items, a)
	}
	return s, nil
}
