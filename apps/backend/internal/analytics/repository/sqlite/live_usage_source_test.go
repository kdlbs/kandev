package sqlite

import (
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/common/usagehistory"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestReadLiveUsageSource(t *testing.T)         { testReadLiveUsageSource(t, false) }
func TestReadLiveUsageSourcePostgres(t *testing.T) { testReadLiveUsageSource(t, true) }

// @covers AC-COSTS-USAGE-IMPORT-005.9
func testReadLiveUsageSource(t *testing.T, postgres bool) {
	fixture := newSourceAdoptionFixture(t, postgres)
	fixture.repo.SetUsageHistoryEnabled(false)
	fixture.createSession(t, "ws", "task", "session", "local")
	fixture.createSession(t, "ws", "task", "pending", "")
	fixture.createSession(t, "ws", "fork", "forked", "forked-transcript")
	fixture.createSession(t, "ws", "transfer", "transferred", "transferred-transcript")
	fixture.createSession(t, "ws", "unmoved", "denied-transfer", "unmoved-transcript")
	fixture.createSession(t, "ws", "task", "shared", "shared-transcript")
	fixture.createSession(t, "other-ws", "other-task", "other-session", "shared-transcript")
	fixture.createSession(t, "ws", "task", "guarded", "erased-transcript")
	write := func(query string, args ...any) {
		t.Helper()
		_, err := fixture.db.Exec(fixture.db.Rebind(query), args...)
		require.NoError(t, err)
	}
	write(`UPDATE task_sessions SET metadata = ? WHERE id = 'forked'`,
		`{"acp":{"session_id":"forked-transcript"},"codex_fork_source_session_id":"parent"}`)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	write(`INSERT INTO task_transfer_audit
		(id,operation_id,actor_kind,task_id,source_workspace_id,source_workflow_id,source_step_id,
		 destination_workspace_id,destination_workflow_id,destination_step_id,task_generation,session_census_json,
		 preservation_digest,idempotency_key,preservation_policy,result,created_at)
		VALUES ('audit','operation','user','transfer','old','wf-a','step-a','ws','wf-b','step-b',?,'[]','digest','idem','preserve','transferred',?)`, at, at)
	require.NoError(t, fixture.tasks.RecordTaskTransferAttempt(t.Context(), taskmodels.TaskTransferCommand{
		TaskID:                    "unmoved",
		ExpectedSourceWorkspaceID: "ws",
		DestinationWorkspaceID:    "other-ws",
		ExpectedTaskUpdatedAt:     at,
		Actor:                     taskmodels.TaskTransferActor{Kind: taskmodels.TaskTransferActorRejected, ID: "viewer"},
	}, taskmodels.TaskTransferAuditDenied))
	write(`INSERT INTO usage_collection_source_guards (source_hash,scope_hash,erased) VALUES (?, ?, 1)`,
		usageSourceGuardHash("usage-transcript", "erased-transcript"), usageSourceGuardHash("usage-scope", usageScopeID("ws", "org-adopt")))

	ctx := authn.WithIdentity(t.Context(), authn.Identity{UserID: "viewer", OrgID: "org-adopt"})
	for _, test := range []struct {
		task, session, transcript string
		ineligible                bool
	}{
		{task: "task", session: "session", transcript: "local"},
		{task: "task", session: "pending"},
		{task: "fork", session: "forked", ineligible: true},
		{task: "transfer", session: "transferred", ineligible: true},
		{task: "unmoved", session: "denied-transfer", transcript: "unmoved-transcript"},
		{task: "task", session: "shared", ineligible: true},
		{task: "task", session: "guarded", ineligible: true},
	} {
		t.Run(test.session, func(t *testing.T) {
			source, err := fixture.repo.ReadLiveUsageSource(ctx, "ws", test.task, test.session)
			require.NoError(t, err)
			require.Equal(t, test.transcript, source.TranscriptID)
			require.Equal(t, test.ineligible, source.Ineligible)
			require.NotEmpty(t, source.SessionIncarnationID)
		})
	}
	_, err := fixture.repo.ReadLiveUsageSource(ctx, "ws", "other-task", "other-session")
	require.ErrorIs(t, err, usagehistory.ErrNotVisible)
	foreign := authn.WithIdentity(t.Context(), authn.Identity{UserID: "foreign", OrgID: "different-org"})
	_, err = fixture.repo.ReadLiveUsageSource(foreign, "ws", "task", "session")
	require.ErrorIs(t, err, usagehistory.ErrNotVisible)

	var retainedRows int
	require.NoError(t, fixture.db.Get(&retainedRows, `SELECT
		(SELECT COUNT(*) FROM usage_subjects) + (SELECT COUNT(*) FROM usage_collection_bindings) +
		(SELECT COUNT(*) FROM usage_collection_grants) + (SELECT COUNT(*) FROM usage_collection_contexts) +
		(SELECT COUNT(*) FROM usage_scope_fences) + (SELECT COUNT(*) FROM usage_collection_guard_workspaces)`))
	require.Zero(t, retainedRows)
	require.NoError(t, fixture.db.Get(&retainedRows, `SELECT COUNT(*) FROM usage_collection_source_guards`))
	require.Equal(t, 1, retainedRows)

	write(`INSERT INTO usage_scope_fences (fence_kind,fence_id,state,generation,updated_at)
		VALUES ('organization','org-adopt','erasing',1,?)`, at)
	erasing, err := fixture.repo.ReadLiveUsageSource(ctx, "ws", "task", "session")
	require.NoError(t, err)
	require.True(t, erasing.Ineligible)
	require.Empty(t, erasing.TranscriptID)
}
