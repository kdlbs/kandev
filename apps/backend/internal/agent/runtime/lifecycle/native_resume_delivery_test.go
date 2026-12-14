package lifecycle

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/journal"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

type nativeDeliveryResumer interface {
	AcknowledgeNativeResumeDelivery(context.Context, string) error
}

func nativeResumeJournalPeer(t *testing.T, store *journal.Journal, rejectRetirement bool, beforeStatus ...func(context.Context) error) *agentctl.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v1/agent/delivery":
			if len(beforeStatus) > 0 {
				if err := beforeStatus[0](r.Context()); err != nil {
					http.Error(w, "status fixture unavailable", http.StatusServiceUnavailable)
					return
				}
			}
			status, err := store.RecoveryDescriptor(r.Context(), "session", "incarnation", 2, "stream")
			if err != nil {
				http.Error(w, "unavailable", http.StatusConflict)
				return
			}
			_ = json.NewEncoder(w).Encode(status)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/agent/delivery/successors":
			streams, err := store.ListSuccessorStreams(r.Context(), "session", "incarnation", 2)
			if err != nil {
				http.Error(w, "successor stream inventory unavailable", http.StatusConflict)
				return
			}
			_ = json.NewEncoder(w).Encode(streams)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/agent/delivery/stream/abandon":
			var stream journal.Stream
			if err := json.NewDecoder(r.Body).Decode(&stream); err != nil {
				http.Error(w, "invalid stream", http.StatusBadRequest)
				return
			}
			if err := store.AbandonStream(r.Context(), stream); err != nil {
				http.Error(w, "stream abandonment rejected", http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/agent/submissions":
			submissions, err := store.ListSubmissions(r.Context(), "session")
			if err != nil {
				http.Error(w, "unavailable", http.StatusConflict)
				return
			}
			_ = json.NewEncoder(w).Encode(submissions)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/agent/submissions/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/v1/agent/submissions/")
			submission, err := store.GetSubmission(r.Context(), id)
			if err != nil {
				http.Error(w, "submission not found", http.StatusNotFound)
				return
			}
			_ = json.NewEncoder(w).Encode(submission)
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/agent/submissions/") && strings.HasSuffix(r.URL.Path, "/retire"):
			if rejectRetirement {
				http.Error(w, "retirement rejected", http.StatusConflict)
				return
			}
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/v1/agent/submissions/"), "/retire")
			var missingPeer struct {
				SessionID         string `json:"session_id"`
				IncarnationID     string `json:"incarnation_id"`
				HarnessGeneration uint64 `json:"harness_generation"`
				StreamID          string `json:"stream_id"`
				Hash              string `json:"hash"`
			}
			var retirementErr error
			if err := json.NewDecoder(r.Body).Decode(&missingPeer); err == nil && missingPeer.Hash != "" {
				_, retirementErr = store.PutSubmission(r.Context(), journal.Submission{
					ID: id, SessionID: missingPeer.SessionID, IncarnationID: missingPeer.IncarnationID,
					HarnessGeneration: missingPeer.HarnessGeneration, StreamID: missingPeer.StreamID,
					Hash: missingPeer.Hash, State: journal.SubmissionInterruptedUnknown, Retired: true,
				})
			} else {
				_, retirementErr = store.RetireStaleSubmission(r.Context(), id, 2)
			}
			if retirementErr != nil {
				http.Error(w, "retirement rejected", http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected operation", http.StatusBadRequest)
		}
	}))
	t.Cleanup(server.Close)
	host, portText, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	return agentctl.NewClient(host, port, newTestLogger())
}

