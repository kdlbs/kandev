package models

import "encoding/json"

// CommandFact is private run metadata. Only CommandWait reaches the session UI.
type CommandFact struct {
	Version    int    `json:"version"`
	Generation uint64 `json:"generation"`
	Call       string `json:"call"`
	Turn       string `json:"turn"`
	Step       string `json:"step"`
	Entry      int64  `json:"entry"`
	Phase      string `json:"phase"`
	Outcome    string `json:"outcome,omitempty"`
	Started    int64  `json:"started"`
	Observed   int64  `json:"observed"`
	Deadline   int64  `json:"deadline,omitempty"`
}

func (f CommandFact) Encode() *string {
	data, _ := json.Marshal(f)
	raw := string(data)
	return &raw
}

func (r *BackgroundRun) CommandFact() (CommandFact, bool) {
	var f CommandFact
	if r == nil || r.CommandWaitJSON == nil || len(*r.CommandWaitJSON) > 4096 || json.Unmarshal([]byte(*r.CommandWaitJSON), &f) != nil || f.Version != 1 {
		return f, false
	}
	return f, true
}

type CommandWait struct {
	Phase       string `json:"phase"`
	Active      int    `json:"active"`
	Completed   int    `json:"completed"`
	Failed      int    `json:"failed"`
	Interrupted int    `json:"interrupted"`
	Started     int64  `json:"started"`
	Observed    int64  `json:"observed"`
	Deadline    int64  `json:"deadline,omitempty"`
}
