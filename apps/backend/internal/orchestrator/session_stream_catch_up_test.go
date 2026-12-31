package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
)

type catchUpAgentManager struct {
	executor.AgentManagerClient
	ctx       context.Context
	sessionID string
	err       error
	calls     int
}

func (m *catchUpAgentManager) CatchUpAgentPromptStream(ctx context.Context, sessionID string) error {
	m.calls++
	m.ctx = ctx
	m.sessionID = sessionID
	return m.err
}

type catchUpTestContextKey struct{}

func TestStreamCatchUpCallsBoundedAgentRecovery(t *testing.T) {
	manager := &catchUpAgentManager{}
	svc := &Service{agentManager: manager}
	ctx := context.WithValue(context.Background(), catchUpTestContextKey{}, "value")

	require.NoError(t, svc.CatchUpSessionStream(ctx, "session-catch-up"))
	require.Equal(t, 1, manager.calls)
	require.Same(t, ctx, manager.ctx)
	require.Equal(t, "session-catch-up", manager.sessionID)

	manager.err = context.DeadlineExceeded
	require.ErrorIs(t, svc.CatchUpSessionStream(ctx, "session-catch-up"), context.DeadlineExceeded)
	require.Equal(t, 2, manager.calls)
}

func TestStreamCatchUpIsOptionalAndSafeWithoutAgentManager(t *testing.T) {
	require.NoError(t, (&Service{}).CatchUpSessionStream(context.Background(), "session"))
	require.NoError(t, (&Service{agentManager: unmanagedAgentManager{}}).CatchUpSessionStream(
		context.Background(), "session",
	))
	require.NoError(t, (&Service{agentManager: &catchUpAgentManager{err: errors.New("ignored")}}).
		CatchUpSessionStream(context.Background(), ""))
}

type unmanagedAgentManager struct {
	executor.AgentManagerClient
}
