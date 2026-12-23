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
	"bytes"
	"crypto/sha256"
 "encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func absoluteAppDir(dir string) (string, error) {
	if !local(dir) || !filepath.IsAbs(dir) {
		return "", errors.New("请选择本地文件夹")
	}
	if !appPathHasNoLinks(filepath.Clean(dir)) {
		return "", errors.New("请选择实际文件夹")
	}
	resolved, e := filepath.EvalSymlinks(dir)
	if e != nil {
		return "", errors.New("请选择实际文件夹")
	}
	if st, e := os.Stat(resolved); e != nil || !st.IsDir() {
		return "", errors.New("文件夹无法打开")
	}
	return resolved, nil
}

// Use Lstat on each path segment rather than comparing spellings. On Windows
// the short and long names of an ordinary folder may differ.
func appPathHasNoLinks(p string) bool {
	if !local(p) {
		return false
	}
	for {
		st, e := os.Lstat(p)
		if e != nil || !(st.IsDir() || st.Mode().IsRegular()) || st.Mode()&os.ModeSymlink != 0 {
			return false
		}
		next := filepath.Dir(p)
		if next == p {
			return true
		}
		p = next
	}
}

func equalAppPaths(a, b string) bool {
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}
func rebuildCreateFolder(w http.ResponseWriter, r *http.Request, origin string) {
	if r.Method != "POST" || r.Header.Get("Origin") != origin {
		http.Error(w, "只允许本机软件创建文件夹", 403)
		return
	}
	var req struct{ Dir, Name string }
	if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); e != nil || !safeLeaf(req.Name) {
		http.Error(w, "文件夹名称不合法", 400)
		return
	}
	d, e := absoluteAppDir(req.Dir)
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	p := filepath.Join(d, req.Name)
	if e = os.Mkdir(p, 0700); errors.Is(e, os.ErrExist) {
		http.Error(w, "同名文件夹或文件已存在", 409)
		return
	} else if e != nil {
		http.Error(w, "无法创建文件夹", 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"path": p})
}

func servePickIdentity(w http.ResponseWriter,r *http.Request,origin string) {
 if r.Method!="POST" || r.Header.Get("Origin")!=origin { http.Error(w,"仅允许本机软件提交",403); return }
 var p struct{Dir,Name string}
 if json.NewDecoder(http.MaxBytesReader(w,r.Body,64<<10)).Decode(&p)!=nil || !safeLeaf(p.Name) {http.Error(w,"无效选片",400);return}
 d,e:=absoluteAppDir(p.Dir)
 if e!=nil {http.Error(w,"无效选片目录",400);return}
 f,st,e:=openPickedSource(filepath.Join(d,p.Name))
 if e!=nil {http.Error(w,"选片已变化，请重选",409);return}
 defer f.Close()
 h:=sha256.New()
 n,e:=io.Copy(h,f)
 end,e2:=os.Lstat(filepath.Join(d,p.Name))
 if e!=nil || e2!=nil || n!=st.Size() || !os.SameFile(st,end) || !st.ModTime().Equal(end.ModTime()) || st.Size()!=end.Size(){http.Error(w,"选片已变化，请重选",409);return}
 w.Header().Set("Content-Type","application/json")
 _=json.NewEncoder(w).Encode(map[string]string{"sha256":hex.EncodeToString(h.Sum(nil))})
}

func openPickedSource(path string)(*os.File,os.FileInfo,error){
 start,e:=os.Lstat(path)
 if e!=nil || !start.Mode().IsRegular(){return nil,nil,errors.New("原选片不可读，请重选")}
 f,e:=os.Open(path); if e!=nil{return nil,nil,e}
 st,e:=f.Stat()
 if e!=nil || !st.Mode().IsRegular() || !os.SameFile(start,st){f.Close();return nil,nil,errors.New("原选片已变化，请重选")}
 return f,st,nil
}

func rebuildCopyPicked(source,destination,want string) error {
 f,st,e:=openPickedSource(source)
 if e!=nil{return e}
 defer f.Close()
 tmp,e:=os.CreateTemp(filepath.Dir(destination),".pick-copy-*")
 if e!=nil{return e}
 defer os.Remove(tmp.Name())
 h:=sha256.New()
 n,e:=io.Copy(io.MultiWriter(tmp,h),f)
 ce:=tmp.Close()
 end,e2:=os.Lstat(source)
 if e!=nil || ce!=nil || e2!=nil || n!=st.Size() || !os.SameFile(st,end) || !st.ModTime().Equal(end.ModTime()) || st.Size()!=end.Size() || hex.EncodeToString(h.Sum(nil))!=want {
  return errors.New("原选片已变化或复制不完整，请重选")
 }
 saved,e:=os.Open(tmp.Name())
 if e!=nil{return e}
 dh:=sha256.New()
 m,e:=io.Copy(dh,saved)
 ce=saved.Close()
 if e!=nil || ce!=nil || m!=n || hex.EncodeToString(dh.Sum(nil))!=want {return errors.New("复制件校验未通过")}
 return renameRebuildNoReplace(tmp.Name(),destination)
}

func rebuildCopyVerified(source, destination string) error {
	a, e := os.Open(source)
	if e != nil {
		return e
	}
	defer a.Close()
	in, e := a.Stat()
	if e != nil || !in.Mode().IsRegular() {
		return errors.New("原文件不可读")
	}
	b, e := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return errors.New("目标已存在或不可写，未覆盖")
	}
	verified := false
	defer func() {
		if !verified {
			_ = os.Remove(destination)
		}
	}()
	sourceHash := sha256.New()
	n, e := io.Copy(io.MultiWriter(b, sourceHash), a)
	closeErr := b.Close()
	if e != nil || closeErr != nil || n != in.Size() {
		return errors.New("复制未完成，未保留半成品")
	}
	c, e := os.Open(destination)
	if e != nil {
		return errors.New("无法校验复制件")
	}
	destHash := sha256.New()
	m, e := io.Copy(destHash, c)
	closeErr = c.Close()
	if e != nil || closeErr != nil || m != n || !bytes.Equal(sourceHash.Sum(nil), destHash.Sum(nil)) {
		return errors.New("复制件校验未通过")
	}
	verified = true
	return nil
}

func rebuildMoveVerified(source, destination string) error {
	start, e := os.Lstat(source)
	if e != nil || !start.Mode().IsRegular() {
		return errors.New("来源不可读取")
	}
	if e = rebuildCopyVerified(source, destination); e != nil {
		return e
	}
	sum := func(path string) ([]byte, error) {
		f, e := os.Open(path)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		out := sha256.New()
		_, e = io.Copy(out, f)
		return out.Sum(nil), e
	}
	s, e := sum(source)
	if e != nil {
		return errors.New("目标已复制，原件未删除")
	}
	d, e := sum(destination)
	if e != nil || !bytes.Equal(s, d) {
		return errors.New("目标已复制，但校验不符，原件保留")
	}
	finish, e := os.Lstat(source)
	if e != nil || !os.SameFile(start, finish) || !start.ModTime().Equal(finish.ModTime()) || start.Size() != finish.Size() {
		return errors.New("目标已复制，原件已变化，保留原件")
	}
	if e = os.Remove(source); e != nil {
		return errors.New("目标已复制，原件没能挪走")
	}
	return nil
}
