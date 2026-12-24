package cleanup

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/system/dataretention"
	"github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.1
func TestAccountingParity(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	f.tasks.SetUsageHistoryRetainer(f.analytics)
	f.tasks.SetUsageHistoryEnabled(true)

	sessionParity := f.seedTask("task-parity", "COMPLETED", false)
	sessionOther := f.seedTask("task-other", "COMPLETED", false)
	sessionNoCopy := f.seedTask("task-no-retained", "COMPLETED", false)

	safePayload := shellPayload("safe output")
	f.seedMessage("safe-tool", "task-parity", sessionParity, "turn-task-parity", "tool_execute", safePayload)
	protectedPayload := genericAccountingPayload(map[string]any{
		"usage_event_id": "evt-protected", "tokens_in": 10, "model": "claude-sonnet-5",
	})
	f.seedMessage("protected-tool", "task-other", sessionOther, "turn-task-other", "tool_call", protectedPayload)
	f.seedMessage("no-copy-tool", "task-no-retained", sessionNoCopy, "turn-task-no-retained", "tool_execute", shellPayload("no copy output"))

	safeSnapshot := `{"workspace_id":"ws-1","status":"done","debug":"` + strings.Repeat("remove me", 40) + `"}`
	protectedSnapshot := `{"workspace_id":"ws-1","status":"done","padding":"` + strings.Repeat("keep", 30) + `","usage_record":{"usage_event_id":"evt-snapshot","tokens_in":12}}`
	f.seedCleanupJob("job-safe", "task-parity", safeSnapshot)
	f.seedCleanupJob("job-protected", "task-other", protectedSnapshot)

	f.seedNativeUsage("task-parity", sessionParity, "turn-task-parity", "native-evt-1", "claude-sonnet-5", "unpriced", 0, false)
	f.seedNativeUsage("task-parity", sessionParity, "turn-task-parity", "native-evt-2", "gpt-5.2", "provider_reported", 42, true)
	f.seedNativeUsage("task-other", sessionOther, "turn-task-other", "native-evt-3", "gemini-3", "unpriced", 0, false)
	f.seedImportedUsage()
	_, setupErr := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE task_sessions SET tokens_in=711, tokens_out=144, tokens_cached_in=233, cost_subcents=987
		WHERE id=?`), sessionNoCopy)
	require.NoError(t, setupErr)

	before := f.captureAccounting(t)
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	toolStatus := f.runToolRetention(ctx, now)
	require.Equal(t, "succeeded", toolStatus.Operation.State)
	dataStatus := f.runDataRetention(ctx, now)
	require.Equal(t, "succeeded", dataStatus.Operation.State)
	require.Contains(t, f.messageMetadata("safe-tool"), "payload_retention")
	require.Contains(t, f.messageMetadata("no-copy-tool"), "payload_retention")
	require.Equal(t, mustJSON(t, seededMetadata("protected-tool", protectedPayload)), f.messageMetadata("protected-tool"))
	require.Contains(t, f.cleanupJobSnapshot("job-safe"), "snapshot_reduced")
	require.Equal(t, protectedSnapshot, f.cleanupJobSnapshot("job-protected"))
	require.Equal(t, before, f.captureAccounting(t))

	testRecoveredOneTimeAccountingParity(t, f, ctx, now, sessionNoCopy)

	// History disabled: recorded native events remain the sole accounting
	// source and are never removed by either reducer.
	f.tasks.SetUsageHistoryEnabled(false)
	f.analytics.SetUsageHistoryEnabled(false)
	disabledSafe := shellPayload("disabled output")
	f.seedMessage("disabled-tool", "task-parity", sessionParity, "turn-task-parity", "tool_execute", disabledSafe)
	f.seedCleanupJob("job-disabled", "task-parity", `{"workspace_id":"ws-1","status":"done","debug":"`+strings.Repeat("x", 300)+`"}`)
	f.seedNativeUsage("task-other", sessionOther, "turn-task-other", "native-evt-disabled", "gpt-5-mini", "unpriced", 0, false)
	beforeDisabled := f.captureAccounting(t)
	f.runToolRetention(ctx, now)
	f.runDataRetention(ctx, now)
	require.Contains(t, f.messageMetadata("disabled-tool"), "payload_retention")
	require.Contains(t, f.cleanupJobSnapshot("job-disabled"), "snapshot_reduced")
	require.Equal(t, beforeDisabled, f.captureAccounting(t))

	// Mid-backfill: an interrupted legacy accounting migration neither
	// changes the original event cohort nor loses retained rows during cleanup.
	f.tasks.SetUsageHistoryEnabled(true)
	f.analytics.SetUsageHistoryEnabled(true)
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		INSERT INTO usage_history_migration_state(source_key, high_water, last_key, complete, updated_at)
		VALUES ('native', 'legacy-high-water', 'partial', 0, ?)
		ON CONFLICT(source_key) DO UPDATE SET complete=0, last_key='partial'`), fixtureOldTime)
	require.NoError(t, err)
	midSafe := shellPayload("mid backfill output")
	f.seedMessage("backfill-tool", "task-parity", sessionParity, "turn-task-parity", "tool_execute", midSafe)
	f.seedCleanupJob("job-backfill", "task-other", `{"workspace_id":"ws-1","debug":"`+strings.Repeat("y", 300)+`"}`)
	beforeMid := f.captureAccounting(t)
	f.runToolRetention(ctx, now)
	f.runDataRetention(ctx, now)
	require.Contains(t, f.messageMetadata("backfill-tool"), "payload_retention")
	require.Contains(t, f.cleanupJobSnapshot("job-backfill"), "snapshot_reduced")
	require.Equal(t, beforeMid, f.captureAccounting(t))
	_, err = f.pool.Writer().Exec(`UPDATE usage_history_migration_state SET complete=1, updated_at=CURRENT_TIMESTAMP WHERE source_key='native'`)
	require.NoError(t, err)

	// Reopen persisted SQLite state after the backfill and run the reducers
	// again: the source cohort must still match exactly.
	restarted := f.reopen()
	restarted.tasks.SetUsageHistoryRetainer(restarted.analytics)
	restarted.seedMessage("restart-tool", "task-parity", sessionParity, "turn-task-parity", "tool_execute", shellPayload("restart output"))
	restarted.seedCleanupJob("job-restart", "task-parity", `{"workspace_id":"ws-1","debug":"`+strings.Repeat("z", 300)+`"}`)
	beforeRestart := restarted.captureAccounting(t)
	restarted.runToolRetention(ctx, now)
	restarted.runDataRetention(ctx, now)
	require.Contains(t, restarted.messageMetadata("restart-tool"), "payload_retention")
	require.Contains(t, restarted.cleanupJobSnapshot("job-restart"), "snapshot_reduced")
	require.Equal(t, beforeRestart, restarted.captureAccounting(t))
}

