package handlers

import (
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

func TestWorkflowWaitDiscoveryPayloadKeepsSourceReferencesScoped(t *testing.T) {
	deadline := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	payload := workflowWaitDiscoveryPayload([]*models.WorkflowWaitSource{{
		SourceRef: "waitsrc_opaque", CandidateRef: "private-candidate", SourceGeneration: "private-head",
		Kind: "ci", Label: "CI for pull request #42", Cursor: "head-cursor", ExpiresAt: deadline,
	}}, []*models.WorkflowWait{{
		WaitID: "wait_opaque", Kind: "ci", State: models.WorkflowWaitStateWaiting, Deadline: deadline,
	}})
	require.Equal(t, "discovered", payload["status"])
	sources, ok := payload["sources"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, sources, 1)
	require.Equal(t, "waitsrc_opaque", sources[0]["source_ref"])
	require.Equal(t, "CI for pull request #42", sources[0]["label"])
	require.NotContains(t, sources[0], "candidate_ref")
	require.NotContains(t, sources[0], "source_generation")
	waits, ok := payload["active_waits"].([]map[string]any)
	require.True(t, ok)
	require.Len(t, waits, 1)
	require.Equal(t, "wait_opaque", waits[0]["wait_id"])
}
