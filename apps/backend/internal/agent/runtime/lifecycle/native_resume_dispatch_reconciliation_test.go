package lifecycle

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestNativeResumeReconcilesJournalUnknownSQLDispatch(t *testing.T) {
	for _, scenario := range []string{"abandoned", "queue origin", "completed without terminal", "failed without terminal", "cancelled without terminal", "completed with terminal sequence", "completed with retained terminal", "hash conflict", "completed hash conflict", "peer still dispatching", "independent work", "unknown missing peer", "unknown peer hash conflict", "dispatching missing peer", "prepared missing peer", "accepted missing peer", "unknown newer generation missing peer"} {
		t.Run(scenario, func(t *testing.T) {
			ctx := context.Background()
			journalPath := filepath.Join(t.TempDir(), "delivery.bbolt")
			store, err := journal.Open(journal.Config{Path: journalPath})
			require.NoError(t, err)
			t.Cleanup(func() { _ = store.Close() })
			peer := journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2, StreamID: "stream", Hash: "original-hash", Payload: []byte("original prompt"), State: journal.SubmissionInterruptedUnknown}
			if scenario == "queue origin" {
				peer.ID = "prompt:queue:interrupted"
			}
			if scenario == "peer still dispatching" {
				peer.State = journal.SubmissionDispatching
			}
			switch scenario {
			case "completed without terminal", "completed with terminal sequence", "completed with retained terminal", "completed hash conflict":
				peer.State = journal.SubmissionCompleted
			case "failed without terminal":
				peer.State = journal.SubmissionFailed
			case "cancelled without terminal":
				peer.State = journal.SubmissionCancelled
			}
			if scenario == "completed with terminal sequence" {
				peer.TerminalSequence = 1
			}
			if scenario == "completed with retained terminal" {
				peer.TerminalEventRetained = true
			}
			strictRetire := scenario == "abandoned" || scenario == "queue origin" || scenario == "completed without terminal" || scenario == "failed without terminal" || scenario == "cancelled without terminal"
			acpFirstRetire := scenario == "hash conflict" || scenario == "completed hash conflict" ||
				scenario == "independent work" || scenario == "unknown peer hash conflict" ||
				scenario == "peer still dispatching" ||
				scenario == "unknown missing peer" || scenario == "dispatching missing peer" ||
				scenario == "prepared missing peer" || scenario == "accepted missing peer"
			canRetire := strictRetire || acpFirstRetire
			missingPeer := scenario == "unknown missing peer" || scenario == "dispatching missing peer" || scenario == "prepared missing peer" || scenario == "accepted missing peer" || scenario == "unknown newer generation missing peer"
			if !missingPeer {
				_, err = store.PutSubmission(ctx, peer)
				require.NoError(t, err)
			}
			repo, _ := runOwnerTestRepository(t)
			require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "Native recovery"}))
			require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", QueueIncarnationID: "incarnation"}))
			hash := peer.Hash
			if scenario == "hash conflict" || scenario == "completed hash conflict" || scenario == "unknown peer hash conflict" {
				hash = "different-hash"
			}
			backendState := models.DeliverySubmissionDispatching
			generation, ownerGeneration := int64(2), int64(2)
			switch scenario {
			case "unknown missing peer", "unknown peer hash conflict":
				backendState = models.DeliverySubmissionInterruptedUnknown
			case "unknown newer generation missing peer":
				backendState = models.DeliverySubmissionInterruptedUnknown
				generation, ownerGeneration = 3, 3
			case "prepared missing peer":
				backendState = models.DeliverySubmissionPrepared
			case "accepted missing peer":
				backendState = models.DeliverySubmissionAccepted
			}
			_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{ID: peer.ID, SessionID: peer.SessionID, IncarnationID: peer.IncarnationID, HarnessGeneration: generation, OwnerGeneration: ownerGeneration, PayloadHash: hash, Payload: peer.Payload, State: backendState})
			require.NoError(t, err)
			if scenario == "independent work" {
				_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{ID: "independent", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: "independent", Payload: []byte("independent"), State: models.DeliverySubmissionAccepted})
				require.NoError(t, err)
			}
			manager := newTestManager(t)
			manager.SetAgentDeliveryRepository(repo)
			execution := &AgentExecution{ID: "replacement", SessionID: "session", ACPSessionID: "original-native", DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream", agentctl: nativeResumeJournalPeer(t, store, false)}
			execution.setSessionInitialized(true)
			require.NoError(t, manager.executionStore.Add(execution))
			err = manager.AcknowledgeNativeResumeDelivery(ctx, "session")
			if canRetire {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			if scenario == "unknown newer generation missing peer" {
				var reasoner interface{ DeliveryRecoveryRefusalReason() string }
				require.ErrorAs(t, err, &reasoner)
				require.Equal(t, DeliveryRecoveryRefusalGenerationSuperseded, reasoner.DeliveryRecoveryRefusalReason())
			}
			submission, err := repo.GetAgentDeliverySubmission(ctx, peer.ID)
			require.NoError(t, err)
			expected := backendState
			if strictRetire {
				expected = models.DeliverySubmissionInterruptedUnknown
				if backendState == models.DeliverySubmissionDispatching {
					require.Equal(t, "unknown", submission.Outcome)
				}
			}
			require.Equal(t, expected, submission.State)
			require.Zero(t, submission.TerminalSequence)
			require.Equal(t, peer.Payload, submission.Payload)
			stored, err := store.GetSubmission(ctx, peer.ID)
			if missingPeer && scenario != "unknown peer hash conflict" && scenario != "unknown missing peer" {
				require.ErrorIs(t, err, journal.ErrSubmissionNotFound,
					"ACP-first settlement does not fabricate a missing journal record")
			} else {
				require.NoError(t, err)
				require.Equal(t, canRetire, stored.Retired)
			}
			if !missingPeer || scenario == "unknown missing peer" {
				expectedPeerState := peer.State
				if stored.Retired {
					switch peer.State {
					case journal.SubmissionPrepared, journal.SubmissionAccepted, journal.SubmissionDispatching:
						expectedPeerState = journal.SubmissionInterruptedUnknown
					}
				}
				require.Equal(t, expectedPeerState, stored.State)
			}
			if !missingPeer {
				require.Equal(t, peer.TerminalSequence, stored.TerminalSequence)
				require.Equal(t, peer.TerminalEventRetained, stored.TerminalEventRetained)
			}
			require.Equal(t, "original-native", execution.ACPSessionID)
		})
	}
}

