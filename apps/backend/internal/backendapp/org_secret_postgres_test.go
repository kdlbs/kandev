package backendapp

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	internaldb "github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/secrets"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	tasksqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/testutil"
	usermodels "github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

const orgSecretPostgresOpTimeout = 5 * time.Second

type orgSecretUserStore interface {
	CreateUser(context.Context, *usermodels.User) error
	UpdateUserRoleStatus(context.Context, string, string, string) (*usermodels.User, error)
}

type orgSecretPostgresFixture struct {
	database  *sqlx.DB
	secretSvc *secrets.Service
	store     secrets.SecretStore
	orgStore  secrets.OrgSecretStore
	users     orgSecretUserStore
	tenant    string
	admin     *usermodels.User
	admin2    *usermodels.User
	member    *usermodels.User
	inheritor *usermodels.User
	direct    *taskmodels.Workspace
	inherited *taskmodels.Workspace
	hidden    *taskmodels.Workspace
}

func seedOrgSecretUser(t *testing.T, ctx context.Context, users orgSecretUserStore, tenant, id, role string) *usermodels.User {
	t.Helper()
	user := &usermodels.User{
		ID: id, Email: id + "@example.test", DisplayName: id,
		Role: role, Status: usermodels.StatusActive, OrgID: tenant,
	}
	require.NoError(t, users.CreateUser(ctx, user))
	return user
}

func newOrgSecretPostgresFixture(t *testing.T) *orgSecretPostgresFixture {
	t.Helper()
	ctx := context.Background()
	database := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	pool := internaldb.NewPool(database, database)
	users, userCleanup, err := userstore.Provide(database, database)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, userCleanup()) })

	orgStore, err := org.NewStore(pool)
	require.NoError(t, err)
	tenant, err := orgStore.Create(ctx, "Tenant", "tenant-single", false)
	require.NoError(t, err)
	authStore, err := authstore.New(database, database)
	require.NoError(t, err)
	unitStore, err := orgunit.NewStore(pool)
	require.NoError(t, err)
	unitService := orgunit.NewService(unitStore, logger.Default())
	root, err := unitService.EnsureRoot(ctx, tenant.ID, tenant.Name)
	require.NoError(t, err)

	f := &orgSecretPostgresFixture{
		database:  database,
		users:     users,
		tenant:    tenant.ID,
		admin:     seedOrgSecretUser(t, ctx, users, tenant.ID, "admin-single", usermodels.RoleAdmin),
		admin2:    seedOrgSecretUser(t, ctx, users, tenant.ID, "admin-two", usermodels.RoleAdmin),
		member:    seedOrgSecretUser(t, ctx, users, tenant.ID, "member-direct", usermodels.RoleMember),
		inheritor: seedOrgSecretUser(t, ctx, users, tenant.ID, "member-inherited", usermodels.RoleMember),
	}
	tasks, err := tasksqlite.NewWithDB(database, database, nil)
	require.NoError(t, err)
	f.direct = &taskmodels.Workspace{Name: "Direct", OwnerID: f.admin.ID, OrgID: tenant.ID, UnitID: root.ID}
	f.inherited = &taskmodels.Workspace{Name: "Inherited", OwnerID: f.admin.ID, OrgID: tenant.ID, UnitID: root.ID}
	f.hidden = &taskmodels.Workspace{Name: "Hidden", OwnerID: "foreign-owner", OrgID: "foreign-tenant"}
	require.NoError(t, tasks.CreateWorkspace(ctx, f.direct))
	require.NoError(t, tasks.CreateWorkspace(ctx, f.inherited))
	require.NoError(t, tasks.CreateWorkspace(ctx, f.hidden))
	require.NoError(t, tasks.UpsertWorkspaceMember(ctx, &taskmodels.WorkspaceMember{
		WorkspaceID: f.direct.ID, UserID: f.member.ID, Role: "collaborator", AddedBy: f.admin.ID,
	}))
	require.NoError(t, unitService.SetMember(ctx, root.ID, f.inheritor.ID, "collaborator", f.admin.ID))

	taskSvc := taskservice.NewService(taskservice.Repos{Workspaces: tasks}, nil, logger.Default(), taskservice.RepositoryDiscoveryConfig{})
	taskSvc.SetUnitReach(unitService)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	authSvc, err := auth.NewService(ctx, auth.Deps{Cfg: cfg, Store: authStore, Users: users, Log: logger.Default()})
	require.NoError(t, err)
	authSvc.SetOrgStatusChecker(organizationStatusChecker(orgStore))

	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, _, err := secrets.Provide(database, database, crypto)
	require.NoError(t, err)
	f.store = store
	f.orgStore = store
	f.secretSvc = secrets.NewService(secrets.NewUserVisibleStore(store), logger.Default())
	f.secretSvc.SetAuthEnabled(func() bool { return true })
	f.secretSvc.SetOrganizationsEnabled(func() bool { return true })
	f.secretSvc.SetOrgIdentityResolver(authSvc.IdentityForUser)
	f.secretSvc.SetSharedSecretAuthority(sharedSecretAuthorityFor(taskSvc, authSvc))
	return f
}

