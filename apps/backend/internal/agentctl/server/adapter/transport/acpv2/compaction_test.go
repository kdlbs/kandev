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

func TestWireProjectsStartupModelNoticeEvidence(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.SessionNotices = true
	fixture.initialize()
	fixture.newSession(fixtureSession)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Startup model changed",
		"_meta": map[string]any{"startup_model": map[string]any{
			"recorded_model": "mock-smart", "starting_model": "mock-fast",
		}},
	})
	event := fixture.event(streams.EventTypeSessionNotice)
	require.NotNil(t, event.SessionNotice)
	require.Equal(t, &streams.SessionNoticeStartupModel{
		RecordedModel: "mock-smart", StartingModel: "mock-fast",
	}, event.SessionNotice.StartupModel)

	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Invalid startup model",
		"_meta": map[string]any{"startup_model": map[string]any{
			"recorded_model": "mock-fast", "starting_model": "mock-fast",
		}},
	})
	invalid := fixture.event(streams.EventTypeSessionNotice)
	require.NotNil(t, invalid.SessionNotice)
	require.Nil(t, invalid.SessionNotice.StartupModel)
}

func TestWireResumeReplaysCompactionAndNoticeStateSilently(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.SessionNotices = true
	fixture.initialize()
	fixture.newSession(fixtureSession)
	done := asyncCall(func() error {
		return fixture.adapter.LoadSession(fixture.ctx, fixtureSession, nil)
	})
	request := fixture.read("session/resume")
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "resume-compact", "status": "in_progress",
	})
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_summary_chunk", "compactionId": "resume-compact",
		"content": map[string]any{"type": "text", "text": "replayed summary "},
	})
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Replayed notice",
	})
	fixture.reply(request, map[string]any{})
	fixture.update(fixtureSession, map[string]any{"sessionUpdate": "replay_complete"})
	require.NoError(t, fixture.wait(done))
	require.Equal(t, streams.SessionStatusResumed, fixture.event(streams.EventTypeSessionStatus).SessionStatus)
	fixture.event(streams.EventTypeSessionModels)
	select {
	case event := <-fixture.adapter.Updates():
		t.Fatalf("replayed compaction/notice emitted event: %#v", event)
	default:
	}
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "resume-compact", "status": "completed",
	})
	completed := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, "compaction:"+fixtureSession+":resume-compact", completed.ToolCallID)
	require.Equal(t, "complete", completed.ToolStatus)
	require.Equal(t, "replayed summary ", completed.NormalizedPayload.ContextCompaction().Summary)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Live notice",
	})
	notice := fixture.event(streams.EventTypeSessionNotice)
	require.NotNil(t, notice.SessionNotice)
	require.Equal(t, "Live notice", notice.SessionNotice.Title)
}

func TestWireChildCompactionAndNoticeAttribution(t *testing.T) {
	fixture := newWireFixture(t)
	fixture.adapter.cfg.SessionNotices = true
	fixture.initialize()
	fixture.newSession(fixtureSession)
	parent := addBackgroundChild(fixture, "child", "child-launch")
	fixture.update("child", map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "shared", "status": "in_progress",
	})
	started := fixture.event(streams.EventTypeToolCall)
	require.Equal(t, fixtureSession, started.SessionID)
	require.Equal(t, parent, started.ParentToolCallID)
	require.Equal(t, "compaction:child:shared", started.ToolCallID)
	fixture.update("child", map[string]any{
		"sessionUpdate": "compaction_summary_chunk", "compactionId": "shared",
		"content": map[string]any{"type": "text", "text": "child summary"},
	})
	chunk := fixture.event(streams.EventTypeToolUpdate)
	require.Equal(t, fixtureSession, chunk.SessionID)
	require.Equal(t, parent, chunk.ParentToolCallID)
	require.Equal(t, "compaction:child:shared", chunk.ToolCallID)
	require.Equal(t, "child summary", chunk.NormalizedPayload.ContextCompaction().Summary)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "compaction_update", "compactionId": "shared", "status": "in_progress",
	})
	root := fixture.event(streams.EventTypeToolCall)
	require.Empty(t, root.ParentToolCallID)
	require.Equal(t, "compaction:"+fixtureSession+":shared", root.ToolCallID)
	fixture.update("child", map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Child advisory",
	})
	childNotice := fixture.event(streams.EventTypeSessionNotice)
	require.Equal(t, fixtureSession, childNotice.SessionID)
	require.Equal(t, parent, childNotice.ParentToolCallID)
	require.NotNil(t, childNotice.SessionNotice)
	require.Equal(t, "Child advisory", childNotice.SessionNotice.Title)
	fixture.adapter.cfg.SessionNotices = false
	fixture.update("child", map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Muted child notice",
	})
	fixture.chunk(fixtureSession, "sentinel-child", "after muted child")
	require.Equal(t, "after muted child", fixture.event(streams.EventTypeMessageChunk).Text)
	fixture.update(fixtureSession, map[string]any{
		"sessionUpdate": "notice", "severity": "warning", "title": "Muted root notice",
	})
	fixture.chunk(fixtureSession, "sentinel-root", "after muted root")
	require.Equal(t, "after muted root", fixture.event(streams.EventTypeMessageChunk).Text)
	select {
	case event := <-fixture.adapter.Updates():
		t.Fatalf("muted notices emitted unexpected event: %#v", event)
	default:
	}
}
