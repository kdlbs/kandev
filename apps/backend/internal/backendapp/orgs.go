package backendapp

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/org"
	pluginstate "github.com/kandev/kandev/internal/plugins/state"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// orgAccountAdapter exposes the account operations the organization service
// needs without making internal/user depend on internal/org.
type orgAccountAdapter struct {
	accounts userstore.AccountRepository
	pool     *db.Pool
}

func (a orgAccountAdapter) AssignUsersWithoutOrg(ctx context.Context, orgID string) (int64, error) {
	return a.tenancy().AssignUsersWithoutOrg(ctx, orgID)
}

func (a orgAccountAdapter) SetOperator(ctx context.Context, id string, operator bool) error {
	return a.tenancy().SetOperator(ctx, id, operator)
}

func (a orgAccountAdapter) CountOperators(ctx context.Context) (int, error) {
	return a.tenancy().CountOperators(ctx)
}

func (a orgAccountAdapter) FirstAdminID(ctx context.Context) (string, error) {
	return a.tenancy().FirstAdminID(ctx)
}

func (a orgAccountAdapter) DeleteUsersByOrg(ctx context.Context, orgID string) error {
	if a.pool != nil {
		accounts, ok := a.accounts.(userstore.TenantAccountRepository)
		if !ok {
			return errors.New("organization account listing is unavailable")
		}
		users, err := accounts.ListUsersByOrg(ctx, orgID)
		if err != nil {
			return err
		}
		store, err := pluginstate.NewUserStore(a.pool)
		if err != nil {
			return err
		}
		for _, user := range users {
			if err := store.DeleteAllForUser(ctx, user.ID); err != nil {
				return err
			}
		}
	}
	return a.tenancy().DeleteUsersByOrg(ctx, orgID)
}

// tenancy narrows the account repository to its tenancy operations. The
// concrete SQLite repository implements them; the interface assertion keeps
// existing AccountRepository fakes unaffected.
func (a orgAccountAdapter) tenancy() userstore.TenancyRepository {
	if t, ok := a.accounts.(userstore.TenancyRepository); ok {
		return t
	}
	return userstore.NoopTenancy{}
}

var _ org.AccountMigrator = orgAccountAdapter{}

type orgMigrationData interface {
	AssignWorkspacesWithoutOrg(ctx context.Context, orgID string) (int64, error)
	DropCrossOrgWorkspaceMembers(ctx context.Context) (int64, error)
}

type orgWorkspaceLifecycle interface {
	DeleteOrganizationWorkspaces(ctx context.Context, orgID string) error
}

type orgUsageEraser interface {
	BeginOrganizationUsageErasure(ctx context.Context, orgID string) error
	EraseOrganizationUsage(ctx context.Context, orgID string) error
}

// orgDataAdapter keeps migration SQL in the repository while routing
// destructive workspace removal through the task service's full lifecycle.
type orgDataAdapter struct {
	migrations orgMigrationData
	workspaces orgWorkspaceLifecycle
	usage      orgUsageEraser
}

func (a orgDataAdapter) AssignWorkspacesWithoutOrg(ctx context.Context, orgID string) (int64, error) {
	return a.migrations.AssignWorkspacesWithoutOrg(ctx, orgID)
}

func (a orgDataAdapter) DropCrossOrgWorkspaceMembers(ctx context.Context) (int64, error) {
	return a.migrations.DropCrossOrgWorkspaceMembers(ctx)
}

func (a orgDataAdapter) DeleteOrgData(ctx context.Context, orgID string) error {
	if a.workspaces == nil {
		return errors.New("workspace deletion lifecycle is unavailable")
	}
	if a.usage == nil {
		return errors.New("organization usage erasure is unavailable")
	}
	if err := a.usage.BeginOrganizationUsageErasure(ctx, orgID); err != nil {
		return err
	}
	if err := a.workspaces.DeleteOrganizationWorkspaces(ctx, orgID); err != nil {
		return err
	}
	return a.usage.EraseOrganizationUsage(ctx, orgID)
}

var _ org.DataMigrator = orgDataAdapter{}

// buildOrgService constructs the organization service. It is built even when
// organizations are off so callers never branch on nil; the service itself
// reports Enabled() false and every lifecycle operation is a no-op.
func buildOrgService(
	cfg *config.Config,
	pool *db.Pool,
	repos *Repositories,
	workspaces orgWorkspaceLifecycle,
	log *logger.Logger,
) (*org.Service, error) {
	store, err := org.NewStore(pool)
	if err != nil {
		return nil, err
	}
	usage, _ := repos.Analytics.(orgUsageEraser)
	service := org.NewService(
		store,
		orgAccountAdapter{accounts: repos.UserAccounts, pool: pool},
		orgDataAdapter{migrations: repos.Task, workspaces: workspaces, usage: usage},
		cfg.Features.MultiTenancy,
		log,
	)
	if lifecycle, ok := repos.Secrets.(org.SecretLifecycle); ok {
		service.SetSecretLifecycle(lifecycle)
	}
	if repos.Auth != nil {
		service.SetInviteLifecycle(repos.Auth)
	}
	return service, nil
}
