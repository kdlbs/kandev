package service

import (
	"context"
	"time"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/authz"
	"github.com/kandev/kandev/internal/task/models"
)

// authorizedWorkflowWriter is implemented by repositories that can recheck
// authority inside the same writer transaction as the workflow mutation.
type authorizedWorkflowWriter interface {
	CreateWorkflowAuthorized(context.Context, *models.Workflow, func(context.Context) error) error
	CreateWorkflowIfWorkspaceUnchangedAuthorized(context.Context, *models.Workflow, time.Time, func(context.Context) error) error
	UpdateWorkflowFieldsAuthorized(context.Context, string, models.WorkflowFieldUpdate, func(context.Context) error) (*models.Workflow, error)
	UpdateWorkflowIfUnchangedAuthorized(context.Context, *models.Workflow, time.Time, func(context.Context) error) error
	DeleteWorkflowAuthorized(context.Context, string, func(context.Context) error) error
	ReorderWorkflowsAuthorized(context.Context, string, []string, func(context.Context) error) error
	ReorderWorkflowsIfUnchangedAuthorized(context.Context, string, []string, time.Time, map[string]time.Time, func(context.Context) error) error
}

func managedWriteRecheckNeeded(ctx context.Context) bool {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.Synthetic {
		return false
	}
	// A credential captured before a later managed grant has no ManagedUntil
	// yet; every real caller must still recheck current workspace authority in
	// the writer transaction.
	return identity.UserID != ""
}

// managedScopeAuthorizer returns an in-transaction authority recheck for
// callers whose workspace access may rely on managed SSO authority.
func (s *Service) managedScopeAuthorizer(
	ctx context.Context, workspaceID string, scope authz.Scope,
) func(context.Context) error {
	if workspaceID == "" || !managedWriteRecheckNeeded(ctx) {
		return nil
	}
	return func(callCtx context.Context) error {
		return s.AuthorizeWorkspaceScope(callCtx, workspaceID, scope)
	}
}

// managedWorkspaceControlAuthorizer mirrors authorizeWorkspaceAction for
// writes that require workspace control.
func (s *Service) managedWorkspaceControlAuthorizer(ctx context.Context, workspaceID string) func(context.Context) error {
	if workspaceID == "" || !managedWriteRecheckNeeded(ctx) {
		return nil
	}
	return func(callCtx context.Context) error {
		if err := s.AuthorizeWorkspaceScope(callCtx, workspaceID, authz.ScopeWorkspaceRead); err != nil {
			return err
		}
		return s.authorizeWorkspaceCollaboration(callCtx, workspaceID, models.CollaborationControl)
	}
}
