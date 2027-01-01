package sqlite

import (
	"context"
	"encoding/json"
	"testing"

	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestCreateWorkflowFromTemplatePersistsEarlyStopPolicy(t *testing.T) {
	repo := newRepoForEntityTests(t)
	ctx := context.Background()
	seedWorkspace(t, repo, "ws-template-early-stop")
	policy := &workflowmodels.EarlyStopPolicy{MaxContinues: 4, Then: workflowmodels.EarlyStopThenInitialAgent}
	template := &workflowmodels.WorkflowTemplate{
		ID: "template-early-stop",
		Steps: []workflowmodels.StepDefinition{{
			ID:                        "implement",
			Name:                      "Implement",
			AutoAdvanceRequiresSignal: true,
			EarlyStop:                 policy,
		}},
	}

	workflowID, err := repo.createWorkflowFromTemplate(ctx, "ws-template-early-stop", "Template", "", template)
	require.NoError(t, err)
	var raw string
	require.NoError(t, repo.db.GetContext(ctx, &raw, repo.db.Rebind("SELECT early_stop FROM workflow_steps WHERE workflow_id = ?"), workflowID))
	var got workflowmodels.EarlyStopPolicy
	require.NoError(t, json.Unmarshal([]byte(raw), &got))
	require.Equal(t, *policy, got)
}
