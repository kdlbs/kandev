package models

import "encoding/json"

const SessionMetaKeyWorkflowEarlyStop = "early_stop"

// WorkflowEarlyStopRecord identifies the one stopped turn that may be resumed
// for the current workflow-step entry.
type WorkflowEarlyStopRecord struct {
	StepID       string `json:"step_id"`
	EntryID      int64  `json:"entry_id"`
	TurnID       string `json:"turn_id"`
	Pending      bool   `json:"pending"`
	Count        int    `json:"count"`
	AskedInitial bool   `json:"asked_initial"`
}

type WorkflowEarlyStopRecipient struct {
	TaskID    string
	SessionID string
}

// LoadWorkflowEarlyStopRecord decodes a session metadata record and rejects
// incomplete identities or counts that cannot belong to a workflow policy.
func LoadWorkflowEarlyStopRecord(metadata map[string]interface{}) (WorkflowEarlyStopRecord, bool) {
	value, ok := metadata[SessionMetaKeyWorkflowEarlyStop]
	if !ok || value == nil {
		return WorkflowEarlyStopRecord{}, false
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return WorkflowEarlyStopRecord{}, false
	}
	var record WorkflowEarlyStopRecord
	if err := json.Unmarshal(encoded, &record); err != nil || record.StepID == "" ||
		record.EntryID < 0 || record.TurnID == "" || record.Count < 0 || record.Count > 20 {
		return WorkflowEarlyStopRecord{}, false
	}
	return record, true
}
