package lifecycle

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
	"time"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

type adoptionDeliveryRepository struct {
	cursor        *models.AgentDeliveryCursor
	generation    *models.HarnessSessionGeneration
	generationErr error
	submissions   map[string]*models.AgentDeliverySubmission
	listErr       error
}

func (r *adoptionDeliveryRepository) ReceiveAgentDeliveryEvent(context.Context, *models.AgentDeliveryEvent, int64) (bool, error) {
	return true, nil
}

func (r *adoptionDeliveryRepository) GetAgentDeliveryCursor(context.Context, string) (*models.AgentDeliveryCursor, error) {
	if r.cursor == nil {
		return nil, sql.ErrNoRows
	}
	copy := *r.cursor
	return &copy, nil
}

func (r *adoptionDeliveryRepository) ProjectAgentDeliveryEvent(context.Context, *models.AgentDeliveryEvent, *models.AgentDeliveryEffect) (bool, error) {
	return true, nil
}

func (r *adoptionDeliveryRepository) GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error) {
	if r.generationErr != nil {
		return nil, r.generationErr
	}
	if r.generation == nil {
		return nil, models.ErrTaskSessionNotFound
	}
	copy := *r.generation
	return &copy, nil
}

func (r *adoptionDeliveryRepository) GetAgentDeliverySubmission(_ context.Context, id string) (*models.AgentDeliverySubmission, error) {
	submission := r.submissions[id]
	if submission == nil {
		return nil, repoerrors.ErrAgentDeliverySubmissionNotFound
	}
	copy := *submission
	return &copy, nil
}

func (r *adoptionDeliveryRepository) ListAgentDeliverySubmissions(context.Context, string) ([]*models.AgentDeliverySubmission, error) {
	if r.listErr != nil {
		return nil, r.listErr
	}
	result := make([]*models.AgentDeliverySubmission, 0, len(r.submissions))
	for _, submission := range r.submissions {
		copy := *submission
		result = append(result, &copy)
	}
	return result, nil
}

func newAdoptionManager(repository AgentDeliveryRepository) *Manager {
	manager := &Manager{streamManager: NewStreamManager(newTestLogger(), StreamCallbacks{}, nil, nil)}
	manager.streamManager.setAgentDeliveryRepository(repository)
	return manager
}

func durableAdoptionStatus() *agentctl.DeliveryStatus {
	return &agentctl.DeliveryStatus{
		StorageCapability: journal.StorageCapability{Version: journal.CurrentVersion, Durable: true},
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		StreamID:          "stream-1",
		Stream: &journal.Stream{
			SessionID: "session-1", IncarnationID: "incarnation-1", HarnessGeneration: 2,
			StreamID: "stream-1", HighWater: 5, Acknowledged: 2, FirstRetained: 3,
		},
	}
}

func durableAdoptionRepository() *adoptionDeliveryRepository {
	return &adoptionDeliveryRepository{
		cursor: &models.AgentDeliveryCursor{
			SessionID: "session-1", IncarnationID: "incarnation-1", HarnessGeneration: 2,
			StreamID: "stream-1", ReceivedSequence: 2, ProjectedSequence: 2,
		},
		generation: &models.HarnessSessionGeneration{
			SessionID: "session-1", IncarnationID: "incarnation-1", Generation: 2,
			NativeSessionID: "native-1", OriginalWorkspace: "/original/workspace",
		},
		submissions: make(map[string]*models.AgentDeliverySubmission),
	}
}

