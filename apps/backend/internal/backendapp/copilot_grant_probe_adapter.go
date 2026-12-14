package backendapp

import (
	"context"
	"errors"
	"strconv"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/github"
)

// copilotGrantProbeAdapter resolves a saved-profile Copilot grant for an
// authenticated host probe. The actor comes only from the request identity.
type copilotGrantProbeAdapter struct {
	github *github.Service
}

func (a copilotGrantProbeAdapter) ResolveCopilotGrantForProbe(
	ctx context.Context,
	workspaceID, grantID string,
) (string, string, error) {
	identity, ok := authn.IdentityFromContext(ctx)
	if !ok || identity.UserID == "" || a.github == nil {
		return "", "", errors.New("authenticated Copilot grant probe requires an identity")
	}
	access, err := a.github.ResolveCopilotAppGrant(ctx, github.CopilotAppGrantResolveRequest{
		ActorUserID: identity.UserID,
		WorkspaceID: workspaceID,
		GrantID:     grantID,
		Purpose:     "copilot",
	})
	if err != nil {
		return "", "", err
	}
	return access.AccessToken, strconv.FormatInt(access.Revision, 10), nil
}
