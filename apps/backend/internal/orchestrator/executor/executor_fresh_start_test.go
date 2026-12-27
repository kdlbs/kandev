package executor

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

func TestApplyRunningRecordToResumeRequest_FreshStart(t *testing.T) {
	exec := newTestExecutor(t, &mockAgentManager{}, newMockRepository())
	task := &v1.Task{ID: "task"}
	for _, tc := range []struct {
		name, route, expected string
		running               *models.ExecutorRunning
	}{
		{"metadata", "", "old", nil},
		{"route", "downstream", "downstream", nil},
		{"running", "downstream", "live", &models.ExecutorRunning{AgentExecutionID: "prior", ResumeToken: "live"}},
		{"cleared", "", "", &models.ExecutorRunning{AgentExecutionID: "prior"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := &models.TaskSession{
				State:                  models.TaskSessionStateWaitingForInput,
				DownstreamACPSessionID: tc.route,
				Metadata:               map[string]any{"acp": map[string]any{"session_id": "old"}},
			}
			for _, action := range []string{"resume", RecoveryActionFreshStart} {
				req := &LaunchAgentRequest{AgentProfileID: "profile", RecoveryAction: action, TaskDescription: "do not replay"}
				exec.applyRunningRecordToResumeRequest(req, task, session, true, tc.running)
				require.Empty(t, req.TaskDescription)
				if tc.running != nil {
					require.Equal(t, tc.running.AgentExecutionID, req.PreviousExecutionID)
				}
				if action == RecoveryActionFreshStart {
					require.Empty(t, req.ACPSessionID)
				} else {
					require.Equal(t, tc.expected, req.ACPSessionID)
				}
			}
		})
	}
}
