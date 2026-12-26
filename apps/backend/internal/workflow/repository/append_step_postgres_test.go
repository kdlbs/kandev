package repository

import (
	"context"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/testutil"
	"github.com/kandev/kandev/internal/workflow/models"
)

// @covers AC-TASKS-WORKFLOW-STEP-ORDERING-002.3
func TestPostgresAppendStepConcurrently(t *testing.T) {
	const count = 8
	repo := setupPostgresDecisionTestRepo(t, testutil.PostgresDSNFromEnv(t), count)
	seedReorderSteps(t, repo)
	ctx := context.Background()
	before, err := repo.ListStepsByWorkflow(ctx, "wf-test")
	require.NoError(t, err)

	errs := make([]error, count)
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			_, errs[i] = repo.AppendStepWithDemotedStartSteps(ctx, &models.WorkflowStep{WorkflowID: "wf-test", Name: "Appended"})
		})
	}
	wg.Wait()
	for _, err := range errs {
		require.NoError(t, err)
	}

	after, err := repo.ListStepsByWorkflow(ctx, "wf-test")
	require.NoError(t, err)
	require.Len(t, after, len(before)+count)
	last := before[len(before)-1].Position
	for i, step := range after[len(before):] {
		require.Equal(t, last+1+i, step.Position)
	}
}
