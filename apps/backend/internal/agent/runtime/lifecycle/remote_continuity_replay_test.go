package lifecycle

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/executor"
	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentruntime"
	"github.com/kandev/kandev/internal/task/models"
)

func testRemoteContinuityReplayRecovery(t *testing.T) {
	const (
		sessionOne     = "session-continuity-replay"
		taskOne        = "task-continuity-replay"
		executionOne   = "execution-continuity-replay"
		incarnationOne = "incarnation-continuity-replay"
		streamOne      = "incarnation-continuity-replay:g3"
		sessionTwo     = "session-continuity-other"
		taskTwo        = "task-continuity-other"
		executionTwo   = "execution-continuity-other"
		incarnationTwo = "incarnation-continuity-other"
		streamTwo      = "incarnation-continuity-other:g5"
		messageCount   = 1000
	)
	repo := newContinuityReplayRepository()
	streamA := continuityReplayStream(sessionOne, incarnationOne, streamOne, "native-continuity-replay", 3, messageCount, true)
	streamB := continuityReplayStream(sessionTwo, incarnationTwo, streamTwo, "native-continuity-other", 5, 5, true)
	repo.addStream(streamA, 3, "native-continuity-replay")
	repo.addStream(streamB, 5, "native-continuity-other")
	server := newContinuityReplayServer(t)
	server.addPeer(executionOne, &continuityReplayPeer{
		association: agentctl.AgentSessionAssociation{
			InstanceID: executionOne, SessionID: sessionOne,
			IncarnationID: incarnationOne, HarnessGeneration: 3,
			NativeSessionID: "native-continuity-replay", AgentStatus: agentProcessStatusRunning,
		},
		stream: streamA, events: continuityReplayEvents(t, streamA, messageCount, true),
		dropAtRequest: 2, rejectAck: true, projected: repo.projectedCount,
	})
	server.addPeer(executionTwo, &continuityReplayPeer{
		association: agentctl.AgentSessionAssociation{
			InstanceID: executionTwo, SessionID: sessionTwo,
			IncarnationID: incarnationTwo, HarnessGeneration: 5,
			NativeSessionID: "native-continuity-other", AgentStatus: agentProcessStatusRunning,
		},
		stream: streamB, events: continuityReplayEvents(t, streamB, 5, true),
		rejectAck: true, projected: repo.projectedCount,
	})
	rowA := &models.ExecutorRunning{
		ID: sessionOne, SessionID: sessionOne, TaskID: taskOne,
		AgentExecutionID: executionOne, Runtime: agentruntime.RuntimeSprites,
		ExecutionProfileID: "profile-continuity-replay", Status: models.ExecutorRunningStatusReady,
		Metadata: map[string]interface{}{
			MetadataKeyOriginalWorkspacePath: "/workspace",
			MetadataKeyTaskEnvironmentID:     "environment-" + taskOne,
		},
	}
	rowB := &models.ExecutorRunning{
		ID: sessionTwo, SessionID: sessionTwo, TaskID: taskTwo,
		AgentExecutionID: executionTwo, Runtime: agentruntime.RuntimeSprites,
		ExecutionProfileID: "profile-continuity-other", Status: models.ExecutorRunningStatusReady,
		Metadata: map[string]interface{}{
			MetadataKeyOriginalWorkspacePath: "/workspace",
			MetadataKeyTaskEnvironmentID:     "environment-" + taskTwo,
		},
	}
	dispatchCount := 1
	buildManager := func() (*Manager, *remoteRecoveryRetry) {
		backend := &task08DetailedRecoveryBackend{MockExecutor: &MockExecutor{name: executor.NameSprites}}
		backend.recoveryResult = func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
			require.Len(t, records, 1)
			record := records[0]
			require.Equal(t, sessionOne, record.SessionID)
			client := server.client(record.AgentExecutionID, record.SessionID)
			return []*ExecutorInstance{{
				InstanceID: record.AgentExecutionID, TaskID: record.TaskID, SessionID: record.SessionID,
				RuntimeName: record.Runtime, WorkspacePath: "/workspace",
				AgentProfileID: record.ExecutionProfileID,
				Client:         client, Metadata: cloneRemoteRecoveryRecord(record).Metadata,
			}}, nil, nil
		}
		mgr, _ := task08ManagerWithBackend(t, backend)
		writer := &task08ExecutorInventoryWriter{
			invariantWriter: invariantWriter{prior: rowA},
			rows:            []*models.ExecutorRunning{rowA, rowB},
		}
		mgr.SetExecutorRunningWriter(writer)
		provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
			sessionOne: task08RemoteSnapshot(rowA),
			sessionTwo: task08RemoteSnapshot(rowB),
		}}
		mgr.workspaceInfoProvider = provider
		mgr.streamManager.setAgentDeliveryRepository(repo)
		entry := mgr.queueRemoteRecovery(rowA, provider.snapshots[sessionOne])
		require.NotNil(t, entry)
		return mgr, entry
	}

	firstMgr, firstEntry := buildManager()
	firstMgr.retryRemoteRecovery(context.Background(), firstEntry)
	require.Equal(t, int64(50), repo.projectedCount(streamOne),
		"the first catch-up page must commit its 50 frames before the simulated drop")
	require.Same(t, firstEntry, firstMgr.pendingRemoteRecoveryForSession(sessionOne),
		"a catch-up drop must preserve the retry owner and launch guard")
	require.ErrorIs(t, firstMgr.recoveryGuard.CheckLaunchAllowed(sessionOne), ErrSessionRecoveryGuarded)
	_, tracked := firstMgr.executionStore.Get(executionOne)
	require.False(t, tracked, "a dropped catch-up attempt must release its temporary execution")
	peerOne := server.peerSnapshot(executionOne)
	require.Zero(t, peerOne.ackHighWater, "the simulated restart happened before the journal acknowledged the 50 committed frames")
	require.Zero(t, peerOne.postSubmits)
	firstSequences := repo.projectedSequences(streamOne)
	require.Len(t, firstSequences, 50)
	for index, sequence := range firstSequences {
		require.Equal(t, int64(index+1), sequence)
	}
	require.Zero(t, repo.projectedCount(streamTwo), "the other session sharing the host must stay unchanged")
	require.Empty(t, server.peerSnapshot(executionTwo).replayRequests)
	require.Zero(t, server.peerSnapshot(executionTwo).ackHighWater)
	require.NoError(t, firstMgr.Stop())

	// Controller restart with the same SQL receipts and retained journal.
	server.setPeer(executionOne, func(peer *continuityReplayPeer) { peer.rejectAck = false })
	secondMgr, secondEntry := buildManager()
	t.Cleanup(func() { require.NoError(t, secondMgr.Stop()) })
	replayStart := len(server.peerSnapshot(executionOne).replayRequests)
	secondMgr.retryRemoteRecovery(context.Background(), secondEntry)
	replayRequests := server.peerSnapshot(executionOne).replayRequests
	require.Greater(t, len(replayRequests), replayStart)
	require.Equal(t, uint64(50), replayRequests[replayStart],
		"the restarted controller must resume from the SQL projected receipt rather than zero")
	for _, after := range replayRequests[replayStart:] {
		require.GreaterOrEqual(t, after, uint64(50), "no replay may re-request committed history")
	}
	require.Equal(t, int64(messageCount), repo.projectedCount(streamOne))
	sequences := repo.projectedSequences(streamOne)
	require.Len(t, sequences, messageCount)
	seen := make(map[int64]bool, messageCount)
	for index, sequence := range sequences {
		require.Equal(t, int64(index+1), sequence, "replayed output must stay ordered and contiguous")
		require.False(t, seen[sequence], "sequence %d projected twice", sequence)
		seen[sequence] = true
	}
	terminal := repo.projectedEvent(streamOne, messageCount)
	require.NotNil(t, terminal)
	require.True(t, terminal.Terminal)
	require.Equal(t, 1, countTerminalProjections(sequences, messageCount))
	require.Nil(t, secondMgr.pendingRemoteRecoveryForSession(sessionOne))
	require.NoError(t, secondMgr.recoveryGuard.CheckLaunchAllowed(sessionOne))
	_, tracked = secondMgr.executionStore.Get(executionOne)
	require.True(t, tracked, "the verified restart must reattach the exact recorded execution")
	require.Eventually(t, func() bool {
		return server.peerSnapshot(executionOne).ackHighWater == messageCount
	}, 3*time.Second, 10*time.Millisecond, "the restarted controller must acknowledge committed contiguous output")
	require.Equal(t, dispatchCount, 1)
	require.Zero(t, server.peerSnapshot(executionOne).postSubmits,
		"recovery must never resend the prompt")
	require.Zero(t, repo.projectedCount(streamTwo))
	require.Empty(t, server.peerSnapshot(executionTwo).replayRequests)
	require.Zero(t, server.peerSnapshot(executionTwo).ackHighWater)
}

