package automation

import "context"

type credentialTargetKey struct{}

// CredentialTarget identifies the actual task and optional existing session
// whose MCP selections participate in credential preflight.
type CredentialTarget struct {
	TaskID    string
	SessionID string
}

// WithCredentialTarget binds a trusted dispatch target. An explicit empty
// target suppresses any saved continuation pointer when creating a new task.
func WithCredentialTarget(ctx context.Context, taskID, sessionID string) context.Context {
	return context.WithValue(ctx, credentialTargetKey{}, CredentialTarget{TaskID: taskID, SessionID: sessionID})
}

func CredentialTargetFromContext(ctx context.Context) (CredentialTarget, bool) {
	target, bound := ctx.Value(credentialTargetKey{}).(CredentialTarget)
	return target, bound
}
