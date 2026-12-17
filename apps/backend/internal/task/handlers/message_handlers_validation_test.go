package handlers

import "testing"

func TestValidateAddMessageRequestRejectsWorkflowNoticeMessageIDs(t *testing.T) {
	tests := []struct {
		name            string
		clientMessageID string
	}{
		{name: "review skip", clientMessageID: "workflow-review-no-changes:task-1:entry-42"},
		{name: "replacement attach failure", clientMessageID: "workflow-replacement-attach-failed:task-1:session-2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validateAddMessageRequest(wsAddMessageRequest{
				TaskID:          "task-1",
				TaskSessionID:   "session-1",
				ClientMessageID: tt.clientMessageID,
				Content:         "user message",
			})
			if got != "client_message_id uses a reserved prefix" {
				t.Fatalf("validation error = %q, want reserved-prefix rejection", got)
			}
		})
	}
}
