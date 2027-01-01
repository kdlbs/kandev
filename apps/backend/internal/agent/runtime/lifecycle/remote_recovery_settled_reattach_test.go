package lifecycle

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"

	"go.uber.org/zap/zaptest/observer"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	agentruntime "github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

type settledHistoricalFixture struct {
	repo          *tasksqlite.Repository
	logs          *observer.ObservedLogs
	server        *httptest.Server
	row           *models.ExecutorRunning
	snapshot      *RemoteRecoverySnapshot
	sessionID     string
	executionID   string
	submissionID  string
	streamID      string
	incarnationID string
	prompts       atomic.Int32
}

func newSettledHistoricalFixture(t *testing.T) *settledHistoricalFixture {
	t.Helper()
	ctx := context.Background()
	repo, database := runOwnerTestRepository(t)
	const (
		taskID        = "task-settled-reattach"
		workspaceID   = "workspace-settled-reattach"
		environmentID = "environment-settled-reattach"
		executorID    = "executor-settled-reattach"
		sessionID     = "session-settled-reattach"
		executionID   = "execution-settled-reattach"
		incarnationID = "incarnation-settled-reattach"
		streamID      = "stream-settled-reattach"
		submissionID  = "submission-settled-reattach"
		agentctlID    = "agentctl-settled-reattach"
		nativeID      = "native-settled-reattach"
	)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Settled"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{
		ID: taskID, WorkspaceID: workspaceID, Title: "Settled reattach",
	}))
	require.NoError(t, repo.CreateTaskEnvironment(ctx, &models.TaskEnvironment{
		ID: environmentID, TaskID: taskID, OwnershipGeneration: 3,
		ExecutorType: string(models.ExecutorTypeRemoteDocker), ExecutorID: executorID,
		WorkspacePath: "/workspace/settled", Status: models.TaskEnvironmentStatusReady,
	}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, TaskEnvironmentID: environmentID,
		QueueIncarnationID: incarnationID, AgentExecutionID: executionID,
		State: models.TaskSessionStateRunning, StartedAt: time.Now().UTC(),
	}))
	require.NoError(t, repo.SetSessionMetadataKey(ctx, sessionID, models.SessionMetaKeyAgentDeliveryRecovery,
		models.AgentDeliveryRecovery{
			Phase: models.AgentDeliveryRecoverySettled, Revision: 4,
			SessionID: sessionID, AgentExecutionID: executionID,
			SubmissionID: submissionID, StreamID: streamID, IncarnationID: incarnationID,
			HarnessGeneration: 2, PromptGeneration: 3,
			UpdatedAt: time.Now().UTC().Add(-time.Minute),
		}))
	require.NoError(t, repo.CreateHarnessSessionGeneration(ctx, &models.HarnessSessionGeneration{
		SessionID: sessionID, IncarnationID: incarnationID, Generation: 2,
		NativeSessionID: nativeID, CreationReason: "initial",
		CreatedAt: time.Now().UTC().Add(-time.Minute), CommittedAt: time.Now().UTC().Add(-time.Minute),
	}))
	_, err := repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{
		ID: submissionID, SessionID: sessionID, IncarnationID: incarnationID,
		HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: "payload-hash-settled",
		Payload: []byte("original prompt"), State: models.DeliverySubmissionCompleted,
		Outcome: "completed", CreatedAt: time.Now().UTC().Add(-time.Minute),
	})
	require.NoError(t, err)
	_, err = database.ExecContext(ctx, `INSERT INTO agent_delivery_cursors
		(stream_id, session_id, incarnation_id, harness_generation, received_sequence,
		 projected_sequence, remote_high_water, updated_at)
		VALUES (?, ?, ?, ?, 1, 1, 1, ?)`,
		streamID, sessionID, incarnationID, 2, time.Now().UTC())
	require.NoError(t, err)
	metadata := map[string]interface{}{
		MetadataKeyRemoteDockerAgentctlInstanceID: agentctlID,
		MetadataKeyTaskEnvironmentID:              environmentID,
		MetadataKeyDeliveryStreamID:               streamID,
		MetadataKeyDeliveryIncarnationID:          incarnationID,
		MetadataKeyDeliveryHarnessGeneration:      int64(2),
	}
	row := &models.ExecutorRunning{
		ID: sessionID, SessionID: sessionID, TaskID: taskID,
		ExecutionProfileID: "profile-settled", ExecutorID: executorID,
		AgentExecutionID: executionID, Runtime: agentruntime.RuntimeRemoteDocker,
		Status: models.ExecutorRunningStatusRunning, ContainerID: "container-settled",
		Resumable: true, ResumeToken: "resume-settled", WorktreePath: "/workspace/settled",
		Metadata: metadata, CreatedAt: time.Now().UTC().Add(-time.Minute), UpdatedAt: time.Now().UTC(),
	}
	require.NoError(t, repo.UpsertExecutorRunning(ctx, row))
	storedRow, err := repo.GetExecutorRunningBySessionID(ctx, sessionID)
	require.NoError(t, err)
	snapshot := &RemoteRecoverySnapshot{
		TaskID: taskID, SessionID: sessionID, SessionState: models.TaskSessionStateRunning,
		AgentExecutionID: executionID, Runtime: string(agentruntime.RuntimeRemoteDocker),
		RouteState: "active", TaskWorkspaceID: workspaceID,
		TaskEnvironmentID: environmentID, EnvironmentOwnerTaskID: taskID,
		EnvironmentOwnershipGen: 3, EnvironmentExecutorType: string(models.ExecutorTypeRemoteDocker),
		EnvironmentExecutorID: executorID, EnvironmentStatus: "ready",
		RecoverySourcePresent: true, RecoverableDeliveryPending: false,
		RecoveryPhase:       models.AgentDeliveryRecoverySettled,
		RecoveryExecutionID: executionID, RecoverySubmissionID: submissionID,
		RecoveryStreamID: streamID, RecoveryIncarnationID: incarnationID,
		RecoveryHarnessGeneration: 2, RecoveryRevision: 4,
	}
	fixture := &settledHistoricalFixture{
		repo: repo, row: storedRow, snapshot: snapshot,
		sessionID: sessionID, executionID: executionID,
		submissionID: submissionID, streamID: streamID, incarnationID: incarnationID,
	}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer settled-token" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/agent/session":
			_ = json.NewEncoder(w).Encode(agentctl.AgentSessionAssociation{
				InstanceID: agentctlID, SessionID: sessionID, IncarnationID: incarnationID,
				HarnessGeneration: 2, NativeSessionID: nativeID,
				AgentStatus: agentProcessStatusRunning,
			})
		case "/api/v1/agent/delivery":
			_ = json.NewEncoder(w).Encode(agentctl.DeliveryStatus{
				StorageCapability: journal.StorageCapability{Version: journal.CurrentVersion, Durable: true},
				SessionID:         sessionID, IncarnationID: incarnationID,
				HarnessGeneration: 2, StreamID: streamID,
				Stream: &journal.Stream{
					SessionID: sessionID, IncarnationID: incarnationID,
					HarnessGeneration: 2, StreamID: streamID, HighWater: 1, FirstRetained: 1,
				},
			})
		case "/api/v1/agent/delivery/stream/ack":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/agent/stream", "/api/v1/workspace/stream":
			conn, err := (&websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		case "/api/v1/workspace/poll-mode", "/api/v1/mcp/refresh-catalog":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/stop":
			_ = json.NewEncoder(w).Encode(map[string]bool{"success": true})
		default:
			if r.URL.Path == "/api/v1/agent/prompt" || r.URL.Path == "/api/v1/agent/submissions" {
				fixture.prompts.Add(1)
			}
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fixture.server.Close)
	return fixture
}

