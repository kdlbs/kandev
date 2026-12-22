package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/workflow/models"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		svc, _, provider := setupTestServiceWithProvider(t)
		ctx := context.Background()
		policy := &models.CompletionConditions{
			Version:         models.CompletionConditionsVersion,
			State:           models.CompletionRequestStateReady,
			RequiredCI:      true,
			ResolvedThreads: true,
		}
		export := &models.WorkflowExport{
			Version: models.CompletionConditionsExportVersion,
			Type:    models.ExportType,
			Workflows: []models.WorkflowPortable{{
				Name: "Imported conditions",
				Steps: []models.StepPortable{
					{
						Name: "Review", Position: 0, Color: "blue", CompletionConditions: policy,
						Events: models.StepEvents{OnTurnComplete: []models.OnTurnCompleteAction{{Type: models.OnTurnCompleteMoveToNext}}},
					},
					{Name: "Done", Position: 1, Color: "green"},
				},
			}},
		}

		result, err := svc.ImportWorkflows(ctx, "ws-1", export)
		require.NoError(t, err)
		require.Equal(t, []string{"Imported conditions"}, result.Created)
		steps, err := svc.repo.ListStepsByWorkflow(ctx, "imported-Imported conditions")
		require.NoError(t, err)
		require.Len(t, steps, 2)
		require.Equal(t, policy, steps[0].CompletionConditions)

		invalid := &models.WorkflowExport{
			Version: models.CompletionConditionsExportVersion,
			Type:    models.ExportType,
			Workflows: []models.WorkflowPortable{{
				Name: "Incompatible import",
				Steps: []models.StepPortable{
					{
						Name: "Review", Position: 0, CompletionConditions: policy,
						Events: models.StepEvents{
							OnTurnComplete: []models.OnTurnCompleteAction{{Type: models.OnTurnCompleteMoveToNext}},
							OnPRClosed:     []models.GenericAction{{Type: models.GenericActionMoveToNext}},
						},
					},
					{Name: "Done", Position: 1},
				},
			}},
		}
		_, err = svc.ImportWorkflows(ctx, "ws-1", invalid)
		require.Error(t, err)
		_, err = provider.GetWorkflow(ctx, "imported-Incompatible import")
		require.Error(t, err, "invalid import must not create the workflow before validation")
	})
}
