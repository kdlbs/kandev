package handlers

import "testing"

func TestValidateAddMessageRequestRejectsWorkflowNoticeMessageIDs(t *testing.T) {
	got := validateAddMessageRequest(wsAddMessageRequest{
		TaskID:          "task-1",
		TaskSessionID:   "session-1",
		ClientMessageID: "workflow-review-no-changes:task-1:entry-42",
		Content:         "user message",
	})
	if got != "client_message_id uses a reserved prefix" {
		t.Fatalf("validation error = %q, want reserved-prefix rejection", got)
	}
}
