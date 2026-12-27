package models

import "encoding/json"

// LowDiskResumeDispatchState is the durable dispatch boundary for a pending
// storage recovery continuation. Sending is never replayed after restart.
type LowDiskResumeDispatchState string

const (
	LowDiskResumeWaiting LowDiskResumeDispatchState = "waiting"
	LowDiskResumeSending LowDiskResumeDispatchState = "sending"
)

// LowDiskResumeRecord contains only the identity needed to revalidate a
// storage-stopped turn. It never stores or repeats the interrupted prompt.
type LowDiskResumeRecord struct {
	SubmissionID   string                     `json:"submission_id"`
	ExecutionID    string                     `json:"execution_id"`
	WorkflowStepID string                     `json:"workflow_step_id"`
	StorageReason  string                     `json:"storage_reason"`
	ResumeCount    int                        `json:"resume_count"`
	DispatchState  LowDiskResumeDispatchState `json:"dispatch_state"`
	QueueMessageID string                     `json:"queue_message_id,omitempty"`
}

// LoadLowDiskResumeRecord decodes metadata from either an in-process record or
// JSON-rehydrated map while rejecting unknown states and incomplete identity.
func LoadLowDiskResumeRecord(metadata map[string]interface{}) (*LowDiskResumeRecord, bool) {
	if metadata == nil {
		return nil, false
	}
	raw, ok := metadata[SessionMetaKeyLowDiskResume]
	if !ok || raw == nil {
		return nil, false
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, false
	}
	var record LowDiskResumeRecord
	if err := json.Unmarshal(encoded, &record); err != nil {
		return nil, false
	}
	if record.SubmissionID == "" || record.ExecutionID == "" || record.ResumeCount < 0 ||
		!lowDiskResumeStorageReason(record.StorageReason) ||
		(record.DispatchState != LowDiskResumeWaiting && record.DispatchState != LowDiskResumeSending) {
		return nil, false
	}
	return &record, true
}

func lowDiskResumeStorageReason(reason string) bool {
	switch reason {
	case AgentStorageReasonDiskSpaceLow, AgentStorageReasonFilesystemFull, AgentStorageReasonDiskQuotaExceeded:
		return true
	default:
		return false
	}
}
