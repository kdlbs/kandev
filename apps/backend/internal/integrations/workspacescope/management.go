package workspacescope

import (
	"context"
	"errors"
	"sync"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	dbutil "github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

var ErrManagementForbidden = errors.New("integration management permission denied")

// Management applies the immutable resource authority independently of runtime access.
type Management struct {
	mu        sync.RWMutex
	authorize func(context.Context, string) (authz.Decision, error)
}

func (m *Management) SetAuthorizer(authorize func(context.Context, string) (authz.Decision, error)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.authorize = authorize
}

// Configured distinguishes native authorization from legacy single-user services.
func (m *Management) Configured() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.authorize != nil
}

func (m *Management) decision(ctx context.Context, workspaceID string) (authz.Decision, error) {
	m.mu.RLock()
	authorize := m.authorize
	m.mu.RUnlock()
	if authorize == nil {
		return authz.Decision{Scopes: authz.WorkspaceScopes(authz.WorkspaceRoleOwner)}, nil
	}
	return authorize(ctx, workspaceID)
}

// Authorize returns authority for a creation, or preserves the stored authority on an update.
func (m *Management) Authorize(ctx context.Context, workspaceID string, existing, requested *bool) (bool, error) {
	decision, err := m.decision(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	if !decision.CanRead() {
		return false, repoerrors.ErrWorkspaceNotFound
	}
	team := false
	switch {
	case existing != nil:
		team = *existing
		if requested != nil && *requested != team {
			return false, ErrManagementForbidden
		}
	case !decision.Has(authz.ScopeSecretManage):
		team = true
	case requested != nil:
		team = *requested
	}
	if !authz.CanManageTeamResource(decision, team) {
		return false, ErrManagementForbidden
	}
	return team, nil
}

// AuthorizeExisting requires stored resource authority before a destructive operation.
// When the row is absent, only an owner can clean up an orphaned credential.
func (m *Management) AuthorizeExisting(ctx context.Context, workspaceID string, existing *bool) (bool, error) {
	if existing != nil {
		return m.Authorize(ctx, workspaceID, existing, nil)
	}
	decision, err := m.decision(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	if !decision.CanRead() {
		return false, repoerrors.ErrWorkspaceNotFound
	}
	if !decision.Has(authz.ScopeSecretManage) {
		return false, ErrManagementForbidden
	}
	return false, nil
}

func (m *Management) CanManage(ctx context.Context, workspaceID string, team bool) bool {
	decision, err := m.decision(ctx, workspaceID)
	return err == nil && authz.CanManageTeamResource(decision, team)
}

// AddTeamManagedColumn defaults legacy connections to protected ownership on both engines.
func AddTeamManagedColumn(conn *sqlx.DB, table string) error {
	cols, err := dbutil.TableColumns(conn, table)
	if err != nil || cols["team_managed"] {
		return err
	}
	_, err = conn.Exec("ALTER TABLE " + table + " ADD COLUMN team_managed BOOLEAN NOT NULL DEFAULT FALSE")
	return err
}
