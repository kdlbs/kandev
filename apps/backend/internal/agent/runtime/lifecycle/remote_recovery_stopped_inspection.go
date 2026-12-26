package lifecycle

import (
	"context"
	"strconv"
	"strings"

	"github.com/kandev/kandev/internal/task/models"
)

type remoteRecoverySessionOwnerReader interface {
	GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error)
	GetTask(ctx context.Context, taskID string) (*models.Task, error)
}

// stoppedRemoteOwnerInspectable admits a stopped row into guarded inspection
// only when durable pending recovery metadata and intact owner bindings still
// describe that exact execution. It never infers eligibility from a resume
// token or from an ambiguous provenance.
func (m *Manager) stoppedRemoteOwnerInspectable(ctx context.Context, row *models.ExecutorRunning) bool {
	if row == nil || row.Status != models.ExecutorRunningStatusStopped {
		return false
	}
	reader, ok := m.runningWriter.(remoteRecoverySessionOwnerReader)
	if !ok || reader == nil {
		return false
	}
	session, err := reader.GetTaskSession(ctx, row.SessionID)
	if err != nil || !stoppedRemoteSessionMatches(session, row) {
		return false
	}
	task, err := reader.GetTask(ctx, row.TaskID)
	if err != nil || task == nil || task.ID != row.TaskID || task.ArchivedAt != nil {
		return false
	}
	recovery, ok := models.LoadAgentDeliveryRecovery(session.Metadata)
	if !ok || !stoppedRemoteInspectableRecovery(recovery, row) {
		return false
	}
	return stoppedRemoteIntactBindings(row, session, recovery)
}

func stoppedRemoteInspectableSessionState(state models.TaskSessionState) bool {
	switch state {
	case models.TaskSessionStateStarting, models.TaskSessionStateRunning,
		models.TaskSessionStateWaitingForInput, models.TaskSessionStateIdle:
		return true
	default:
		return false
	}
}

func stoppedRemoteInspectableRecovery(recovery models.AgentDeliveryRecovery, row *models.ExecutorRunning) bool {
	if recovery.Phase != models.AgentDeliveryRecoveryReconnecting &&
		recovery.Phase != models.AgentDeliveryRecoveryUncertain &&
		recovery.Phase != models.AgentDeliveryRecoverySettled {
		return false
	}
	return recovery.SessionID == row.SessionID && recovery.AgentExecutionID == row.AgentExecutionID &&
		recovery.SubmissionID != "" && recovery.StreamID != "" && recovery.IncarnationID != "" &&
		recovery.HarnessGeneration > 0 && recovery.Revision > 0 && recovery.PromptGeneration > 0
}

func stoppedRemoteIntactBindings(
	row *models.ExecutorRunning,
	session *models.TaskSession,
	recovery models.AgentDeliveryRecovery,
) bool {
	if row.Metadata == nil || session.TaskEnvironmentID == "" ||
		getMetadataString(row.Metadata, MetadataKeyTaskEnvironmentID) != session.TaskEnvironmentID {
		return false
	}
	if getMetadataString(row.Metadata, MetadataKeyDeliveryStreamID) != recovery.StreamID ||
		getMetadataString(row.Metadata, MetadataKeyDeliveryIncarnationID) != recovery.IncarnationID {
		return false
	}
	return remoteRecoveryMetadataInt64(row.Metadata, MetadataKeyDeliveryHarnessGeneration) == recovery.HarnessGeneration
}

func remoteRecoveryMetadataInt64(metadata map[string]interface{}, key string) int64 {
	if metadata == nil {
		return 0
	}
	switch value := metadata[key].(type) {
	case int:
		return int64(value)
	case int64:
		return value
	case float64:
		if value == float64(int64(value)) {
			return int64(value)
		}
	case string:
		parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err == nil {
			return parsed
		}
	}
	return 0
}

func stoppedRemoteSessionMatches(session *models.TaskSession, row *models.ExecutorRunning) bool {
	return session != nil && session.ID == row.SessionID && session.TaskID == row.TaskID &&
		session.AgentExecutionID == row.AgentExecutionID && stoppedRemoteInspectableSessionState(session.State)
}