func (f *orgSecretPostgresFixture) context(user *usermodels.User, role authn.Role) context.Context {
	return authn.WithIdentity(context.Background(), authn.Identity{UserID: user.ID, Role: role, OrgID: f.tenant})
}

func (f *orgSecretPostgresFixture) adminContext() context.Context {
	return f.context(f.admin, authn.RoleAdmin)
}

func (f *orgSecretPostgresFixture) admin2Context() context.Context {
	return f.context(f.admin2, authn.RoleAdmin)
}

func (f *orgSecretPostgresFixture) memberContext() context.Context {
	return f.context(f.member, authn.RoleMember)
}

func (f *orgSecretPostgresFixture) inheritorContext() context.Context {
	return f.context(f.inheritor, authn.RoleMember)
}

// assertNoPoolWait runs one guarded operation under a caller deadline and
// proves it did not need a second connection.
func (f *orgSecretPostgresFixture) assertNoPoolWait(t *testing.T, name string, ctx context.Context, call func(context.Context) error) {
	t.Helper()
	before := f.database.Stats().WaitCount
	opCtx, cancel := context.WithTimeout(ctx, orgSecretPostgresOpTimeout)
	defer cancel()
	require.NoErrorf(t, call(opCtx), "%s", name)
	require.Equalf(t, before, f.database.Stats().WaitCount,
		"%s waited for another pool connection", name)
}

func (f *orgSecretPostgresFixture) createSecret(t *testing.T, ctx context.Context) *secrets.SecretListItem {
	t.Helper()
	return f.createOrgSecret(t, ctx, "CENTRAL_KEY", "value-before", secrets.AccessPolicySelectedWorkspaces,
		[]string{f.direct.ID, f.inherited.ID})
}

func (f *orgSecretPostgresFixture) createOrgSecret(
	t *testing.T,
	ctx context.Context,
	name, value string,
	policy secrets.OrgSecretAccessPolicy,
	allowed []string,
) *secrets.SecretListItem {
	t.Helper()
	var item *secrets.SecretListItem
	f.assertNoPoolWait(t, "create "+name, ctx, func(opCtx context.Context) error {
		created, err := f.secretSvc.Create(opCtx, &secrets.CreateSecretRequest{
			Name: name, Value: value, OwnerKind: secrets.OwnerKindOrg,
			AccessPolicy: policy, AllowedWorkspaceIDs: allowed,
		})
		item = created
		return err
	})
	return item
}

