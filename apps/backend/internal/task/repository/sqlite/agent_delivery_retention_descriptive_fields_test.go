package sqlite

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/modelcatalog"
	"github.com/kandev/kandev/internal/task/models"
)

// retentionControlEvent carries the descriptive fields that producers send, so
// their model and token key names reach the accounting guard.
func retentionControlEvent(kind string) streams.AgentEvent {
	event := streams.AgentEvent{Type: kind, SessionID: "controls-session", Text: "preserved output", SupportsImage: true}
	capabilities := streams.WorkloadCapabilities{Discovery: "snapshot", Output: "snapshot", AttributableUsage: true}
	switch kind {
	case streams.EventTypeSessionModels:
		options := []streams.ConfigOption{{Type: "select", ID: "model", CurrentValue: "m1", Catalog: &modelcatalog.Catalog{
			Compositions: []modelcatalog.Composition{{ID: "effort", Bindings: []modelcatalog.Binding{{Model: "m1"}}}},
		}}}
		event.CurrentModelID = "m1"
		event.SessionModels = []streams.SessionModelInfo{{ModelID: "m1", Name: "One", UsageMultiplier: "1x"}}
		event.ConfigOptions = options
		event.ConfigBaselineCandidate = options
		event.OriginalConfigCandidate = options
	case streams.EventTypeMCPAttachment:
		tools := []streams.MCPToolSummary{{
			Name: "create_task", EstimatedTokens: 12,
			InputSchema: json.RawMessage(`{"type":"object","properties":{"model":{"type":"string"}}}`),
		}}
		event.MCPAttachment = &streams.MCPAttachmentEvidence{Tools: tools, ToolTokenEstimator: "estimate"}
		event.MCPAttachmentAttempt = &streams.MCPAttachmentAttempt{
			Servers: []streams.MCPServerAttachment{{Name: "kandev", Tools: tools, ToolTokenEstimator: "estimate"}},
		}
	case streams.EventTypeBackgroundWorkUpdated:
		event.BackgroundWork = &streams.WorkloadRunObservation{
			SessionID: "controls-session", WorkID: "work", Output: "line 1\nline 2", Capabilities: capabilities,
		}
	case streams.EventTypeBackgroundWorkOutput:
		// Job output can quote usage JSON; it is text, not recorded usage.
		event.BackgroundWorkOutput = &streams.WorkloadOutputChunk{
			SessionID: "controls-session", WorkID: "work", Chunk: `{"usage":{"input_tokens":5}}`, Stream: "stdout",
		}
	case streams.EventTypeToolUpdate:
		event.NormalizedPayload = streams.NewShellExec("make test", "", "", 0, true)
		event.NormalizedPayload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "work", true, false)
		event.NormalizedPayload.SetBackgroundWorkCapabilities(capabilities)
	}
	return event
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-001.2
func TestDeliveryRetentionDescriptiveFieldsKeepUsageProtected(t *testing.T) {
	events := make([]streams.AgentEvent, 0, 5)
	for _, kind := range []string{
		streams.EventTypeSessionModels, streams.EventTypeMCPAttachment,
		streams.EventTypeBackgroundWorkUpdated, streams.EventTypeToolUpdate,
		streams.EventTypeBackgroundWorkOutput,
	} {
		event := retentionControlEvent(kind)
		event.Usage = &streams.PromptUsage{InputTokens: 5}
		events = append(events, event)
	}
	requireRetentionAccountingProtected(t, events)
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-001.2
func TestDeliveryRetentionDescriptiveFieldsAreTypeScoped(t *testing.T) {
	var events []streams.AgentEvent
	for source, hosts := range map[string][]string{
		streams.EventTypeSessionModels: {streams.EventTypeMCPAttachment, streams.EventTypeMessageChunk},
		streams.EventTypeMCPAttachment: {streams.EventTypeSessionModels, streams.EventTypeMessageChunk},
	} {
		for _, host := range hosts {
			event := retentionControlEvent(source)
			event.Type = host
			events = append(events, event)
		}
	}
	requireRetentionAccountingProtected(t, events)
}

func TestWithoutDescriptiveFieldsKeepsUnreadablePayload(t *testing.T) {
	for _, payload := range []string{`{"session_models":`, `null`, `[{"model_id":"m1"}]`} {
		require.Equal(t, payload, string(withoutDescriptiveFields(streams.EventTypeSessionModels, []byte(payload))))
	}
}

// requireRetentionAccountingProtected projects each event and checks that the
// preview and the batch both leave every payload in place.
func requireRetentionAccountingProtected(t *testing.T, events []streams.AgentEvent) {
	t.Helper()
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			seedAgentDeliveryTestSession(t, repo, "controls-session", "controls-incarnation")
			base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			for index, wire := range events {
				payload, err := json.Marshal(wire)
				require.NoError(t, err)
				event := &models.AgentDeliveryEvent{SessionID: "controls-session", IncarnationID: "controls-incarnation",
					HarnessGeneration: 1, StreamID: "controls-stream", Sequence: int64(index + 1), EventType: wire.Type,
					Payload: payload, ReceivedAt: base}
				_, err = repo.ReceiveAgentDeliveryEvent(t.Context(), event, event.Sequence)
				require.NoError(t, err)
				effect := completedRetentionEventEffect(event)
				effect.EffectKey = "agent_delivery.event:" + event.StreamID + ":" + strconv.FormatInt(event.Sequence, 10)
				_, err = repo.ProjectAgentDeliveryEvent(t.Context(), event, effect)
				require.NoError(t, err)
			}

			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			preview, err := repo.AnalyzeAgentDeliveryRetention(t.Context(), models.AgentDeliveryRetentionBatchOptions{})
			require.NoError(t, err)
			require.Zero(t, preview.EventPayloadCandidates)
			require.Zero(t, preview.EventReceiptCandidates)
			result, err := repo.RunAgentDeliveryRetentionBatch(t.Context(), models.AgentDeliveryRetentionBatchOptions{})
			require.NoError(t, err)
			require.Zero(t, result.EventPayloadsPruned)
			require.Equal(t, len(events), result.ProtectedAccountingSkips)
			assertRetentionRowCount(t, repo, "agent_delivery_inbox",
				"stream_id=? AND payload_pruned_at IS NULL", "controls-stream", len(events))
		})
	}
}
