package acpv2

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestWireProjectsCompactionUpdatesAndSummaryChunks(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "compact-1", "status": "in_progress",
	})
	started := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, "context_compaction", started.ToolName)
	require.Equal(t, "compaction:"+fixtureSession+":compact-1", started.ToolCallID)
	require.NotNil(t, started.NormalizedPayload)
	require.Equal(t, "in_progress", started.NormalizedPayload.ContextCompaction().Status)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_summary_chunk", "compactionId": "compact-1",
		"content": map[string]any{"type": "text", "text": "retained "},
	})
	chunked := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "retained ", chunked.NormalizedPayload.ContextCompaction().Summary)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "compact-1", "status": "completed",
		"summary": []any{map[string]any{"type": "text", "text": "final summary"}},
		"_meta": map[string]any{"contextCompaction": map[string]any{
			"trigger": "manual", "pre_tokens": 1000, "post_tokens": 200, "duration_ms": 1500,
		}},
	})
	completed := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "complete", completed.ToolStatus)
	payload := completed.NormalizedPayload.ContextCompaction()
	require.Equal(t, "final summary", payload.Summary)
	require.Equal(t, "manual", payload.Trigger)
	require.NotNil(t, payload.PreTokens)
	require.Equal(t, int64(1000), *payload.PreTokens)
	require.NotNil(t, payload.PostTokens)
	require.Equal(t, int64(200), *payload.PostTokens)
	require.NotNil(t, payload.DurationMs)
	require.Equal(t, int64(1500), *payload.DurationMs)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "compact-1", "status": "failed",
		"error": "provider failed",
	})
	failed := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "error", failed.ToolStatus)
	require.Equal(t, "provider failed", failed.NormalizedPayload.ContextCompaction().Error)
}

func TestWireProjectsSessionNotice(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.SessionNotices = true
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Model fallback",
		"description": "Claude continued with another model.",
	})
	event := fixture.event(streams.EventTypeSessionNotice)
	require.NotNil(t, event.SessionNotice)
	require.Equal(t, "warning", event.SessionNotice.Severity)
	require.Equal(t, "Model fallback", event.SessionNotice.Title)
	require.Equal(t, "Claude continued with another model.", event.SessionNotice.Description)
}
