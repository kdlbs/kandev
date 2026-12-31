package cleanup

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/system/dataretention"
	"github.com/kandev/kandev/internal/system/toolretention"
	"github.com/kandev/kandev/internal/task/models"
)

func legacyCompressedShellMetadata(stdout string, extra map[string]any) map[string]any {
	metadata := map[string]any{
		"tool_call_id": "tool-call-compressed",
		"title":        "run command",
		"status":       "complete",
		"normalized": map[string]any{
			"kind": "shell_exec",
			"shell_exec": map[string]any{
				"command": "run",
				"output": map[string]any{
					"stdout": stdout, "stderr": "", "exit_code": 0, "truncated": false,
				},
			},
		},
	}
	for key, value := range extra {
		metadata[key] = value
	}
	return metadata
}

func seedLegacyInlineShell(t *testing.T, f *cleanupFixture, id, taskID, sessionID, turnID string, metadata map[string]any) {
	t.Helper()
	f.seedMessage(id, taskID, sessionID, turnID, "tool_execute", map[string]any{"placeholder": "legacy"})
	raw, err := json.Marshal(metadata)
	require.NoError(t, err)
	_, err = f.pool.Writer().Exec(f.pool.Writer().Rebind(`
		UPDATE task_session_messages
		SET metadata=?, payload_digest='', payload_size=0, created_at=?, updated_at=?
		WHERE id=?`), string(raw), fixtureOldTime, fixtureOldTime, id)
	require.NoError(t, err)
	f.setTaskTimes(taskID, sessionID, turnID, fixtureOldTime)
}

type compressedCleanupFixture struct {
	f                   *cleanupFixture
	unsharedID          string
	sharedID            string
	protectedID         string
	usageID             string
	unsharedDigest      string
	sharedDigest        string
	usageDigest         string
	unsharedOutput      string
	sharedOutput        string
	usageOutput         string
	unsharedCompressed  int64
	sharedCompressed    int64
	unsharedUpdatedText string
	sharedUpdatedText   string
}

func newCompressedCleanupFixture(t *testing.T, now time.Time) *compressedCleanupFixture {
	t.Helper()
	f := newCleanupFixture(t)
	unsharedSession := f.seedTask("task-unshared", "COMPLETED", false)
	sharedSession := f.seedTask("task-shared", "COMPLETED", false)
	protectedSession := f.seedTask("task-protected", "IN_PROGRESS", false)
	usageSession := f.seedTask("task-usage", "COMPLETED", false)
	unsharedOutput := strings.Repeat("unshared-log-", 500)
	sharedOutput := strings.Repeat("shared-log-", 500)
	usageOutput := strings.Repeat("usage-log-", 500)
	seedLegacyInlineShell(t, f, "compressed-unshared", "task-unshared", unsharedSession, "turn-task-unshared",
		legacyCompressedShellMetadata(unsharedOutput, nil))
	seedLegacyInlineShell(t, f, "compressed-shared", "task-shared", sharedSession, "turn-task-shared",
		legacyCompressedShellMetadata(sharedOutput, nil))
	f.seedMessage("compressed-protected", "task-protected", protectedSession, "turn-task-protected",
		"tool_execute", legacyCompressedShellMetadata(sharedOutput, nil))
	seedLegacyInlineShell(t, f, "compressed-usage", "task-usage", usageSession, "turn-task-usage",
		legacyCompressedShellMetadata(usageOutput, map[string]any{
			"result": map[string]any{"token_usage": map[string]any{"total_tokens": 9}},
		}))
	for attempt := 0; attempt < 20; attempt++ {
		result, err := f.tasks.RunDetailPackingBatch(context.Background(), tasksqliteDetailPackOptions(now))
		require.NoError(t, err)
		if !result.Continuation {
			break
		}
	}
	require.NotEmpty(t, f.messageDigest(t, "compressed-unshared"))
	require.NotEmpty(t, f.messageDigest(t, "compressed-shared"))
	require.NotEmpty(t, f.messageDigest(t, "compressed-usage"))
	require.Equal(t, f.messageDigest(t, "compressed-protected"), f.messageDigest(t, "compressed-shared"))
	return &compressedCleanupFixture{
		f: f, unsharedID: "compressed-unshared", sharedID: "compressed-shared",
		protectedID: "compressed-protected", usageID: "compressed-usage",
		unsharedDigest: f.messageDigest(t, "compressed-unshared"),
		sharedDigest:   f.messageDigest(t, "compressed-shared"),
		usageDigest:    f.messageDigest(t, "compressed-usage"),
		unsharedOutput: unsharedOutput, sharedOutput: sharedOutput, usageOutput: usageOutput,
		unsharedCompressed:  f.compressedSize(t, "compressed-unshared"),
		sharedCompressed:    f.compressedSize(t, "compressed-shared"),
		unsharedUpdatedText: f.messageUpdatedAt(t, "compressed-unshared"),
		sharedUpdatedText:   f.messageUpdatedAt(t, "compressed-shared"),
	}
}

