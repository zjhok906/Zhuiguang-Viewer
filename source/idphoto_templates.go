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
	"net/http"
	"path/filepath"
	"strings"
	"sync"
)

type idTemplate struct {
	Name, Unit                                     string
	W, H, HeadMin, HeadMax, TopMin, TopMax, Center float64
	DPI                                            int
}

var idTemplateMu sync.Mutex

func idValidateTemplate(t idTemplate) error {
	if !validStudioName(t.Name) || strings.TrimSpace(t.Name) == "" {
		return errors.New("请输入有效模板名，不能使用路径或特殊符号")
	}
	if t.DPI < 150 || t.DPI > 600 {
		return errors.New("DPI 须在 150–600 之间")
	}
	if t.Unit != "mm" && t.Unit != "px" {
		return errors.New("请选择毫米或像素")
	}
	if t.Unit == "mm" && !(t.W >= 10 && t.W <= 100 && t.H >= 10 && t.H <= 150) {
		return errors.New("毫米尺寸须在 10–100 × 10–150 之间")
	}
	if t.Unit == "px" && (!(t.W >= 120 && t.W <= 2300 && t.H >= 120 && t.H <= 3500) || float64(int(t.W)) != t.W || float64(int(t.H)) != t.H) {
		return errors.New("像素尺寸须为整数，范围 120–2300 × 120–3500")
	}
	if t.HeadMin == 0 && t.HeadMax == 0 && t.TopMin == 0 && t.TopMax == 0 {
		if t.Center >= 25 && t.Center <= 75 {
			return nil
		}
		return errors.New("人物横向中心须在 25%–75%")
	}
	if !(t.HeadMin > 0 && t.HeadMin <= t.HeadMax && t.TopMin >= 0 && t.TopMin <= t.TopMax && t.HeadMax+t.TopMax < t.H && t.Center >= 25 && t.Center <= 75) {
		return errors.New("头高和头顶留白须按所选单位填写，最大值相加必须小于成品高度，横向中心 25%–75%")
	}
	return nil
}

func idTemplateAPI(w http.ResponseWriter, r *http.Request, origin string) {
	if r.Method != "GET" && ((r.Method != "POST" && r.Method != "DELETE") || r.Header.Get("Origin") != origin) {
		http.Error(w, "只允许本机窗口", 403)
		return
	}
	idTemplateMu.Lock()
	defer idTemplateMu.Unlock()
	dir, e := settingsFolder()
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	file := filepath.Join(dir, "id-photo-templates.json")
	items := []idTemplate{}
	if e := readRebuildPrefs(file, &items); e != nil {
		http.Error(w, "不能读取已保存的证件照模板", 500)
		return
	}
	if r.Method == "POST" {
		var t idTemplate
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		d.DisallowUnknownFields()
		if e = d.Decode(&t); e != nil {
			http.Error(w, "无效模板数据", 422)
			return
		}
		t.Name = strings.TrimSpace(t.Name)
		if e := idValidateTemplate(t); e != nil {
			http.Error(w, e.Error(), 422)
			return
		}
		i := 0
		for i < len(items) && !strings.EqualFold(items[i].Name, t.Name) {
			i++
		}
		if i < len(items) {
			items[i] = t
		} else if len(items) < 32 {
			items = append(items, t)
		} else {
			http.Error(w, "最多保存 32 个模板，请先删掉不再使用的模板", 422)
			return
		}
		if e = writeRebuildPrefs(file, items); e != nil {
			http.Error(w, "无法保存证件照模板", 500)
			return
		}
	}
	if r.Method == "DELETE" {
		for i, t := range items {
			if t.Name == r.URL.Query().Get("name") {
				items = append(items[:i], items[i+1:]...)
				break
			}
		}
		if e = writeRebuildPrefs(file, items); e != nil {
			http.Error(w, "无法移除证件照模板", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}
