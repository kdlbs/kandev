package agentruntime

import "context"

type passiveSandboxAccessKey struct{}

// WithPassiveSandboxAccess allows access to already running Sandbox compute.
func WithPassiveSandboxAccess(ctx context.Context) context.Context {
	return context.WithValue(ctx, passiveSandboxAccessKey{}, true)
}

func IsPassiveSandboxAccess(ctx context.Context) bool {
	passive, _ := ctx.Value(passiveSandboxAccessKey{}).(bool)
	return passive
}
