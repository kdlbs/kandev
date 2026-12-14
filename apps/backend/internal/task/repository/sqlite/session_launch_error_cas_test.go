package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestSetSessionMetadataKeyIfStampIsAtomicAndPreservesOtherKeys(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedForMsgTest(t, repo, "session-cas-write-task", "session-cas-write", "turn-cas-write")
	ctx := context.Background()
	if err := repo.SetSessionMetadataKey(ctx, "session-cas-write", "other_key", "keep me"); err != nil {
		t.Fatalf("seed session metadata: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, "session-cas-write", models.SessionMetaKeyLastAgentError, models.LastAgentError{
		Message:    "old error",
		OccurredAt: time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC),
		StampValue: "old-stamp",
	}); err != nil {
		t.Fatalf("seed session error: %v", err)
	}

	stored, err := repo.SetSessionMetadataKeyIfStamp(ctx, "session-cas-write", models.SessionMetaKeyLastAgentError, "old-stamp", models.LastAgentError{
		Message:    "new error",
		OccurredAt: time.Date(2026, 8, 20, 10, 0, 0, 0, time.UTC),
		StampValue: "new-stamp",
	})
	if err != nil {
		t.Fatalf("stamped session write: %v", err)
	}
	if !stored {
		t.Fatal("current session error was not replaced")
	}

	stored, err = repo.SetSessionMetadataKeyIfStamp(ctx, "session-cas-write", models.SessionMetaKeyLastAgentError, "old-stamp", models.LastAgentError{
		Message:    "stale error",
		OccurredAt: time.Date(2026, 8, 20, 11, 0, 0, 0, time.UTC),
		StampValue: "stale-stamp",
	})
	if err != nil {
		t.Fatalf("stale stamped session write: %v", err)
	}
	if stored {
		t.Fatal("stale session write replaced the newer error")
	}

	session, err := repo.GetTaskSession(ctx, "session-cas-write")
	if err != nil {
		t.Fatalf("load session: %v", err)
	}
	lastError, ok := models.LoadLastAgentError(session.Metadata)
	if !ok || lastError.Stamp() != "new-stamp" {
		t.Fatalf("session error = %#v, want new-stamp", lastError)
	}
	if session.Metadata["other_key"] != "keep me" {
		t.Fatalf("other session metadata = %#v, want preserved value", session.Metadata["other_key"])
	}
}

func TestRemoveSessionMetadataKeyIfStampDoesNotEraseNewerError(t *testing.T) {
	repo := newRepoForSessionTests(t)
	seedForMsgTest(t, repo, "task-session-error-cas", "session-error-cas", "turn-error-cas")
	ctx := context.Background()
	if err := repo.SetSessionMetadataKey(ctx, "session-error-cas", "last_agent_error", map[string]interface{}{
		"message":     "new error",
		"stamp":       "new-stamp",
		"occurred_at": "2026-08-19T00:00:00Z",
	}); err != nil {
		t.Fatalf("seed session error: %v", err)
	}

	removed, err := repo.RemoveSessionMetadataKeyIfStamp(ctx, "session-error-cas", "last_agent_error", "old-stamp")
	if err != nil {
		t.Fatalf("RemoveSessionMetadataKeyIfStamp: %v", err)
	}
	if removed {
		t.Fatal("stale stamp removed a newer session error")
	}

	removed, err = repo.RemoveSessionMetadataKeyIfStamp(ctx, "session-error-cas", "last_agent_error", "new-stamp")
	if err != nil {
		t.Fatalf("RemoveSessionMetadataKeyIfStamp with current stamp: %v", err)
	}
	if !removed {
		t.Fatal("current stamp did not remove the session error")
	}
}

