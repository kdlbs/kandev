package lifecycle

import "context"

// agentStartupContext keeps tagged resume startup cancellable by its owner
// while ordinary callers continue to share caller-independent work.
func agentStartupContext(owner, shared context.Context) (context.Context, func()) {
	if ResumeAttemptIDFromContext(owner) == "" {
		return shared, func() {}
	}
	startup, cancel := context.WithCancel(shared)
	stopOwner := context.AfterFunc(owner, cancel)
	if owner.Err() != nil {
		cancel()
	}
	return startup, func() {
		stopOwner()
		cancel()
	}
}

type interruptedStartupCleanupKey struct{}

// WithInterruptedStartupCleanup marks ctx as the cleanup of an agent startup
// that this manager's shutdown cancelled. StopAgentWithReason omits the stop
// notification only when this marker, the bootstrap-failure reason and a
// stopped manager all agree, so a replacement service never reconciles the
// retired launch as a real stop.
func WithInterruptedStartupCleanup(ctx context.Context) context.Context {
	return context.WithValue(ctx, interruptedStartupCleanupKey{}, true)
}

func isInterruptedStartupCleanup(ctx context.Context) bool {
	marked, _ := ctx.Value(interruptedStartupCleanupKey{}).(bool)
	return marked
}
