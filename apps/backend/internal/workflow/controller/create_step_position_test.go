package controller

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/workflow/models"
	"github.com/kandev/kandev/internal/workflow/repository"
	"github.com/kandev/kandev/internal/workflow/service"
)

func intPtr(v int) *int { return &v }

func newCreateStepController(t *testing.T) (*Controller, *repository.Repository) {
	t.Helper()
	database, err := sqlx.Open("sqlite3", filepath.Join(t.TempDir(), "steps.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	database.SetMaxOpenConns(1)
	_, err = database.Exec(`CREATE TABLE workflows (id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL DEFAULT '', workflow_template_id TEXT DEFAULT '', name TEXT NOT NULL, description TEXT DEFAULT '', created_at TIMESTAMP NOT NULL, updated_at TIMESTAMP NOT NULL)`)
	require.NoError(t, err)
	repo, err := repository.NewWithDB(database, database, nil)
	require.NoError(t, err)
	_, err = database.Exec(`INSERT INTO workflows (id, name, created_at, updated_at) VALUES ('wf', 'Test', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`)
	require.NoError(t, err)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := service.NewService(repo, log)
	t.Cleanup(func() { _ = svc.Close() })
	return NewController(svc), repo
}

// @covers AC-TASKS-WORKFLOW-STEP-ORDERING-002.1
func TestCreateStepWithoutPositionAcceptsEarlierSessionTarget(t *testing.T) {
	controller, repo := newCreateStepController(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateStep(ctx, &models.WorkflowStep{
		ID: "source", WorkflowID: "wf", Name: "Source", Position: 0, AgentProfileID: "profile",
	}))

	resp, err := controller.CreateStep(ctx, CreateStepRequest{
		WorkflowID: "wf",
		Name:       "Follow-up",
		SessionTarget: SessionTargetPatch{Set: true, Target: &models.WorkflowSessionTarget{
			Kind: models.WorkflowSessionTargetStep, StepID: "source",
		}},
	})
	require.NoError(t, err)
	require.Equal(t, 1, resp.Step.Position)
}

// Both creates read the same end position before either one inserts.
//
// @covers AC-TASKS-WORKFLOW-STEP-ORDERING-002.3
func TestAppendStepsThatReadTheSameEndPosition(t *testing.T) {
	controller, repo := newCreateStepController(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateStep(ctx, &models.WorkflowStep{WorkflowID: "wf", Name: "Existing"}))

	appended := []*models.WorkflowStep{{WorkflowID: "wf", Name: "First"}, {WorkflowID: "wf", Name: "Second"}}
	for _, step := range appended {
		end, err := controller.svc.NextStepPosition(ctx, "wf")
		require.NoError(t, err)
		require.Equal(t, 1, end)
		step.Position = end
	}
	for i, step := range appended {
		_, err := controller.svc.AppendStepWithStartStepUpdates(ctx, step)
		require.NoError(t, err)
		stored, err := repo.GetStep(ctx, step.ID)
		require.NoError(t, err)
		require.Equal(t, i+1, stored.Position)
	}
}