// @covers AC-PLATFORM-DURABLE-AGENT-DELIVERY-006.12
func TestNativeResumeAcknowledgesRealJournalBeforeNewWork(t *testing.T) {
	for _, condition := range []string{"interrupted", "earlier generation", "legacy failure", "live work", "retirement rejected", "uninitialized", "wrong incarnation"} {
		t.Run(condition, func(t *testing.T) {
			ctx := context.Background()
			store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
			require.NoError(t, err)
			t.Cleanup(func() { _ = store.Close() })
			original := journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2, StreamID: "stream", Hash: "hash", Payload: []byte("original prompt"), State: journal.SubmissionInterruptedUnknown}
			if condition == "earlier generation" {
				original.HarnessGeneration = 1
			}
			if condition == "legacy failure" {
				original.State = journal.SubmissionFailed
			}
			_, err = store.PutSubmission(ctx, original)
			require.NoError(t, err)
			if condition == "live work" {
				live := original
				live.ID, live.State = "live", journal.SubmissionAccepted
				_, err = store.PutSubmission(ctx, live)
				require.NoError(t, err)
			}
			mgr := newTestManager(t)
			repository := &adoptionDeliveryRepository{submissions: map[string]*models.AgentDeliverySubmission{
				original.ID: {ID: original.ID, SessionID: original.SessionID, IncarnationID: original.IncarnationID,
					HarnessGeneration: int64(original.HarnessGeneration), PayloadHash: original.Hash, State: models.DeliverySubmissionInterruptedUnknown},
			}}
			mgr.streamManager.setAgentDeliveryRepository(repository)
			execution := &AgentExecution{ID: "execution", SessionID: "session", ACPSessionID: "native-conversation", DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream", agentctl: nativeResumeJournalPeer(t, store, condition == "retirement rejected")}
			execution.setSessionInitialized(condition != "uninitialized")
			if condition == "wrong incarnation" {
				execution.DeliveryIncarnationID = "other"
			}
			require.NoError(t, mgr.executionStore.Add(execution))
			resumer, ok := any(mgr).(nativeDeliveryResumer)
			require.True(t, ok, "explicit native resume must reconcile the retained journal")
			err = resumer.AcknowledgeNativeResumeDelivery(ctx, execution.SessionID)
			retires := condition == "interrupted" || condition == "earlier generation" ||
				condition == "legacy failure" || condition == "live work"
			if retires {
				require.NoError(t, err)
			} else {
				require.Error(t, err)
			}
			stored, err := store.GetSubmission(ctx, original.ID)
			require.NoError(t, err)
			require.Equal(t, retires, stored.Retired)
			expectedState := original.State
			if condition == "live work" {
				expectedState = journal.SubmissionInterruptedUnknown
			}
			require.Equal(t, expectedState, stored.State)
			require.Equal(t, original.Payload, stored.Payload)
			if condition == "live work" {
				liveStored, liveErr := store.GetSubmission(ctx, "live")
				require.NoError(t, liveErr)
				require.True(t, liveStored.Retired)
				require.Equal(t, journal.SubmissionInterruptedUnknown, liveStored.State)
				require.Equal(t, []byte("original prompt"), liveStored.Payload)
				require.Equal(t, "hash", liveStored.Hash)
			}
			require.Equal(t, "native-conversation", execution.ACPSessionID)
			if stored.Retired {
				proof, err := mgr.GetNativeResumeDeliveryEvidence(ctx, execution.SessionID)
				require.NoError(t, err)
				require.Equal(t, execution.ACPSessionID, proof.NativeSessionID)
				require.Equal(t, execution.DeliveryStreamID, proof.StreamID)
				if !proof.ACPFirst {
					require.Len(t, proof.Submissions, 1)
					require.Equal(t, original.Hash, proof.Submissions[0].PayloadHash)
				}
				require.NoError(t, mgr.AcknowledgeNativeResumeDelivery(ctx, execution.SessionID), "repeated recovery must use retained evidence")
				status, err := execution.agentctl.GetDeliveryStatus(ctx, execution.DeliveryStreamID)
				require.NoError(t, err)
				require.NoError(t, newAdoptionManager(repository).restoreRecoveredSubmission(ctx, execution, status, repository, execution.agentctl))
				require.Empty(t, execution.deliverySubmissionIDSnapshot())
			}
		})
	}
}

func TestAcknowledgedUnknownHistorySurvivesDurableAdoption(t *testing.T) {
	ctx := context.Background()
	store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	repository := &adoptionDeliveryRepository{submissions: make(map[string]*models.AgentDeliverySubmission)}
	for _, id := range []string{"earlier", "interrupted"} {
		generation := uint64(2)
		if id == "earlier" {
			generation = 1
		}
		_, err = store.PutSubmission(ctx, journal.Submission{ID: id, SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: generation, StreamID: "stream", Hash: "hash", Payload: []byte("prompt"), State: journal.SubmissionInterruptedUnknown, Retired: true})
		require.NoError(t, err)
		repository.submissions[id] = &models.AgentDeliverySubmission{ID: id, SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: int64(generation), PayloadHash: "hash", State: models.DeliverySubmissionInterruptedUnknown}
	}
	client := nativeResumeJournalPeer(t, store, false)
	status, err := client.GetDeliveryStatus(ctx, "stream")
	require.NoError(t, err)
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{SessionID: "session", DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream"}
	require.NoError(t, manager.restoreRecoveredSubmission(ctx, execution, status, repository, client))
	require.Empty(t, execution.deliverySubmissionIDSnapshot())
}

func TestDurableAdoptionRejectsMismatchedRetirementEvidence(t *testing.T) {
	ctx := context.Background()
	store, err := journal.Open(journal.Config{Path: filepath.Join(t.TempDir(), "delivery.bbolt")})
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	_, err = store.PutSubmission(ctx, journal.Submission{ID: "interrupted", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2, Hash: "peer-hash", State: journal.SubmissionInterruptedUnknown, Retired: true})
	require.NoError(t, err)
	repository := &adoptionDeliveryRepository{submissions: map[string]*models.AgentDeliverySubmission{
		"interrupted": {ID: "interrupted", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2, PayloadHash: "different-sql-hash", State: models.DeliverySubmissionInterruptedUnknown},
	}}
	client := nativeResumeJournalPeer(t, store, false)
	status, err := client.GetDeliveryStatus(ctx, "stream")
	require.NoError(t, err)
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{SessionID: "session", DeliveryIncarnationID: "incarnation", DeliveryHarnessGeneration: 2, DeliveryStreamID: "stream"}
	require.ErrorIs(t, manager.restoreRecoveredSubmission(ctx, execution, status, repository, client), ErrDurableAdoptionBlocked)
}
