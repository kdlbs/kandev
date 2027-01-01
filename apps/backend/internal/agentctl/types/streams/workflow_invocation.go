package streams

import "context"

type workflowInvocationContextKey struct{}
type workflowEndpointHandshakeContextKey struct{}

// WithWorkflowInvocationID binds the next native session attachment to the
// durable turn that is about to be dispatched.
func WithWorkflowInvocationID(ctx context.Context, turnID string) context.Context {
	if turnID == "" {
		return ctx
	}
	return context.WithValue(ctx, workflowInvocationContextKey{}, turnID)
}

// WorkflowInvocationIDFromContext returns the turn identity selected by the
// backend before the native session was attached.
func WorkflowInvocationIDFromContext(ctx context.Context) string {
	turnID, _ := ctx.Value(workflowInvocationContextKey{}).(string)
	return turnID
}

// WithWorkflowEndpointHandshakeRequired asks a native session load to wait
// until its turn-scoped endpoint receives MCP initialize.
func WithWorkflowEndpointHandshakeRequired(ctx context.Context) context.Context {
	return context.WithValue(ctx, workflowEndpointHandshakeContextKey{}, true)
}

func WorkflowEndpointHandshakeRequiredFromContext(ctx context.Context) bool {
	required, _ := ctx.Value(workflowEndpointHandshakeContextKey{}).(bool)
	return required
}
