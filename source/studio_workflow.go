package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type studioSizeCount struct {
	W, H  float64
	Count int
}

func studioApplyPackage(s studioSnapshot, c studioCommand) (studioSnapshot, error) {
	n := 0
	if len(c.Sizes) == 0 || len(c.Sizes) > 12 {
		return s, errors.New("请选择 1 至 12 组尺寸")
	}
	for _, v := range c.Sizes {
		if v.Count < 1 || v.Count > 100 || v.W < 1 || v.H < 1 || math.IsNaN(v.W+v.H) || v.W > s.PaperW-2*s.Margin || v.H > s.PaperH-2*s.Margin {
			return s, errors.New("套装尺寸或份数无效，或者纸张放不下")
		}
		n += v.Count
	}
	if n > 100 || len(s.Items)+n-1 > 2000 {
		return s, errors.New("套装最多 100 份，整单最多 2000 个出片格")
	}
	next := studioClone(s)
	i := -1
	for j, a := range next.Items {
		if a.ID == c.ID {
			i = j
			break
		}
	}
	if i < 0 || next.Items[i].Locked {
		return s, errors.New("请选择未锁定的出片格")
	}
	a := next.Items[i]
	next.Items = append(next.Items[:i], next.Items[i+1:]...)
	seq := len(s.Items)
	insertAt := i
	for _, v := range c.Sizes {
		for j := 0; j < v.Count; j++ {
			b := a
			b.W, b.H = v.W, v.H
			if insertAt == i {
				b.Rect.W, b.Rect.H = v.W, v.H
				canStay := studioBound(next, b)
				for _, x := range next.Items {
					if x.Page == b.Page && studioClash(b.Rect, x.Rect, next.Gap) {
						canStay = false
						break
					}
				}
				if !canStay {
					if e := studioPlace(next, &b); e != nil {
						return s, e
					}
				}
				next.Items = append(next.Items, studioAsset{})
				copy(next.Items[i+1:], next.Items[i:])
				next.Items[i] = b
				insertAt++
			} else {
				b.ID = studioAddID(b.Path, s.Revision, seq)
				seq++
				if e := studioPlace(next, &b); e != nil {
					return s, e
				}
				next.Items = append(next.Items, b)
			}
		}
	}
	return next, nil
}

type studioRelinkKey struct {
	Name        string
	Size, Stamp int64
}

func studioAssetKey(a studioAsset) studioRelinkKey {
	return studioRelinkKey{strings.ToLower(a.Name), a.Size, a.Stamp}
}
func studioAssetLive(a studioAsset) bool {
	f, e := os.Lstat(a.Path)
	return e == nil && f.Mode().IsRegular() && f.Size() == a.Size && f.ModTime().UnixNano() == a.Stamp
}
func studioRelink(ctx context.Context, s studioSnapshot, dir string) (studioSnapshot, error) {
	dir = filepath.Clean(dir)
	f, e := os.Lstat(dir)
	if e != nil || !local(dir) || !f.IsDir() || f.Mode()&os.ModeSymlink != 0 {
		return s, errors.New("请选择本机真实目录")
	}
	// Refuse a root or intermediate directory redirected by a symlink/junction.
	if !studioPathHasNoLinks(dir) {
		return s, errors.New("请指定真实目录，不能通过链接或目录联接查找")
	}
	wanted := map[studioRelinkKey][]int{}
	for i, a := range s.Items {
		if !studioAssetLive(a) {
			k := studioAssetKey(a)
			wanted[k] = append(wanted[k], i)
		}
	}
	if len(wanted) == 0 {
		return s, errors.New("没有需要找回的照片")
	}
	found := map[studioRelinkKey]string{}
	ambiguous := map[studioRelinkKey]bool{}
	visited := 0
	e = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("无法完整扫描 %s：%w", filepath.Base(p), walkErr)
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		visited++
		if visited > 25000 {
			return errors.New("目录项目超过 25000，请选更小的范围")
		}
		if d == nil || !d.Type().IsRegular() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if kind(strings.ToLower(filepath.Ext(name))) == "" {
			return nil
		}
		f, e := d.Info()
		if e != nil {
			return e
		}
		k := studioRelinkKey{name, f.Size(), f.ModTime().UnixNano()}
		if _, ok := wanted[k]; !ok {
			return nil
		}
		if !studioPathHasNoLinks(p) {
			return nil
		}
		if found[k] != "" {
			ambiguous[k] = true
		} else {
			found[k] = p
		}
		return nil
	})
	if e != nil {
		return s, e
	}
	next := studioClone(s)
	count, missing, multi := 0, 0, 0
	for k, indices := range wanted {
		switch {
		case ambiguous[k]:
			multi += len(indices)
		case found[k] == "":
			missing += len(indices)
		default:
			for _, i := range indices {
				next.Items[i].Path = found[k]
				count++
			}
		}
	}
	summary := fmt.Sprintf("找回 %d 格，未找到 %d 格，有多个同名同大小同时间候选 %d 格", count, missing, multi)
	if count == 0 {
		return s, errors.New(summary + "；没有改动")
	}
	next.Notice = summary
	return next, nil
}

// Use Lstat on each path segment rather than comparing spellings. On Windows
// the short and long names of an ordinary folder may differ.
func studioPathHasNoLinks(p string) bool {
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

func studioProof(ctx context.Context, s studioSnapshot, page int, x, y float64) (*image.NRGBA, []string, error) {
	if math.IsNaN(x+y) || x < 0 || x > 1 || y < 0 || y > 1 {
		return nil, nil, errors.New("检查区域无效")
	}
	w, h := studioPX(s.PaperW, s.DPI), studioPX(s.PaperH, s.DPI)
	rw, rh := min(1000, w), min(700, h)
	sx, sy := int(math.Round(x*float64(w-1)))-rw/2, int(math.Round(y*float64(h-1)))-rh/2
	sx, sy = max(0, min(w-rw, sx)), max(0, min(h-rh, sy))
	return studioRenderRect(ctx, s, page, s.DPI, image.Rect(sx, sy, sx+rw, sy+rh))
}

func studioSnapCoordinate(v, size, margin, paper float64) float64 {
	return studioClamp(margin+10*math.Round((v-margin)/10), margin, paper-margin-size)
}
