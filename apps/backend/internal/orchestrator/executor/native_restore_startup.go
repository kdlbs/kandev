package executor

import (
	"context"

	"github.com/kandev/kandev/internal/task/models"
)

type nativeRestoreStartupContextKey struct{}

func isNativeRestoreStartupContext(ctx context.Context) bool {
	owned, _ := ctx.Value(nativeRestoreStartupContextKey{}).(bool)
	return owned
}

func awaitNativeRestoreStartup(ctx context.Context, result <-chan error) error {
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

type startupRecoveryRoundKey struct{}

// WithStartupRecoveryRound lets the round settle transient failures once. The
// ordinal counts launches in the round, starting at one. Zero means no round.
func WithStartupRecoveryRound(ctx context.Context, ordinal int) context.Context {
	if ordinal > 0 {
		return context.WithValue(ctx, startupRecoveryRoundKey{}, ordinal)
	}
	return ctx
}

func inStartupRecoveryRound(ctx context.Context) bool {
	ordinal, _ := ctx.Value(startupRecoveryRoundKey{}).(int)
	return ordinal > 0
}

// retriesOwnStartup reports whether STARTING was projected by an earlier
// attempt of this round rather than by a launch still in progress.
func retriesOwnStartup(ctx context.Context, state models.TaskSessionState) bool {
	ordinal, _ := ctx.Value(startupRecoveryRoundKey{}).(int)
	return ordinal > 1 && state == models.TaskSessionStateStarting
}
