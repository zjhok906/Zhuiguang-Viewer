// The contents of this file are subject to the Common Public Attribution License Version 1.0 (the “License”); you may not use this file except in compliance with the License. You may obtain a copy of the License at https://github.com/zjhok906/Zhuiguang-Viewer/blob/main/LICENSE. The License is based on the Mozilla Public License Version 1.1 but Sections 14 and 15 have been added to cover use of software over a computer network and provide for limited attribution for the Original Developer.
//
// In addition, Exhibit B specifies the attribution information for the Original Developer.
//
// Software distributed under the License is distributed on an “AS IS” basis, WITHOUT WARRANTY OF ANY KIND, either express or implied. See the License for the specific language governing rights and limitations under the License.
//
// The Original Code is the project-authored Zhuiguang Viewer (追光看图) source code to which this notice is attached.
// The Initial Developer and Original Developer of the Original Code is 张加辉 (加辉影像). All portions of the code written by 张加辉 are Copyright (c) 2026. All Rights Reserved.

package main

type modelTurn struct {
	ID        string `json:"id"`
	Prompt    string `json:"prompt"`
	Answer    string `json:"answer,omitempty"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
	Completed int    `json:"completed"`
	Private   bool   `json:"-"`
}

func modelHistoryForProvider(turns []modelTurn, allowPrivate bool) []modelMessage {
	var o []modelMessage
	bytes := 0
	for i := len(turns) - 1; i >= 0 && len(o) < 12; i-- {
		h := turns[i]
		if h.Status != "done" || h.Answer == "" || h.Private && !allowPrivate {
			continue
		}
		if bytes+len(h.Prompt)+len(h.Answer) > 40<<10 {
			break
		}
		bytes += len(h.Prompt) + len(h.Answer)
		o = append(o, modelMessage{Role: "assistant", Content: h.Answer}, modelMessage{Role: "user", Content: h.Prompt})
	}
	for i, j := 0, len(o)-1; i < j; i, j = i+1, j-1 {
		o[i], o[j] = o[j], o[i]
	}
	return o
}
