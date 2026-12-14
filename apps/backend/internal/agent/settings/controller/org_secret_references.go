package controller

import (
	"context"

	"github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

// OrgSecretAuthority keeps profile configuration separate from runtime delivery.
type OrgSecretAuthority interface {
	ValidateOrgProfileReference(context.Context, string) error
	ResolveOrgValue(context.Context, secrets.WorkspaceSecretUse, string, string) (string, error)
}

// SetOrgSecretAuthority wires centrally managed profile credential references.
func (c *Controller) SetOrgSecretAuthority(authority OrgSecretAuthority) {
	c.orgSecrets = authority
}

func (c *Controller) validateProfileSecretReference(ctx context.Context, id string) error {
	if secrets.IsOrgSecretID(id) {
		if c.orgSecrets == nil {
			return secrets.ErrOrgSecretNotPermitted
		}
		return c.orgSecrets.ValidateOrgProfileReference(ctx, id)
	}
	return secrets.ValidateGlobalReference(ctx, c.secretStore, id)
}

func unchangedOrgEnvReference(previous [][]models.ProfileEnvVar, key, id string) bool {
	for _, env := range previous {
		for _, entry := range env {
			if entry.Key == key && entry.SecretID == id {
				return true
			}
		}
	}
	return false
}