func tasksqliteDetailPackOptions(now time.Time) models.DetailPackingBatchOptions {
	return models.DetailPackingBatchOptions{Now: now, Cutoff: now.AddDate(0, 0, -7)}
}
func (f *cleanupFixture) messageDigest(t *testing.T, id string) string {
	t.Helper()
	var digest string
	require.NoError(t, f.pool.Reader().Get(&digest,
		`SELECT COALESCE(payload_digest,'') FROM task_session_messages WHERE id=?`, id))
	return digest
}

func (f *cleanupFixture) payloadSize(t *testing.T, id string) int64 {
	t.Helper()
	var size int64
	require.NoError(t, f.pool.Reader().Get(&size,
		`SELECT COALESCE(payload_size,0) FROM task_session_messages WHERE id=?`, id))
	return size
}

func (f *cleanupFixture) compressedSize(t *testing.T, messageID string) int64 {
	t.Helper()
	var size int64
	require.NoError(t, f.pool.Reader().Get(&size, `
		SELECT p.compressed_size FROM task_message_payloads p
		JOIN task_session_messages m ON m.payload_digest = p.digest
		WHERE m.id = ?`, messageID))
	return size
}

func (f *cleanupFixture) messageUpdatedAt(t *testing.T, id string) string {
	t.Helper()
	var updated string
	require.NoError(t, f.pool.Reader().Get(&updated,
		`SELECT CAST(updated_at AS TEXT) FROM task_session_messages WHERE id=?`, id))
	return updated
}

func (f *cleanupFixture) payloadExists(t *testing.T, digest string) bool {
	t.Helper()
	var count int
	require.NoError(t, f.pool.Reader().Get(&count,
		`SELECT COUNT(1) FROM task_message_payloads WHERE digest=?`, digest))
	return count == 1
}

func (f *cleanupFixture) assertCompressedOutputReadable(t *testing.T, id, wantOutput string) {
	t.Helper()
	message, err := f.tasks.GetMessage(context.Background(), id)
	require.NoError(t, err)
	require.NoError(t, f.tasks.RehydrateMessagePayload(context.Background(), message))
	normalized := message.Metadata["normalized"].(map[string]any)
	shell := normalized["shell_exec"].(map[string]any)
	output := shell["output"].(map[string]any)
	require.Equal(t, wantOutput, output["stdout"])
}

func (f *cleanupFixture) assertCompressedRemoved(t *testing.T, id string) {
	t.Helper()
	raw := f.messageMetadata(id)
	require.Contains(t, raw, "payload_retention")
	require.Equal(t, "", f.messageDigest(t, id))
	require.Zero(t, f.payloadSize(t, id))
}