// TestOrgSecretPostgresSingleConnection covers AC-WORKSPACES-ORG-SECRETS-001.5:
// guarded org-secret operations must use the single connection they already
// hold, re-read authority after lock waits, and still deny revoked accounts.
func TestOrgSecretPostgresSingleConnection(t *testing.T) {
	f := newOrgSecretPostgresFixture(t)
	adminCtx := f.adminContext()
	item := f.createSecret(t, adminCtx)
	require.NotNil(t, item)
	ctx, cancel := context.WithTimeout(context.Background(), orgSecretPostgresOpTimeout)
	defer cancel()
	_, err := f.database.ExecContext(ctx, f.database.Rebind(
		`INSERT INTO org_secret_workspaces (secret_id, workspace_id) VALUES (?, ?)`,
	), item.ID, f.hidden.ID)
	require.NoError(t, err)

	f.exerciseSingleConnectionReads(t, item, adminCtx)
	f.exerciseSingleConnectionDelivery(t, item, adminCtx)
	f.exerciseSingleConnectionRevocation(t, item)
	f.assertNoPoolWait(t, "delete", adminCtx, func(opCtx context.Context) error {
		return f.secretSvc.DeleteOrgSecret(opCtx, item.ID, true)
	})
	notFoundCtx, notFoundCancel := context.WithTimeout(adminCtx, orgSecretPostgresOpTimeout)
	defer notFoundCancel()
	_, err = f.secretSvc.GetOrgSecret(notFoundCtx, item.ID)
	require.ErrorIs(t, err, secrets.ErrNotFound)
}

func (f *orgSecretPostgresFixture) exerciseSingleConnectionReads(
	t *testing.T,
	item *secrets.SecretListItem,
	adminCtx context.Context,
) {
	t.Helper()
	f.assertNoPoolWait(t, "management metadata", adminCtx, func(opCtx context.Context) error {
		got, err := f.secretSvc.GetOrgSecret(opCtx, item.ID)
		if err != nil {
			return err
		}
		require.Equal(t, item.Name, got.Name)
		require.NotContains(t, got.AllowedWorkspaceIDs, f.hidden.ID,
			"an inaccessible selection must not be disclosed")
		return nil
	})
	f.assertNoPoolWait(t, "direct-member reference", f.memberContext(), func(opCtx context.Context) error {
		got, err := f.secretSvc.GetOrgReference(opCtx, item.ID, f.direct.ID)
		if err != nil {
			return err
		}
		require.NotNil(t, got)
		return nil
	})
	f.assertNoPoolWait(t, "inherited reference", f.inheritorContext(), func(opCtx context.Context) error {
		got, err := f.secretSvc.GetOrgReference(opCtx, item.ID, f.inherited.ID)
		if err != nil {
			return err
		}
		require.NotNil(t, got)
		return nil
	})
	f.assertNoPoolWait(t, "reveal", adminCtx, func(opCtx context.Context) error {
		value, err := f.secretSvc.RevealOrgSecret(opCtx, item.ID)
		require.Equal(t, "value-before", value)
		return err
	})
	renamed := "RENAMED_KEY"
	selections := []string{f.direct.ID, f.inherited.ID}
	f.assertNoPoolWait(t, "visible selection edit", adminCtx, func(opCtx context.Context) error {
		updated, err := f.secretSvc.UpdateOrgSecret(opCtx, item.ID, &secrets.UpdateSecretRequest{
			Name: &renamed, AllowedWorkspaceIDs: &selections,
		})
		if err != nil {
			return err
		}
		require.Equal(t, renamed, updated.Name)
		require.ElementsMatch(t, selections, updated.AllowedWorkspaceIDs)
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), orgSecretPostgresOpTimeout)
	defer cancel()
	stored, err := f.orgStore.GetOrg(ctx, item.ID, f.tenant)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{f.direct.ID, f.inherited.ID, f.hidden.ID}, stored.AllowedWorkspaceIDs,
		"an edit must preserve selections the caller cannot see")
}

