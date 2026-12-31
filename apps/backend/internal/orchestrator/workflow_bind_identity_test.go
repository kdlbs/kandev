package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	bindOldNative = "native-before-bind"
	bindNewNative = "native-after-bind"
	bindExecution = "workflow-endpoint-hold-execution"
)

// replacingBindAgentManager replaces the native conversation during the bind
// when the orchestrator permits it, as lifecycle does for an unprompted one.
type replacingBindAgentManager struct {
	*mockAgentManager
	live    string
	allowed bool
	bindErr error
}

func (m *replacingBindAgentManager) SetPromptTurnID(context.Context, string, string) error {
	return nil
}

func (m *replacingBindAgentManager) SetWorkflowInvocationID(ctx context.Context, _, _ string) error {
	m.allowed = lifecycle.UnpromptedConversationReplacementAllowed(ctx)
	if m.allowed {
		m.live = bindNewNative
	}
	return m.bindErr
}

type bindIdentityFixture struct {
	svc      *Service
	repo     *sqliterepo.Repository
	manager  *replacingBindAgentManager
	session  *models.TaskSession
	dispatch func() error
	// promptedToken is the durable resume token when the prompt reached the agent.
	promptedToken string
}

func newBindIdentityFixture(t *testing.T, storedToken string, withGeneration bool) *bindIdentityFixture {
	t.Helper()
	ctx := context.Background()
	f := &bindIdentityFixture{manager: &replacingBindAgentManager{live: bindOldNative}}
	svc, repo, base, session, step, _ := newRoutedStepFixture(t, func(base *mockAgentManager) executor.AgentManagerClient {
		f.manager.mockAgentManager = base
		return f.manager
	})
	t.Cleanup(svc.stopSendNowWorkers)
	f.svc, f.repo, f.session = svc, repo, session
	base.getACPSessionIDForSessionFunc = func(string) (string, bool) { return f.manager.live, true }
	base.promptAgentFunc = func(context.Context, string, string, []v1.MessageAttachment, bool) (*executor.PromptResult, error) {
		running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
		if err != nil {
			return nil, err
		}
		f.promptedToken = running.ResumeToken
		return &executor.PromptResult{}, nil
	}
	require.NoError(t, repo.UpdateResumeToken(ctx, session.ID, bindExecution, storedToken, ""))
	if withGeneration {
		require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
			SessionID: session.ID, IncarnationID: rebindIncarnationID(session), Generation: 1,
			NativeSessionID: bindOldNative, CreationReason: "native_started",
		}))
	}
	session.AgentExecutionID = bindExecution
	f.dispatch = func() error {
		return svc.autoStartStepPromptWithPromptContext(
			ctx, session.TaskID, session, step, "review the change", false, false, nil, "",
		)
	}
	return f
}

// @covers AC-AGENTS-HARNESS-SESSION-CONTINUITY-001.3
func TestWorkflowBindCommitsReplacedConversation(t *testing.T) {
	ctx := context.Background()

	t.Run("generation and token move before the prompt", func(t *testing.T) {
		f := newBindIdentityFixture(t, bindOldNative, true)
		require.NoError(t, f.dispatch())
		require.Equal(t, bindNewNative, f.promptedToken)
		requireResetNativeIdentity(t, f.repo, f.session, bindNewNative, 1)
	})

	t.Run("session without a generation", func(t *testing.T) {
		f := newBindIdentityFixture(t, bindOldNative, false)
		require.NoError(t, f.dispatch())
		require.Equal(t, bindNewNative, f.promptedToken)
	})

	t.Run("unverified token gives no permission", func(t *testing.T) {
		f := newBindIdentityFixture(t, "some-other-conversation", true)
		require.NoError(t, f.dispatch())
		require.False(t, f.manager.allowed)
		require.Equal(t, "some-other-conversation", f.promptedToken)
	})

	t.Run("replacement is committed when the bind fails afterwards", func(t *testing.T) {
		f := newBindIdentityFixture(t, bindOldNative, true)
		f.manager.bindErr = errors.New("restore session configuration")
		require.Error(t, f.dispatch())
		require.Empty(t, f.manager.capturedPrompts)
		requireResetNativeIdentity(t, f.repo, f.session, bindNewNative, 1)
	})

	t.Run("unconnected replacement commits the identity and holds the prompt", func(t *testing.T) {
		f := newBindIdentityFixture(t, bindOldNative, true)
		f.manager.bindErr = &lifecycle.WorkflowEndpointUnattachedError{Reason: models.WorkflowEndpointReasonUnverified}

		require.NoError(t, f.dispatch())

		require.Empty(t, f.manager.capturedPrompts)
		requireResetNativeIdentity(t, f.repo, f.session, bindNewNative, 1)
		queue := f.svc.messageQueue.GetStatus(ctx, f.session.ID)
		require.Len(t, queue.Entries, 1)
		require.True(t, queue.Entries[0].IsWorkflowEndpointHeld())
		require.Equal(t, "review the change", queue.Entries[0].Content)
		turns, err := f.repo.ListTurnsBySession(ctx, f.session.ID)
		require.NoError(t, err)
		for _, turn := range turns {
			require.NotNil(t, turn.CompletedAt, "no turn may stay attached to a held prompt")
		}
	})

	t.Run("failed commit blocks prompts until an explicit reset", func(t *testing.T) {
		f := newBindIdentityFixture(t, bindOldNative, true)
		failing := &failOnceRebindRepository{Repository: f.repo}
		failing.failures.Store(1)
		f.svc.repo = newRepoDouble(failing)

		require.Error(t, f.dispatch())
		require.Empty(t, f.manager.capturedPrompts)
		require.ErrorIs(t, f.svc.validatePromptTaskStart(f.session.ID), ErrSessionResetInProgress)
		requireResetNativeRebindState(t, f.repo, f.session, bindOldNative, bindOldNative, 0)

		require.True(t, f.svc.resetAgentContext(ctx, f.session.TaskID, f.session, "review"))
		require.NoError(t, f.svc.validatePromptTaskStart(f.session.ID))
		requireResetNativeIdentity(t, f.repo, f.session, bindNewNative, 1)
	})
}
