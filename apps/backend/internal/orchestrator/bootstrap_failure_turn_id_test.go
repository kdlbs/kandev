package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type bootstrapFailureTurnRepoStub struct {
	Repository *sqliterepo.Repository

	session    *models.TaskSession
	getCalls   int
	casMisses  int
	casCalls   int
	recorded   *models.TaskSession
	onGetAfter func(call int, session *models.TaskSession)
}

func (r *bootstrapFailureTurnRepoStub) GetTaskSession(_ context.Context, _ string) (*models.TaskSession, error) {
	r.getCalls++
	if r.onGetAfter != nil {
		r.onGetAfter(r.getCalls, r.session)
	}
	copySession := *r.session
	copySession.Metadata = cloneSessionMetadata(r.session.Metadata)
	return &copySession, nil
}

func (r *bootstrapFailureTurnRepoStub) UpdateTaskSessionIfCurrentSnapshot(
	_ context.Context,
	session *models.TaskSession,
	_ models.TaskSessionState,
	_ time.Time,
	metadata map[string]any,
) (bool, error) {
	r.casCalls++
	if r.casCalls <= r.casMisses {
		r.session.UpdatedAt = r.session.UpdatedAt.Add(time.Millisecond)
		return false, nil
	}
	updated := *session
	updated.Metadata = cloneSessionMetadata(metadata)
	r.session = &updated
	r.recorded = &updated
	return true, nil
}

func TestRecordBootstrapFailureTurnID_RetriesPastTransientSnapshotChurn(t *testing.T) {
	baseErr := models.LastAgentError{
		Message:    "The agent could not start.",
		OccurredAt: time.Date(2026, 12, 25, 18, 56, 59, 0, time.UTC),
		Scope:      "session",
		Phase:      "bootstrap",
		AttemptID:  "resume-1",
	}
	stub := &bootstrapFailureTurnRepoStub{
		session: &models.TaskSession{
			ID:        "session-1",
			State:     models.TaskSessionStateFailed,
			UpdatedAt: time.Date(2026, 12, 25, 18, 56, 59, 0, time.UTC),
			Metadata: map[string]any{
				models.SessionMetaKeyLastAgentError: baseErr,
			},
		},
		casMisses: 4,
	}
	svc := &Service{repo: newRepoDouble(stub)}
	withTurn := baseErr
	withTurn.TurnID = "turn-1"

	err := svc.recordBootstrapFailureTurnID(context.Background(), "session-1", withTurn)
	require.NoError(t, err)
	assert.Equal(t, 5, stub.casCalls)
	require.NotNil(t, stub.recorded)
	saved, ok := models.LoadLastAgentError(stub.recorded.Metadata)
	require.True(t, ok)
	assert.Equal(t, "turn-1", saved.TurnID)
}

func TestRecordBootstrapFailureTurnID_StopsImmediatelyWhenStampChanges(t *testing.T) {
	baseErr := models.LastAgentError{
		Message:    "The agent could not start.",
		OccurredAt: time.Date(2026, 12, 25, 18, 56, 59, 0, time.UTC),
		Scope:      "session",
		Phase:      "bootstrap",
		AttemptID:  "resume-1",
	}
	superseded := baseErr
	superseded.Message = "A different agent failure."
	superseded.OccurredAt = baseErr.OccurredAt.Add(time.Second)
	stub := &bootstrapFailureTurnRepoStub{
		session: &models.TaskSession{
			ID:        "session-1",
			State:     models.TaskSessionStateFailed,
			UpdatedAt: time.Date(2026, 12, 25, 18, 56, 59, 0, time.UTC),
			Metadata: map[string]any{
				models.SessionMetaKeyLastAgentError: superseded,
			},
		},
	}
	svc := &Service{repo: newRepoDouble(stub)}
	withTurn := baseErr
	withTurn.TurnID = "turn-1"

	err := svc.recordBootstrapFailureTurnID(context.Background(), "session-1", withTurn)
	require.ErrorContains(t, err, "bootstrap failure changed before its turn owner was recorded")
	assert.Equal(t, 0, stub.casCalls)
}
