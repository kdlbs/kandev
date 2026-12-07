package backendapp

import (
	"context"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/github"
)

// copilotAppGrantResolverAdapter exposes the GitHub service resolver to the
// lifecycle launch boundary.
type copilotAppGrantResolverAdapter struct {
	github *github.Service
}

func (a copilotAppGrantResolverAdapter) ResolveCopilotAppGrant(
	ctx context.Context,
	req lifecycle.CopilotAppGrantRequest,
) (lifecycle.CopilotAppGrantToken, error) {
	access, err := a.github.ResolveCopilotAppGrant(ctx, github.CopilotAppGrantResolveRequest{
		ActorUserID:      req.ActorUserID,
		WorkspaceID:      req.WorkspaceID,
		GrantID:          req.GrantID,
		Purpose:          "copilot",
		TaskID:           req.TaskID,
		SessionID:        req.SessionID,
		ExecutionID:      req.ExecutionID,
		RejectedRevision: req.RejectedRevision,
	})
	if err != nil {
		return lifecycle.CopilotAppGrantToken{}, err
	}
	return lifecycle.CopilotAppGrantToken{
		AccessToken: access.AccessToken,
		Revision:    access.Revision,
	}, nil
}

// RejectCopilotAppGrant records an authoritative provider rejection of the
// exact access revision the process was launched with.
func (a copilotAppGrantResolverAdapter) RejectCopilotAppGrant(
	ctx context.Context,
	req lifecycle.CopilotAppGrantRequest,
) error {
	return a.github.RejectCopilotAppGrant(ctx, github.CopilotAppGrantResolveRequest{
		ActorUserID:      req.ActorUserID,
		WorkspaceID:      req.WorkspaceID,
		GrantID:          req.GrantID,
		Purpose:          "copilot",
		TaskID:           req.TaskID,
		SessionID:        req.SessionID,
		ExecutionID:      req.ExecutionID,
		RejectedRevision: req.RejectedRevision,
	})
}