func TestDurableAdoptionRestoresProjectedCursor(t *testing.T) {
	for _, tc := range []struct {
		name       string
		existingID string
		wantID     string
	}{
		{name: "generation fallback on empty", existingID: "", wantID: "native-1"},
		{name: "preserves existing identity", existingID: "existing-native", wantID: "existing-native"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repository := durableAdoptionRepository()
			manager := newAdoptionManager(repository)
			execution := &AgentExecution{SessionID: "session-1", WorkspacePath: "/current/workspace"}
			if tc.existingID != "" {
				execution.setACPSessionID(tc.existingID)
			}
			ri := &ExecutorInstance{
				ProviderSessionID: "native-1",
				DeliveryStatus:    durableAdoptionStatus(),
			}

			if err := manager.restoreRecoveredDelivery(context.Background(), execution, ri); err != nil {
				t.Fatalf("restoreRecoveredDelivery: %v", err)
			}
			if execution.DeliveryMode != DurableDeliveryV1 {
				t.Fatalf("delivery mode = %q, want %q", execution.DeliveryMode, DurableDeliveryV1)
			}
			if execution.DeliveryStreamID != "stream-1" || execution.DeliveryIncarnationID != "incarnation-1" || execution.DeliveryHarnessGeneration != 2 {
				t.Fatalf("delivery identity = %q/%q/%d", execution.DeliveryStreamID, execution.DeliveryIncarnationID, execution.DeliveryHarnessGeneration)
			}
			if execution.DeliveryReplayCursor != 2 {
				t.Fatalf("replay cursor = %d, want 2", execution.DeliveryReplayCursor)
			}
			if execution.OriginalWorkspacePath != "/original/workspace" {
				t.Fatalf("original workspace = %q", execution.OriginalWorkspacePath)
			}
			if got := execution.ACPSessionID(); got != tc.wantID {
				t.Fatalf("native session ID = %q, want %q", got, tc.wantID)
			}
		})
	}
}

func TestDurableAdoptionRestoresQuietSubmission(t *testing.T) {
	repository := durableAdoptionRepository()
	repository.submissions["submission-1"] = &models.AgentDeliverySubmission{
		ID: "submission-1", SessionID: "session-1", IncarnationID: "incarnation-1",
		HarnessGeneration: 2, State: models.DeliverySubmissionDispatching,
	}
	status := durableAdoptionStatus()
	status.Submissions = []journal.SubmissionSummary{{
		ID: "submission-1", SessionID: "session-1", IncarnationID: "incarnation-1",
		HarnessGeneration: 2, State: journal.SubmissionDispatching,
	}}
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{SessionID: "session-1"}

	if err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{DeliveryStatus: status}); err != nil {
		t.Fatalf("restoreRecoveredDelivery: %v", err)
	}
	if got := execution.deliverySubmissionIDSnapshot(); got != "submission-1" {
		t.Fatalf("submission identity = %q, want submission-1", got)
	}
}

func TestDurableAdoptionMatchesRetainedPeerTerminalToActiveBackendSubmission(t *testing.T) {
	repository := durableAdoptionRepository()
	repository.submissions["submission-terminal"] = &models.AgentDeliverySubmission{
		ID:                "submission-terminal",
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		PayloadHash:       "hash-terminal",
		State:             models.DeliverySubmissionDispatching,
	}
	status := durableAdoptionStatus()
	status.Stream.HighWater = 3
	status.Stream.Acknowledged = 2
	status.Stream.FirstRetained = 3
	status.Submissions = []journal.SubmissionSummary{{
		ID:                    "submission-terminal",
		SessionID:             "session-1",
		IncarnationID:         "incarnation-1",
		HarnessGeneration:     2,
		Hash:                  "hash-terminal",
		State:                 journal.SubmissionCompleted,
		TerminalEventRetained: true,
		TerminalSequence:      3,
	}}
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{SessionID: "session-1"}

	if err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{DeliveryStatus: status}); err != nil {
		t.Fatalf("restoreRecoveredDelivery: %v", err)
	}
	if got := execution.deliverySubmissionIDSnapshot(); got != "submission-terminal" {
		t.Fatalf("submission identity = %q, want submission-terminal", got)
	}
}

