package completionpolicy

import (
	"testing"

	officemodels "github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestPendingApproverIDsAtStepIgnoresEarlierApproval(t *testing.T) {
	approvers := []sqlite.Participant{{AgentProfileID: "agent-a", Role: "approver"}}
	decisions := []*wfmodels.WorkflowStepDecision{
		{StepID: "step-1", DeciderID: "agent-a", Decision: officemodels.DecisionApproved},
		{StepID: "step-2", DeciderID: "agent-a", Decision: "changes_requested"},
	}
	pending := PendingApproverIDsAtStep(approvers, decisions, "step-2")
	if len(pending) != 1 || pending[0] != "agent-a" {
		t.Fatalf("pending = %v, want current-step rejection to block agent-a", pending)
	}
}
