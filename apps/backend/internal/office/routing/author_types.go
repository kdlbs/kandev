package routing

// ExclusionDeclaration names one workflow step whose ensure_participant_seat
// action sets exclude_author_provider for a participant role.
type ExclusionDeclaration struct {
	WorkflowID   string
	WorkflowName string
	StepID       string
	StepName     string
	Role         string
}

// SetupWarningCode is the closed set of author-exclusion setup predictions.
type SetupWarningCode string

const (
	SetupWarningRoutingDisabled     SetupWarningCode = "routing_disabled"
	SetupWarningSingleProvider      SetupWarningCode = "single_provider"
	SetupWarningAgentSingleProvider SetupWarningCode = "agent_single_provider"
	SetupWarningAgentBoundProfile   SetupWarningCode = "agent_bound_profile"
	SetupWarningCheckFailed         SetupWarningCode = "check_failed"
)

// SetupWarning is one predicted problem for one declaration.
type SetupWarning struct {
	Code        SetupWarningCode
	Declaration ExclusionDeclaration
	ProviderID  ProviderID
	AgentID     string
	AgentName   string
}

// SeatStep is one workflow step's ensure_participant_seat action for a role.
type SeatStep struct {
	WorkflowID            string
	WorkflowName          string
	StepID                string
	StepName              string
	Role                  string
	ExcludeAuthorProvider bool
}
