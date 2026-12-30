package handlers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowCompletionImportHTTP(t *testing.T) {
	const path = "/api/v1/workspaces/ws-1/workflows/import"
	const document = `version: 4
type: kandev_workflow
workflows:
  - name: Delivery
    steps:
      - name: Review
        position: 0
        complete_task_on_enter: false
        auto_advance_requires_signal: true
        events:
          on_turn_complete:
            - type: move_to_step
              config: {step_position: 5}
        completion_conditions:
          version: 1
          state: ready
          resolved_threads: true
      - name: QA
        position: 2
        complete_task_on_enter: false
      - name: Done
        position: 5
        complete_task_on_enter: true
`
	t.Run("preview and import named destination", func(t *testing.T) {
		h := setupStepRouter(t)
		provider := &fakeWorkflowProvider{}
		h.setWorkflowProvider(provider)

		preview := doRaw(t, h, http.MethodPost, path+"/preview", document)
		require.Equal(t, http.StatusOK, preview.Code, preview.Body.String())
		require.Empty(t, provider.created)
		imported := doJSON(t, h.router, http.MethodPost, path, map[string]string{"yaml": document})
		require.Equal(t, http.StatusOK, imported.Code, imported.Body.String())
		require.Equal(t, []string{"Delivery"}, provider.created)

		steps, err := h.repo.ListStepsByWorkflow(context.Background(), "created-Delivery")
		require.NoError(t, err)
		require.Len(t, steps, 3)
		source, destination := steps[0], steps[2]
		require.Equal(t, "Done", destination.Name)
		require.True(t, destination.CompleteTaskOnEnter)
		require.True(t, source.AutoAdvanceRequiresSignal)
		require.Equal(t, &models.CompletionConditions{
			Version: models.CompletionConditionsVersion, State: models.CompletionRequestStateReady, ResolvedThreads: true,
		}, source.CompletionConditions)
		require.Equal(t, []models.OnTurnCompleteAction{{
			Type: models.OnTurnCompleteMoveToStep, Config: map[string]any{"step_id": destination.ID},
		}}, source.Events.OnTurnComplete)
	})

	t.Run("preview and import reject self move before next", func(t *testing.T) {
		h := setupStepRouter(t)
		provider := &fakeWorkflowProvider{}
		h.setWorkflowProvider(provider)
		invalid := strings.Replace(document, "config: {step_position: 5}", "config: {step_position: 0}\n            - type: move_to_next", 1)

		preview := doRaw(t, h, http.MethodPost, path+"/preview", invalid)
		imported := doJSON(t, h.router, http.MethodPost, path, map[string]string{"yaml": invalid})
		require.Empty(t, provider.created)
		require.Equal(t, http.StatusBadRequest, preview.Code, preview.Body.String())
		require.Equal(t, http.StatusBadRequest, imported.Code, imported.Body.String())
		require.Contains(t, imported.Body.String(), "invalid completion_conditions")
		require.JSONEq(t, preview.Body.String(), imported.Body.String())
	})
}
