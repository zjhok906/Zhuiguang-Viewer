package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"strings"
)

type associationGroup struct {
	Title string   `json:"title"`
	Types []string `json:"types"`
}
type rebuildAssociationState struct {
	Supported  bool               `json:"supported"`
	Path       string             `json:"path"`
	Registered []string           `json:"registered"`
	Moved      bool               `json:"moved"`
	Groups     []associationGroup `json:"groups"`
	Common     []string           `json:"common"`
}

var associationGroups = []associationGroup{
	{"常用图片", strings.Fields(".jpg .jpeg .png .gif .bmp .webp .tif .tiff .ico .avif")},
	{"后期与设计", strings.Fields(".psd .psb .psdt .heic .heif .tga .svg .xcf .ora .kra")},
	{"相机 RAW", strings.Fields(".raw .cr2 .cr3 .nef .arw .dng .raf .rw2 .orf .pef .srw")},
}

func associationState(available bool, path string, registered []string, moved bool) rebuildAssociationState {
	if registered == nil {
		registered = []string{}
	}
	return rebuildAssociationState{available, path, registered, moved, associationGroups, []string{".jpg", ".jpeg", ".png", ".gif", ".bmp", ".webp", ".tif", ".tiff", ".psd"}}
}

type associationBackend interface {
	state() (rebuildAssociationState, error)
	set([]string) error
	settings() error
}

func serveRebuildAssociation(w http.ResponseWriter, r *http.Request, origin string, backend associationBackend) {
	if r.Method != "GET" && r.Method != "HEAD" && (r.Method != "POST" || r.Header.Get("Origin") != origin) {
		http.Error(w, "只能由当前窗口登记", 403)
		return
	}
	if r.Method == "POST" {
		var p struct {
			Action string
			Types  []string
		}
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&p); e != nil {
			http.Error(w, "文件类型请求无效", 400)
			return
		}
		var e error
		switch p.Action {
		case "apply":
			allowed := map[string]bool{}
			for _, g := range associationGroups {
				for _, s := range g.Types {
					allowed[s] = true
				}
			}
			checked := map[string]bool{}
			items := []string{}
			if p.Types == nil {
				http.Error(w, "缺少已确认的文件类型", 400)
				return
			}
			for _, s := range p.Types {
				if !allowed[s] {
					http.Error(w, "不支持的关联格式", 400)
					return
				}
				if !checked[s] {
					checked[s] = true
					items = append(items, s)
				}
			}
			e = backend.set(items)
		case "settings":
			e = backend.settings()
		default:
			http.Error(w, "未知的文件关联动作", 400)
			return
		}
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
	}
	state, e := backend.state()
	if e != nil {
		http.Error(w, e.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method != "HEAD" {
		_ = json.NewEncoder(w).Encode(state)
	}
}
func rebuildNavigation(home string) []ent {
	if home == "" {
		return []ent{}
	}
	parent := home
	if p, e := userHomeForNavigation(); e == nil {
		parent = p
	}
	places := []ent{}
	for _, d := range []struct{ name, leaf string }{{"桌面", "Desktop"}, {"下载", "Downloads"}, {"文档", "Documents"}, {"图片", "Pictures"}} {
		if p, ok := existingLocalFolder(parent, d.leaf); ok {
			places = append(places, ent{Name: d.name, Path: p, Kind: "folder"})
		}
	}
	if runtime.GOOS == "windows" {
		places = append(places, ent{Name: "网络", Kind: "network"})
	}
	return places
}