func TestDurableAdoptionLooksUpRetainedPeerTerminalOmittedFromSummary(t *testing.T) {
	repository := durableAdoptionRepository()
	repository.submissions["submission-terminal"] = &models.AgentDeliverySubmission{
		ID:                "submission-terminal",
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		PayloadHash:       "hash-terminal",
		State:             models.DeliverySubmissionDispatching,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/agent/submissions/submission-terminal" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(journal.Submission{
			ID:                    "submission-terminal",
			SessionID:             "session-1",
			IncarnationID:         "incarnation-1",
			HarnessGeneration:     2,
			Hash:                  "hash-terminal",
			State:                 journal.SubmissionCompleted,
			TerminalEventRetained: true,
			TerminalSequence:      3,
		})
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}

	status := durableAdoptionStatus()
	status.Stream.HighWater = 3
	status.Stream.Acknowledged = 2
	status.Stream.FirstRetained = 3
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{SessionID: "session-1"}
	client := agentctl.NewClient(parsed.Hostname(), port, newTestLogger())

	if err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{
		DeliveryStatus: status,
		Client:         client,
	}); err != nil {
		t.Fatalf("restoreRecoveredDelivery: %v", err)
	}
	if got := execution.deliverySubmissionIDSnapshot(); got != "submission-terminal" {
		t.Fatalf("submission identity = %q, want submission-terminal", got)
	}
}

func TestDurableAdoptionRestoresLifecycleInitialSubmissionWithoutBackendRow(t *testing.T) {
	repository := durableAdoptionRepository()
	status := durableAdoptionStatus()
	status.Submissions = []journal.SubmissionSummary{{
		ID:                initialPromptSubmissionID("session-1", 2),
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		State:             journal.SubmissionDispatching,
	}}
	manager := newAdoptionManager(repository)
	execution := &AgentExecution{
		SessionID:                 "session-1",
		DeliveryHarnessGeneration: 2,
	}

	if err := manager.restoreRecoveredDelivery(context.Background(), execution, &ExecutorInstance{DeliveryStatus: status}); err != nil {
		t.Fatalf("restoreRecoveredDelivery: %v", err)
	}
	if got := execution.deliverySubmissionIDSnapshot(); got != initialPromptSubmissionID("session-1", 2) {
		t.Fatalf("submission identity = %q, want lifecycle initial submission", got)
	}
}

func TestDurableAdoptionRejectsUnknownPeerSubmissionWithoutBackendRow(t *testing.T) {
	repository := durableAdoptionRepository()
	status := durableAdoptionStatus()
	status.Submissions = []journal.SubmissionSummary{{
		ID:                "prompt:unknown",
		SessionID:         "session-1",
		IncarnationID:     "incarnation-1",
		HarnessGeneration: 2,
		State:             journal.SubmissionDispatching,
	}}
	manager := newAdoptionManager(repository)
	err := manager.restoreRecoveredDelivery(context.Background(), &AgentExecution{SessionID: "session-1"}, &ExecutorInstance{DeliveryStatus: status})
	if !errors.Is(err, ErrDurableAdoptionBlocked) {
		t.Fatalf("error = %v, want durable adoption blocked", err)
	}
}

