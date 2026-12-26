package occurrence

import (
	"encoding/json"
)

// ClarificationNotification extracts an active agent question that can be
// routed as a user-input occurrence.
func ClarificationNotification(data map[string]interface{}) (taskID, sessionID, pendingID string, ok bool) {
	if data["type"] != "clarification_request" ||
		data["requests_input"] != true ||
		data["author_type"] != "agent" {
		return "", "", "", false
	}
	metadata, ok := data["metadata"].(map[string]interface{})
	if !ok {
		return "", "", "", false
	}
	pendingID, ok = metadata["pending_id"].(string)
	if !ok || pendingID == "" {
		return "", "", "", false
	}
	taskID, taskOK := data["task_id"].(string)
	sessionID, sessionOK := data["session_id"].(string)
	if !taskOK || !sessionOK || taskID == "" || sessionID == "" {
		return "", "", "", false
	}
	return taskID, sessionID, pendingID, true
}

// PermissionNotification extracts a permission request that remains open for
// a person. Auto-approved and approval-pending records are not wake events.
func PermissionNotification(data any) (taskID, sessionID, pendingID string, ok bool) {
	var payload struct {
		TaskID               string `json:"task_id"`
		SessionID            string `json:"session_id"`
		PendingID            string `json:"pending_id"`
		AutoApprovedOptionID string `json:"auto_approved_option_id"`
		AutoApprovalPending  bool   `json:"auto_approval_pending"`
	}
	encoded, err := json.Marshal(data)
	if err != nil || json.Unmarshal(encoded, &payload) != nil {
		return "", "", "", false
	}
	if payload.TaskID == "" || payload.SessionID == "" || payload.PendingID == "" ||
		payload.AutoApprovedOptionID != "" || payload.AutoApprovalPending {
		return "", "", "", false
	}
	return payload.TaskID, payload.SessionID, payload.PendingID, true
}
