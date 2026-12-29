package executor

import (
	"context"
	"errors"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
)

type damagedJournalRetryKey struct{}

// WithDamagedJournalRetry marks a launch whose caller replaces a damaged
// delivery journal and launches again, so that refusal is not reported.
func WithDamagedJournalRetry(ctx context.Context) context.Context {
	return context.WithValue(ctx, damagedJournalRetryKey{}, true)
}

// RetriesDamagedJournal reports a refusal that the caller will retry.
func RetriesDamagedJournal(ctx context.Context, launchErr error) bool {
	retries, _ := ctx.Value(damagedJournalRetryKey{}).(bool)
	return retries && errors.Is(launchErr, agentruntime.ErrDeliveryJournalDamaged)
}