func TestCleanupRemovesCompressedOutput(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	ctx := context.Background()
	expectedBytes := func(c *compressedCleanupFixture) int64 {
		return c.unsharedCompressed + c.sharedCompressed
	}

	t.Run("unified", func(t *testing.T) {
		c := newCompressedCleanupFixture(t, now)
		f := c.f
		svc := startRunService(t, f, Options{}, now)
		previewID, err := svc.Analyze(ctx, Selection{
			Scope: ScopeFinishedOrArchived, Age: Age{Value: 30, Unit: AgeUnitDays},
			Categories: []CategorySelection{{ID: CategoryToolPayloads, Enabled: true}},
		})
		require.NoError(t, err)
		status := waitAnalysis(t, svc, previewID, 15*time.Second)
		require.Equal(t, "succeeded", status.Last.State)
		estimate := estimateFor(status, CategoryToolPayloads)
		require.Equal(t, int64(2), estimate.Rows)
		require.Equal(t, expectedBytes(c), estimate.LogicalBytes)
		require.GreaterOrEqual(t, status.Last.Skipped["protected_usage"], int64(1))
		created, err := svc.Run(ctx, RunRequest{PreviewID: previewID, RequestID: "compressed-unified", BackupChoice: "skip"}, "admin")
		require.NoError(t, err)
		view := waitRun(t, svc, created.ID, 15*time.Second)
		require.Equal(t, "succeeded", view.State)
		require.Equal(t, int64(2), view.AppliedRows)
		require.Equal(t, estimate.LogicalBytes, view.AppliedBytes)
		assertCompressedCleanupOutcome(t, c)
	})

	t.Run("tool retention V1", func(t *testing.T) {
		c := newCompressedCleanupFixture(t, now)
		f := c.f
		svc := toolretention.New(f.pool, toolretention.Options{
			Now:          func() time.Time { return now },
			CreateBackup: func(context.Context) (string, error) { return "verified-receipt", nil },
			VerifyBackup: func(context.Context, string) error { return nil },
		})
		svc.Start(ctx)
		defer svc.Stop()
		analysisID, err := svc.Analyze(ctx, toolretention.Age{Value: 3, Unit: "months"})
		require.NoError(t, err)
		waitFor(t, ctx, func() bool {
			status, getErr := svc.Get(ctx)
			return getErr == nil && status.Operation != nil && status.Operation.ID == analysisID && status.Operation.State != "running"
		})
		status, err := svc.Get(ctx)
		require.NoError(t, err)
		estimateBytes := status.Operation.PayloadBytes
		require.Equal(t, expectedBytes(c), estimateBytes)
		saved, err := svc.Save(ctx, toolretention.Update{
			Enabled: true, Age: toolretention.Age{Value: 3, Unit: "months"},
			Revision: status.Policy.Revision, BackupChoice: "skip",
		})
		require.NoError(t, err)
		waitFor(t, ctx, func() bool {
			current, getErr := svc.Get(ctx)
			return getErr == nil && current.Policy.Enabled && current.Preparation.State == "ready" &&
				current.Operation != nil && current.Operation.ID != analysisID && current.Operation.State != "running"
		})
		_ = saved
		status, err = svc.Get(ctx)
		require.NoError(t, err)
		require.Equal(t, "succeeded", status.Operation.State)
		require.Equal(t, estimateBytes, status.Operation.PayloadBytes)
		require.GreaterOrEqual(t, status.Operation.Skipped["protected_usage"], int64(1))
		assertCompressedCleanupOutcome(t, c)
	})

	t.Run("data retention messages", func(t *testing.T) {
		c := newCompressedCleanupFixture(t, now)
		f := c.f
		svc := dataretention.New(f.pool, dataretention.Options{
			Now:          func() time.Time { return now },
			CreateBackup: func(context.Context) (string, error) { return "verified-receipt", nil },
			VerifyBackup: func(context.Context, string) error { return nil },
		})
		svc.Start(ctx)
		defer svc.Stop()
		draft := dataretention.DefaultPolicy()
		draft.Messages.Enabled = true
		draft.Messages.Age = dataretention.Age{Days: 30}
		analysisID, err := svc.Analyze(ctx, draft)
		require.NoError(t, err)
		waitFor(t, ctx, func() bool {
			status, getErr := svc.Get(ctx)
			return getErr == nil && status.LastAnalysis != nil && status.LastAnalysis.ID == analysisID &&
				status.LastAnalysis.State != "running"
		})
		status, err := svc.Get(ctx)
		require.NoError(t, err)
		estimateBytes := status.LastAnalysis.Results[dataretention.TargetMessages].Bytes
		require.Equal(t, expectedBytes(c), estimateBytes)
		policy := dataretention.DefaultPolicy()
		policy.Messages.Enabled = true
		policy.Messages.Age = dataretention.Age{Days: 30}
		policy.Revision = status.Policy.Revision
		_, err = svc.Save(ctx, dataretention.Update{Policy: policy, BackupChoice: "skip"})
		require.NoError(t, err)
		waitFor(t, ctx, func() bool {
			current, getErr := svc.Get(ctx)
			return getErr == nil && current.Active && current.Preparation.State == "ready" &&
				current.Operation != nil && current.Operation.ID != analysisID &&
				current.Operation.Kind == "cleanup" && current.Operation.State != "running"
		})
		status, err = svc.Get(ctx)
		require.NoError(t, err)
		require.Equal(t, "succeeded", status.Operation.State)
		result := status.Operation.Results[dataretention.TargetMessages]
		require.Equal(t, estimateBytes, result.Bytes)
		require.GreaterOrEqual(t, result.Skipped["protected_usage"], int64(1))
		assertCompressedCleanupOutcome(t, c)
	})
}

func assertCompressedCleanupOutcome(t *testing.T, c *compressedCleanupFixture) {
	t.Helper()
	f := c.f
	f.assertCompressedRemoved(t, c.unsharedID)
	require.False(t, f.payloadExists(t, c.unsharedDigest))
	require.Equal(t, c.unsharedUpdatedText, f.messageUpdatedAt(t, c.unsharedID))
	f.assertCompressedRemoved(t, c.sharedID)
	require.True(t, f.payloadExists(t, c.sharedDigest), "shared payload must remain for the protected message")
	require.Equal(t, c.sharedUpdatedText, f.messageUpdatedAt(t, c.sharedID))
	require.Equal(t, c.sharedDigest, f.messageDigest(t, c.protectedID))
	require.NotContains(t, f.messageMetadata(c.protectedID), "payload_retention")
	f.assertCompressedOutputReadable(t, c.protectedID, c.sharedOutput)
	require.Equal(t, c.usageDigest, f.messageDigest(t, c.usageID))
	require.NotContains(t, f.messageMetadata(c.usageID), "payload_retention")
	require.True(t, f.payloadExists(t, c.usageDigest))
	f.assertCompressedOutputReadable(t, c.usageID, c.usageOutput)
}
