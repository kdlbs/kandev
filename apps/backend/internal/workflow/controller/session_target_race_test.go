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

// interleaveOnce runs other after the controller validated a step mutation and
// before the mutation is written.
func interleaveOnce(svc *service.Service, other func()) {
	done := false
	svc.SetExecutorMutationChecker(func(context.Context, string) error {
		if !done {
			done = true
			other()
		}
		return nil
	})
}

func newSessionTargetRaceController(t *testing.T) (*Controller, *service.Service, *repository.Repository) {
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
	ctx := context.Background()
	require.NoError(t, repo.CreateStep(ctx, &models.WorkflowStep{
		ID: "source", WorkflowID: "wf", Name: "Source", Position: 0, AgentProfileID: "profile",
	}))
	require.NoError(t, repo.CreateStep(ctx, &models.WorkflowStep{
		ID: "other", WorkflowID: "wf", Name: "Other", Position: 1, PullFromStepID: "source",
		Events: models.StepEvents{OnTurnComplete: []models.OnTurnCompleteAction{{
			Type: models.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": "source"},
		}}},
	}))
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	require.NoError(t, err)
	svc := service.NewService(repo, log)
	t.Cleanup(func() { _ = svc.Close() })
	return NewController(svc), svc, repo
}

func sourceTarget() SessionTargetPatch {
	return SessionTargetPatch{Set: true, Target: &models.WorkflowSessionTarget{
		Kind: models.WorkflowSessionTargetStep, StepID: "source",
	}}
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestCreateStepRefusesSessionTargetDeletedAfterValidation(t *testing.T) {
	controller, svc, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	interleaveOnce(svc, func() { require.NoError(t, controller.DeleteStep(ctx, "source")) })

	_, err := controller.CreateStep(ctx, CreateStepRequest{
		WorkflowID: "wf", Name: "Dependent", Position: intPtr(2), SessionTarget: sourceTarget(),
	})
	require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)

	steps, err := repo.ListStepsByWorkflow(ctx, "wf")
	require.NoError(t, err)
	require.Len(t, steps, 1)
	require.Equal(t, "other", steps[0].ID)
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestUpdateStepRefusesSessionTargetDeletedAfterValidation(t *testing.T) {
	controller, svc, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	interleaveOnce(svc, func() { require.NoError(t, controller.DeleteStep(ctx, "source")) })

	pull := ""
	_, err := controller.UpdateStep(ctx, UpdateStepRequest{
		ID: "other", PullFromStepID: &pull, SessionTarget: sourceTarget(),
	})
	require.ErrorIs(t, err, models.ErrWorkflowStepNotFound)

	stored, err := repo.GetStep(ctx, "other")
	require.NoError(t, err)
	require.Nil(t, stored.SessionTarget)
}

// @covers AC-TASKS-WORKFLOW-PROFILE-SESSIONS-002.14
func TestDeleteStepRefusesSessionTargetCreatedAfterValidation(t *testing.T) {
	controller, svc, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	interleaveOnce(svc, func() {
		_, err := controller.CreateStep(ctx, CreateStepRequest{
			WorkflowID: "wf", Name: "Dependent", Position: intPtr(2), SessionTarget: sourceTarget(),
		})
		require.NoError(t, err)
	})

	require.ErrorContains(t, controller.DeleteStep(ctx, "source"), "is the session target of")

	_, err := repo.GetStep(ctx, "source")
	require.NoError(t, err)
	other, err := repo.GetStep(ctx, "other")
	require.NoError(t, err)
	require.Equal(t, "source", other.PullFromStepID, "a refused delete keeps references to the step")
	require.Len(t, other.Events.OnTurnComplete, 1)
}

func TestDeleteStepClearsReferences(t *testing.T) {
	controller, _, repo := newSessionTargetRaceController(t)
	ctx := context.Background()
	require.NoError(t, controller.DeleteStep(ctx, "source"))
	other, err := repo.GetStep(ctx, "other")
	require.NoError(t, err)
	require.Empty(t, other.PullFromStepID)
	require.Empty(t, other.Events.OnTurnComplete)
}