func testRecoveredOneTimeAccountingParity(t *testing.T, f *cleanupFixture, ctx context.Context, now time.Time, legacySessionID string) {
	t.Helper()
	payload := shellPayload("unified one-time cleanup")
	f.seedMessage("one-time-cleanup-tool", "task-parity", "session-task-parity", "turn-task-parity", "tool_execute", payload)
	beforePayload := f.messageMetadata("one-time-cleanup-tool")
	beforeAccounting := f.captureAccounting(t)
	var legacyEventCount int
	require.NoError(t, f.pool.Reader().Get(&legacyEventCount,
		`SELECT COUNT(*) FROM task_usage_events WHERE session_id=?`, legacySessionID))
	require.Zero(t, legacyEventCount)

	ctrl := newRunTestController()
	adapter := &oneTimeoutRepoPreviewAdapter{
		repoPreviewAdapter: repoPreviewAdapter{repo: f.tasks},
		onTimeout: func() {
			f.seedMessage("one-time-late-tool", "task-parity", "session-task-parity", "turn-task-parity", "tool_execute", shellPayload("arrived after frozen upper bound"))
		},
	}
	options := ctrl.options()
	options.Candidates = adapter
	options.DatabasePath = f.path
	options.HomeDir = filepath.Dir(f.path)
	options.Now = func() time.Time { return now }
	options.PageRows = 2
	svc := New(f.pool, options)
	svc.Start(ctx)
	t.Cleanup(svc.Stop)
	previewID, err := svc.Analyze(ctx, Selection{
		Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
		Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
	})
	require.NoError(t, err)
	preview := waitAnalysis(t, svc, previewID, 10*time.Second)
	require.Equal(t, "succeeded", preview.Last.State)
	created, err := svc.Run(ctx, RunRequest{
		PreviewID: previewID, RequestID: "session-cost-preservation", BackupChoice: "skip",
	}, "admin-1")
	require.NoError(t, err)
	run := waitRun(t, svc, created.ID, 10*time.Second)
	require.Equal(t, "succeeded", run.State)
	require.Equal(t, "succeeded", run.Cleanup.State)
	require.Greater(t, run.Cleanup.AppliedRows, int64(0))

	afterPayload := f.messageMetadata("one-time-cleanup-tool")
	require.Less(t, len(afterPayload), len(beforePayload))
	require.Contains(t, afterPayload, "payload_retention")
	require.NotContains(t, f.messageMetadata("one-time-late-tool"), "payload_retention")
	require.Equal(t, beforeAccounting, f.captureAccounting(t))
	require.NoError(t, f.pool.Reader().Get(&legacyEventCount,
		`SELECT COUNT(*) FROM task_usage_events WHERE session_id=?`, legacySessionID))
	require.Zero(t, legacyEventCount)
	require.Equal(t, 1, adapter.timeoutCalls())
}

