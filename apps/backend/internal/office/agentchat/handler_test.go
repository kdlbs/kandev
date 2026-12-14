package agentchat

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/scheduler"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

func TestChatSendErrors(t *testing.T) {
	for _, tc := range []struct {
		err    error
		id     string
		status int
		code   string
	}{
		{errInvalidMessage, "", http.StatusBadRequest, "invalid_message"},
		{sqlite.ErrInvalidChatProject, "", http.StatusBadRequest, "invalid_project"},
		{errMessageNotFound, "", http.StatusNotFound, "message_not_found"},
		{sqlite.ErrChatMessageConflict, "", http.StatusConflict, "submission_conflict"},
		{errUnsupportedExecutor, "", http.StatusConflict, "unsupported_executor"},
		{shared.ErrWorkspacePaused, "saved", http.StatusConflict, workspacePausedOutcome},
		{&scheduler.AgentUnavailableError{Status: models.AgentStatusPaused}, "saved", http.StatusConflict, "agent_paused"},
		{&scheduler.AgentUnavailableError{Status: models.AgentStatusStopped}, "saved", http.StatusConflict, "agent_stopped"},
		{&scheduler.AgentUnavailableError{Status: models.AgentStatusPendingApproval}, "saved", http.StatusConflict, "agent_pending_approval"},
		{errAdmissionRefused, "saved", http.StatusConflict, "admission_refused"},
		{shared.ErrPauseGateUnavailable, "saved", http.StatusServiceUnavailable, "service_unavailable"},
		{errors.New("connection failed"), "saved", http.StatusServiceUnavailable, "service_unavailable"},
		{sql.ErrNoRows, "saved", http.StatusServiceUnavailable, "service_unavailable"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			writeSendError(c, tc.id, tc.err)
			require.Equal(t, tc.status, w.Code)
			var body map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.Equal(t, tc.code, body["code"])
			if tc.id == "" {
				require.NotContains(t, body, "message_id")
			} else {
				require.Equal(t, tc.id, body["message_id"])
			}
			if tc.status == http.StatusServiceUnavailable {
				require.Equal(t, "chat service unavailable", body["error"])
			}
		})
	}
}

func TestProjectDeliveryShowsPausedOutcomeAsRetryable(t *testing.T) {
	state := sqlite.ChatDelivery{CommentRunStatus: sqlite.CommentRunStatus{
		Status: "finished", Outcome: workspacePausedOutcome, RunID: "run-1",
	}}
	got := projectDelivery(state)
	if got.Status != "paused" || got.Outcome != workspacePausedOutcome || got.RunID != "run-1" {
		t.Fatalf("projectDelivery() = %+v, want paused workspace outcome", got)
	}

	state.Outcome = "processed"
	if got := projectDelivery(state); got.Status != "finished" {
		t.Fatalf("processed run status = %q, want finished", got.Status)
	}
}

func TestChatReplyAvailabilityRequiresDurableStructuredOutput(t *testing.T) {
	for _, tc := range []struct {
		name      string
		profile   *models.AgentInstance
		available bool
	}{
		{name: "structured reply", profile: &models.AgentInstance{}, available: true},
		{name: "terminal only", profile: &models.AgentInstance{CLIPassthrough: true}, available: false},
		{name: "missing profile", profile: nil, available: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := chatReplyAvailable(tc.profile); got != tc.available {
				t.Fatalf("chatReplyAvailable() = %v, want %v", got, tc.available)
			}
		})
	}
}
