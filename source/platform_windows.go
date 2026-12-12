package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func localVolume(p string) bool {
	v := filepath.VolumeName(p)
	if len(v) != 2 || v[1] != ':' || strings.Contains(p[2:], ":") {
		return false
	}
	ptr, _ := syscall.UTF16PtrFromString(v + `\`)
	x, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(ptr)))
	return x == 2 || x == 3 || x == 5 || x == 6
}
func volumes() []ent {
	m, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	v := []ent{}
	for i := 0; i < 26; i++ {
		if m&(1<<i) == 0 {
			continue
		}
		x := fmt.Sprintf("%c:\\", 'A'+i)
		if localVolume(x) {
			v = append(v, ent{Name: "磁盘 (" + x[:2] + ")", Path: x, Kind: "folder"})
		}
	}
	return v
}
func launch(url string) (*exec.Cmd, string, error) {
	for _, p := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if !filepath.IsAbs(p) {
			continue
		}
		b := filepath.Join(p, "Microsoft", "Edge", "Application", "msedge.exe")
		if s, e := os.Stat(b); e == nil && s.Mode().IsRegular() {
			dir, e := os.MkdirTemp("", "qinglan-edge-")
			if e != nil {
				return nil, "", e
			}
			c := exec.Command(b, "--app="+url, "--user-data-dir="+dir, "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--disable-component-update", "--disable-sync", "--disable-extensions")
			if e = c.Start(); e == nil {
				return c, dir, nil
			}
			_ = os.RemoveAll(dir)
		}
	}
	return nil, "", errors.New("Edge not found")
}
func cliName(s string) bool { return strings.EqualFold(filepath.Base(s), "photocraft-cli.exe") }
func silent(c *exec.Cmd)    { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func problem(s string) {
	msg, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("轻览")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 16)
}
