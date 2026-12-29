package stepusage

// Keys for rows that do not name a step.
const (
	OtherStepKey        = "other"
	UnattributedStepKey = "unattributed"
)

// StepName is how one step may be shown to the authorized workspace.
type StepName struct {
	// Key is the step ID, or OtherStepKey when the step cannot be verified
	// as belonging to the workspace.
	Key  string
	Name string
	// Removed marks a local step that no longer has any recorded name.
	Removed      bool
	Other        bool
	WorkflowID   string
	WorkflowName string
	// Position orders live steps of their workflow; -1 for removed steps.
	Position int
}

// ResolveStep applies the single name rule used by both reports, the filter
// options and the drill-down. Unknown provenance is never treated as local.
func ResolveStep(
	workspaceID, stepID string,
	snapshot Transition,
	steps map[string]LiveStep,
	workflows map[string]LiveWorkflow,
) StepName {
	if live, ok := steps[stepID]; ok && live.WorkspaceID == workspaceID && workspaceID != "" {
		return StepName{
			Key: stepID, Name: live.Name, WorkflowID: live.WorkflowID,
			WorkflowName: workflows[live.WorkflowID].Name, Position: live.Position,
		}
	}
	if snapshot.WorkspaceID == workspaceID && workspaceID != "" && snapshot.StepName != "" {
		return StepName{
			Key: stepID, Name: snapshot.StepName, WorkflowID: snapshot.WorkflowID,
			WorkflowName: snapshot.WorkflowName, Position: -1,
		}
	}
	if workflow, ok := workflows[snapshot.WorkflowID]; ok && workflow.WorkspaceID == workspaceID && workspaceID != "" {
		return StepName{
			Key: stepID, Removed: true, WorkflowID: snapshot.WorkflowID,
			WorkflowName: workflow.Name, Position: -1,
		}
	}
	return StepName{Key: OtherStepKey, Other: true, Position: -1}
}
