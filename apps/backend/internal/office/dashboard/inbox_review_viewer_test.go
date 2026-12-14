package dashboard

import (
	"testing"

	"github.com/kandev/kandev/internal/office/models"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestEnsureApproverRoleKeepsExistingReviewerRole(t *testing.T) {
	roles := ensureApproverRole([]string{models.ParticipantRoleReviewer})
	if len(roles) != 2 || roles[0] != models.ParticipantRoleReviewer || roles[1] != models.ParticipantRoleApprover {
		t.Fatalf("roles = %v, want reviewer then approver", roles)
	}
}

func TestDecisionMatchesViewerUsesHumanDeciderType(t *testing.T) {
	human := &workflowmodels.WorkflowStepDecision{DeciderType: models.DeciderTypeUser, DeciderID: "operator-1"}
	if !decisionMatchesViewer(human, "") {
		t.Fatal("human decision must clear the human viewer regardless of decider id")
	}
	agent := &workflowmodels.WorkflowStepDecision{DeciderType: models.DeciderTypeAgent, DeciderID: "agent-1"}
	if decisionMatchesViewer(agent, "") {
		t.Fatal("agent decision must not clear the human viewer")
	}
}

func TestHumanApprovalRecordedRequiresCurrentStep(t *testing.T) {
	decisions := []*workflowmodels.WorkflowStepDecision{
		{StepID: "step-1", DeciderType: models.DeciderTypeUser, DeciderID: "operator-1", Decision: models.DecisionApproved, Role: models.ParticipantRoleApprover},
		{StepID: "step-2", DeciderType: models.DeciderTypeUser, DeciderID: "operator-1", Decision: "changes_requested", Role: models.ParticipantRoleApprover},
	}
	if humanApprovalRecorded(decisions, "step-2") {
		t.Fatal("an earlier approval must not satisfy the current-step human gate")
	}
	if !humanApprovalRecorded(decisions, "step-1") {
		t.Fatal("the step-scoped approval must remain visible at its own step")
	}
}