func TestNativeResumeMissingPeerRetirementUsesClosedRefusalReasons(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{name: "owner mismatch", err: journal.ErrOwnerMismatch, want: DeliveryRecoveryRefusalNativeIdentityMismatch},
		{name: "busy dispatcher", err: journal.ErrSubmissionState, want: DeliveryRecoveryRefusalLiveWork},
		{name: "hash conflict", err: journal.ErrSubmissionConflict, want: DeliveryRecoveryRefusalPeerRecordMismatch},
		{name: "http owner mismatch", err: &agentctl.DeliveryHTTPError{Body: `{"code":"OWNER_MISMATCH"}`}, want: DeliveryRecoveryRefusalNativeIdentityMismatch},
		{name: "http live work", err: &agentctl.DeliveryHTTPError{Body: `{"code":"SUBMISSION_STATE"}`}, want: DeliveryRecoveryRefusalLiveWork},
		{name: "http conflict", err: &agentctl.DeliveryHTTPError{Body: `{"code":"SUBMISSION_CONFLICT"}`}, want: DeliveryRecoveryRefusalPeerRecordMismatch},
		{name: "unavailable", err: errors.New("peer unavailable"), want: DeliveryRecoveryRefusalPeerRecordMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, nativeResumeMissingPeerRefusalReason(tc.err))
		})
	}
}
