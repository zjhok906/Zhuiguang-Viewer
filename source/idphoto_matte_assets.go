package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type idMatteFile struct {
	n          int64
	sum, media string
}

var idMatteFiles = map[string]idMatteFile{
	"ort.wasm.min.js":             {48327, "65e09376df69107e881b5c34d2d37aed333a366b6d941073ec518168e269b87d", "text/javascript; charset=utf-8"},
	"ort-wasm-simd-threaded.mjs":  {20856, "30dd851d9c00622940500f71ddd2ff8820c5cb65270816080175b958705385a8", "text/javascript; charset=utf-8"},
	"ort-wasm-simd-threaded.wasm": {11210254, "71aef04959c5c1b6de461b6538e2058e306610034a85aad2742d0c7fd4533fe4", "application/wasm"},
	"modnet-portrait.onnx":        {25888640, "07c308cf0fc7e6e8b2065a12ed7fc07e1de8febb7dc7839d7b7f15dd66584df9", "application/octet-stream"},
}
var idMatteCached = struct {
	sync.Mutex
	files map[string][]byte
}{files: map[string][]byte{}}

func idMatteFolder() string {
	p, e := os.Executable()
	if e != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(p), "codecs", "matting")
}
func serveIDMatteAsset(w http.ResponseWriter, r *http.Request, q string) bool {
	const base = "api/id-photo/engine/"
	if !strings.HasPrefix(q, base) {
		return false
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.Error(w, "仅支持读取", 405)
		return true
	}
	name := strings.TrimPrefix(q, base)
	folder := idMatteFolder()
	if name == "available" {
		state := folder != ""
		for name, spec := range idMatteFiles {
			f, e := os.Lstat(filepath.Join(folder, name))
			if e != nil || !f.Mode().IsRegular() || f.Size() != spec.n {
				state = false
				break
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]bool{"available": state})
		return true
	}
	f, ok := idMatteFiles[name]
	if !ok || folder == "" {
		http.NotFound(w, r)
		return true
	}
	idMatteCached.Lock()
	body := idMatteCached.files[name]
	if body == nil {
		src, e := os.Open(filepath.Join(folder, name))
		if e == nil {
			b, e := io.ReadAll(io.LimitReader(src, f.n+1))
			_ = src.Close()
			hash := sha256.Sum256(b)
			if e == nil && int64(len(b)) == f.n && hex.EncodeToString(hash[:]) == f.sum {
				body = b
				idMatteCached.files[name] = b
			}
		}
	}
	idMatteCached.Unlock()
	if body == nil {
		http.Error(w, "未找到完整、经过校验的本机人物抠图组件", 503)
		return true
	}
	w.Header().Set("Content-Type", f.media)
	w.Header().Set("Cache-Control", "private, max-age=600, immutable")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
	return true
}
