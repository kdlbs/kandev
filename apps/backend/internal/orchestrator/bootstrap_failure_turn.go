package orchestrator

import "context"

type bootstrapFailureTurnContextKey struct{}

func withBootstrapFailureTurnID(ctx context.Context, turnID string) context.Context {
	if turnID == "" {
		return ctx
	}
	return context.WithValue(ctx, bootstrapFailureTurnContextKey{}, turnID)
}

func bootstrapFailureTurnIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	turnID, _ := ctx.Value(bootstrapFailureTurnContextKey{}).(string)
	return turnID
}