type oneTimeoutRepoPreviewAdapter struct {
	repoPreviewAdapter
	mu        sync.Mutex
	calls     int
	timeouts  int
	onTimeout func()
}

func (a *oneTimeoutRepoPreviewAdapter) PreviewPage(
	ctx context.Context,
	selection NormalizedSelection,
	cursor Cursor,
	upper UpperBounds,
	limits PageLimits,
) (CandidatePage, error) {
	a.mu.Lock()
	a.calls++
	call := a.calls
	a.mu.Unlock()
	page, err := a.repoPreviewAdapter.PreviewPage(ctx, selection, cursor, upper, limits)
	if err != nil || call != 1 {
		return page, err
	}
	if a.onTimeout != nil {
		a.onTimeout()
	}
	a.mu.Lock()
	a.timeouts++
	a.mu.Unlock()
	return CandidatePage{Next: cursor, Upper: page.Upper, Partial: true, LimitReached: true}, nil
}

func (a *oneTimeoutRepoPreviewAdapter) timeoutCalls() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.timeouts
}

func shellPayload(output string) map[string]any {
	return map[string]any{
		"tool_call_id": "tool-1",
		"title":        "echo " + output,
		"normalized": map[string]any{
			"kind": "shell_exec",
			"shell_exec": map[string]any{
				"command": "echo " + output,
				"output":  map[string]any{"stdout": strings.Repeat(output, 20), "stderr": "", "exit_code": 0},
			},
		},
		"result": strings.Repeat(output, 20),
	}
}

func genericAccountingPayload(input map[string]any) map[string]any {
	return map[string]any{
		"tool_call_id": "tool-generic",
		"title":        "accounting envelope",
		"normalized": map[string]any{
			"kind": "generic",
			"generic": map[string]any{
				"name":   "ordinary_tool",
				"input":  input,
				"output": strings.Repeat("ordinary output", 20),
			},
		},
		"result": strings.Repeat("ordinary result", 20),
	}
}

