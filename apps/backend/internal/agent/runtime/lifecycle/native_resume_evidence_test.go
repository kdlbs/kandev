package lifecycle

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestNativeResumeSettlesIncompleteSQLHistory(t *testing.T) {
	for _, condition := range []string{"missing", "hash", "incarnation", "generation", "session", "live SQL", "SQL unavailable", "SQL repository missing", "already retired"} {
		t.Run(condition, func(t *testing.T) {
			ctx := context.Background()
			store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
			require.NoError(t, err)
			t.Cleanup(func() { _ = store.Close() })
			peer := journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation",
				HarnessGeneration: 2, StreamID: "stream", Hash: "hash", State: journal.SubmissionInterruptedUnknown}
			peer.Retired = condition == "already retired"
			_, err = store.PutSubmission(ctx, peer)
			require.NoError(t, err)
			sql := &models.AgentDeliverySubmission{ID: peer.ID, SessionID: peer.SessionID, IncarnationID: peer.IncarnationID,
				HarnessGeneration: int64(peer.HarnessGeneration), PayloadHash: peer.Hash, State: models.DeliverySubmissionInterruptedUnknown}
			switch condition {
			case "missing":
				sql.ID = "sql-only"
			case "hash":
				sql.PayloadHash = "different"
			case "incarnation":
				sql.IncarnationID = "different"
			case "generation":
				sql.HarnessGeneration = 1
			case "session":
				sql.SessionID = "different"
			case "live SQL":
				sql.State = models.DeliverySubmissionAccepted
			}
			repository := &adoptionDeliveryRepository{submissions: map[string]*models.AgentDeliverySubmission{sql.ID: sql}}
			if condition == "SQL unavailable" {
				repository.listErr = errors.New("SQL unavailable")
			}
			manager := newTestManager(t)
			originalState := sql.State
			manager.streamManager.setAgentDeliveryRepository(repository)
			if condition == "SQL repository missing" {
				manager.streamManager.setAgentDeliveryRepository(nil)
			}
			execution := &AgentExecution{ID: "execution", SessionID: "session",
				DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream",
				agentctl: nativeResumeJournalPeer(t, store, false)}
			execution.setACPSessionID("native")
			execution.setSessionInitialized(true)
			require.NoError(t, manager.executionStore.Add(execution))
			err = manager.AcknowledgeNativeResumeDelivery(ctx, execution.SessionID)
			if condition == "SQL unavailable" {
				require.Error(t, err, "an unavailable SQL inventory must not be treated as empty history")
				return
			}
			require.NoError(t, err)
			retained, err := store.GetSubmission(ctx, peer.ID)
			require.NoError(t, err)
			require.True(t, retained.Retired)
			require.Equal(t, originalState, repository.submissions[sql.ID].State, "lifecycle retirement must not rewrite SQL history")
		})
	}
}

func TestNativeResumeAllowsHistoricalSettledTurns(t *testing.T) {
	tests := []struct {
		name       string
		history    journal.Submission
		historySQL models.DeliverySubmissionState
	}{
		{name: "completed turn", history: journal.Submission{
			ID: "history", SessionID: "session", IncarnationID: "incarnation",
			HarnessGeneration: 2, StreamID: "stream", Hash: "history-hash",
			State: journal.SubmissionCompleted, TerminalEventRetained: true, TerminalSequence: 1,
		}, historySQL: models.DeliverySubmissionCompleted},
		{name: "previously recovered turn", history: journal.Submission{
			ID: "history", SessionID: "session", IncarnationID: "incarnation",
			HarnessGeneration: 2, StreamID: "stream", Hash: "history-hash",
			State: journal.SubmissionInterruptedUnknown, Retired: true,
		}, historySQL: models.DeliverySubmissionInterruptedUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
			require.NoError(t, err)
			t.Cleanup(func() { _ = store.Close() })
			_, err = store.PutSubmission(ctx, tt.history)
			require.NoError(t, err)
			current := journal.Submission{ID: "current", SessionID: "session", IncarnationID: "incarnation",
				HarnessGeneration: 2, StreamID: "stream", Hash: "current-hash",
				State: journal.SubmissionDispatching, Payload: []byte("current prompt")}
			_, err = store.PutSubmission(ctx, current)
			require.NoError(t, err)
			repository := &adoptionDeliveryRepository{submissions: map[string]*models.AgentDeliverySubmission{
				tt.history.ID: {ID: tt.history.ID, SessionID: tt.history.SessionID,
					IncarnationID: tt.history.IncarnationID, HarnessGeneration: 2,
					PayloadHash: tt.history.Hash, State: tt.historySQL,
					TerminalStreamID: "stream", TerminalSequence: 1},
				current.ID: {ID: current.ID, SessionID: current.SessionID,
					IncarnationID: current.IncarnationID, HarnessGeneration: 2,
					PayloadHash: current.Hash, State: models.DeliverySubmissionDispatching},
			}}
			manager := newTestManager(t)
			manager.SetAgentDeliveryRepository(repository)
			execution := &AgentExecution{ID: "execution", SessionID: "session",
				DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream",
				agentctl: nativeResumeJournalPeer(t, store, false)}
			execution.setACPSessionID("native")
			execution.setSessionInitialized(true)
			require.NoError(t, manager.executionStore.Add(execution))
			require.NoError(t, manager.AcknowledgeNativeResumeDelivery(ctx, execution.SessionID))
			retired, err := store.GetSubmission(ctx, current.ID)
			require.NoError(t, err)
			require.True(t, retired.Retired)
			require.Equal(t, journal.SubmissionInterruptedUnknown, retired.State)
			proof, err := manager.GetNativeResumeDeliveryEvidence(ctx, execution.SessionID)
			require.NoError(t, err)
			require.NotNil(t, proof)
			require.True(t, proof.ACPFirst)
		})
	}
}

func TestNativeResumeTerminalSQLHistoryRequiresProof(t *testing.T) {
	ctx := context.Background()
	store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	peer := journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 2, StreamID: "stream", Hash: "hash", Payload: []byte("prompt"),
		State: journal.SubmissionInterruptedUnknown}
	_, err = store.PutSubmission(ctx, peer)
	require.NoError(t, err)
	repository := &adoptionDeliveryRepository{submissions: map[string]*models.AgentDeliverySubmission{
		peer.ID: {ID: peer.ID, SessionID: peer.SessionID, IncarnationID: peer.IncarnationID,
			HarnessGeneration: 2, PayloadHash: peer.Hash, State: models.DeliverySubmissionCompleted,
			Outcome: string(models.DeliverySubmissionCompleted)},
	}}
	manager := newTestManager(t)
	manager.SetAgentDeliveryRepository(repository)
	execution := &AgentExecution{ID: "execution", SessionID: "session",
		DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream",
		agentctl: nativeResumeJournalPeer(t, store, false)}
	execution.setACPSessionID("native")
	execution.setSessionInitialized(true)
	require.NoError(t, manager.executionStore.Add(execution))
	err = manager.AcknowledgeNativeResumeDelivery(ctx, execution.SessionID)
	require.Error(t, err, "an unproven terminal SQL label for current work must block ACP-first settlement")
}