func (f *orgSecretPostgresFixture) exerciseSingleConnectionDelivery(
	t *testing.T,
	item *secrets.SecretListItem,
	adminCtx context.Context,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), orgSecretPostgresOpTimeout)
	defer cancel()
	f.assertNoPoolWait(t, "validate only", f.memberContext(), func(opCtx context.Context) error {
		value, err := f.secretSvc.ResolveOrgValue(opCtx, secrets.WorkspaceSecretUse{
			ValidateOnly: true, TaskID: "task-1", ActorUserID: f.member.ID,
		}, item.ID, f.direct.ID)
		require.Empty(t, value)
		return err
	})
	usesAfterValidation, err := f.orgStore.ListOrgUses(ctx, item.ID, f.tenant, 10)
	require.NoError(t, err)
	require.Empty(t, usesAfterValidation, "validation-only must not record exposure")
	f.assertNoPoolWait(t, "delivery", f.memberContext(), func(opCtx context.Context) error {
		value, err := f.secretSvc.ResolveOrgValue(opCtx, secrets.WorkspaceSecretUse{
			TaskID: "task-1", SessionID: "session-1", EnvKey: "CENTRAL_KEY", ActorUserID: f.member.ID,
		}, item.ID, f.direct.ID)
		require.Equal(t, "value-before", value)
		return err
	})
	f.assertNoPoolWait(t, "task admission", f.memberContext(), func(opCtx context.Context) error {
		return f.secretSvc.AuthorizeOrgSecretTaskUse(opCtx, "task-1", f.member.ID, f.direct.ID)
	})
	f.assertNoPoolWait(t, "usage list", adminCtx, func(opCtx context.Context) error {
		uses, err := f.secretSvc.ListOrgSecretUses(opCtx, item.ID, 10)
		require.Len(t, uses, 1, "exactly one delivery should be recorded")
		return err
	})
}

func (f *orgSecretPostgresFixture) exerciseSingleConnectionRevocation(t *testing.T, item *secrets.SecretListItem) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), orgSecretPostgresOpTimeout)
	defer cancel()
	_, err := f.orgStore.GetOrg(ctx, item.ID, f.tenant)
	require.NoError(t, err)
	_, err = f.secretSvc.GetOrgReference(f.memberContext(), item.ID, f.direct.ID)
	require.NoError(t, err)

	_, err = f.users.UpdateUserRoleStatus(ctx, f.member.ID, usermodels.RoleMember, usermodels.StatusDisabled)
	require.NoError(t, err)
	deniedCtx, deniedCancel := context.WithTimeout(f.memberContext(), orgSecretPostgresOpTimeout)
	defer deniedCancel()
	_, err = f.secretSvc.GetOrgReference(deniedCtx, item.ID, f.direct.ID)
	require.ErrorIs(t, err, secrets.ErrOrgSecretNotPermitted)
	_, err = f.secretSvc.ResolveOrgValue(deniedCtx, secrets.WorkspaceSecretUse{
		TaskID: "task-1", EnvKey: "CENTRAL_KEY", ActorUserID: f.member.ID,
	}, item.ID, f.direct.ID)
	require.ErrorIs(t, err, secrets.ErrOrgSecretNotPermitted)
	err = f.secretSvc.AuthorizeOrgSecretTaskUse(deniedCtx, "task-1", f.member.ID, f.direct.ID)
	require.ErrorIs(t, err, secrets.ErrOrgSecretNotPermitted)
	uses, err := f.orgStore.ListOrgUses(ctx, item.ID, f.tenant, 10)
	require.NoError(t, err)
	require.Len(t, uses, 1, "a denied attempt must not record another exposure")
}

func orgSecretLockKey(id string) string { return "org-secret:" + id }