func TestCommitBootstrapFailureIfCurrentExecutionGuardsStateExecutionAndStamp(t *testing.T) {
	tests := []struct {
		name          string
		seedError     *models.LastAgentError
		expectedStamp string
		seedExecution string
		commitExec    string
		expectedState models.TaskSessionState
		wantChanged   bool
	}{
		{
			name:          "absent error",
			seedExecution: "exec-current",
			commitExec:    "exec-current",
			expectedState: models.TaskSessionStateStarting,
			wantChanged:   true,
		},
		{
			name:          "unchanged stamp",
			seedError:     &models.LastAgentError{Message: "old", OccurredAt: time.Date(2026, 9, 11, 10, 0, 0, 0, time.UTC), StampValue: "old-stamp"},
			expectedStamp: "old-stamp",
			seedExecution: "exec-current",
			commitExec:    "exec-current",
			expectedState: models.TaskSessionStateStarting,
			wantChanged:   true,
		},
		{
			name:          "successor execution",
			seedExecution: "exec-successor",
			commitExec:    "exec-old",
			expectedState: models.TaskSessionStateStarting,
			wantChanged:   false,
		},
		{
			name:          "state changed",
			seedExecution: "exec-current",
			commitExec:    "exec-current",
			expectedState: models.TaskSessionStateRunning,
			wantChanged:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			seedForMsgTest(t, repo, "task-bootstrap-atomic", "session-bootstrap-atomic", "turn-bootstrap-atomic")
			ctx := context.Background()
			if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_sessions SET state = ?, metadata = ? WHERE id = ?`),
				string(models.TaskSessionStateStarting), `{}`, "session-bootstrap-atomic"); err != nil {
				t.Fatalf("seed session state: %v", err)
			}
			if tt.seedError != nil {
				if err := repo.SetSessionMetadataKey(ctx, "session-bootstrap-atomic", models.SessionMetaKeyLastAgentError, *tt.seedError); err != nil {
					t.Fatalf("seed session error: %v", err)
				}
			}
			if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
				ID: "session-bootstrap-atomic", SessionID: "session-bootstrap-atomic", TaskID: "task-bootstrap-atomic",
				AgentExecutionID: tt.seedExecution,
			}); err != nil {
				t.Fatalf("seed execution: %v", err)
			}

			changed, _, err := repo.CommitBootstrapFailureIfCurrentExecution(
				ctx,
				"task-bootstrap-atomic",
				"session-bootstrap-atomic",
				tt.commitExec,
				tt.expectedState,
				tt.expectedStamp,
				models.LastAgentError{Message: "new", OccurredAt: time.Date(2026, 9, 11, 11, 0, 0, 0, time.UTC), StampValue: "new-stamp"},
			)
			if err != nil {
				t.Fatalf("commit bootstrap failure: %v", err)
			}
			if changed != tt.wantChanged {
				t.Fatalf("changed = %t, want %t", changed, tt.wantChanged)
			}
			session, err := repo.GetTaskSession(ctx, "session-bootstrap-atomic")
			if err != nil {
				t.Fatalf("load session: %v", err)
			}
			if tt.wantChanged {
				if session.State != models.TaskSessionStateFailed || session.ErrorMessage != "new" {
					t.Fatalf("committed session = %+v, want FAILED/new", session)
				}
				value, ok := models.LoadLastAgentError(session.Metadata)
				if !ok || value.Stamp() != "new-stamp" {
					t.Fatalf("committed error = %+v, found=%t", value, ok)
				}
				return
			}
			if session.State != models.TaskSessionStateStarting {
				t.Fatalf("rejected session state = %q, want STARTING", session.State)
			}
			if value, ok := models.LoadLastAgentError(session.Metadata); ok && value.Stamp() == "new-stamp" {
				t.Fatal("rejected bootstrap failure replaced session error")
			}
		})
	}
}

func seedWorkflowReplacementAttachFailureDestination(
	t *testing.T, repo *Repository, taskID, sessionID string,
) *models.TaskSession {
	t.Helper()
	seedForMsgTest(t, repo, taskID, sessionID, "turn-"+sessionID)
	ctx := context.Background()
	if _, err := repo.db.Exec(repo.db.Rebind(`
		UPDATE task_sessions
		SET state = ?, is_primary = 0, route_generation = ?
		WHERE id = ?
	`), string(models.TaskSessionStateCreated), 3, sessionID); err != nil {
		t.Fatalf("seed replacement state: %v", err)
	}
	if err := repo.SetSessionMetadataKey(ctx, sessionID, "other_key", "keep me"); err != nil {
		t.Fatalf("seed unrelated metadata: %v", err)
	}
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("load replacement: %v", err)
	}
	return session
}

func TestCommitWorkflowReplacementAttachFailure(t *testing.T) {
	ctx := context.Background()
	errorValue := models.LastAgentError{
		Message:    "The replacement workspace could not be attached.",
		OccurredAt: time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC),
		Scope:      models.ErrorScopeSession,
		Phase:      models.LaunchErrorPhaseBootstrap,
		Code:       models.LaunchErrorCategoryGenericLaunchFailure,
		StampValue: "attach-failure-stamp",
	}
	tests := []struct {
		name            string
		mutate          func(t *testing.T, repo *Repository, taskID, sessionID string)
		queueOverride   string
		generationDelta int64
		wantChanged     bool
	}{
		{name: "accepts the unstarted destination", wantChanged: true},
		{
			name: "rejects a primary destination",
			mutate: func(t *testing.T, repo *Repository, _, sessionID string) {
				if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_sessions SET is_primary = 1 WHERE id = ?`), sessionID); err != nil {
					t.Fatalf("promote destination: %v", err)
				}
			},
		},
		{
			name: "rejects a started destination",
			mutate: func(t *testing.T, repo *Repository, _, sessionID string) {
				if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE task_sessions SET state = ? WHERE id = ?`), string(models.TaskSessionStateStarting), sessionID); err != nil {
					t.Fatalf("start destination: %v", err)
				}
			},
		},
		{
			name: "rejects a persisted start attempt",
			mutate: func(t *testing.T, repo *Repository, _, sessionID string) {
				if err := repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyAgentStartAttemptID, "attempt-new"); err != nil {
					t.Fatalf("seed start attempt: %v", err)
				}
			},
		},
		{
			name: "rejects a parking handoff",
			mutate: func(t *testing.T, repo *Repository, _, sessionID string) {
				if err := repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyWorkflowParking, models.WorkflowParking{
					Stamp: "park-1", ParkedAt: time.Now().UTC(), SourceSessionID: "source-session",
				}); err != nil {
					t.Fatalf("seed parking handoff: %v", err)
				}
			},
		},
		{
			name: "rejects an existing error",
			mutate: func(t *testing.T, repo *Repository, _, sessionID string) {
				if err := repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyLastAgentError, models.LastAgentError{
					Message: "prior failure", OccurredAt: time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC), StampValue: "prior-stamp",
				}); err != nil {
					t.Fatalf("seed existing error: %v", err)
				}
			},
		},
		{
			name: "rejects a registered execution owner",
			mutate: func(t *testing.T, repo *Repository, taskID, sessionID string) {
				if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
					ID: sessionID, SessionID: sessionID, TaskID: taskID, AgentExecutionID: "execution-new",
				}); err != nil {
					t.Fatalf("seed execution owner: %v", err)
				}
			},
		},
		{name: "rejects a stale queue incarnation", queueOverride: "incarnation-stale"},
		{name: "rejects a changed route generation", generationDelta: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepoForSessionTests(t)
			const taskID, sessionID = "task-replacement-attach", "session-replacement-attach"
			destination := seedWorkflowReplacementAttachFailureDestination(t, repo, taskID, sessionID)
			if tt.mutate != nil {
				tt.mutate(t, repo, taskID, sessionID)
			}
			before, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			queueIncarnationID := destination.QueueIncarnationID
			if tt.queueOverride != "" {
				queueIncarnationID = tt.queueOverride
			}

			changed, updatedAt, err := repo.CommitWorkflowReplacementAttachFailure(
				ctx, taskID, sessionID, queueIncarnationID,
				destination.RouteGeneration+tt.generationDelta, errorValue,
			)
			require.NoError(t, err)
			require.Equal(t, tt.wantChanged, changed)
			stored, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			if !tt.wantChanged {
				require.Equal(t, before.State, stored.State)
				require.Empty(t, stored.ErrorMessage)
				require.Nil(t, stored.CompletedAt)
				if current, ok := models.LoadLastAgentError(stored.Metadata); ok {
					require.NotEqual(t, errorValue.Stamp(), current.Stamp(), "rejected write replaced the session error")
				}
				return
			}
			require.False(t, updatedAt.IsZero())
			require.Equal(t, models.TaskSessionStateFailed, stored.State)
			require.Equal(t, errorValue.Message, stored.ErrorMessage)
			require.NotNil(t, stored.CompletedAt)
			require.Equal(t, "keep me", stored.Metadata["other_key"])
			persisted, ok := models.LoadLastAgentError(stored.Metadata)
			require.True(t, ok)
			require.Equal(t, errorValue.Stamp(), persisted.Stamp())
			require.Equal(t, models.ErrorScopeSession, persisted.Scope)
			require.Equal(t, models.LaunchErrorPhaseBootstrap, persisted.Phase)

			duplicate, _, err := repo.CommitWorkflowReplacementAttachFailure(
				ctx, taskID, sessionID, destination.QueueIncarnationID,
				destination.RouteGeneration, errorValue,
			)
			require.NoError(t, err)
			require.False(t, duplicate, "duplicate delivery must be rejected after the first commit")
			reloaded, err := repo.GetTaskSession(ctx, sessionID)
			require.NoError(t, err)
			retained, ok := models.LoadLastAgentError(reloaded.Metadata)
			require.True(t, ok)
			require.Equal(t, errorValue.Stamp(), retained.Stamp(), "duplicate delivery replaced the first failure stamp")
		})
	}
}

func TestCommitBootstrapFailureIfCurrentAttemptRejectsSameExecutionRetry(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	seedForMsgTest(t, repo, "task-bootstrap-attempt", "session-bootstrap-attempt", "turn-bootstrap-attempt")
	require.NoError(t, repo.UpdateTaskSessionState(ctx, "session-bootstrap-attempt", models.TaskSessionStateStarting, ""))
	require.NoError(t, repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "runtime-bootstrap-attempt", SessionID: "session-bootstrap-attempt", TaskID: "task-bootstrap-attempt",
		AgentExecutionID: "execution-shared",
	}))
	oldAttempt, err := repo.GetTaskSession(ctx, "session-bootstrap-attempt")
	require.NoError(t, err)
	require.NoError(t, repo.UpdateSessionMetadata(ctx, oldAttempt.ID, map[string]interface{}{
		models.SessionMetaKeyAgentStartAttemptID: "attempt-old",
	}))

	// A retry can keep the same executor identity and STARTING state while it
	// replaces the persisted start-attempt identity.
	newAttempt, err := repo.GetTaskSession(ctx, oldAttempt.ID)
	require.NoError(t, err)
	newAttempt.ErrorMessage = "new start attempt owns this session"
	require.NoError(t, repo.UpdateTaskSession(ctx, newAttempt))
	require.NoError(t, repo.UpdateSessionMetadata(ctx, newAttempt.ID, map[string]interface{}{
		models.SessionMetaKeyAgentStartAttemptID: "attempt-new",
	}))

	changed, _, err := repo.CommitBootstrapFailureIfCurrentAttempt(
		ctx,
		"task-bootstrap-attempt",
		"session-bootstrap-attempt",
		"execution-shared",
		models.TaskSessionStateStarting,
		"",
		"attempt-old",
		models.LastAgentError{Message: "stale attempt failed", StampValue: "stale-attempt"},
	)
	require.NoError(t, err)
	require.False(t, changed, "execution equality must not admit a stale same-execution failure")

	stored, err := repo.GetTaskSession(ctx, oldAttempt.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateStarting, stored.State)
	require.Equal(t, "new start attempt owns this session", stored.ErrorMessage)
	_, found := models.LoadLastAgentError(stored.Metadata)
	require.False(t, found, "stale attempt must not persist its failure projection")
}