func testRemoteContinuityReplayFailures(t *testing.T) {
	t.Run("gap", func(t *testing.T) {
		const (
			sessionID, taskID, executionID = "session-gap", "task-gap", "execution-gap"
			incarnationID, streamID        = "incarnation-gap", "incarnation-gap:g2"
		)
		stream := continuityReplayStream(sessionID, incarnationID, streamID, "native-gap", 2, 100, true)
		repo := newContinuityReplayRepository()
		repo.addStream(stream, 2, "native-gap")
		// Seed receipts for sequences 1..50; the retained journal prunes 51..59.
		for index := 1; index <= 50; index++ {
			_, err := repo.ProjectAgentDeliveryEvent(context.Background(), &models.AgentDeliveryEvent{
				StreamID: streamID, SessionID: sessionID, IncarnationID: incarnationID,
				HarnessGeneration: 2, Sequence: int64(index), EventType: "plan", Payload: []byte(`{}`),
			}, nil)
			require.NoError(t, err)
		}
		server := newContinuityReplayServer(t)
		server.addPeer(executionID, &continuityReplayPeer{
			association: agentctl.AgentSessionAssociation{
				InstanceID: executionID, SessionID: sessionID,
				IncarnationID: incarnationID, HarnessGeneration: 2,
				NativeSessionID: "native-gap", AgentStatus: agentProcessStatusRunning,
			},
			stream: stream, events: continuityReplayEvents(t, stream, 100, true),
			firstRetained: 60, projected: repo.projectedCount,
		})
		manager := newAdoptionManager(repo)
		status := &agentctl.DeliveryStatus{
			StorageCapability: journal.StorageCapability{Version: journal.CurrentVersion, Durable: true},
			SessionID:         sessionID, IncarnationID: incarnationID,
			HarnessGeneration: 2, StreamID: streamID,
			Stream: &journal.Stream{
				SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 2,
				StreamID: streamID, HighWater: 100, FirstRetained: 60, Acknowledged: 0,
			},
		}
		execution := &AgentExecution{ID: executionID, TaskID: taskID, SessionID: sessionID}
		err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{
			InstanceID: executionID, SessionID: sessionID,
			RuntimeName: agentruntime.RuntimeSprites, DeliveryStatus: status,
		})
		require.ErrorIs(t, err, ErrAgentDeliveryHistoryGap,
			"a pruned interval must be reported as missing history")
		require.NotErrorIs(t, err, ErrDurableAdoptionIdentityMismatch)
		require.Equal(t, int64(50), repo.projectedCount(streamID),
			"the existing receipt must be preserved without a cursor leap")

		// Direct replay also refuses the pruned interval instead of jumping to the first retained event.
		client := server.client(executionID, sessionID)
		execution.DeliveryMode = DurableDeliveryV1
		execution.DeliveryStreamID = streamID
		execution.DeliveryIncarnationID = incarnationID
		execution.DeliveryHarnessGeneration = 2
		execution.DeliveryReplayCursor = 50
		execution.DeliveryDescriptor = status
		execution.agentctl = client
		streamManager := NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)
		streamManager.setAgentDeliveryRepository(repo)
		t.Cleanup(streamManager.Wait)
		err = streamManager.ReplayRecoveredDelivery(context.Background(), execution)
		require.ErrorIs(t, err, ErrAgentDeliveryHistoryGap)
		require.Equal(t, int64(50), repo.projectedCount(streamID))
	})

	t.Run("wrong-owner", func(t *testing.T) {
		const (
			sessionID, taskID, executionID = "session-wrong-owner", "task-wrong-owner", "execution-wrong-owner"
			incarnationID, streamID        = "incarnation-wrong-owner", "incarnation-wrong-owner:g2"
		)
		stream := continuityReplayStream(sessionID, incarnationID, streamID, "native-wrong-owner", 2, 3, true)
		repo := newContinuityReplayRepository()
		repo.addStream(stream, 2, "native-wrong-owner")
		server := newContinuityReplayServer(t)
		server.addPeer(executionID, &continuityReplayPeer{
			association: agentctl.AgentSessionAssociation{
				InstanceID: executionID, SessionID: sessionID,
				IncarnationID: incarnationID, HarnessGeneration: 2,
				NativeSessionID: "native-wrong-owner", AgentStatus: agentProcessStatusRunning,
			},
			stream: stream, events: continuityReplayEvents(t, stream, 3, true),
			statusMode: continuityStatusForeignOwner, projected: repo.projectedCount,
		})
		row := &models.ExecutorRunning{
			ID: sessionID, SessionID: sessionID, TaskID: taskID,
			AgentExecutionID: executionID, Runtime: agentruntime.RuntimeSprites,
			ExecutionProfileID: "profile-wrong-owner", Status: models.ExecutorRunningStatusReady,
			Metadata: map[string]interface{}{
				MetadataKeyOriginalWorkspacePath: "/workspace",
				MetadataKeyTaskEnvironmentID:     "environment-" + taskID,
			},
		}
		backend := &task08DetailedRecoveryBackend{MockExecutor: &MockExecutor{name: executor.NameSprites}}
		backend.recoveryResult = func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
			require.Len(t, records, 1)
			client := server.client(executionID, sessionID)
			return []*ExecutorInstance{{
				InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
				RuntimeName: agentruntime.RuntimeSprites, WorkspacePath: "/workspace",
				AgentProfileID: row.ExecutionProfileID,
				Client:         client, Metadata: cloneRemoteRecoveryRecord(row).Metadata,
			}}, nil, nil
		}
		manager := newAdoptionManager(repo)
		captureErr := func() error {
			client := server.client(executionID, sessionID)
			instance := &ExecutorInstance{
				InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
				RuntimeName: agentruntime.RuntimeSprites, Client: client,
				Metadata: cloneRemoteRecoveryRecord(row).Metadata,
			}
			return manager.captureAuthenticatedAgentSessionEvidence(context.Background(), instance)
		}()
		require.ErrorIs(t, captureErr, ErrDurableAdoptionIdentityMismatch)

		mgr, _ := task08ManagerWithBackend(t, backend)
		writer := &task08ExecutorInventoryWriter{invariantWriter: invariantWriter{prior: row}, rows: []*models.ExecutorRunning{row}}
		mgr.SetExecutorRunningWriter(writer)
		provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
			sessionID: task08RemoteSnapshot(row),
		}}
		mgr.workspaceInfoProvider = provider
		mgr.streamManager.setAgentDeliveryRepository(repo)
		entry := mgr.queueRemoteRecovery(row, provider.snapshots[sessionID])
		require.NotNil(t, entry)
		t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
		mgr.retryRemoteRecovery(context.Background(), entry)
		require.Same(t, entry, mgr.pendingRemoteRecoveryForSession(sessionID))
		require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(sessionID), ErrSessionRecoveryGuarded)
		_, tracked := mgr.executionStore.Get(executionID)
		require.False(t, tracked, "a mismatched owner must never be adopted")
		require.Zero(t, repo.projectedCount(streamID), "a mismatched owner must leave the receipt unchanged")
		require.Empty(t, backend.stopInstanceCalls, "a mismatched owner must never authorize replacement or cleanup")
		require.Equal(t, row.Metadata, writer.prior.Metadata, "the original owner binding must be preserved")
		require.Zero(t, server.peerSnapshot(executionID).postSubmits)
		require.Zero(t, server.peerSnapshot(executionID).ackHighWater)
	})

	t.Run("unavailable", func(t *testing.T) {
		for _, mode := range []string{
			continuityStatusMissingRoute, continuityStatusNotDurable, continuityStatusUnavailable,
		} {
			t.Run(mode, func(t *testing.T) {
				sessionID := "session-unavailable-" + mode
				taskID := "task-unavailable-" + mode
				executionID := "execution-unavailable-" + mode
				incarnationID := "incarnation-unavailable-" + mode
				streamID := incarnationID + ":g2"
				stream := continuityReplayStream(sessionID, incarnationID, streamID, "native-"+mode, 2, 5, true)
				repo := newContinuityReplayRepository()
				repo.addStream(stream, 2, "native-"+mode)
				server := newContinuityReplayServer(t)
				server.addPeer(executionID, &continuityReplayPeer{
					association: agentctl.AgentSessionAssociation{
						InstanceID: executionID, SessionID: sessionID,
						IncarnationID: incarnationID, HarnessGeneration: 2,
						NativeSessionID: "native-" + mode, AgentStatus: agentProcessStatusRunning,
					},
					stream: stream, events: continuityReplayEvents(t, stream, 5, true),
					statusMode: mode, projected: repo.projectedCount,
				})
				row := &models.ExecutorRunning{
					ID: sessionID, SessionID: sessionID, TaskID: taskID,
					AgentExecutionID: executionID, Runtime: agentruntime.RuntimeSprites,
					ExecutionProfileID: "profile-" + mode, Status: models.ExecutorRunningStatusReady,
					Metadata: map[string]interface{}{
						MetadataKeyOriginalWorkspacePath: "/workspace",
						MetadataKeyTaskEnvironmentID:     "environment-" + taskID,
						MetadataKeyDurableJournalPath:    "/root/.kandev/agentctl-journals/" + sessionID + "/delivery.bbolt",
						MetadataKeyDurableJournalOwnerID: sessionID,
						MetadataKeyDeliveryRetention:     DeliveryRetentionJournaled,
					},
				}
				client := server.client(executionID, sessionID)
				instance := &ExecutorInstance{
					InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
					RuntimeName: agentruntime.RuntimeSprites, Client: client,
					Metadata: cloneRemoteRecoveryRecord(row).Metadata,
				}
				manager := newAdoptionManager(repo)
				captureErr := manager.captureAuthenticatedAgentSessionEvidence(context.Background(), instance)
				require.ErrorIs(t, captureErr, ErrDurableAdoptionEvidenceUnavailable,
					"a previously journaled owner cannot silently downgrade to legacy acceptance")
				require.False(t, instance.DeliveryLegacyEvidence)
				require.False(t, instance.DeliveryHistoryUnverified)
				require.Nil(t, instance.DeliveryStatus)

				backend := &task08DetailedRecoveryBackend{MockExecutor: &MockExecutor{name: executor.NameSprites}}
				backend.recoveryResult = func(records []*models.ExecutorRunning) ([]*ExecutorInstance, map[string]RecoveryCandidateOutcome, error) {
					require.Len(t, records, 1)
					return []*ExecutorInstance{{
						InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
						RuntimeName: agentruntime.RuntimeSprites, WorkspacePath: "/workspace",
						AgentProfileID: row.ExecutionProfileID,
						Client:         server.client(executionID, sessionID),
						Metadata:       cloneRemoteRecoveryRecord(row).Metadata,
					}}, nil, nil
				}
				mgr, _ := task08ManagerWithBackend(t, backend)
				writer := &task08ExecutorInventoryWriter{invariantWriter: invariantWriter{prior: row}, rows: []*models.ExecutorRunning{row}}
				mgr.SetExecutorRunningWriter(writer)
				provider := &task08RemoteSnapshotProvider{snapshots: map[string]*RemoteRecoverySnapshot{
					sessionID: task08RemoteSnapshot(row),
				}}
				mgr.workspaceInfoProvider = provider
				mgr.streamManager.setAgentDeliveryRepository(repo)
				entry := mgr.queueRemoteRecovery(row, provider.snapshots[sessionID])
				require.NotNil(t, entry)
				t.Cleanup(func() { require.NoError(t, mgr.Stop()) })
				mgr.retryRemoteRecovery(context.Background(), entry)
				require.Same(t, entry, mgr.pendingRemoteRecoveryForSession(sessionID))
				require.ErrorIs(t, mgr.recoveryGuard.CheckLaunchAllowed(sessionID), ErrSessionRecoveryGuarded)
				_, tracked := mgr.executionStore.Get(executionID)
				require.False(t, tracked)
				require.Zero(t, repo.projectedCount(streamID),
					"a completion signal alone must not establish complete history")
				require.Empty(t, backend.stopInstanceCalls, "unavailable storage must not authorize replacement or cleanup")
				require.Equal(t, row.Metadata, writer.prior.Metadata)
				require.Zero(t, server.peerSnapshot(executionID).postSubmits)
				require.Zero(t, server.peerSnapshot(executionID).ackHighWater)
			})
		}

		t.Run("legacy-old-peer-limited", func(t *testing.T) {
			const (
				sessionID, taskID, executionID = "session-legacy-limited", "task-legacy-limited", "execution-legacy-limited"
				incarnationID                  = "incarnation-legacy-limited"
			)
			stream := continuityReplayStream(sessionID, incarnationID, incarnationID+":g2", "native-legacy", 2, 0, false)
			repo := newContinuityReplayRepository()
			repo.addGeneration(sessionID, incarnationID, 2, "native-legacy")
			server := newContinuityReplayServer(t)
			server.addPeer(executionID, &continuityReplayPeer{
				association: agentctl.AgentSessionAssociation{
					InstanceID: executionID, SessionID: sessionID,
					IncarnationID: incarnationID, HarnessGeneration: 2,
					NativeSessionID: "native-legacy", AgentStatus: agentProcessStatusRunning,
				},
				stream: stream, events: nil, statusMode: continuityStatusMissingRoute,
			})
			manager := newAdoptionManager(repo)
			instance := &ExecutorInstance{
				InstanceID: executionID, TaskID: taskID, SessionID: sessionID,
				RuntimeName: agentruntime.RuntimeSprites, Client: server.client(executionID, sessionID),
				Metadata: map[string]interface{}{MetadataKeySpriteName: "kandev-legacy"},
			}
			require.NoError(t, manager.captureAuthenticatedAgentSessionEvidence(context.Background(), instance))
			require.True(t, instance.DeliveryLegacyEvidence)
			require.True(t, instance.DeliveryHistoryUnverified,
				"legacy acceptance cannot prove retained journal coverage")
		})
	})
}

func countTerminalProjections(sequences []int64, terminal int64) int {
	count := 0
	for _, sequence := range sequences {
		if sequence == terminal {
			count++
		}
	}
	return count
}
