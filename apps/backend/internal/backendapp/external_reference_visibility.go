package backendapp

import (
	"context"
	"errors"

	"github.com/kandev/kandev/internal/secrets"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

type externalMCPReferenceVisibility struct {
	secrets *secrets.Service
}

// SecretReferenceVisible checks live workspace and organization eligibility
// without revealing the referenced value.
func (v externalMCPReferenceVisibility) SecretReferenceVisible(
	ctx context.Context, workspaceID, secretID string,
) bool {
	if v.secrets == nil || secretID == "" {
		return false
	}
	if secrets.IsOrgSecretID(secretID) {
		_, err := v.secrets.GetOrgReference(ctx, secretID, workspaceID)
		return err == nil
	}
	secret, err := v.secrets.GetWorkspaceSecret(ctx, secretID, workspaceID)
	if errors.Is(err, secrets.ErrNotFound) {
		_, err = v.secrets.GetForWorkspace(ctx, secretID, workspaceID)
		return err == nil
	}
	if err != nil || secret == nil {
		return false
	}
	if secret.OwnerKind != secrets.OwnerKindWorkspace {
		return true
	}
	usable, err := v.secrets.SharedSecretUsable(ctx, secret, "")
	return err == nil && usable
}

type externalProfileReferenceVisibility struct {
	secrets *secrets.Service
	tasks   *taskservice.Service
}

// SecretReferenceVisible reports whether the current profile caller can see a
// saved secret reference. Global profiles can reference global or organization
// secrets; organization references are checked against currently reachable
// workspaces.
func (v externalProfileReferenceVisibility) SecretReferenceVisible(
	ctx context.Context, secretID string,
) bool {
	if v.secrets == nil || secretID == "" {
		return false
	}
	if _, err := v.secrets.Get(ctx, secretID); err == nil {
		return true
	}
	if !secrets.IsOrgSecretID(secretID) || v.tasks == nil {
		return false
	}
	workspaces, err := v.tasks.ListWorkspacesWithAccessErrors(ctx)
	if err != nil {
		return false
	}
	for _, workspace := range workspaces {
		if workspace == nil {
			continue
		}
		if _, refErr := v.secrets.GetOrgReference(ctx, secretID, workspace.ID); refErr == nil {
			return true
		}
	}
	return false
}
