package models

import "context"

// ChatTaskWriteScope identifies the project and runner authorized by a verified Office chat.
type ChatTaskWriteScope struct {
	WorkspaceID string
	ProjectID   string
	AgentID     string
}

type chatTaskWriteScopeKey struct{}

func WithChatTaskWriteScope(ctx context.Context, scope ChatTaskWriteScope) context.Context {
	return context.WithValue(ctx, chatTaskWriteScopeKey{}, scope)
}

func ChatTaskWriteScopeFromContext(ctx context.Context) (ChatTaskWriteScope, bool) {
	scope, ok := ctx.Value(chatTaskWriteScopeKey{}).(ChatTaskWriteScope)
	return scope, ok
}