func seededMetadata(id string, metadata map[string]any) map[string]any {
	stored := make(map[string]any, len(metadata))
	for key, value := range metadata {
		stored[key] = value
	}
	if _, exists := stored["tool_call_id"]; exists {
		stored["tool_call_id"] = "tool-call-" + id
	}
	return stored
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	require.NoError(t, err)
	return string(encoded)
}

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-001.2
func TestProtectedCandidates(t *testing.T) {
	f := newCleanupFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, -3, 0)

	// Protected lifecycle states all own old safe payloads that must survive.
	activeSession := f.seedTask("task-active", "TODO", false)
	f.seedMessage("active-tool", "task-active", activeSession, "turn-task-active", "tool_execute", shellPayload("active"))
	_, err := f.pool.Writer().Exec(`UPDATE task_sessions SET state='RUNNING' WHERE id=?`, activeSession)
	require.NoError(t, err)
	queuedSession := f.seedTask("task-queued", "TODO", false)
	f.seedMessage("queued-tool", "task-queued", queuedSession, "turn-task-queued", "tool_execute", shellPayload("queued"))
	_, err = f.pool.Writer().Exec(`UPDATE tasks SET queued_for_step_id='step-1', queued_at=? WHERE id='task-queued'`, fixtureOldTime)
	require.NoError(t, err)
	awaitingSession := f.seedTask("task-awaiting", "TODO", false)
	f.seedMessage("awaiting-tool", "task-awaiting", awaitingSession, "turn-task-awaiting", "tool_execute", shellPayload("awaiting"))
	_, err = f.pool.Writer().Exec(`UPDATE task_sessions SET state='WAITING_FOR_INPUT' WHERE id=?`, awaitingSession)
	require.NoError(t, err)
	resumedSession := f.seedTask("task-resumed", "COMPLETED", false)
	f.seedMessage("resumed-tool", "task-resumed", resumedSession, "turn-task-resumed", "tool_execute", shellPayload("resumed"))
	_, err = f.pool.Writer().Exec(`UPDATE task_sessions SET updated_at=? WHERE id=?`, time.Now().UTC(), resumedSession)
	require.NoError(t, err)
	pendingSession := f.seedTask("task-pending", "COMPLETED", false)
	f.seedMessage("pending-tool", "task-pending", pendingSession, "turn-task-pending", "tool_execute", shellPayload("pending"))
	_, err = f.pool.Writer().Exec(`INSERT INTO queued_messages(task_id,session_id) VALUES('task-pending',?)`, pendingSession)
	require.NoError(t, err)

	archivedSession := f.seedTask("task-archived", "COMPLETED", true)
	f.seedMessage("archived-safe", "task-archived", archivedSession, "turn-task-archived", "tool_execute", shellPayload("archived"))
	protected := genericAccountingPayload(map[string]any{"usage_event_id": "evt-1", "cost_subcents": 9})
	f.seedMessage("archived-protected", "task-archived", archivedSession, "turn-task-archived", "tool_call", protected)
	unknownShape := genericAccountingPayload(map[string]any{"some_tokens": 4, "estimated_usage_cost": "12"})
	f.seedMessage("archived-unknown", "task-archived", archivedSession, "turn-task-archived", "tool_call", unknownShape)

	changedSession := f.seedTask("task-eligibility", "COMPLETED", false)
	f.seedMessage("eligibility-tool", "task-eligibility", changedSession, "turn-task-eligibility", "tool_execute", shellPayload("eligibility"))
	eligible, err := tasksqlite.PayloadTaskEligible(ctx, f.pool.Reader(), "task-eligibility", cutoff)
	require.NoError(t, err)
	require.True(t, eligible)
	_, err = f.pool.Writer().Exec(`UPDATE task_sessions SET state='RUNNING' WHERE id=?`, changedSession)
	require.NoError(t, err)
	eligible, err = tasksqlite.PayloadTaskEligible(ctx, f.pool.Reader(), "task-eligibility", cutoff)
	require.NoError(t, err)
	require.False(t, eligible)

	toolStatus := f.runToolRetention(ctx, now)
	require.Equal(t, "succeeded", toolStatus.Operation.State)
	dataStatus := f.runDataRetention(ctx, now)
	require.Equal(t, "succeeded", dataStatus.Operation.State)

	for _, id := range []string{"active-tool", "queued-tool", "awaiting-tool", "resumed-tool", "pending-tool", "eligibility-tool"} {
		require.NotContains(t, f.messageMetadata(id), "payload_retention", id)
	}
	require.Contains(t, f.messageMetadata("archived-safe"), "payload_retention")
	require.Equal(t, mustJSON(t, seededMetadata("archived-protected", protected)), f.messageMetadata("archived-protected"))
	require.Equal(t, mustJSON(t, seededMetadata("archived-unknown", unknownShape)), f.messageMetadata("archived-unknown"))
	require.Greater(t, sumSkipped(toolStatus.Operation.Skipped, "protected_usage"), int64(0))
	require.Greater(t, sumSkipped(dataStatus.Operation.Results[dataretention.TargetMessages].Skipped, "protected_usage"), int64(0))
	require.Greater(t, sumSkipped(toolStatus.Operation.Skipped, "protected_tasks"), int64(0))
	require.Greater(t, sumSkipped(dataStatus.Operation.Results[dataretention.TargetMessages].Skipped, "protected_tasks"), int64(0))

	assertDeliveryAccountingProof(t, f)
}

