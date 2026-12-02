package lifecycle

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// The table describes native Resume settlement. ACP-first retirement (R)
// seals non-terminal or interrupted-unknown journal work while leaving SQL
// states for the atomic settlement transaction. Terminal SQL or journal labels
// need their own verified terminal evidence, so they block (B).
func TestNativeResumeCrossStoreStateDisposition(t *testing.T) {
	states := []string{"prepared", "accepted", "dispatching", "interrupted_unknown"}
	model := []string{
		"RRRR", // SQL prepared
		"RRRR", // SQL accepted
		"RRRR", // SQL dispatching
		"RRRR", // SQL interrupted_unknown
	}
	for sqlIndex, sqlState := range states {
		for peerIndex, peerState := range states {
			t.Run(sqlState+"/"+peerState, func(t *testing.T) {
				ctx := context.Background()
				store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
				require.NoError(t, err)
				t.Cleanup(func() { _ = store.Close() })
				peer := journal.Submission{ID: "prompt:queue:interrupted", SessionID: "session", IncarnationID: "incarnation",
					HarnessGeneration: 2, StreamID: "stream", Hash: "immutable-hash", Payload: []byte("old instruction"), State: journal.SubmissionState(peerState)}
				_, err = store.PutSubmission(ctx, peer)
				require.NoError(t, err)
				repo, _ := runOwnerTestRepository(t)
				require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: "task", Title: "State model"}))
				require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: "session", TaskID: "task", QueueIncarnationID: "incarnation"}))
				_, err = repo.PrepareAgentDeliverySubmission(ctx, &models.AgentDeliverySubmission{ID: peer.ID, SessionID: peer.SessionID,
					IncarnationID: peer.IncarnationID, HarnessGeneration: 2, OwnerGeneration: 2, PayloadHash: peer.Hash, Payload: peer.Payload, State: models.DeliverySubmissionState(sqlState)})
				require.NoError(t, err)
				manager := newTestManager(t)
				manager.SetAgentDeliveryRepository(repo)
				execution := &AgentExecution{ID: "replacement", SessionID: "session", ACPSessionID: "saved-native", DeliveryIncarnationID: "incarnation",
					DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream", agentctl: nativeResumeJournalPeer(t, store, false)}
				execution.setSessionInitialized(true)
				require.NoError(t, manager.executionStore.Add(execution))
				err = manager.AcknowledgeNativeResumeDelivery(ctx, "session")
				disposition := model[sqlIndex][peerIndex]
				if disposition == 'B' {
					require.Error(t, err)
				} else {
					require.NoError(t, err)
				}
				stored, err := store.GetSubmission(ctx, peer.ID)
				require.NoError(t, err)
				require.Equal(t, disposition == 'R', stored.Retired)
				expectedPeerState := journal.SubmissionState(peerState)
				if disposition == 'R' {
					expectedPeerState = journal.SubmissionInterruptedUnknown
				}
				require.Equal(t, expectedPeerState, stored.State)
				require.Equal(t, peer.Payload, stored.Payload)
				require.Equal(t, peer.Hash, stored.Hash)
				require.Zero(t, stored.TerminalSequence)
				row, err := repo.GetAgentDeliverySubmission(ctx, peer.ID)
				require.NoError(t, err)
				expectedSQLState := models.DeliverySubmissionState(sqlState)
				if disposition == 'R' && sqlState == "dispatching" && peerState == "interrupted_unknown" {
					expectedSQLState = models.DeliverySubmissionInterruptedUnknown
				}
				require.Equal(t, expectedSQLState, row.State)
				require.Zero(t, row.TerminalSequence)
				if disposition == 'R' {
					require.NoError(t, manager.AcknowledgeNativeResumeDelivery(ctx, "session"), "repeated recovery must converge")
					require.Empty(t, execution.deliverySubmissionIDSnapshot(), "old queue instruction cannot become current work")
				}
			})
		}
	}
}
