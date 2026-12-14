package controller

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository/repoerrors"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/repository"
	"github.com/kdlbs/kandev/apps/backend/internal/workflow/service"
)

type versionFenceWorkflowProvider struct {
	workflow *taskmodels.Workflow
}

func (p versionFenceWorkflowProvider) ListWorkflows(context.Context, string, bool) ([]*taskmodels.Workflow, error) {
	return []*taskmodels.Workflow{p.workflow}, nil
}

func (p versionFenceWorkflowProvider) GetWorkflow(context.Context, string) (*taskmodels.Workflow, error) {
	copy := *p.workflow
	return &copy, nil
}

func (p versionFenceWorkflowProvider) CreateWorkflow(context.Context, string, string, string) (*taskmodels.Workflow, error) {
	return p.workflow, nil
}

func (versionFenceWorkflowProvider) UpdateWorkflow(context.Context, *taskmodels.Workflow) error {
	return nil
}

func TestExternalStepPatchUsesNativeVersionFence(t *testing.T) {
	ctx := context.Background()
	database, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	_, err = database.Exec(`CREATE TABLE workflows (
		id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL DEFAULT '',
		workflow_template_id TEXT DEFAULT '', name TEXT NOT NULL,
		description TEXT DEFAULT '', created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL
	)`)
	require.NoError(t, err)
	repo, err := repository.NewWithDB(database, database, nil)
	require.NoError(t, err)
	workflowUpdatedAt := time.Now().UTC().Truncate(time.Microsecond)
	_, err = database.Exec(`INSERT INTO workflows (id, name, created_at, updated_at)
		VALUES ('workflow', 'Workflow', ?, ?)`, workflowUpdatedAt, workflowUpdatedAt)
	require.NoError(t, err)
	step := &models.WorkflowStep{ID: "step", WorkflowID: "workflow", Name: "Original", Prompt: "Original prompt"}
	require.NoError(t, repo.CreateStep(ctx, step))
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := service.NewService(repo, log)
	t.Cleanup(func() { _ = svc.Close() })
	svc.SetWorkflowProvider(versionFenceWorkflowProvider{workflow: &taskmodels.Workflow{
		ID: "workflow", UpdatedAt: workflowUpdatedAt,
	}})
	svc.SetExecutorMutationChecker(func(context.Context, string) error {
		_, err := database.ExecContext(ctx, `UPDATE workflow_steps SET prompt = ?, updated_at = ? WHERE id = ?`,
			"Granted execution change", step.UpdatedAt.Add(time.Second), step.ID)
		return err
	})
	name := "Basic edit"
	controller := NewController(svc)
	request := UpdateStepRequest{ID: step.ID, Name: &name}
	_, err = controller.UpdateStepWithVersionFence(ctx, request, step.UpdatedAt)
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)

	// A second edit admitted against the old version must fail before a write.
	svc.SetExecutorMutationChecker(func(context.Context, string) error {
		t.Fatal("stale admission reached write validation")
		return nil
	})
	_, err = controller.UpdateStepWithVersionFence(ctx, request, step.UpdatedAt)
	require.ErrorIs(t, err, repoerrors.ErrTaskVersionConflict)

	stored, err := svc.GetStep(ctx, step.ID)
	require.NoError(t, err)
	require.Equal(t, "Original", stored.Name)
	require.Equal(t, "Granted execution change", stored.Prompt)
}