func TestDurableAdoptionRejectsOwnerAndCursorEvidence(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*adoptionDeliveryRepository, *agentctl.DeliveryStatus)
		want    error
	}{
		{
			name: "owner mismatch",
			prepare: func(_ *adoptionDeliveryRepository, status *agentctl.DeliveryStatus) {
				status.HarnessGeneration = 3
			},
			want: ErrDurableAdoptionIdentityMismatch,
		},
		{
			name: "missing SQL owner",
			prepare: func(repository *adoptionDeliveryRepository, _ *agentctl.DeliveryStatus) {
				repository.generation = nil
			},
			want: ErrDurableAdoptionIdentityMismatch,
		},
		{
			name: "database cursor error",
			prepare: func(repository *adoptionDeliveryRepository, _ *agentctl.DeliveryStatus) {
				repository.cursor = nil
			},
			want: ErrDurableAdoptionEvidenceUnavailable,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repository := durableAdoptionRepository()
			status := durableAdoptionStatus()
			test.prepare(repository, status)
			manager := newAdoptionManager(repository)
			err := manager.restoreRecoveredDelivery(context.Background(), &AgentExecution{SessionID: "session-1"}, &ExecutorInstance{DeliveryStatus: status})
			if !errors.Is(err, test.want) {
				t.Fatalf("error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestStandaloneDeliveryDiscoveryRequiresPositiveLegacyEvidence(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/agent/delivery" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	executor := NewStandaloneExecutor(agentctl.NewControlClient(parsed.Hostname(), port, newTestLogger()), parsed.Hostname(), port, newTestLogger())
	executor.SetRecoveryRetryConfig(time.Second, 0)
	executor.SetPeerCapabilities([]string{"agent-survival.v1"})
	client := agentctl.NewClient(parsed.Hostname(), port, newTestLogger())

	_, legacy, err := executor.discoverDeliveryStatus(context.Background(), client)
	if err == nil || legacy {
		t.Fatalf("discovery = legacy %v, err %v; 401 must block", legacy, err)
	}
}

func TestDurableAdoptionAllowsLegacyOnlyForUnsupportedOldRoute(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	executor := NewStandaloneExecutor(agentctl.NewControlClient(parsed.Hostname(), port, newTestLogger()), parsed.Hostname(), port, newTestLogger())
	executor.SetRecoveryRetryConfig(time.Second, 0)
	executor.SetPeerCapabilities([]string{"agent-survival.v1"})
	client := agentctl.NewClient(parsed.Hostname(), port, newTestLogger())

	status, legacy, err := executor.discoverDeliveryStatus(context.Background(), client)
	if err != nil || !legacy || status != nil {
		t.Fatalf("discovery = status %#v, legacy %v, err %v; unsupported old route should be legacy", status, legacy, err)
	}
}

func TestDurableAdoptionLegacyBlocksUnresolvedSQLSubmission(t *testing.T) {
	repository := durableAdoptionRepository()
	repository.submissions["submission-1"] = &models.AgentDeliverySubmission{
		ID: "submission-1", SessionID: "session-1", State: models.DeliverySubmissionAccepted,
	}
	manager := newAdoptionManager(repository)
	err := manager.restoreRecoveredDelivery(context.Background(), &AgentExecution{SessionID: "session-1"}, &ExecutorInstance{DeliveryLegacyEvidence: true})
	if !errors.Is(err, ErrDurableAdoptionBlocked) {
		t.Fatalf("error = %v, want durable adoption blocked", err)
	}
}

func TestDurableAdoptionMissingCursorWithRetainedSuffixBlocks(t *testing.T) {
	repository := durableAdoptionRepository()
	repository.cursor = nil
	status := durableAdoptionStatus()
	manager := newAdoptionManager(repository)
	err := manager.restoreRecoveredDelivery(context.Background(), &AgentExecution{SessionID: "session-1"}, &ExecutorInstance{DeliveryStatus: status})
	if !errors.Is(err, ErrDurableAdoptionEvidenceUnavailable) {
		t.Fatalf("error = %v, want cursor evidence error", err)
	}
}

func TestDurableAdoptionErrorTextIncludesReason(t *testing.T) {
	err := fmt.Errorf("%w: %w", ErrDurableAdoptionBlocked, ErrDurableAdoptionIdentityMismatch)
	if !errors.Is(err, ErrDurableAdoptionIdentityMismatch) {
		t.Fatal("wrapped adoption reason was not discoverable")
	}
}

func TestInitialPromptDeliverySubmissionIDUsesAdmittedMessageIdentity(t *testing.T) {
	execution := &AgentExecution{
		SessionID:                 "session-1",
		DeliveryMode:              DurableDeliveryV1,
		DeliveryHarnessGeneration: 3,
		metadata: map[string]interface{}{
			"initial_delivery_submission_id": "message-1",
		},
	}

	if got := initialPromptDeliverySubmissionID(execution); got != "message-1" {
		t.Fatalf("initial prompt submission ID = %q, want the admitted message identity", got)
	}
}

func TestInitialPromptDeliverySubmissionIDSeparatesAuthorizedLaunchAttempts(t *testing.T) {
	first := &AgentExecution{ID: "attempt-1", SessionID: "session-1", DeliveryMode: DurableDeliveryV1, DeliveryHarnessGeneration: 3}
	second := &AgentExecution{ID: "attempt-2", SessionID: "session-1", DeliveryMode: DurableDeliveryV1, DeliveryHarnessGeneration: 3}
	firstID := initialPromptDeliverySubmissionID(first)
	if firstID == initialPromptDeliverySubmissionID(second) {
		t.Fatal("separate authorized launches reused a submission identity")
	}
	if firstID != initialPromptDeliverySubmissionID(first) {
		t.Fatal("one launch changed its immutable submission identity")
	}
	first.CausingRunID = "run-1"
	first.setPromptTurnID("turn-1")
	wakeID := initialPromptDeliverySubmissionID(first)
	first.CausingRunID = "run-2"
	if wakeID == firstID || wakeID == initialPromptDeliverySubmissionID(first) {
		t.Fatal("different wakes reused one submission")
	}
	first.CausingRunID = "run-1"
	first.setPromptTurnID("turn-2")
	if wakeID == initialPromptDeliverySubmissionID(first) {
		t.Fatal("different turns reused one submission")
	}
	first.setMetadataValue(initialDeliverySubmissionIDMetadataKey, "admitted")
	if initialPromptDeliverySubmissionID(first) != "admitted" {
		t.Fatal("Office wake replaced caller admission")
	}
	for _, id := range []string{wakeID, firstID, initialPromptSubmissionID(first.SessionID, 3)} {
		if !isInitialPromptSubmission(second, journal.SubmissionSummary{ID: id, HarnessGeneration: 3}) {
			t.Fatalf("retained initial submission %q cannot be adopted", id)
		}
	}
}

func TestDeliverySubmissionIdentityPrefersExplicitRequest(t *testing.T) {
	tests := []struct {
		name         string
		requested    string
		acknowledged string
		want         string
	}{
		{
			name:         "explicit message identity survives concurrent prompt acknowledgement",
			requested:    "message-1",
			acknowledged: "prompt:message-2",
			want:         "prompt:message-1",
		},
		{
			name:         "server generated identity is used when request has no durable identity",
			acknowledged: "prompt:generated",
			want:         "prompt:generated",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deliverySubmissionIdentityForPrompt(tt.requested, tt.acknowledged); got != tt.want {
				t.Fatalf("deliverySubmissionIdentityForPrompt(%q, %q) = %q, want %q", tt.requested, tt.acknowledged, got, tt.want)
			}
		})
	}
}

func TestSetInitialDeliverySubmissionIDBindsOnlyBeforeSessionInitialization(t *testing.T) {
	manager := newTestManager(t)
	execution := &AgentExecution{ID: "execution-1", SessionID: "session-1"}
	if err := manager.executionStore.Add(execution); err != nil {
		t.Fatalf("add execution: %v", err)
	}
	if err := manager.SetInitialDeliverySubmissionID(context.Background(), execution.ID, "message-1"); err != nil {
		t.Fatalf("set initial delivery submission: %v", err)
	}
	if got := execution.metadataString(initialDeliverySubmissionIDMetadataKey); got != "message-1" {
		t.Fatalf("initial delivery submission = %q, want message-1", got)
	}
	execution.setSessionInitialized(true)
	if err := manager.SetInitialDeliverySubmissionID(context.Background(), execution.ID, "message-2"); err == nil {
		t.Fatal("expected initialized execution to reject a replacement initial identity")
	}
	if got := execution.metadataString(initialDeliverySubmissionIDMetadataKey); got != "message-1" {
		t.Fatalf("rejected replacement changed initial delivery submission to %q", got)
	}
}
