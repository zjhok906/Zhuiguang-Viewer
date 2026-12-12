package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var rebuildMoveFileW = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileW")

func renameRebuildNoReplace(source, dst string) error {
	if source == dst {
		return nil
	}
	s, e := syscall.UTF16PtrFromString(source)
	if e != nil {
		return e
	}
	d, e := syscall.UTF16PtrFromString(dst)
	if e != nil {
		return e
	}
	ok, _, _ := rebuildMoveFileW.Call(uintptr(unsafe.Pointer(s)), uintptr(unsafe.Pointer(d)))
	if ok == 0 {
		return errors.New("目标已存在或不可写，原件未更改")
	}
	return nil
}