func (f *settledHistoricalFixture) manager(t *testing.T) *Manager {
	t.Helper()
	host, portText, err := net.SplitHostPort(f.server.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	backend := &task08DetailedRecoveryBackend{
		MockExecutor: &MockExecutor{name: executor.NameRemoteDocker},
		recoveryResult: func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
			require.Len(t, records, 1)
			record := records[0]
			client := agentctl.NewClient(host, port, newTestLogger(),
				agentctl.WithExecutionID(f.executionID), agentctl.WithAuthToken("settled-token"))
			return []*ExecutorInstance{{
				InstanceID: f.executionID, TaskID: record.TaskID, SessionID: f.sessionID,
				RuntimeName: agentruntime.RuntimeRemoteDocker, WorkspacePath: "/workspace/settled",
				AgentProfileID: record.ExecutionProfileID, Client: client,
				Metadata: cloneRemoteRecoveryRecord(record).Metadata,
			}}, nil, nil
		},
	}
	log, logs := newObservedRecoveryManagerLogger(t)
	f.logs = logs
	registry := NewExecutorRegistry(log)
	registry.Register(backend)
	mgr := NewManager(newTestRegistry(), &MockEventBus{}, registry, &MockCredentialsManager{}, &MockProfileResolver{}, nil,
		ExecutorFallbackWarn, "", log)
	cleanupManagerStopCh(t, mgr)
	mgr.SetExecutorRunningWriter(f.repo)
	mgr.SetAgentDeliveryRepository(f.repo)
	mgr.workspaceInfoProvider = &task08RemoteSnapshotProvider{
		snapshots: map[string]*RemoteRecoverySnapshot{f.sessionID: f.snapshot},
	}
	mgr.SetPassthroughLookup(alwaysNotPassthrough)
	mgr.SetRecoveryDeadline(time.Second)
	t.Cleanup(func() { _ = mgr.Stop() })
	return mgr
}

