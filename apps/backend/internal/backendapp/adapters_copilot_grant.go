package backendapp

import "context"

// RejectCopilotAppGrant forwards an authoritative Copilot grant rejection to
// the lifecycle execution store. The production orchestrator holds
// lifecycleAdapter, not lifecycle.Manager, so this method must remain here for
// the optional rejector assertion to succeed.
func (a *lifecycleAdapter) RejectCopilotAppGrant(ctx context.Context, executionID string) error {
	if a == nil || a.mgr == nil {
		return nil
	}
	return a.mgr.RejectCopilotAppGrant(ctx, executionID)
}

// HasCopilotAppGrant reports whether the execution has a managed Copilot grant
// binding. The orchestrator asserts this production adapter before rejecting.
func (a *lifecycleAdapter) HasCopilotAppGrant(executionID string) bool {
	if a == nil || a.mgr == nil {
		return false
	}
	return a.mgr.HasCopilotAppGrant(executionID)
}

var _ interface {
	RejectCopilotAppGrant(context.Context, string) error
	HasCopilotAppGrant(string) bool
} = (*lifecycleAdapter)(nil)
