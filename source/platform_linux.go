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