func (f *settledHistoricalFixture) attempt(t *testing.T, mgr *Manager) bool {
	t.Helper()
	ctx := context.Background()
	row, err := f.repo.GetExecutorRunningBySessionID(ctx, f.sessionID)
	require.NoError(t, err)
	entry := mgr.queueRemoteRecovery(row, nil)
	require.NotNil(t, entry)
	require.True(t, mgr.beginRemoteRecovery(entry))
	entry.snapshot = f.snapshot
	mgr.attachRemoteRecovery(ctx, entry, f.snapshot)
	mgr.finishRemoteRecoveryAttempt(entry)
	_, tracked := mgr.executionStore.Get(f.executionID)
	return tracked
}

func insertSettledHistorySubmission(
	t *testing.T,
	f *settledHistoricalFixture,
	id string,
	state models.DeliverySubmissionState,
	createdAt time.Time,
) {
	t.Helper()
	_, err := f.repo.PrepareAgentDeliverySubmission(context.Background(), &models.AgentDeliverySubmission{
		ID: id, SessionID: f.sessionID, IncarnationID: f.incarnationID,
		HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: "hash-" + id,
		Payload: []byte(id), State: state, Outcome: "prompt_dispatch_failed", CreatedAt: createdAt,
	})
	require.NoError(t, err)
}

