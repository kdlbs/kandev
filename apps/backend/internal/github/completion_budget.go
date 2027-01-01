package github

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	workflowCompletionReadRequestLimit = 32
	workflowCompletionReadTimeout      = 60 * time.Second
	workflowCompletionRequestTimeout   = 10 * time.Second
)

// ErrWorkflowCompletionReadBudgetExceeded reports that a provider evaluation
// attempted more external reads than its fixed budget allows.
var ErrWorkflowCompletionReadBudgetExceeded = errors.New("workflow completion provider read budget exceeded")

type workflowCompletionReadBudgetKey struct{}
type workflowCompletionRequiredStatusChecksKey struct{}

type workflowCompletionReadBudget struct {
	mu       sync.Mutex
	requests int
}

func withWorkflowCompletionReadBudget(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, workflowCompletionReadTimeout)
	return context.WithValue(ctx, workflowCompletionReadBudgetKey{}, &workflowCompletionReadBudget{}), cancel
}

func consumeWorkflowCompletionRead(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	budget, ok := ctx.Value(workflowCompletionReadBudgetKey{}).(*workflowCompletionReadBudget)
	if !ok || budget == nil {
		return nil
	}
	budget.mu.Lock()
	defer budget.mu.Unlock()
	if budget.requests >= workflowCompletionReadRequestLimit {
		return ErrWorkflowCompletionReadBudgetExceeded
	}
	budget.requests++
	return nil
}

func workflowCompletionReadBudgetActive(ctx context.Context) bool {
	budget, ok := ctx.Value(workflowCompletionReadBudgetKey{}).(*workflowCompletionReadBudget)
	return ok && budget != nil
}

func withWorkflowCompletionRequiredStatusChecks(ctx context.Context, checks []RequiredStatusCheck) context.Context {
	return context.WithValue(ctx, workflowCompletionRequiredStatusChecksKey{}, append([]RequiredStatusCheck(nil), checks...))
}

func workflowCompletionRequiredStatusChecks(ctx context.Context) []RequiredStatusCheck {
	checks, _ := ctx.Value(workflowCompletionRequiredStatusChecksKey{}).([]RequiredStatusCheck)
	return checks
}

func workflowCompletionRequestContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if !workflowCompletionReadBudgetActive(ctx) {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, workflowCompletionRequestTimeout)
}
