package secrets

import (
	"context"
	"errors"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
)

// ListOrgSecretUses returns centrally managed audit metadata with workspace privacy redaction.
func (s *Service) ListOrgSecretUses(ctx context.Context, id string, limit int) ([]*SharedSecretUse, error) {
	identity, err := s.orgManager(ctx)
	if err != nil {
		return nil, err
	}
	store, err := s.orgStore()
	if err != nil {
		return nil, err
	}
	if _, err = store.GetOrg(ctx, id, identity.OrgID); err != nil {
		return nil, err
	}
	uses, err := store.ListOrgUses(ctx, id, identity.OrgID, limit)
	if err != nil {
		return nil, err
	}
	for _, use := range uses {
		decision, e := s.sharedDecision(ctx, use.WorkspaceID, identity.UserID)
		if errors.Is(e, repoerrors.ErrWorkspaceNotFound) {
			redactOrgSecretUse(use)
			continue
		}
		if e != nil {
			return nil, e
		}
		if !decision.CanRead() {
			redactOrgSecretUse(use)
			continue
		}
		if s.sharedActorName != nil && use.ActorUserID != "" {
			use.ActorName, _ = s.sharedActorName(ctx, use.ActorUserID)
		}
		if use.TaskID != "" {
			title, reachable := s.orgUseTaskTitle(ctx, use.TaskID, identity.UserID)
			if !reachable {
				use.TaskID = ""
				use.SessionID = ""
				use.AutomationRunID = ""
			}
			use.TaskTitle = title
		}

	}
	return uses, nil
}

func redactOrgSecretUse(use *SharedSecretUse) {
	use.WorkspaceID = ""
	use.TaskID = ""
	use.SessionID = ""
	use.AutomationRunID = ""
	use.ActorUserID = ""
	use.ActorName = ""
	use.EnvKey = ""
	use.TaskTitle = ""
}

// SetOrgSecretTaskMetadataResolver supplies one canonical task snapshot for audit privacy.
func (s *Service) SetOrgSecretTaskMetadataResolver(resolve func(context.Context, string) (string, string, error)) {
	s.orgTaskMetadata = resolve
}

func (s *Service) orgUseTaskTitle(ctx context.Context, taskID, userID string) (string, bool) {
	if s.orgTaskMetadata == nil {
		return "", false
	}
	workspaceID, title, err := s.orgTaskMetadata(ctx, taskID)
	if err != nil || workspaceID == "" {
		return "", false
	}
	decision, err := s.sharedDecision(ctx, workspaceID, userID)
	if err != nil || !decision.CanRead() {
		return "", false
	}
	return title, true
}