func insertSettledHistoryResolution(
	t *testing.T,
	f *settledHistoricalFixture,
	id string,
	submissionID string,
	generation int64,
	incarnationID string,
	action string,
	consumer string,
	resolvedAt *time.Time,
) {
	t.Helper()
	at := time.Now().UTC()
	_, err := f.repo.DB().ExecContext(context.Background(), `
		INSERT INTO session_recovery_blocks
			(id, session_id, incarnation_id, expected_generation, reason, state,
			 consumer_reference, delivery_submission_id, authorized_action,
			 created_at, updated_at, resolved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, f.sessionID, incarnationID, generation, "unknown_prompt_outcome", models.RecoveryBlockResolved,
		consumer, submissionID, action, at, at, resolvedAt)
	require.NoError(t, err)
}

func TestRemoteSettledReattach(t *testing.T) {
	t.Run("ordered history", checkOrderedHistory)
	t.Run("live settled owner reattaches across two restarts without new dispatch", func(t *testing.T) {
		fixture := newSettledHistoricalFixture(t)
		for attempt := 1; attempt <= 2; attempt++ {
			mgr := fixture.manager(t)
			require.True(t, fixture.attempt(t, mgr), "attempt %d must track the original live execution", attempt)
			require.NoError(t, mgr.recoveryGuard.CheckLaunchAllowed(fixture.sessionID), "attempt %d must clear the pending guard", attempt)
			require.Nil(t, mgr.pendingRemoteRecoveryForSession(fixture.sessionID))
			execution, ok := mgr.executionStore.Get(fixture.executionID)
			require.True(t, ok)
			require.Equal(t, fixture.executionID, execution.ID)
			require.Equal(t, agentruntime.RuntimeRemoteDocker, execution.RuntimeName)
			submission, err := fixture.repo.GetAgentDeliverySubmission(context.Background(), fixture.submissionID)
			require.NoError(t, err)
			require.Equal(t, models.DeliverySubmissionCompleted, submission.State)
			require.Equal(t, "payload-hash-settled", submission.PayloadHash)
			cursor, err := fixture.repo.GetAgentDeliveryCursor(context.Background(), fixture.streamID)
			require.NoError(t, err)
			require.EqualValues(t, 1, cursor.ProjectedSequence)
			require.Zero(t, fixture.prompts.Load(), "historical reattach must not dispatch a prompt")
		}
	})

	t.Run("variant is accepted or stays guarded", func(t *testing.T) {
		for _, test := range []struct {
			name   string
			want   bool
			mutate func(*settledHistoricalFixture)
		}{
			{name: "valid historical omission", want: true},
			{
				name: "older resolved dispatch failures remain valid",
				want: true,
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-1",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-4*time.Hour))
					insertSettledHistorySubmission(t, f, "prior-2",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-3*time.Hour))
					resolved1 := now.Add(-2 * time.Hour)
					resolved2 := now.Add(-90 * time.Minute)
					insertSettledHistoryResolution(t, f, "prior-1-resolution", "prior-1", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved1)
					insertSettledHistoryResolution(t, f, "prior-2-resolution", "prior-2", 2,
						f.incarnationID, "resume", "", &resolved2)
				},
			},
			{
				name: "older resolved dispatch failure with waiting state remains valid",
				want: true,
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-waiting",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved := now.Add(-time.Hour)
					insertSettledHistoryResolution(t, f, "prior-waiting-resolution", "prior-waiting", 2,
						f.incarnationID, "resume", "", &resolved)
					_, err := f.repo.DB().ExecContext(context.Background(),
						`UPDATE task_sessions SET state = ? WHERE id = ?`,
						models.TaskSessionStateWaitingForInput, f.sessionID)
					require.NoError(t, err)
					f.snapshot.SessionState = models.TaskSessionStateWaitingForInput
				},
			},
			{
				name: "unresolved interrupted submission remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					insertSettledHistorySubmission(t, f, "prior-unresolved",
						models.DeliverySubmissionInterruptedUnknown, time.Now().UTC().Add(-2*time.Hour))
				},
			},
			{
				name: "interrupted submission with open block remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-open",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					_, err := f.repo.DB().ExecContext(context.Background(), `
						INSERT INTO session_recovery_blocks
							(id, session_id, incarnation_id, expected_generation, reason, state,
							 consumer_reference, delivery_submission_id, authorized_action, created_at, updated_at)
						VALUES ('prior-open-block', ?, ?, 2, 'unknown_prompt_outcome', ?, 'agent_delivery', 'prior-open', '', ?, ?)`,
						f.sessionID, f.incarnationID, models.RecoveryBlockOpen, now, now)
					require.NoError(t, err)
				},
			},
			{
				name: "ambiguous duplicate resolutions remain guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-duplicate",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved1 := now.Add(-time.Hour)
					resolved2 := now.Add(-90 * time.Minute)
					insertSettledHistoryResolution(t, f, "prior-duplicate-1", "prior-duplicate", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved1)
					insertSettledHistoryResolution(t, f, "prior-duplicate-2", "prior-duplicate", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved2)
				},
			},
			{
				name: "conflicting resolved action remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-stop",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved := now.Add(-time.Hour)
					insertSettledHistoryResolution(t, f, "prior-stop-resolution", "prior-stop", 2,
						f.incarnationID, "stop", "agent_delivery", &resolved)
				},
			},
			{
				name: "unrelated consumer resolution remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-consumer",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved := now.Add(-time.Hour)
					insertSettledHistoryResolution(t, f, "prior-consumer-resolution", "prior-consumer", 2,
						f.incarnationID, "resume", "workspace_recovery", &resolved)
				},
			},
			{
				name: "mismatched generation resolution remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-generation",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved := now.Add(-time.Hour)
					insertSettledHistoryResolution(t, f, "prior-generation-resolution", "prior-generation", 3,
						f.incarnationID, "resume", "agent_delivery", &resolved)
				},
			},
			{
				name: "resolution newer than pinned prompt remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-newer-resolution",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-2*time.Hour))
					resolved := now.Add(time.Minute)
					insertSettledHistoryResolution(t, f, "prior-newer-resolution-block", "prior-newer-resolution", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved)
				},
			},
			{
				name: "resolution before prior submission remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-before-created",
						models.DeliverySubmissionInterruptedUnknown, now.Add(-5*time.Minute))
					resolved := now.Add(-10 * time.Minute)
					insertSettledHistoryResolution(t, f, "prior-before-created-block", "prior-before-created", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved)
				},
			},
			{
				name: "newer interrupted submission remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					insertSettledHistorySubmission(t, f, "prior-newer-submission",
						models.DeliverySubmissionInterruptedUnknown, now.Add(time.Minute))
					resolved := now.Add(time.Minute)
					insertSettledHistoryResolution(t, f, "prior-newer-submission-block", "prior-newer-submission", 2,
						f.incarnationID, "resume", "agent_delivery", &resolved)
				},
			},
			{
				name: "pending phase remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					f.snapshot.RecoveryPhase = models.AgentDeliveryRecoveryReconnecting
					f.snapshot.RecoverableDeliveryPending = true
				},
			},
			{
				name: "changed revision remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					f.snapshot.RecoveryRevision = 5
				},
			},
			{
				name: "missing terminal submission remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					_, err := f.repo.DB().ExecContext(context.Background(),
						`UPDATE agent_delivery_submissions SET state = ? WHERE id = ?`,
						models.DeliverySubmissionDispatching, f.submissionID)
					require.NoError(t, err)
				},
			},
			{
				name: "null payload retirement timestamp is not used as proof",
				want: true,
				mutate: func(f *settledHistoricalFixture) {
					_, err := f.repo.DB().ExecContext(context.Background(),
						`UPDATE agent_delivery_submissions SET payload = x'', payload_pruned_at = ? WHERE id = ?`,
						time.Now().UTC(), f.submissionID)
					require.NoError(t, err)
				},
			},
			{
				name: "missing cursor remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					_, err := f.repo.DB().ExecContext(context.Background(),
						`DELETE FROM agent_delivery_cursors WHERE stream_id = ?`, f.streamID)
					require.NoError(t, err)
				},
			},
			{
				name: "incomplete projected coverage remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					_, err := f.repo.DB().ExecContext(context.Background(),
						`UPDATE agent_delivery_cursors SET received_sequence = 0, projected_sequence = 0 WHERE stream_id = ?`,
						f.streamID)
					require.NoError(t, err)
				},
			},
			{
				name: "open turn remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					now := time.Now().UTC()
					require.NoError(t, f.repo.CreateTurn(context.Background(), &models.Turn{
						ID: "turn-settled", TaskID: "task-settled-reattach",
						TaskSessionID: f.sessionID, StartedAt: now, CreatedAt: now, UpdatedAt: now,
					}))
				},
			},
			{
				name: "open recovery block remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					require.NoError(t, f.repo.UpsertSessionRecoveryBlock(context.Background(), &models.SessionRecoveryBlock{
						ID: "block-settled", SessionID: f.sessionID, IncarnationID: f.incarnationID,
						ExpectedGeneration: 2, Reason: "delivery_unknown_prompt",
						State: models.RecoveryBlockOpen, ConsumerReference: "agent_delivery",
						CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
					}))
				},
			},
			{
				name: "newer uncertain submission remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					_, err := f.repo.PrepareAgentDeliverySubmission(context.Background(), &models.AgentDeliverySubmission{
						ID: "submission-newer", SessionID: f.sessionID, IncarnationID: f.incarnationID,
						HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: "hash-newer",
						Payload: []byte("newer"), State: models.DeliverySubmissionDispatching,
					})
					require.NoError(t, err)
				},
			},
			{
				name: "newer harness generation remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					require.NoError(t, f.repo.CreateHarnessSessionGeneration(context.Background(), &models.HarnessSessionGeneration{
						SessionID: f.sessionID, IncarnationID: f.incarnationID, Generation: 3,
						NativeSessionID: "native-newer", CreationReason: "initial",
						CreatedAt: time.Now().UTC(), CommittedAt: time.Now().UTC(),
					}))
				},
			},
			{
				name: "changed session owner remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					f.snapshot.AgentExecutionID = "execution-foreign"
					f.snapshot.RecoveryExecutionID = "execution-foreign"
				},
			},
			{
				name: "changed task owner remains guarded",
				mutate: func(f *settledHistoricalFixture) {
					f.snapshot.TaskID = "task-foreign"
				},
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				fixture := newSettledHistoricalFixture(t)
				if test.mutate != nil {
					test.mutate(fixture)
				}
				mgr := fixture.manager(t)
				got := fixture.attempt(t, mgr)
				require.Equal(t, test.want, got)
				if !test.want {
					require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(fixture.sessionID), ErrSessionRecoveryGuarded,
						"ambiguous historical omission must preserve the owner guard and Stop reachability")
					require.NotNil(t, mgr.pendingRemoteRecoveryForSession(fixture.sessionID))
				}
			})
		}
	})
}
