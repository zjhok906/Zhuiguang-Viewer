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
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

type restoredAlbum struct {
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}
type restoredCollections struct {
	Favorites []string        `json:"favorites"`
	Albums    []restoredAlbum `json:"albums"`
}
type collectionAction struct {
	Op, Album, Path string
	Paths           []string
}

func rebuildCollections(w http.ResponseWriter, r *http.Request, origin string) {
	if r.Method != "GET" && r.Method != "HEAD" && (r.Method != "POST" || r.Header.Get("Origin") != origin) {
		http.Error(w, "只能在本机软件中操作", 403)
		return
	}
	dir, e := settingsFolder()
	if e != nil {
		http.Error(w, "无法打开收藏配置", 500)
		return
	}
	rebuildPrefsMu.Lock()
	defer rebuildPrefsMu.Unlock()
	file := filepath.Join(dir, "collections.json")
	data := restoredCollections{Favorites: []string{}, Albums: []restoredAlbum{}}
	if info, e := os.Stat(file); e == nil {
		if info.Size() > 8<<20 {
			http.Error(w, "收藏配置太大，未覆盖", 400)
			return
		}
		b, e := os.ReadFile(file)
		if e != nil || json.Unmarshal(b, &data) != nil {
			http.Error(w, "收藏配置不可读，原文件未改", 500)
			return
		}
	}
	if data.Favorites == nil {
		data.Favorites = []string{}
	}
	if data.Albums == nil {
		data.Albums = []restoredAlbum{}
	}
	if r.Method == "POST" {
		var op collectionAction
		if e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&op); e != nil {
			http.Error(w, "收藏请求无效", 400)
			return
		}
		if e = applyRestoredCollection(&data, op); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if e = writeRebuildPrefs(file, data); e != nil {
			http.Error(w, "收藏未保存", 500)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method != "HEAD" {
		_ = json.NewEncoder(w).Encode(data)
	}
}
func applyRestoredCollection(data *restoredCollections, op collectionAction) error {
	name := strings.TrimSpace(op.Album)
	idx := -1
	for i, a := range data.Albums {
		if a.Name == name {
			idx = i
			break
		}
	}
	remove := func(paths []string, p string) []string {
		for i, x := range paths {
			if equalAppPaths(x, p) {
				return append(paths[:i], paths[i+1:]...)
			}
		}
		return paths
	}
	switch op.Op {
	case "favorite-add":
		p, e := absoluteAppDir(op.Path)
		if e != nil {
			return e
		}
		for _, x := range data.Favorites {
			if equalAppPaths(x, p) {
				return nil
			}
		}
		data.Favorites = append(data.Favorites, p)
	case "favorite-remove":
		data.Favorites = remove(data.Favorites, op.Path)
	case "album-create":
		if name == "" || utf8.RuneCountInString(name) > 60 || strings.ContainsAny(name, "\r\n\x00") {
			return fmt.Errorf("相册名称无效")
		}
		if idx >= 0 {
			return fmt.Errorf("已存在同名相册")
		}
		data.Albums = append(data.Albums, restoredAlbum{Name: name, Paths: []string{}})
	case "album-delete":
		if idx < 0 {
			return fmt.Errorf("相册不存在")
		}
		data.Albums = append(data.Albums[:idx], data.Albums[idx+1:]...)
	case "album-add":
		if idx < 0 {
			return fmt.Errorf("相册不存在")
		}
		for _, p := range op.Paths {
			if !local(p) || !filepath.IsAbs(p) {
				return fmt.Errorf("只允许本地图片")
			}
			info, e := os.Lstat(p)
			if e != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("照片已移走或不可读取")
			}
			exists := false
			for _, x := range data.Albums[idx].Paths {
				if equalAppPaths(p, x) {
					exists = true
					break
				}
			}
			if !exists {
				data.Albums[idx].Paths = append(data.Albums[idx].Paths, p)
			}
		}
	case "album-remove":
		if idx < 0 {
			return fmt.Errorf("相册不存在")
		}
		data.Albums[idx].Paths = remove(data.Albums[idx].Paths, op.Path)
	default:
		return fmt.Errorf("不支持的收藏操作")
	}
	return nil
}
