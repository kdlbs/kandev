package backendapp

import (
	"context"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	taskmodels "github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	taskservice "github.com/kdlbs/kandev/apps/backend/internal/task/service"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

type externalArchivePlacementRaceRepo struct {
	repository.TaskRepository
	db               *sqlx.DB
	rootID           string
	childID          string
	workspaceID      string
	workflowID       string
	workflowStepID   string
	placementChanged bool
}

type externalArchiveChildrenReader interface {
	ListChildrenLimited(context.Context, string, int) ([]*taskmodels.Task, error)
	ListChildrenIncludingArchivedLimited(context.Context, string, int) ([]*taskmodels.Task, error)
	ListChildrenIncludingArchivedByCascadeLimited(context.Context, string, string, int) ([]*taskmodels.Task, error)
}

type externalArchiveCleanupRecorder struct {
	calls []string
}

func (r *externalArchiveCleanupRecorder) PrepareTaskResourceCleanup(
	_ context.Context,
	taskID string,
	_ taskmodels.TaskResourceCleanupTrigger,
	_ string,
	_ bool,
) error {
	r.calls = append(r.calls, "prepare:"+taskID)
	return nil
}

func (r *externalArchiveCleanupRecorder) StartPreparedTaskResourceCleanup(_ context.Context, operationID string) error {
	r.calls = append(r.calls, "start:"+operationID)
	return nil
}

func (r *externalArchiveCleanupRecorder) CancelPreparedTaskResourceCleanup(_ context.Context, operationID string) error {
	r.calls = append(r.calls, "cancel:"+operationID)
	return nil
}

func (r *externalArchiveCleanupRecorder) CleanupTaskResources(_ context.Context, taskID string, _ bool) {
	r.calls = append(r.calls, "cleanup:"+taskID)
}

func (r *externalArchivePlacementRaceRepo) ListChildrenLimited(
	ctx context.Context, parentID string, limit int,
) ([]*taskmodels.Task, error) {
	reader, ok := r.TaskRepository.(externalArchiveChildrenReader)
	if !ok {
		return nil, taskservice.ErrTaskDeletePreflightUnavailable
	}
	children, err := reader.ListChildrenLimited(ctx, parentID, limit)
	if err != nil {
		return nil, err
	}
	if parentID == r.rootID && !r.placementChanged {
		r.placementChanged = true
		_, err = r.db.ExecContext(ctx, `
			UPDATE tasks SET workspace_id = ?, workflow_id = ?, workflow_step_id = ? WHERE id = ?
		`, r.workspaceID, r.workflowID, r.workflowStepID, r.childID)
	}
	return children, err
}

func (r *externalArchivePlacementRaceRepo) ListChildrenIncludingArchivedLimited(
	ctx context.Context, parentID string, limit int,
) ([]*taskmodels.Task, error) {
	return r.TaskRepository.(externalArchiveChildrenReader).ListChildrenIncludingArchivedLimited(ctx, parentID, limit)
}

func (r *externalArchivePlacementRaceRepo) ListChildrenIncludingArchivedByCascadeLimited(
	ctx context.Context, parentID, cascadeID string, limit int,
) ([]*taskmodels.Task, error) {
	return r.TaskRepository.(externalArchiveChildrenReader).ListChildrenIncludingArchivedByCascadeLimited(
		ctx, parentID, cascadeID, limit,
	)
}

func TestExternalManagementArchiveReauthorizesDescendantsAfterCascadeResolution(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newExternalAgentFixture(t)
	root := createExternalManagementTask(t, f, f.workspace, f.workflow, "Archive root")
	child, err := f.harness.taskSvc.CreateTask(context.Background(), &taskservice.CreateTaskRequest{
		WorkspaceID: f.workspace, WorkflowID: f.workflow,
		WorkflowStepID: externalManagementStartStep(t, f, f.workflow).ID,
		ParentID:       root.ID, Title: "Archive child",
	})
	require.NoError(t, err)
	otherStep := &wfmodels.WorkflowStep{
		WorkflowID: f.otherWorkflow, Name: "Other start", Position: 0, IsStartStep: true,
	}
	require.NoError(t, f.harness.workflowSvc.CreateStep(context.Background(), otherStep))
	token, _ := f.tokenWithGrant(t, selectedTaskManagementGrant(f.workspace))

	raceRepo := &externalArchivePlacementRaceRepo{
		TaskRepository: f.harness.taskRepo,
		db:             f.harness.db,
		rootID:         root.ID,
		childID:        child.Task.ID,
		workspaceID:    f.other,
		workflowID:     f.otherWorkflow,
		workflowStepID: otherStep.ID,
	}
	handoff := taskservice.NewHandoffService(raceRepo, nil, nil, nil, nil, nil)
	cleanup := &externalArchiveCleanupRecorder{}
	handoff.SetTaskResourceCleaner(cleanup)
	f.handler.SetHandoffService(handoff)

	response := f.do(http.MethodPost,
		externalManagementTaskPath(f.workspace, root.ID)+"/archive?cascade=true", token, "")
	require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
	require.Empty(t, cleanup.calls, "cleanup must not start for a target outside token reach")
	for _, taskID := range []string{root.ID, child.Task.ID} {
		task, getErr := f.harness.taskSvc.GetTask(context.Background(), taskID)
		require.NoError(t, getErr)
		require.Nil(t, task.ArchivedAt, "task %s must remain active after descendant scope is lost", taskID)
	}
}