// reserveRepeatableReadOrgSecretLock holds the secret advisory lock from one
// connection and leaves the pool's only other connection configured with a
// REPEATABLE READ session default. A guarded transaction must still opt into
// READ COMMITTED so a demotion committed while it queues stays visible.
func reserveRepeatableReadOrgSecretLock(
	t *testing.T,
	ctx context.Context,
	database *sqlx.DB,
	id string,
) *sql.Tx {
	t.Helper()
	database.SetMaxOpenConns(2)
	database.SetMaxIdleConns(2)
	blocker, err := database.Conn(ctx)
	require.NoError(t, err)
	waiting, err := database.Conn(ctx)
	require.NoError(t, err)
	for _, connection := range []*sql.Conn{blocker, waiting} {
		_, err = connection.ExecContext(ctx,
			`SET SESSION CHARACTERISTICS AS TRANSACTION ISOLATION LEVEL REPEATABLE READ`)
		require.NoError(t, err)
	}
	require.NoError(t, waiting.Close(), "returns the configured connection to the pool")
	tx, err := blocker.BeginTx(ctx, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = tx.Rollback()
		_ = blocker.Close()
		database.SetMaxOpenConns(1)
		database.SetMaxIdleConns(1)
	})
	_, err = tx.ExecContext(ctx, database.Rebind(
		`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`), orgSecretLockKey(id))
	require.NoError(t, err)
	return tx
}

func waitForOrgSecretLockWait(t *testing.T, ctx context.Context, tx *sql.Tx, database *sqlx.DB, id string) {
	t.Helper()
	key := orgSecretLockKey(id)
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var waiting int
		err := tx.QueryRowContext(waitCtx, database.Rebind(`
			SELECT COUNT(*) FROM pg_locks
			WHERE locktype='advisory' AND NOT granted
			  AND objid=((hashtextextended(?,0) & 4294967295)::oid)
			  AND classid=(((hashtextextended(?,0) >> 32) & 4294967295)::oid)`), key, key).Scan(&waiting)
		require.NoError(t, err)
		if waiting > 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("guarded org-secret request never queued on the secret lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func startOrgSecretCall(
	ctx context.Context,
	call func(context.Context) error,
) (<-chan error, context.CancelFunc) {
	callCtx, cancel := context.WithTimeout(ctx, orgSecretPostgresOpTimeout)
	done := make(chan error, 1)
	go func() { done <- call(callCtx) }()
	return done, cancel
}

func awaitOrgSecretCall(t *testing.T, done <-chan error, cancel context.CancelFunc) error {
	t.Helper()
	select {
	case err := <-done:
		cancel()
		return err
	case <-time.After(orgSecretPostgresOpTimeout + 2*time.Second):
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Log("guarded org-secret call did not stop after cancellation")
		}
		t.Fatal("guarded org-secret call did not return within its bound")
		return nil
	}
}

