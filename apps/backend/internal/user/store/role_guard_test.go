package store_test

import (
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/user/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

func TestPostgresSSORoleGuard(t *testing.T) {
	dsn := testutil.PostgresDSNFromEnv(t)
	t.Run("ConcurrentDemotions", func(t *testing.T) { testConcurrentAdminChange(t, dsn, models.RoleMember, "") })
	t.Run("ConcurrentDisable", func(t *testing.T) { testConcurrentAdminChange(t, dsn, "", models.StatusDisabled) })
}

func testConcurrentAdminChange(t *testing.T, dsn, role, status string) {
	t.Helper()
	ctx := t.Context()
	firstDB := testutil.OpenIsolatedPostgres(t, dsn)
	var schema string
	require.NoError(t, firstDB.GetContext(ctx, &schema, `SELECT current_schema()`))
	secondDB, err := sqlx.ConnectContext(ctx, firstDB.DriverName(), testutil.PostgresDSNWithSearchPath(t, dsn, schema))
	require.NoError(t, err)
	t.Cleanup(func() { _ = secondDB.Close() })
	secondDB.SetMaxOpenConns(1)
	secondDB.SetMaxIdleConns(1)
	var pidA, pidB int
	require.NoError(t, firstDB.GetContext(ctx, &pidA, `SELECT pg_backend_pid()`))
	require.NoError(t, secondDB.GetContext(ctx, &pidB, `SELECT pg_backend_pid()`))
	require.NotEqual(t, pidA, pidB)
	a, accounts := guardedAuthService(t, firstDB)
	b, _ := guardedAuthService(t, secondDB)
	adminA := &models.User{ID: "admin-a", Role: models.RoleAdmin, Status: models.StatusActive, OrgID: "one-org", Email: "first@example.test"}
	adminB := &models.User{ID: "admin-b", Role: models.RoleAdmin, Status: models.StatusActive, OrgID: "one-org", Email: "second@example.test"}
	require.NoError(t, accounts.CreateUser(ctx, adminA))
	require.NoError(t, accounts.CreateUser(ctx, adminB))

	start, ready, result := make(chan struct{}), make(chan struct{}, 2), make(chan error, 2)
	change := func(svc *auth.Service, account *models.User) {
		ready <- struct{}{}
		<-start
		actor := authn.WithIdentity(ctx, authn.Identity{UserID: account.ID, OrgID: account.OrgID, Role: authn.RoleAdmin})
		_, err := svc.AdminSetRoleStatus(actor, account.ID, role, status)
		result <- err
	}
	go change(a, adminA)
	go change(b, adminB)
	<-ready
	<-ready
	close(start)
	one, two := <-result, <-result
	if one == nil {
		one, two = two, one
	}
	require.ErrorIs(t, one, auth.ErrLastAdmin)
	require.NoError(t, two)
	remaining, err := accounts.ListUsers(ctx)
	require.NoError(t, err)
	var count int
	for _, user := range remaining {
		if user.OrgID == adminA.OrgID && user.Role == models.RoleAdmin && user.Status == models.StatusActive {
			count++
		}
	}
	require.Equal(t, 1, count)
}

func guardedAuthService(t *testing.T, database *sqlx.DB) (*auth.Service, userstore.AccountRepository) {
	t.Helper()
	users, closeUsers, err := userstore.Provide(database, database)
	require.NoError(t, err)
	t.Cleanup(func() { _ = closeUsers() })
	st, err := authstore.New(database, database)
	require.NoError(t, err)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	svc, err := auth.NewService(t.Context(), auth.Deps{Store: st, Cfg: cfg, Users: users})
	require.NoError(t, err)
	return svc, users
}
