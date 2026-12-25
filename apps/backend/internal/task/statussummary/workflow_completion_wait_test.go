package statussummary

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/task/models"
)

func TestWorkflowCompletionSummaryFromWait(t *testing.T) {
	deadline := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	summary := WorkflowCompletionSummaryFromWait(&models.WorkflowWait{
		WaitID: "wait_review_reply", Kind: "reviewer_reply",
		State:       models.WorkflowWaitStateRegistered,
		SourceLabel: "Review request revreq_123", Deadline: deadline,
	})
	require.NotNil(t, summary)
	require.Equal(t, "wait", summary.Kind)
	require.Equal(t, "registered", summary.State)
	require.Equal(t, "waiting_for_event", summary.Reason)
	require.Equal(t, "rediscover", summary.Action)
	require.Equal(t, "wait:wait_review_reply", summary.Version)
	require.NotNil(t, summary.Deadline)
	require.Equal(t, deadline, *summary.Deadline)
	require.NoError(t, validateWorkflowCompletion(summary))

	require.Nil(t, WorkflowCompletionSummaryFromWait(&models.WorkflowWait{
		WaitID: "settled", State: models.WorkflowWaitStateReady,
	}))
}