func TestOrgSecretPostgresSingleConnectionRechecksAfterLockWait(t *testing.T) {
	f := newOrgSecretPostgresFixture(t)
	secret := f.createOrgSecret(t, f.admin2Context(), "LOCKED_KEY", "locked-value",
		secrets.AccessPolicyAdminsOnly, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx := reserveRepeatableReadOrgSecretLock(t, ctx, f.database, secret.ID)

	renamed := "SHOULD_NOT_APPLY"
	done, callCancel := startOrgSecretCall(f.admin2Context(), func(callCtx context.Context) error {
		_, updateErr := f.secretSvc.UpdateOrgSecret(callCtx, secret.ID,
			&secrets.UpdateSecretRequest{Name: &renamed})
		return updateErr
	})
	defer callCancel()
	waitForOrgSecretLockWait(t, ctx, tx, f.database, secret.ID)
	_, err := tx.ExecContext(ctx, f.database.Rebind(`UPDATE users SET role = ? WHERE id = ?`),
		usermodels.RoleMember, f.admin2.ID)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	require.ErrorIs(t, awaitOrgSecretCall(t, done, callCancel), secrets.ErrForbidden)
	stored, err := f.orgStore.GetOrg(ctx, secret.ID, f.tenant)
	require.NoError(t, err)
	require.Equal(t, "LOCKED_KEY", stored.Name)
	require.NotEqual(t, renamed, stored.Name)
}

func TestOrgSecretPostgresSingleConnectionRechecksRevealAfterLockWait(t *testing.T) {
	f := newOrgSecretPostgresFixture(t)
	secret := f.createOrgSecret(t, f.admin2Context(), "LOCKED_REVEAL", "locked-secret-value",
		secrets.AccessPolicyAdminsOnly, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx := reserveRepeatableReadOrgSecretLock(t, ctx, f.database, secret.ID)

	done, callCancel := startOrgSecretCall(f.admin2Context(), func(callCtx context.Context) error {
		_, revealErr := f.secretSvc.RevealOrgSecret(callCtx, secret.ID)
		return revealErr
	})
	defer callCancel()
	waitForOrgSecretLockWait(t, ctx, tx, f.database, secret.ID)
	_, err := tx.ExecContext(ctx, f.database.Rebind(`UPDATE users SET role = ? WHERE id = ?`),
		usermodels.RoleMember, f.admin2.ID)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	require.ErrorIs(t, awaitOrgSecretCall(t, done, callCancel), secrets.ErrForbidden)
	revealCtx, revealCancel := context.WithTimeout(f.adminContext(), orgSecretPostgresOpTimeout)
	defer revealCancel()
	value, err := f.secretSvc.RevealOrgSecret(revealCtx, secret.ID)
	require.NoError(t, err)
	require.Equal(t, "locked-secret-value", value, "a denied reveal must not change the value")
}

func TestOrgSecretPostgresSingleConnectionCancellationReleasesTransaction(t *testing.T) {
	f := newOrgSecretPostgresFixture(t)
	secret := f.createOrgSecret(t, f.admin2Context(), "CANCELED_KEY", "canceled-value",
		secrets.AccessPolicyAdminsOnly, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tx := reserveRepeatableReadOrgSecretLock(t, ctx, f.database, secret.ID)

	done, callCancel := startOrgSecretCall(f.admin2Context(), func(callCtx context.Context) error {
		_, readErr := f.secretSvc.GetOrgSecret(callCtx, secret.ID)
		return readErr
	})
	waitForOrgSecretLockWait(t, ctx, tx, f.database, secret.ID)
	callCancel()
	require.ErrorIs(t, awaitOrgSecretCall(t, done, callCancel), context.Canceled)
	// database/sql can finish cancellation rollback asynchronously. The lock
	// holder still pins one connection, so acquiring the other proves the
	// canceled transaction released its slot before we measure fresh reads.
	releaseCtx, stop := context.WithTimeout(ctx, orgSecretPostgresOpTimeout)
	defer stop()
	conn, err := f.database.Conn(releaseCtx)
	require.NoError(t, err, "canceled transaction did not release its pool slot")
	require.NoError(t, conn.Close())
	require.NoError(t, tx.Rollback())

	f.assertNoPoolWait(t, "post-cancel read", f.admin2Context(), func(opCtx context.Context) error {
		got, err := f.secretSvc.GetOrgSecret(opCtx, secret.ID)
		if err != nil {
			return err
		}
		require.Equal(t, "CANCELED_KEY", got.Name)
		return nil
	})
	f.assertNoPoolWait(t, "post-cancel delete", f.admin2Context(), func(opCtx context.Context) error {
		return f.secretSvc.DeleteOrgSecret(opCtx, secret.ID, true)
	})
}

func TestOrgSecretPostgresSingleConnectionDeniesMissingEligibility(t *testing.T) {
	f := newOrgSecretPostgresFixture(t)
	secret := f.createOrgSecret(t, f.adminContext(), "SELECTED_KEY", "selected-value",
		secrets.AccessPolicySelectedWorkspaces, []string{f.direct.ID})
	deniedCtx, deniedCancel := context.WithTimeout(f.inheritorContext(), orgSecretPostgresOpTimeout)
	defer deniedCancel()
	_, err := f.secretSvc.GetOrgReference(deniedCtx, secret.ID, f.inherited.ID)
	require.ErrorIs(t, err, secrets.ErrOrgSecretNotPermitted)
	ctx, cancel := context.WithTimeout(context.Background(), orgSecretPostgresOpTimeout)
	defer cancel()
	uses, err := f.orgStore.ListOrgUses(ctx, secret.ID, f.tenant, 10)
	require.NoError(t, err)
	require.Empty(t, uses)
}
