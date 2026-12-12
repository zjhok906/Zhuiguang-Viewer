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
