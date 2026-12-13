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
