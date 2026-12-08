package service

import (
	"context"
	"fmt"

	"github.com/kandev/kandev/internal/auth/authn"
)

// ErrSharedSecretNotPermitted denies prompt or shell admission to a task whose
// environment received a Shared secret the caller may no longer use. It wraps
// ErrForbidden so HTTP and WebSocket handlers answer with 403.
var ErrSharedSecretNotPermitted = fmt.Errorf(
	"%w: shared_secret_not_permitted: shared secret is not available to this account", ErrForbidden,
)

// SharedSecretUseChecker enforces the caller's current eligibility for every
// Shared secret released into a task environment.
type SharedSecretUseChecker func(context.Context, string, string) error

// SetSharedSecretUseChecker wires Shared-secret admission into task access.
func (s *Service) SetSharedSecretUseChecker(checker SharedSecretUseChecker) {
	s.sharedSecretUse = checker
}

// authorizeSharedSecretUse checks the caller against every Shared secret that
// entered the task environment. A task without Shared-secret uses is allowed.
func (s *Service) authorizeSharedSecretUse(ctx context.Context, taskID string) error {
	if taskID == "" {
		return nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if ok && !identity.Synthetic && s.sharedSecretUse != nil {
		if err := s.sharedSecretUse(ctx, taskID, identity.UserID); err != nil {
			return ErrSharedSecretNotPermitted
		}
	}
	return s.authorizeOrgSecretUse(ctx, taskID, identity.UserID)
}

func (s *Service) authorizeOrgSecretUse(ctx context.Context, taskID, userID string) error {
	if s.orgSecrets != nil {
		task, err := s.tasks.GetTask(ctx, taskID)
		if err != nil {
			return err
		}
		if task == nil {
			return ErrSharedSecretNotPermitted
		}
		if err := s.orgSecrets.AuthorizeOrgSecretTaskUse(ctx, taskID, userID, task.WorkspaceID); err != nil {
			return ErrSharedSecretNotPermitted
		}
	}
	return nil
}
