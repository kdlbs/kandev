package handlers

import (
	"testing"

	"github.com/kandev/kandev/internal/task/dto"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestEnrichTaskWorkflowStepNames(t *testing.T) {
	tasks := []dto.TaskDTO{{WorkflowStepID: "step-review"}, {WorkflowStepID: "step-missing"}}
	steps := []*workflowmodels.WorkflowStep{{ID: "step-review", Name: "Review"}, nil}

	enrichTaskWorkflowStepNames(tasks, steps)

	require.Equal(t, "Review", tasks[0].WorkflowStepName)
	require.Empty(t, tasks[1].WorkflowStepName)
}
