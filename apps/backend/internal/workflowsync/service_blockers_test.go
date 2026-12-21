package workflowsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/authcircuit"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	workflowservice "github.com/kandev/kandev/internal/workflow/service"
)

type fakeBlockerResolver struct {
	refs   []workflowmodels.SyncBlockerRef
	groups []workflowmodels.SyncBlockerGroup
	err    error
}

func (f *fakeBlockerResolver) ResolveSyncBlockers(
	_ context.Context,
	_ string,
	refs []workflowmodels.SyncBlockerRef,
) ([]workflowmodels.SyncBlockerGroup, error) {
	f.refs = refs
	if f.err != nil {
		return nil, f.err
	}
	return f.groups, nil
}

func setupBlockerStatusService(t *testing.T, resolver *fakeBlockerResolver) (*Service, *fakeApplier) {
	t.Helper()
	store := setupTestStore(t)
	applier := &fakeApplier{}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := NewService(store, fakeGitHubClients{}, nil, nil, applier, log)
	svc.SetBlockerResolver(resolver)
	return svc, applier
}

func blockedSyncApplierResult() *workflowservice.SyncApplyResult {
	return &workflowservice.SyncApplyResult{
		Warnings: []string{`workflow "Build" was removed from the sync source but still has 1 task(s); move or archive them, then sync again`},
		BlockedWorkflows: []workflowmodels.SyncBlockerRef{{
			WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build", WarningIndex: 0,
		}},
	}
}

func TestBlockedWorkflowStatus(t *testing.T) {
	ctx := context.Background()
	resolver := &fakeBlockerResolver{}
	svc, applier := setupBlockerStatusService(t, resolver)
	configureWorkspace(t, svc, "ws-1")

	cfg, err := svc.store.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	applier.result = blockedSyncApplierResult()
	_, err = svc.applyFetchedFiles(ctx, cfg, []fetchedFile{
		{path: "flows/broken.yml", content: []byte("not: [valid")},
	}, syncManual)
	require.NoError(t, err)

	cfg, err = svc.store.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	require.Len(t, cfg.LastWarnings, 2)
	require.Len(t, cfg.LastBlockedWorkflows, 1)
	assert.Equal(t, 1, cfg.LastBlockedWorkflows[0].WarningIndex,
		"the reference must be offset past parse warnings")
	assert.Equal(t, "wf-old", cfg.LastBlockedWorkflows[0].WorkflowID)

	// Reload resolves live owners and titles; nothing task-shaped is persisted.
	resolver.groups = []workflowmodels.SyncBlockerGroup{{
		SyncBlockerRef: cfg.LastBlockedWorkflows[0].SyncBlockerRef,
		Tasks: []workflowmodels.SyncBlockerTask{
			{ID: "task-1", Title: "Review logs"},
			{ID: "task-2", Title: "Check release"},
		},
	}}
	hydrated, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Equal(t, []workflowmodels.SyncBlockerRef{{
		WorkflowID: "wf-old", SourcePath: "old/build.yml", Name: "Build", WarningIndex: 1,
	}}, resolver.refs)
	require.Len(t, hydrated.LastBlockedWorkflows, 1)
	assert.Equal(t, []workflowmodels.SyncBlockerTask{
		{ID: "task-1", Title: "Review logs"},
		{ID: "task-2", Title: "Check release"},
	}, hydrated.LastBlockedWorkflows[0].Tasks)
	stored, err := svc.store.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Empty(t, stored.LastBlockedWorkflows[0].Tasks,
		"resolved task data must never be written with the status")

	// Stale identity (workflow deleted or path replaced) removes controls but
	// never the original text warning.
	resolver.groups = nil
	stale, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Len(t, stale.LastWarnings, 2)
	assert.Empty(t, stale.LastBlockedWorkflows)

	// A read failure is not an empty result: text warnings remain and no
	// action can be offered.
	resolver.err = errors.New("task read failed")
	failing, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Len(t, failing.LastWarnings, 2)
	assert.Empty(t, failing.LastBlockedWorkflows)

	// A source reset clears the references with the warnings.
	resolver.err = nil
	_, err = svc.SetConfigForWorkspace(ctx, "ws-1", &SetConfigRequest{RepoOwner: "acme", RepoName: "other"})
	require.NoError(t, err)
	reset, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Empty(t, reset.LastWarnings)
	assert.Empty(t, reset.LastBlockedWorkflows)

	// The next successful sync with no blockers clears both together.
	cfg, err = svc.store.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	applier.result = &workflowservice.SyncApplyResult{}
	_, err = svc.applyFetchedFiles(ctx, cfg, nil, syncManual)
	require.NoError(t, err)
	cleared, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	require.NoError(t, err)
	assert.Empty(t, cleared.LastBlockedWorkflows)
}

func TestBlockedWorkflowStatusDeniedRead(t *testing.T) {
	ctx := context.Background()
	svc, _ := setupBlockerStatusService(t, &fakeBlockerResolver{})
	configureWorkspace(t, svc, "ws-1")
	svc.SetWorkspaceAuthorizer(func(context.Context, string) error {
		return repoerrors.ErrWorkspaceNotFound
	})

	cfg, err := svc.GetConfigForWorkspace(ctx, "ws-1")
	assert.Nil(t, cfg)
	assert.ErrorIs(t, err, repoerrors.ErrWorkspaceNotFound)
}

func TestBlockedWorkflowStatusCorruptReferencesStayTextOnly(t *testing.T) {
	for name, blockedJSON := range map[string]string{
		"syntax error":      `{`,
		"partial type loss": `[{"workflow_id":"wf-old","source_path":"old/build.yml","name":"Build","warning_index":"bad"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			store := setupTestStore(t)
			ctx := context.Background()
			_, err := store.UpsertConfigForWorkspace(ctx, "ws-1", testRequest())
			require.NoError(t, err)
			at := time.Now().UTC()
			require.NoError(t, store.RecordSyncStatus(
				ctx, "ws-1", true, "", []string{"legacy warning"}, nil, "hash", at, authcircuit.State{},
			))
			_, err = store.db.Exec(
				`UPDATE workflow_sync_configs SET last_blocked_workflows = ? WHERE workspace_id = 'ws-1'`,
				blockedJSON,
			)
			require.NoError(t, err)

			cfg, err := store.GetConfigForWorkspace(ctx, "ws-1")
			require.NoError(t, err)
			assert.Equal(t, []string{"legacy warning"}, cfg.LastWarnings)
			assert.Empty(t, cfg.LastBlockedWorkflows)
		})
	}
}
