package main

import (
	"errors"
	"os"
	"path/filepath"
)

type platformRebuildAssoc struct{}

func (platformRebuildAssoc) state() (rebuildAssociationState, error) {
	return associationState(false, "", nil, false), nil
}
func (platformRebuildAssoc) set([]string) error {
	return errors.New("只有 Windows 支持文件关联")
}
func (platformRebuildAssoc) settings() error { return errors.New("只有 Windows 支持文件关联") }
func openRebuildNetwork() error              { return errors.New("只有 Windows 支持网络位置") }
func userHomeForNavigation() (string, error) { return os.UserHomeDir() }
func existingLocalFolder(p, n string) (string, bool) {
	q := filepath.Join(p, n)
	s, e := os.Stat(q)
	return q, e == nil && s.IsDir()
}
