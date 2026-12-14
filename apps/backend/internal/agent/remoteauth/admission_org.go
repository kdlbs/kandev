package remoteauth

import (
	"context"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
)

type orgAdmissionContextKey struct{}
type orgAdmissionValidation struct {
	validate    func(context.Context, string, string) (bool, error)
	workspaceID string
}

func validateOrgAdmissionReference(ctx context.Context, id string) (bool, error) {
	if !secrets.IsOrgSecretID(id) {
		return false, nil
	}
	validation, _ := ctx.Value(orgAdmissionContextKey{}).(orgAdmissionValidation)
	if validation.validate == nil {
		return true, secrets.ErrOrgSecretNotPermitted
	}
	handled, err := validation.validate(ctx, id, validation.workspaceID)
	if !handled && err == nil {
		err = secrets.ErrOrgSecretNotPermitted
	}
	return true, err
}
