package statussummary

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowCompletionSummary(t *testing.T) {
	for _, reason := range []string{"workflow_approval_required", "deployment_approval_required", "checks_access_denied", "required_check_running"} {
		summary := WorkflowCompletionSummaryFromEvaluation(&models.WorkflowCompletionEvaluation{Version: 1, State: models.WorkflowCompletionStateBlocked, Reason: reason})
		require.Equal(t, reason, summary.Reason)
		require.NoError(t, validateWorkflowCompletion(summary))
	}
	t.Run("commit-2", func(t *testing.T) {
		t.Run("ready state omits empty reason and action", func(t *testing.T) {
			summary := WorkflowCompletionSummaryFromEvaluation(&models.WorkflowCompletionEvaluation{
				Version: 4, State: models.WorkflowCompletionStateReady,
			})

			require.NotNil(t, summary)
			require.Empty(t, summary.Reason)
			require.Empty(t, summary.Action)
			require.NoError(t, validateWorkflowCompletion(summary))
		})

		t.Run("correction action is allowlisted and text is byte bounded", func(t *testing.T) {
			summary := WorkflowCompletionSummaryFromEvaluation(&models.WorkflowCompletionEvaluation{
				Version: 5, State: models.WorkflowCompletionStateBlocked,
				Reason: "new_input", Action: "review_input",
				Expected: strings.Repeat("界", 100),
			})

			require.NotNil(t, summary)
			require.Equal(t, "review_input", summary.Action)
			require.LessOrEqual(t, len(summary.Expected), 192)
			require.NoError(t, validateWorkflowCompletion(summary))
		})

		t.Run("non UTC timestamp is rejected", func(t *testing.T) {
			value := time.Date(2026, 1, 1, 0, 0, 0, 0, time.FixedZone("zero", 0))
			require.Error(t, validateWorkflowCompletion(&WorkflowCompletionSummary{
				Kind: "condition", State: models.WorkflowCompletionStateBlocked,
				Version: "v1", Deadline: &value,
			}))
		})
	})
}
