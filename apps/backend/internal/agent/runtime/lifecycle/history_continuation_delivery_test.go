package lifecycle

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestHistoryContinuationDeliveryChecksSuccessorJournal(t *testing.T) {
	old := journal.Submission{
		ID: "prompt:before", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 1, StreamID: "old-stream", State: journal.SubmissionInterruptedUnknown,
	}
	saved := journal.Submission{
		ID: "prompt:saved", SessionID: "session", IncarnationID: "incarnation",
		HarnessGeneration: 2, StreamID: "new-stream", State: journal.SubmissionCompleted, TerminalSequence: 4,
	}
	for _, tc := range []struct {
		name        string
		submissions []journal.Submission
		want        *journal.Submission
		fault       bool
	}{
		{name: "predecessor only", submissions: []journal.Submission{old}},
		{name: "saved submission", submissions: []journal.Submission{old, saved}, want: &saved},
		{name: "unrelated successor work", submissions: []journal.Submission{{
			ID: "prompt:other", SessionID: "session", IncarnationID: "incarnation", HarnessGeneration: 2,
		}}, fault: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manager, generation := historyDeliveryFixture(t, tc.submissions)
			got, err := manager.ReadHistoryContinuationDelivery(t.Context(), "execution", generation.NativeSessionID, saved.ID, generation)
			if tc.fault {
				require.ErrorIs(t, err, ErrDeliveryRecordEvidenceConflict)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
}

func historyDeliveryFixture(t *testing.T, submissions []journal.Submission) (*Manager, *models.HarnessSessionGeneration) {
	t.Helper()
	status := agentctl.DeliveryStatus{
		StorageCapability: journal.StorageCapability{Version: journal.CurrentProtocolVersion, Durable: true},
		SessionID:         "session", IncarnationID: "incarnation", HarnessGeneration: 2, StreamID: "new-stream",
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/agent/delivery":
			_ = json.NewEncoder(w).Encode(status)
		case "/api/v1/agent/submissions":
			_ = json.NewEncoder(w).Encode(submissions)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	endpoint, err := url.Parse(server.URL)
	require.NoError(t, err)
	port, err := strconv.Atoi(endpoint.Port())
	require.NoError(t, err)
	manager := newAdoptionManager(nil)
	manager.executionStore = NewExecutionStore()
	workspace := t.TempDir()
	execution := &AgentExecution{
		ID: "execution", SessionID: status.SessionID, WorkspacePath: workspace,
		DeliveryIncarnationID: status.IncarnationID, DeliveryHarnessGeneration: status.HarnessGeneration,
		DeliveryStreamID: status.StreamID, sessionInitialized: true,
		agentctl: agentctl.NewClient(endpoint.Hostname(), port, newTestLogger()),
	}
	execution.setACPSessionID("native")
	require.NoError(t, manager.executionStore.Add(execution))
	return manager, &models.HarnessSessionGeneration{
		SessionID: status.SessionID, IncarnationID: status.IncarnationID, Generation: 2,
		NativeSessionID: "native", CurrentWorkspace: workspace,
	}
}
