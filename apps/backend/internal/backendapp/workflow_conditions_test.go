package backendapp

import (
	"testing"

	taskdto "github.com/kandev/kandev/internal/task/dto"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		policy := &wfmodels.CompletionConditions{
			Version: wfmodels.CompletionConditionsVersion, State: wfmodels.CompletionRequestStateReady,
			RequiredCI: true, ResolvedThreads: true,
		}
		state := mapKanbanStepState(taskdto.WorkflowStepDTO{ID: "review", CompletionConditions: policy})
		if got, ok := state["completion_conditions"].(*wfmodels.CompletionConditions); !ok || got == nil || *got != *policy {
			t.Fatalf("boot completion conditions = %#v, want %+v", state["completion_conditions"], policy)
		}
	})
}
