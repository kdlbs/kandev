package models

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestReduceCleanupSnapshotKeepsUnreducibleSnapshots(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name, snapshot, reason string
	}{
		{"empty", ``, payloadMalformed},
		{"invalid json", `{"workspace_id":`, payloadMalformed},
		{"not an object", `[1,2]`, payloadMalformed},
		{"null", `null`, payloadMalformed},
		{"numeric workspace", `{"workspace_id":7,"progress":"x"}`, payloadMalformed},
		{"manifest object", `{"archive_source_manifest":{"manifest":1},"progress":"x"}`, payloadMalformed},
		{"manifest field has wrong type", `{"archive_source_manifest":[{"task_id":7}],"progress":"x"}`, payloadMalformed},
		{"manifest without workspace id", `{"archive_source_manifest":[{"task_id":"t","cleanup_job_id":"j","worktree_id":"w","repository_id":"r"}],"worktrees":[],"progress":"x"}`, payloadMalformed},
		{"manifest without worktrees", `{"archive_source_manifest":[{"task_id":"t","cleanup_job_id":"j","worktree_id":"w","repository_id":"r"}],"workspace_id":"ws","progress":"x"}`, payloadMalformed},
		{"manifest with null worktrees", `{"archive_source_manifest":[{"task_id":"t","cleanup_job_id":"j","worktree_id":"w","repository_id":"r"}],"workspace_id":"ws","worktrees":null,"progress":"x"}`, payloadMalformed},
		{"manifest without a matching worktree", `{"archive_source_manifest":[{"task_id":"t","cleanup_job_id":"j","worktree_id":"missing","repository_id":"r"}],"workspace_id":"ws","worktrees":[{"id":"w","task_id":"t","repository_id":"r"}],"progress":"x"}`, payloadMalformed},
		{"manifest with null workspace identity", `{"archive_source_manifest":[{}],"workspace_id":null,"worktrees":[],"progress":"x"}`, payloadMalformed},
		{"manifest with empty workspace identity", `{"archive_source_manifest":[{}],"workspace_id":"","worktrees":[],"progress":"x"}`, payloadMalformed},
		{"worktrees string", `{"worktrees":"w1","progress":"x"}`, payloadMalformed},
		{"worktree field has wrong type", `{"worktrees":[{"id":7}],"progress":"x"}`, payloadMalformed},
		{"already reduced", `{"workspace_id":"ws","snapshot_reduced":{"version":1},"progress":"x"}`, "already_removed"},
		{"only retained keys", `{"archive_source_manifest":[],"workspace_id":"ws","worktrees":[]}`, "no_payload"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ReduceCleanupSnapshot(tt.snapshot, at)
			require.NoError(t, err)
			require.Equal(t, tt.reason, got.Reason)
			require.Equal(t, tt.snapshot, got.Snapshot)
			require.Zero(t, got.RemovedBytes)
		})
	}
}

func TestReduceCleanupSnapshotKeepsEvidenceBytes(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	snapshot := `{"progress":"` + strings.Repeat("x", 512) + `","worktrees":[ {"id":"w1","task_id":"t","repository_id":"r"} ],` +
		`"workspace_id":"ws-1","archive_source_manifest":[{"task_id":"t", "cleanup_job_id":"j", "worktree_id":"w1", "repository_id":"r"}],` +
		`"managed_delete":{"version":1,"operation_id":"delete-1"},"sessions":[{"id":"s"}]}`
	got, err := ReduceCleanupSnapshot(snapshot, at)
	require.NoError(t, err)
	require.Empty(t, got.Reason)
	require.Equal(t, int64(len(snapshot)-len(got.Snapshot)), got.RemovedBytes)
	require.Positive(t, got.RemovedBytes)

	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(got.Snapshot), &fields))
	require.Equal(t, `[ {"id":"w1","task_id":"t","repository_id":"r"} ]`, string(fields["worktrees"]))
	require.Equal(t, `"ws-1"`, string(fields["workspace_id"]))
	require.Equal(t, `[{"task_id":"t", "cleanup_job_id":"j", "worktree_id":"w1", "repository_id":"r"}]`, string(fields["archive_source_manifest"]))
	require.Equal(t, `{"version":1,"operation_id":"delete-1"}`, string(fields["managed_delete"]))
	require.NotContains(t, fields, "progress")
	require.NotContains(t, fields, "sessions")
	var marker struct {
		RemovedFields []string `json:"removed_fields"`
	}
	require.NoError(t, json.Unmarshal(fields[snapshotReducedKey], &marker))
	require.Equal(t, []string{"progress", "sessions"}, marker.RemovedFields)

	again, err := ReduceCleanupSnapshot(snapshot, at)
	require.NoError(t, err)
	require.Equal(t, got, again, "the same input must encode to the same bytes")

	second, err := ReduceCleanupSnapshot(got.Snapshot, at.Add(time.Hour))
	require.NoError(t, err)
	require.Equal(t, "already_removed", second.Reason)
	require.Equal(t, got.Snapshot, second.Snapshot)
}
