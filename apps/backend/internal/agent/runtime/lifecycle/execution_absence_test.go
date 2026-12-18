package lifecycle

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

type absenceInventoryStore struct {
	captureExecutorRunningWriter
	rows []*models.ExecutorRunning
	err  error
}

func (s *absenceInventoryStore) ListExecutorsRunning(context.Context) ([]*models.ExecutorRunning, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.rows, nil
}

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.4
func TestStopAgentWithReasonVerifiesPersistedAbsence(t *testing.T) {
	log := newNopLogger(t)
	for _, tc := range []struct {
		name      string
		store     *absenceInventoryStore
		unconfirm bool
		wantCause string
	}{
		{
			name: "active persisted execution fails closed",
			store: &absenceInventoryStore{rows: []*models.ExecutorRunning{{
				SessionID: "session-1", AgentExecutionID: "execution-1",
				Status: models.ExecutorRunningStatusReady,
			}}},
			unconfirm: true,
		},
		{
			name:      "unreadable inventory fails closed with cause",
			store:     &absenceInventoryStore{err: errors.New("database is locked")},
			wantCause: "database is locked",
		},
		{
			name:      "no matching persisted execution is confirmed absence",
			store:     &absenceInventoryStore{},
			unconfirm: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mgr := &Manager{
				logger:         log,
				executionStore: NewExecutionStore(),
				runningWriter:  tc.store,
			}
			err := mgr.StopAgentWithReason(context.Background(), "execution-1", "session removed", true)
			require.Error(t, err)
			switch {
			case tc.unconfirm:
				require.ErrorIs(t, err, ErrExecutionNotFound)
				require.ErrorIs(t, err, ErrExecutionAbsenceUnconfirmed)
			case tc.wantCause != "":
				require.Contains(t, err.Error(), tc.wantCause)
				require.False(t, errors.Is(err, ErrExecutionNotFound))
				require.False(t, errors.Is(err, ErrExecutionAbsenceUnconfirmed))
			default:
				require.ErrorIs(t, err, ErrExecutionNotFound)
				require.False(t, errors.Is(err, ErrExecutionAbsenceUnconfirmed))
			}
		})
	}
}
