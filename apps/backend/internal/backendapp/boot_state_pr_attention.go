package backendapp

import (
	"context"
	"net/http"
	"time"

	"github.com/kandev/kandev/internal/github"
	"github.com/kandev/kandev/internal/webapp"
)

func (b bootStateBuilder) addPRInboxState(ctx context.Context, req *http.Request, state map[string]any, route webapp.RouteClassification) {
	if !b.p.features.NeedsYouInbox || b.p.services == nil || b.p.services.GitHub == nil {
		return
	}
	workspace := b.resolveQuickChatWorkspaceID(ctx, req, state, route)
	if workspace == "" {
		return
	}
	readCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	defer cancel()
	page, err := b.p.services.GitHub.ListInboxAttentionForBootUser(readCtx, workspace, github.InboxAttentionUserID(readCtx))
	if err != nil {
		b.logBootError("get PR attention boot summary", err)
		return
	}
	state["prAttentionBoot"] = map[string]any{
		"workspaceId": workspace, "count": page.Count, "hasMore": page.HasMore,
		"complete": page.Complete, "health": page.Health,
	}
}
