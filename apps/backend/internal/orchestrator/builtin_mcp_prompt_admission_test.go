package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"github.com/stretchr/testify/require"
)

type mcpPreparingPromptManager struct {
	*retentionPromptAgentManager
	prepare func() error
}

func (m *mcpPreparingPromptManager) PromptAgentWithAdmissionCallbackAndSubmissionID(
	ctx context.Context, executionID, prompt string, attachments []v1.MessageAttachment,
	dispatchOnly bool, admit func(context.Context, string, []v1.MessageAttachment) error,
	onDispatched func(), submissionID string,
) (*executor.PromptResult, error) {
	if m.prepare != nil {
		if err := m.prepare(); err != nil {
			return nil, err
		}
		if err := admit(ctx, prompt, attachments); err != nil {
			return nil, err
		}
		return nil, errors.New("prompt failed: provider replacement is in progress")
	}
	return m.retentionPromptAgentManager.PromptAgentWithAdmissionCallbackAndSubmissionID(
		ctx, executionID, prompt, attachments, dispatchOnly, admit, onDispatched, submissionID,
	)
}

func TestBuiltinApplicationClaimsAfterDirectSendBeforeProviderAdmission(t *testing.T) {
	const taskID, sessionID, executionID = "mcp-task", "mcp-session", "mcp-execution"
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)
	base := &mockAgentManager{isAgentRunning: true, repoForExecutionLookup: repo}
	manager := &mcpPreparingPromptManager{retentionPromptAgentManager: &retentionPromptAgentManager{
		durableDeliveryTestAgentManager: &durableDeliveryTestAgentManager{
			mockAgentManager: base, advertised: true,
			capability: agentruntime.DurableDeliveryCapability{Version: journal.CurrentVersion, Durable: true},
		},
	}}
	service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), manager)
	service.executor = withTestCapabilities(executor.NewExecutor(manager, repo, testLogger(), executor.ExecutorConfig{}))
	manager.prepare = func() error {
		now := time.Now().UTC()
		_, err := repo.DB().ExecContext(ctx, `INSERT INTO task_builtin_mcp_applications
			(session_id,task_id,workspace_id,target_revision,policy_revision,selection_hash,requested_by,request_id,stage,created_at,updated_at)
			SELECT ?,id,workspace_id,1,0,'hash','human','request','preparing',?,? FROM tasks WHERE id=?`, sessionID, now, now, taskID)
		if err != nil {
			return err
		}
		blocked, err := service.BuiltinMCPDispatchBlocked(ctx, sessionID)
		require.True(t, blocked, "the preparation must belong to this session")
		return err
	}

	_, admitted := service.ReserveMessageTurn(ctx, taskID, sessionID, "")
	require.True(t, admitted)
	_, err := service.PromptTaskWithDeliverySubmissionID(ctx, taskID, sessionID, "original prompt", "", false, nil, false, "direct-id")
	require.ErrorIs(t, err, agentruntime.ErrProviderMCPApplicationPending)
	require.False(t, errors.Is(err, ErrSessionRecoveryRequired))
	provenance, err := repo.ListAgentDeliverySubmissions(ctx, sessionID)
	require.NoError(t, err)
	require.Empty(t, provenance, "deferral must precede durable dispatch admission")
	assertResumeSessionState(t, repo, sessionID, models.TaskSessionStateWaitingForInput)

	_, err = repo.DB().ExecContext(ctx, `UPDATE task_builtin_mcp_applications SET stage='applied' WHERE session_id=?`, sessionID)
	require.NoError(t, err)
	manager.prepare = nil
	_, err = service.PromptTaskWithDeliverySubmissionID(ctx, taskID, sessionID, "original prompt", "", false, nil, false, "direct-id")
	require.NoError(t, err)
	require.Equal(t, []string{"prompt:direct-id"}, manager.submissionIDs)
	require.Equal(t, 1, capturedPromptCount(base))
}
