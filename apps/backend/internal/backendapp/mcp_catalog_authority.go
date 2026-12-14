package backendapp

import (
	"context"
	"errors"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/mcpconfig"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

func configureMCPCatalogAuthority(p routeParams, catalog *mcpconfig.CatalogService) {
	catalog.SetTeamManagementAuthorizer(func(ctx context.Context, workspaceID string, teamManaged bool) error {
		decision, err := p.taskSvc.WorkspaceDecisionByID(ctx, workspaceID)
		if err != nil {
			return err
		}
		if !authz.CanManageTeamResource(decision, teamManaged) {
			return mcpconfig.ErrMCPManagementAccess
		}
		scope := authz.ScopeSecretManage
		if !decision.Has(scope) {
			scope = authz.ScopeTeamConfigManage
		}
		return p.taskSvc.AuthorizeWorkspaceScope(ctx, workspaceID, scope)
	})
	catalog.SetSecretBindingValidator(func(ctx context.Context, workspaceID, secretID string) error {
		if p.secretsSvc == nil {
			return errors.New("secret metadata is unavailable")
		}
		if secrets.IsOrgSecretID(secretID) {
			_, err := p.secretsSvc.GetOrgReference(ctx, secretID, workspaceID)
			return err
		}
		secret, err := p.secretsSvc.GetWorkspaceSecret(ctx, secretID, workspaceID)
		if errors.Is(err, secrets.ErrNotFound) {
			_, err = p.secretsSvc.GetForWorkspace(ctx, secretID, workspaceID)
			return err
		}
		if err != nil {
			return err
		}
		if secret.OwnerKind != secrets.OwnerKindWorkspace {
			return nil
		}
		usable, err := p.secretsSvc.SharedSecretUsable(ctx, secret, "")
		if err != nil {
			return err
		}
		if !usable {
			return secrets.ErrSharedSecretNotPermitted
		}
		return nil
	})
}
