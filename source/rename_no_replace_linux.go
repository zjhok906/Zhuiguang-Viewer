package main

import (
	"errors"
	"os"
)

func renameRebuildNoReplace(source, dst string) error {
	if source == dst {
		return nil
	}
	if e := os.Link(source, dst); e != nil {
		return errors.New("目标已存在或不可写，原件未更改")
	}
	if e := os.Remove(source); e != nil {
		if rollback := os.Remove(dst); rollback != nil {
			return errors.New("原件未能挪走，请检查目标中的副本")
		}
		return errors.New("原件未能改名，已撤回新名称")
	}
	return nil
}