func sumSkipped(skipped map[string]int64, key string) int64 {
	if skipped == nil {
		return 0
	}
	return skipped[key]
}

func (f *cleanupFixture) seedDeliveryStream(t *testing.T, streamID, taskID, sessionID, turnID string, payload map[string]any, projectedAt time.Time) {
	t.Helper()
	ctx := context.Background()
	encoded, err := json.Marshal(payload)
	require.NoError(t, err)
	event := &models.AgentDeliveryEvent{
		SessionID: sessionID, IncarnationID: "inc-" + taskID, HarnessGeneration: 1,
		StreamID: streamID, Sequence: 1, EventType: "message_chunk",
		Payload: encoded, ReceivedAt: projectedAt,
	}
	inserted, err := f.tasks.ReceiveAgentDeliveryEvent(ctx, event, 1)
	require.NoError(t, err)
	require.True(t, inserted)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE agent_delivery_inbox SET projected_at=? WHERE stream_id=? AND sequence=1`), projectedAt, streamID)
	require.NoError(t, err)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE agent_delivery_cursors SET projected_sequence=1 WHERE stream_id=?`), streamID)
	require.NoError(t, err)
	completed := projectedAt
	_, err = f.tasks.PutAgentDeliveryEffect(ctx, &models.AgentDeliveryEffect{
		EffectKey: "agent_delivery.event:" + streamID + ":1", StreamID: streamID, Sequence: 1,
		EffectType: "agent_delivery.event", State: models.DeliveryEffectCompleted,
		SessionID: sessionID, IncarnationID: "inc-" + taskID, HarnessGeneration: 1,
		CreatedAt: projectedAt, CompletedAt: &completed,
	})
	require.NoError(t, err)
}

