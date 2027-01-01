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

// TaskSecretUseChecker checks all secret-use policies from one task history snapshot.
type TaskSecretUseChecker func(context.Context, string, string, string) error

type taskExecutorActorReader interface {
	GetTaskExecutorActor(context.Context, string) (string, error)
}

// SetSharedSecretUseChecker wires Shared-secret admission into task access.
func (s *Service) SetSharedSecretUseChecker(checker SharedSecretUseChecker) {
	s.sharedSecretUse = checker
}

// SetTaskSecretUseChecker wires combined Shared and Org-secret admission into task access.
func (s *Service) SetTaskSecretUseChecker(checker TaskSecretUseChecker) {
	s.taskSecretUse = checker
}

// authorizeSharedSecretUse checks the caller against every Shared secret that
// entered the task environment. A task without Shared-secret uses is allowed.
func (s *Service) authorizeSharedSecretUse(ctx context.Context, taskID string) error {
	return s.authorizeSharedSecretUseAt(ctx, taskID, "", false)
}

func (s *Service) authorizeSharedSecretUseAt(ctx context.Context, taskID, workspaceID string, hasAuthorizedWorkspace bool) error {
	return s.authorizeSharedSecretUseAtForSessionActor(ctx, taskID, workspaceID, hasAuthorizedWorkspace, "")
}

func (s *Service) authorizeSharedSecretUseAtForSessionActor(
	ctx context.Context,
	taskID, workspaceID string,
	hasAuthorizedWorkspace bool,
	sessionActorID string,
) error {
	if taskID == "" {
		return nil
	}
	identity, ok := authn.IdentityFromContext(ctx)
	if ok {
		if !identity.Synthetic {
			return s.authorizeAuthenticatedTaskSecretUse(ctx, taskID, identity, workspaceID, hasAuthorizedWorkspace)
		}
		return s.authorizeOrgSecretUse(ctx, taskID, identity.UserID)
	}
	return s.authorizeRecordedActorOrgSecretUse(ctx, taskID, sessionActorID)
}

func (s *Service) authorizeRecordedActorOrgSecretUse(ctx context.Context, taskID, sessionActorID string) error {
	actorID := sessionActorID
	if actorID == "" {
		reader, ok := s.tasks.(taskExecutorActorReader)
		if !ok {
			return s.authorizeOrgSecretUse(ctx, taskID, "")
		}
		var err error
		actorID, err = reader.GetTaskExecutorActor(ctx, taskID)
		if err != nil {
			return s.authorizeOrgSecretUse(ctx, taskID, "")
		}
	}
	if actorID == "" {
		return s.authorizeOrgSecretUse(ctx, taskID, "")
	}
	actorCtx, err := s.ExecutorActorContext(ctx, actorID)
	if err != nil {
		return s.authorizeOrgSecretUse(ctx, taskID, "")
	}
	identity, ok := authn.IdentityFromContext(actorCtx)
	if !ok || identity.UserID == "" {
		return s.authorizeOrgSecretUse(ctx, taskID, "")
	}
	return s.authorizeOrgSecretUse(actorCtx, taskID, identity.UserID)
}

func (s *Service) authorizeAuthenticatedTaskSecretUse(ctx context.Context, taskID string, identity authn.Identity, workspaceID string, hasAuthorizedWorkspace bool) error {
	if s.taskSecretUse == nil {
		if err := s.authorizeLegacySharedSecretUse(ctx, taskID, identity.UserID); err != nil {
			return err
		}
		return s.authorizeOrgSecretUse(ctx, taskID, identity.UserID)
	}
	workspaceID, err := s.taskSecretUseWorkspace(ctx, taskID, workspaceID, hasAuthorizedWorkspace)
	if err != nil {
		return err
	}
	if err := s.taskSecretUse(ctx, taskID, identity.UserID, workspaceID); err != nil {
		return ErrSharedSecretNotPermitted
	}
	return nil
}

func (s *Service) taskSecretUseWorkspace(ctx context.Context, taskID, workspaceID string, hasAuthorizedWorkspace bool) (string, error) {
	if hasAuthorizedWorkspace {
		return workspaceID, nil
	}
	task, err := s.tasks.GetTask(ctx, taskID)
	if err != nil {
		return "", err
	}
	if task == nil {
		return "", ErrSharedSecretNotPermitted
	}
	return task.WorkspaceID, nil
}

func (s *Service) authorizeLegacySharedSecretUse(ctx context.Context, taskID, userID string) error {
	if s.sharedSecretUse == nil {
		return nil
	}
	if err := s.sharedSecretUse(ctx, taskID, userID); err != nil {
		return ErrSharedSecretNotPermitted
	}
	return nil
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
