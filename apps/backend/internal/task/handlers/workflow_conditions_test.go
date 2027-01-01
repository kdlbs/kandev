package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	workflowmodels "github.com/kandev/kandev/internal/workflow/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowConditions(t *testing.T) {
	t.Run("conditions-1", func(t *testing.T) {
		for _, test := range []struct {
			name    string
			fields  map[string]json.RawMessage
			allowed bool
			status  int
		}{
			{name: "omitted", fields: map[string]json.RawMessage{}, allowed: true},
			{name: "set", fields: map[string]json.RawMessage{"completion_conditions": json.RawMessage(`{"version":1}`)}, status: http.StatusBadRequest},
			{name: "cleared", fields: map[string]json.RawMessage{"completion_conditions": json.RawMessage("null")}, status: http.StatusBadRequest},
		} {
			t.Run(test.name, func(t *testing.T) {
				recorder := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(recorder)
				allowed := rejectExternalWorkflowCompletionConditions(ctx, test.fields)
				require.Equal(t, test.allowed, allowed)
				if !test.allowed {
					require.Equal(t, test.status, recorder.Code)
					require.Contains(t, recorder.Body.String(), "workflow settings API")
				}
			})
		}
	})
}

func TestExternalWorkflowEarlyStopValidationAndResponse(t *testing.T) {
	policy, err := externalEarlyStop(json.RawMessage(`{"max_continues":5,"then":"initial_agent"}`))
	require.NoError(t, err)
	require.Equal(t, &workflowmodels.EarlyStopPolicy{MaxContinues: 5, Then: workflowmodels.EarlyStopThenInitialAgent}, policy)
	response := externalManagedWorkflowStep(&workflowmodels.WorkflowStep{ID: "implement", EarlyStop: policy})
	require.True(t, response.EarlyStop.IsSpecified())
	require.False(t, response.EarlyStop.IsNull())
	require.Equal(t, 5, response.EarlyStop.MustGet().MaxContinues)
	require.Equal(t, "initial_agent", string(response.EarlyStop.MustGet().Then))

	cleared := externalManagedWorkflowStep(&workflowmodels.WorkflowStep{ID: "implement"})
	require.True(t, cleared.EarlyStop.IsSpecified())
	require.True(t, cleared.EarlyStop.IsNull())

	_, err = externalEarlyStop(json.RawMessage(`{"max_continues":21,"then":"user"}`))
	require.ErrorContains(t, err, "early_stop.max_continues")
	_, err = externalEarlyStop(json.RawMessage(`{"max_continues":5,"then":"other"}`))
	require.ErrorContains(t, err, "early_stop.then")
	_, err = externalEarlyStop(json.RawMessage(`{"max_continues":5,"then":"user","extra":true}`))
	require.ErrorContains(t, err, "extra")
}
