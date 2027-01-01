package backendapp

import "context"

// orchestrator.Service.RenameSession finds this forwarder through an optional
// interface, so a missing or changed method would silently stop the rename from
// reaching the agent.
var _ interface {
	SetSessionTitleBySessionID(ctx context.Context, sessionID, title string) (string, error)
} = (*lifecycleAdapter)(nil)

// SetSessionTitleBySessionID forwards a local session label to the running agent.
func (a *lifecycleAdapter) SetSessionTitleBySessionID(ctx context.Context, sessionID, title string) (string, error) {
	return a.mgr.SetSessionTitleBySessionID(ctx, sessionID, title)
}
