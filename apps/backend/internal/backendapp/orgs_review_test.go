package backendapp

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/org"
	pluginstate "github.com/kandev/kandev/internal/plugins/state"
	"github.com/kandev/kandev/internal/secrets"
	usermodels "github.com/kandev/kandev/internal/user/models"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	analyticssqlite "github.com/kandev/kandev/internal/analytics/repository/sqlite"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	taskservice "github.com/kandev/kandev/internal/task/service"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type orgReviewSecretDeleter struct {
	workspaceIDs []string
}

func (d *orgReviewSecretDeleter) DeleteWorkspaceSecrets(_ context.Context, workspaceID string) error {
	d.workspaceIDs = append(d.workspaceIDs, workspaceID)
	return nil
}

type orgReviewTenantSecretLifecycle struct {
	org.SecretLifecycle
	beforeDelete func(context.Context, string)
}

func (s orgReviewTenantSecretLifecycle) DeleteOrgSecrets(ctx context.Context, id string) error {
	s.beforeDelete(ctx, id)
	return s.SecretLifecycle.DeleteOrgSecrets(ctx, id)
}

func TestOrganizationDeletionUsesWorkspaceLifecycle(t *testing.T) {
	ctx := context.Background()
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "org-delete.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(raw, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	taskRepo, cleanupTaskRepo, err := repository.Provide(database, database, nil)
	if err != nil {
		t.Fatalf("task repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanupTaskRepo() })
	analyticsRepo, err := analyticssqlite.NewWithDB(database, database)
	if err != nil {
		t.Fatalf("analytics repository: %v", err)
	}
	accounts, cleanupAccounts, err := userstore.Provide(database, database)
	if err != nil {
		t.Fatalf("user repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanupAccounts() })
	log, err := logger.NewFromZap(zap.NewNop())
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	t.Cleanup(eventBus.Close)
	taskSvc := taskservice.NewService(taskservice.Repos{
		Workspaces:        taskRepo,
		Tasks:             taskRepo,
		TaskRepos:         taskRepo,
		WorkspaceFolders:  taskRepo,
		Workflows:         taskRepo,
		Messages:          taskRepo,
		Attachments:       taskRepo,
		Turns:             taskRepo,
		Sessions:          taskRepo,
		GitSnapshots:      taskRepo,
		RepoEntities:      taskRepo,
		RepositorySets:    taskRepo,
		BranchPolicies:    taskRepo,
		RepositoryCleanup: taskRepo,
		Executors:         taskRepo,
		Environments:      taskRepo,
		TaskEnvironments:  taskRepo,
		Reviews:           taskRepo,
		ResourceCleanups:  taskRepo,
		StatusSummaries:   taskRepo,
		TaskActivity:      taskRepo,
		SubagentContexts:  taskRepo,
		Usage:             taskRepo,
	}, eventBus, log, taskservice.RepositoryDiscoveryConfig{})
	secretDeleter := &orgReviewSecretDeleter{}
	taskSvc.SetWorkspaceSecretDeleter(secretDeleter)

	cfg := &config.Config{}
	cfg.Features.MultiTenancy = true
	pool := db.NewPool(database, database)
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	credentials, closeCredentials, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeCredentials()) })
	existing := &secrets.SecretWithValue{Secret: secrets.Secret{Name: "Before tenant toggle", Scope: secrets.ScopeGlobal, OwnerKind: secrets.OwnerKindOrg, AccessPolicy: secrets.AccessPolicyOrg}, Value: "synthetic-default-org"}
	require.NoError(t, credentials.CreateOrg(ctx, existing))
	orgSvc, err := buildOrgService(cfg, pool, &Repositories{Task: taskRepo, UserAccounts: accounts, Analytics: analyticsRepo, Secrets: credentials}, taskSvc, log)
	if err != nil {
		t.Fatalf("organization service: %v", err)
	}
	defaultOrg, err := orgSvc.EnsureDefaultOrg(ctx, "Default organization")
	if err != nil {
		t.Fatalf("create default organization: %v", err)
	}
	assigned, err := credentials.GetOrg(ctx, existing.ID, defaultOrg.ID)
	require.NoError(t, err)
	require.Equal(t, existing.UpdatedAt, assigned.UpdatedAt)
	_, err = orgSvc.EnsureDefaultOrg(ctx, "Default organization")
	require.NoError(t, err)
	keptValue, err := credentials.RevealOrg(ctx, existing.ID, defaultOrg.ID)
	require.NoError(t, err)
	require.Equal(t, "synthetic-default-org", keptValue)
	doomedOrg, err := orgSvc.Create(ctx, "Doomed", "doomed")
	if err != nil {
		t.Fatalf("create doomed organization: %v", err)
	}
	if err := taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-doomed", Name: "Doomed workspace", OrgID: doomedOrg.ID,
	}); err != nil {
		t.Fatalf("create doomed workspace: %v", err)
	}
	if err := taskRepo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-keep", Name: "Kept workspace", OrgID: defaultOrg.ID,
	}); err != nil {
		t.Fatalf("create kept workspace: %v", err)
	}
	doomedCredential := &secrets.SecretWithValue{Secret: secrets.Secret{Name: "Doomed credential", Scope: secrets.ScopeGlobal, OwnerKind: secrets.OwnerKindOrg, OrgID: doomedOrg.ID, AccessPolicy: secrets.AccessPolicyOrg}, Value: "synthetic-doomed"}
	require.NoError(t, credentials.CreateOrg(ctx, doomedCredential))
	require.NoError(t, accounts.CreateUser(ctx, &usermodels.User{ID: "doomed-admin", Email: "doomed-admin@test.invalid", Role: "admin", Status: "active", OrgID: doomedOrg.ID}))
	personal, err := pluginstate.NewUserStore(pool)
	require.NoError(t, err)
	require.NoError(t, personal.RecordEstimate(ctx, "voice", "doomed-admin", pluginstate.Estimate{ID: "event", Model: "voice"}))
	cleanupObserved := false
	orgSvc.SetSecretLifecycle(orgReviewTenantSecretLifecycle{SecretLifecycle: credentials, beforeDelete: func(ctx context.Context, id string) {
		require.Equal(t, doomedOrg.ID, id)
		_, e := accounts.GetUser(ctx, "doomed-admin")
		require.Error(t, e, "account authority must be removed before acquiring the secret cleanup fence")
		cleanupObserved = true
	}})
	deletedWorkspaceID := ""
	subscription, err := eventBus.Subscribe(events.WorkspaceDeleted, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			deletedWorkspaceID, _ = data["id"].(string)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe to workspace deletion: %v", err)
	}
	t.Cleanup(func() { _ = subscription.Unsubscribe() })

	if err := orgSvc.Delete(ctx, doomedOrg.ID, doomedOrg.Slug); err != nil {
		t.Fatalf("delete organization: %v", err)
	}
	require.True(t, cleanupObserved)
	totals, err := personal.EstimateTotals(ctx, "doomed-admin", "voice", "", "", "")
	require.NoError(t, err)
	require.Empty(t, totals)
	_, err = credentials.GetOrg(ctx, doomedCredential.ID, doomedOrg.ID)
	require.ErrorIs(t, err, secrets.ErrNotFound)
	_, err = credentials.GetOrg(ctx, existing.ID, defaultOrg.ID)
	require.NoError(t, err)
	if len(secretDeleter.workspaceIDs) != 1 || secretDeleter.workspaceIDs[0] != "ws-doomed" || deletedWorkspaceID != "ws-doomed" {
		t.Fatalf("workspace lifecycle secret deletes=%v deleted event=%q", secretDeleter.workspaceIDs, deletedWorkspaceID)
	}
	if _, err := taskRepo.GetWorkspace(ctx, "ws-keep"); err != nil {
		t.Fatalf("unrelated organization workspace was removed: %v", err)
	}
}
