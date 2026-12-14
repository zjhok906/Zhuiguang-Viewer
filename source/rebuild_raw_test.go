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
	"image"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
)

func TestPublicCameraRAWOriginalView(t *testing.T) {
	f := os.Getenv("ZHUIGUANG_TEST_RAW")
	if f == "" {
		t.Skip("separate CC0 camera fixture required")
	}
	host := "127.0.0.1:7770"
	h := routes(host, "abc", "", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "http://"+host+"/abc/api/image?p="+url.QueryEscape(f)+"&s=0&mode=raw-full", nil))
	if w.Code != 200 || w.Header().Get("X-Image-Source") != "raw-full" {
		t.Fatalf("RAW response: %d %q %s", w.Code, w.Header().Get("X-Image-Source"), w.Body.String()[:min(w.Body.Len(), 200)])
	}
	cfg, _, e := image.DecodeConfig(w.Body)
	if e != nil || cfg.Width < 6600 || cfg.Height < 4400 {
		t.Fatalf("expected Canon EOS R full image, got %+v %v", cfg, e)
	}
}
