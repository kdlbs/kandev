package backendapp

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	externalprofiles "github.com/kdlbs/kandev/apps/backend/internal/externalagent/profiles"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type externalProfileOrganizationAccess struct{}

func (externalProfileOrganizationAccess) AuthorizeOrganization(ctx context.Context, scope authz.Scope) error {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || !identity.CanUseExternalAgentCredentials() {
		return taskservice.ErrForbidden
	}
	subject := authz.Subject{
		UserID: identity.UserID, OrgID: identity.OrgID,
		OrgRole: authz.NormalizeOrgRole(string(identity.Role)),
	}
	if !authz.SubjectOrgScopes(subject).Has(scope) {
		return taskservice.ErrForbidden
	}
	return nil
}

type externalProfileWorkspaceAccess struct {
	tasks *taskservice.Service
}

func (a externalProfileWorkspaceAccess) AuthorizeWorkspaceScope(
	ctx context.Context,
	workspaceID string,
	scope authz.Scope,
) error {
	if a.tasks == nil {
		return externalprofiles.ErrUnavailable
	}
	return a.tasks.AuthorizeWorkspaceScope(ctx, workspaceID, scope)
}

func (a externalProfileWorkspaceAccess) IsOfficeWorkspace(ctx context.Context, workspaceID string) (bool, error) {
	if a.tasks == nil {
		return false, externalprofiles.ErrUnavailable
	}
	workspace, err := a.tasks.GetWorkspace(ctx, workspaceID)
	if err != nil {
		if errors.Is(err, repoerrors.ErrWorkspaceNotFound) || taskservice.IsForbidden(err) {
			return false, repoerrors.ErrWorkspaceNotFound
		}
		return false, err
	}
	return workspace != nil && workspace.OfficeWorkflowID != "", nil
}
