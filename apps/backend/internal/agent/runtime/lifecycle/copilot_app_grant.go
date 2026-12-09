package lifecycle

import "context"

// CopilotAppGrantEnvKey selects a protected Copilot App grant from a saved
// concrete Copilot profile. It is a controller input, never child environment.
const CopilotAppGrantEnvKey = "KANDEV_COPILOT_APP_GRANT"

// CopilotAppGrantRequest authorizes one launch-time grant resolution.
type CopilotAppGrantRequest struct {
	ActorUserID      string
	WorkspaceID      string
	TaskID           string
	SessionID        string
	ExecutionID      string
	GrantID          string
	RejectedRevision int64
}

// CopilotAppGrantToken is the committed access value and its safe revision.
type CopilotAppGrantToken struct {
	AccessToken string
	Revision    int64
}

// CopilotAppGrantResolver rechecks live grant authority and rotates the
// protected user-to-server grant through the backend coordinator.
type CopilotAppGrantResolver interface {
	ResolveCopilotAppGrant(ctx context.Context, req CopilotAppGrantRequest) (CopilotAppGrantToken, error)
}

// CopilotAppGrantRejector records one rejected access revision so the next
// launch or explicit Resume rotates the grant.
type CopilotAppGrantRejector interface {
	RejectCopilotAppGrant(ctx context.Context, req CopilotAppGrantRequest) error
}

// SetCopilotAppGrantResolver installs the backend grant resolver.
func (m *Manager) SetCopilotAppGrantResolver(resolver CopilotAppGrantResolver) {
	if m != nil {
		m.copilotAppGrants = resolver
	}
}
