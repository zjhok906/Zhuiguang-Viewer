package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

type rebuildAppearance struct {
	Theme       string `json:"theme"`
	FolderWidth int    `json:"folderWidth,omitempty"`
}

var rebuildPrefsMu sync.Mutex
var settingID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,45}$`)

func settingsFolder() (string, error) {
	if p := os.Getenv("ZHUIGUANG_REBUILD_CONFIG"); p != "" {
		if !filepath.IsAbs(p) {
			return "", errors.New("配置目录必须是绝对路径")
		}
		return p, nil
	}
	p, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(p, "Zhuiguang-Rebuild"), nil
}
func readRebuildPrefs(path string, dst any) error {
	f, e := os.Open(path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	defer f.Close()
	return json.NewDecoder(io.LimitReader(f, 32<<10)).Decode(dst)
}
func writeRebuildPrefs(path string, value any) error {
	d := filepath.Dir(path)
	if e := os.MkdirAll(d, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(d, "prefs-*")
	if e != nil {
		return e
	}
	temp := f.Name()
	defer os.Remove(temp)
	if e = json.NewEncoder(f).Encode(value); e != nil {
		_ = f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return os.Rename(temp, path)
}
func rebuildSetting(w http.ResponseWriter, r *http.Request, origin, kind string) {
	if r.Method != "GET" && r.Method != "HEAD" && (r.Method != "POST" || r.Header.Get("Origin") != origin) {
		http.Error(w, "只接受本机软件请求", 403)
		return
	}
	d, e := settingsFolder()
	if e != nil {
		http.Error(w, "无法打开复原版配置", 500)
		return
	}
	path := filepath.Join(d, kind+".json")
	rebuildPrefsMu.Lock()
	defer rebuildPrefsMu.Unlock()
	var out any
	switch kind {
	case "appearance":
		a := rebuildAppearance{Theme: "system"}
		if e = readRebuildPrefs(path, &a); e != nil {
			http.Error(w, "外观设置损坏，未覆盖旧文件", 500)
			return
		}
		if r.Method == "POST" {
			var change struct {
				Theme       *string `json:"theme"`
				FolderWidth *int    `json:"folderWidth"`
			}
			e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&change)
			if e != nil || change.Theme == nil && change.FolderWidth == nil {
				http.Error(w, "外观设定无效", 400)
				return
			}
			if change.Theme != nil {
				a.Theme = *change.Theme
				if a.Theme != "dark" && a.Theme != "light" && a.Theme != "system" {
					http.Error(w, "主题设定无效", 400)
					return
				}
			}
			if change.FolderWidth != nil {
				a.FolderWidth = *change.FolderWidth
				if a.FolderWidth < 96 || a.FolderWidth > 680 {
					http.Error(w, "文件夹栏宽度无效", 400)
					return
				}
			}
			if e = writeRebuildPrefs(path, a); e != nil {
				http.Error(w, "外观设定未保存", 500)
				return
			}
		}
		out = a
	case "shortcuts":
		a := map[string]string{}
		if r.Method == "POST" {
			e = json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&a)
			if e != nil || a == nil || len(a) > 100 {
				http.Error(w, "快捷键设定无效", 400)
				return
			}
			for k, v := range a {
				if !settingID.MatchString(k) || len(v) > 40 {
					http.Error(w, "快捷键名称或按键无效", 400)
					return
				}
			}
			if e = writeRebuildPrefs(path, a); e != nil {
				http.Error(w, "快捷键未保存", 500)
				return
			}
		} else if e = readRebuildPrefs(path, &a); e != nil {
			http.Error(w, "快捷键设定未读取", 500)
			return
		}
		out = a
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method != "HEAD" {
		_ = json.NewEncoder(w).Encode(out)
	}
}
