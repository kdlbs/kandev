package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/common/sessioncatalog"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type catalogSettlementFaultRepository struct {
	Repository                             *sqliterepo.Repository
	failSettle, failAvailability, failRead bool
}

func (r *catalogSettlementFaultRepository) GetTaskSession(ctx context.Context, sessionID string) (*models.TaskSession, error) {
	if r.failRead {
		return nil, errors.New("TOKEN=private-storage-detail")
	}
	return r.Repository.GetTaskSession(ctx, sessionID)
}

func (r *catalogSettlementFaultRepository) SettleSessionCatalogDiscovery(ctx context.Context, sessionID, executionID, profileID string, expected any, next sessioncatalog.Observation) (*sessioncatalog.Observation, error) {
	if r.failSettle {
		return nil, errors.New("TOKEN=private-storage-detail")
	}
	return r.Repository.SettleSessionCatalogDiscovery(ctx, sessionID, executionID, profileID, expected, next)
}

func (r *catalogSettlementFaultRepository) PersistSessionCatalogAvailability(ctx context.Context, sessionID string, owner sessioncatalog.Owner, result sessioncatalog.Discovery) (*sessioncatalog.ProviderCatalog, error) {
	if r.failAvailability {
		return nil, errors.New("TOKEN=private-storage-detail")
	}
	return r.Repository.PersistSessionCatalogAvailability(ctx, sessionID, owner, result)
}

func TestSessionCatalogSettlementFailureLogsCategoryOnly(t *testing.T) {
	for _, tc := range []struct {
		name, reason                           string
		failSettle, failAvailability, failRead bool
	}{
		{name: "settlement", reason: "settlement_failed", failSettle: true},
		{name: "availability", reason: "availability_failed", failAvailability: true},
		{name: "session read", reason: "session_read_failed", failRead: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "log-task", "log-session", models.TaskSessionStateIdle)
			session, err := repo.GetTaskSession(ctx, "log-session")
			require.NoError(t, err)
			session.ExecutionProfileID = "concrete-profile"
			require.NoError(t, repo.UpdateTaskSession(ctx, session))
			seedExecutorRunning(t, repo, session.ID, session.TaskID, "log-execution")
			running, err := repo.GetExecutorRunningBySessionID(ctx, session.ID)
			require.NoError(t, err)
			running.ExecutionProfileID = session.ExecutionProfileID
			require.NoError(t, repo.UpsertExecutorRunning(ctx, running))
			owner := sessioncatalog.Owner{ExecutionID: running.AgentExecutionID, AttemptID: "log-attempt", SourceGeneration: 1}
			_, err = repo.BeginSessionCatalogDiscovery(ctx, session.ID, session.ExecutionProfileID, owner, "strict")
			require.NoError(t, err)
			notice, err := repo.PublishSessionCatalog(ctx, session.ID, owner.ExecutionID, session.ExecutionProfileID, nil, sessioncatalog.Observation{Owner: owner, ProfileID: session.ExecutionProfileID, Digest: "host", Disposition: "host_candidates", Models: []sessioncatalog.Choice{{ID: "host-model"}}})
			require.NoError(t, err)
			require.NotNil(t, notice)
			service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			service.eventBus = bus.NewMemoryEventBus(testLogger())
			service.repo = newRepoDouble(&catalogSettlementFaultRepository{Repository: repo, failSettle: tc.failSettle, failAvailability: tc.failAvailability, failRead: tc.failRead})
			logCore, logs := observer.New(zap.WarnLevel)
			service.logger, err = logger.NewFromZap(zap.New(logCore))
			require.NoError(t, err)
			payload := &lifecycle.AgentStreamEventPayload{TaskID: session.TaskID, SessionID: session.ID, ExecutionID: owner.ExecutionID, AttemptID: owner.AttemptID, SessionSettingsSourceGeneration: owner.SourceGeneration, Data: &lifecycle.AgentStreamEventData{Type: streams.EventTypeSessionCatalogDiscovery, CatalogDiscovery: &sessioncatalog.Discovery{Outcome: "unsupported", Generation: 7}}}
			service.handleAgentStreamEvent(ctx, payload)
			failures := logs.FilterMessage("session catalog settlement failed").All()
			require.Len(t, failures, 1)
			fields := failures[0].ContextMap()
			require.Equal(t, tc.reason, fields["reason"])
			require.Equal(t, sessioncatalog.FailureCauseError, fields["cause"])
			require.Equal(t, session.TaskID, fields["task_id"])
			require.Equal(t, session.ID, fields["session_id"])
			require.Equal(t, owner.ExecutionID, fields["execution_id"])
			require.Equal(t, owner.AttemptID, fields["attempt_id"])
			for _, entry := range logs.All() {
				encoded, encodeErr := json.Marshal(entry.ContextMap())
				require.NoError(t, encodeErr)
				require.NotContains(t, entry.Message+string(encoded), "TOKEN")
			}
		})
	}
}

// A settlement for a session that no longer exists, or that belongs to
// another task, is a resolved outcome rather than a failure.
func TestSessionCatalogSettlementSessionAbsenceIsQuiet(t *testing.T) {
	for _, tc := range []struct{ name, taskID, sessionID string }{
		{name: "missing session", taskID: "quiet-task", sessionID: "missing-session"},
		{name: "task mismatch", taskID: "other-task", sessionID: "quiet-session"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := setupTestRepo(t)
			seedTaskAndSession(t, repo, "quiet-task", "quiet-session", models.TaskSessionStateIdle)
			service := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
			logCore, logs := observer.New(zap.WarnLevel)
			var err error
			service.logger, err = logger.NewFromZap(zap.New(logCore))
			require.NoError(t, err)
			payload := &lifecycle.AgentStreamEventPayload{TaskID: tc.taskID, SessionID: tc.sessionID, ExecutionID: "quiet-execution", AttemptID: "quiet-attempt", SessionSettingsSourceGeneration: 1, Data: &lifecycle.AgentStreamEventData{Type: streams.EventTypeSessionCatalogDiscovery, CatalogDiscovery: &sessioncatalog.Discovery{Outcome: "unsupported", Generation: 7}}}
			service.handleSessionCatalogDiscovery(ctx, payload)
			require.Empty(t, logs.FilterMessage("session catalog settlement failed").All())
		})
	}
}