func assertDeliveryAccountingProof(t *testing.T, f *cleanupFixture) {
	t.Helper()
	ctx := context.Background()
	taskID, sessionID, turnID := "task-archived", "session-task-archived", "turn-task-archived"
	// Relative to the repository clock: beyond the payload grace period and
	// inside the replay window so compaction prunes bodies without retiring rows.
	projectedAt := time.Now().UTC().Add(-2 * time.Hour)

	proofEnvelope := map[string]any{
		"type": "message_chunk", "text": "accounting proof output",
		"session_id": sessionID, "turn_id": turnID, "model": "claude-sonnet-5",
		"usage": map[string]any{
			"input_tokens": 100, "output_tokens": 20, "output_tokens_present": true,
			"cached_read_tokens": 5, "cached_write_tokens": 3, "thought_tokens": 7,
			"total_tokens": 135, "provider_reported_cost_subcents": 42,
			"provider_reported_cost_present": true, "estimated": false,
		},
		"usage_observation": map[string]any{
			"schema_version": 1, "source": "response",
			"provider_thread_id": "thread-proof", "provider_turn_id": "pturn-proof",
			"provider_response_id": "resp-proof", "scope": "direct",
			"completeness": "exact", "model": "claude-sonnet-5",
		},
	}
	unprovedEnvelope := map[string]any{
		"type": "message_chunk", "text": "unproved accounting output",
		"session_id": sessionID, "turn_id": turnID, "model": "claude-sonnet-5",
		"usage": map[string]any{
			"input_tokens": 55, "output_tokens": 10, "output_tokens_present": true,
			"total_tokens": 65, "provider_reported_cost_subcents": 17,
			"provider_reported_cost_present": true,
		},
		"usage_observation": map[string]any{
			"schema_version": 1, "source": "response",
			"provider_thread_id": "thread-unproved", "provider_turn_id": "pturn-unproved",
			"provider_response_id": "resp-unproved", "scope": "direct",
			"completeness": "exact", "model": "claude-sonnet-5",
		},
	}
	safe := map[string]any{"type": "message_chunk", "text": "safe delivery output"}
	f.seedDeliveryStream(t, "stream-proof", taskID, sessionID, turnID, proofEnvelope, projectedAt)
	f.seedDeliveryStream(t, "stream-unproved", taskID, sessionID, turnID, unprovedEnvelope, projectedAt)
	f.seedDeliveryStream(t, "stream-safe", taskID, sessionID, turnID, safe, projectedAt)

	namespace := uuid.MustParse("2f6a6f8c-6c1b-4b8a-9e3e-7a6d2c5b9f10")
	usageEventID := uuid.NewSHA1(namespace, []byte("native\x00"+sessionID+"\x00thread-proof\x00pturn-proof\x00resp-proof")).String()
	_, err := f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		INSERT INTO task_usage_events (
			usage_event_id, task_id, session_id, turn_id, usage_binding_id,
			agent_profile_id, agent_type, model, provider,
			provider_thread_id, provider_turn_id, provider_response_id,
			native_scope, measurement_source, usage_completeness, usage_schema_version,
			tokens_in, tokens_cached_read, tokens_cached_write, tokens_out, tokens_thought,
			tokens_total, cost_subcents, cost_source, estimated, contract_version, occurred_at, created_at
		) VALUES (?, ?, ?, ?, '', 'profile-1', 'claude', 'claude-sonnet-5', 'anthropic',
			'thread-proof', 'pturn-proof', 'resp-proof', 'direct', 'response', 'exact', 1,
			100, 5, 3, 20, 7, 135, 42, 'provider_reported', 0, 1, ?, ?)`),
		usageEventID, taskID, sessionID, turnID, fixtureOldTime, fixtureOldTime)
	require.NoError(t, err)

	beforeUnproved, err := json.Marshal(unprovedEnvelope)
	require.NoError(t, err)
	result, err := f.tasks.RunAgentDeliveryRetentionBatch(ctx, models.AgentDeliveryRetentionBatchOptions{})
	require.NoError(t, err)
	require.GreaterOrEqual(t, result.ProtectedAccountingSkips, 1)
	require.GreaterOrEqual(t, result.EventPayloadsPruned, 2)

	var retainedPayload string
	var prunedAt *time.Time
	require.NoError(t, f.pool.Reader().QueryRowx(`SELECT payload, payload_pruned_at FROM agent_delivery_inbox WHERE stream_id='stream-unproved'`).Scan(&retainedPayload, &prunedAt))
	require.Equal(t, string(beforeUnproved), retainedPayload)
	require.Nil(t, prunedAt)
	for _, stream := range []string{"stream-proof", "stream-safe"} {
		var payload string
		var pruned *time.Time
		err = f.pool.Reader().QueryRowx(
			`SELECT payload, payload_pruned_at FROM agent_delivery_inbox WHERE stream_id=?`, stream,
		).Scan(&payload, &pruned)
		require.NoError(t, err, stream)
		require.Empty(t, payload, stream)
		require.NotNil(t, pruned, stream)
	}
}
