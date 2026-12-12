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
