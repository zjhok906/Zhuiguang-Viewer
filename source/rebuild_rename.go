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
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func makeRestoredName(n, pattern, casing string, index int) (string, bool) {
	if index < 0 || index > 100000298 || pattern == "" || utf8.RuneCountInString(pattern) > 150 {
		return "", false
	}
	ext := filepath.Ext(n)
	stem := strings.TrimSuffix(n, ext)
	if strings.HasSuffix(strings.ToLower(n), ".xcf.gz") {
		ext = n[len(n)-7:]
		stem = n[:len(n)-7]
	}
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			out.WriteString(stem)
		case '#':
			j := i + 1
			for j < len(pattern) && pattern[j] == '#' {
				j++
			}
			if j-i > 32 {
				return "", false
			}
			fmt.Fprintf(&out, "%0*d", j-i, index)
			i = j - 1
		default:
			out.WriteByte(pattern[i])
		}
	}
	result := out.String()
	switch casing {
	case "upper":
		result = strings.ToUpper(result)
	case "lower":
		result = strings.ToLower(result)
	case "":
	default:
		return "", false
	}
	if !safeLeaf(result) || utf8.RuneCountInString(result+ext) > 255 {
		return "", false
	}
	return result + ext, true
}
