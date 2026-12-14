package backendapp

import (
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/common/processidentity"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	ws "github.com/kdlbs/kandev/apps/backend/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestSessionSubscriptionSnapshotOmitsWindowsJobName(t *testing.T) {
	const jobName = `Local\kandev-agentctl-fixture`
	recovery := &models.AgentDeliveryRecovery{
		OriginalRuntime: processidentity.Identity{
			PID:            42,
			BirthToken:     "windows:123",
			WindowsJobName: jobName,
		},
		Phase:        models.AgentDeliveryRecoveryUncertain,
		Revision:     7,
		SubmissionID: "submission-1",
	}
	session := &models.TaskSession{
		ID:       "session-1",
		TaskID:   "task-1",
		Metadata: map[string]interface{}{models.SessionMetaKeyAgentDeliveryRecovery: recovery},
	}

	messages := appendSessionStateMessage(session.ID, session, nil)
	require.Len(t, messages, 1)
	require.Equal(t, ws.ActionSessionStateChanged, messages[0].Action)
	require.NotContains(t, string(messages[0].Payload), "windows_job_name")
	payload := decodePayload(t, messages[0].Payload)
	metadata, ok := payload["session_metadata"].(map[string]interface{})
	require.True(t, ok)
	projected, ok := models.LoadAgentDeliveryRecovery(metadata)
	require.True(t, ok)
	require.Equal(t, recovery.Revision, projected.Revision)
	require.Equal(t, recovery.Phase, projected.Phase)
	require.Equal(t, recovery.OriginalRuntime.BirthToken, projected.OriginalRuntime.BirthToken)
	require.Equal(t, jobName, recovery.OriginalRuntime.WindowsJobName)
}
