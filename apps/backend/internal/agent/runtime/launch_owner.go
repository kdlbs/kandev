package runtime

import (
	"context"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
)

// WithLaunchOwner names the context that owns a launch when the call itself runs
// under a shorter one.
func WithLaunchOwner(ctx, owner context.Context) context.Context {
	return lifecycle.WithLaunchOwner(ctx, owner)
}

// LaunchOwner returns the context that owns the launch made with ctx.
func LaunchOwner(ctx context.Context) context.Context { return lifecycle.LaunchOwner(ctx) }
