package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	orchmodels "github.com/kandev/kandev/internal/office/models"
	storageworkspaces "github.com/kandev/kandev/internal/system/storage/workspaces"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/service"
	"github.com/kandev/kandev/internal/worktree"
)

type unarchiveWorkspaceRepo struct {
	mockRepository
	archived         bool
	cascadeID        string
	taskRepositories []*models.TaskRepository
	readbackErrors   []error
	readbackCalls    int
	taskRepoUpdates  []*models.TaskRepository
}

func (r *unarchiveWorkspaceRepo) ListTaskRepositories(
	context.Context,
	string,
) ([]*models.TaskRepository, error) {
	return r.taskRepositories, nil
}

func (r *unarchiveWorkspaceRepo) UpdateTaskRepository(_ context.Context, taskRepo *models.TaskRepository) error {
	r.taskRepoUpdates = append(r.taskRepoUpdates, taskRepo)
	return nil
}

func (r *unarchiveWorkspaceRepo) GetTask(context.Context, string) (*models.Task, error) {
	task := &models.Task{ID: "task-1", WorkspaceID: "workspace-1", ArchivedByCascadeID: r.cascadeID}
	if r.archived {
		now := time.Now().UTC()
		task.ArchivedAt = &now
	}
	return task, nil
}

func (r *unarchiveWorkspaceRepo) UnarchiveTask(context.Context, string) (bool, error) {
	r.archived = false
	r.cascadeID = ""
	return true, nil
}

func (r *unarchiveWorkspaceRepo) UnarchiveTaskByCascade(_ context.Context, taskID, cascadeID string) (bool, error) {
	if taskID != "task-1" || !r.archived || r.cascadeID != cascadeID {
		return false, nil
	}
	r.archived = false
	r.cascadeID = ""
	return true, nil
}

func (r *unarchiveWorkspaceRepo) ArchiveTaskIfActive(_ context.Context, taskID, cascadeID string) (bool, error) {
	if taskID != "task-1" || r.archived {
		return false, nil
	}
	r.archived = true
	r.cascadeID = cascadeID
	return true, nil
}

func (r *unarchiveWorkspaceRepo) GetTasksByIDs(ctx context.Context, ids []string) ([]*models.Task, error) {
	r.readbackCalls++
	if len(r.readbackErrors) > 0 {
		err := r.readbackErrors[0]
		r.readbackErrors = r.readbackErrors[1:]
		if err != nil {
			return nil, err
		}
	}
	tasks := make([]*models.Task, 0, len(ids))
	for _, id := range ids {
		if id != "task-1" {
			continue
		}
		task, err := r.GetTask(ctx, id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	return tasks, nil
}

func (r *unarchiveWorkspaceRepo) ListStructuralChildrenLimited(
	context.Context,
	string,
	int,
) ([]*models.Task, error) {
	return []*models.Task{}, nil
}

func (r *unarchiveWorkspaceRepo) ListChildrenLimited(context.Context, string, int) ([]*models.Task, error) {
	return []*models.Task{}, nil
}

func (r *unarchiveWorkspaceRepo) ListChildrenIncludingArchivedLimited(
	context.Context,
	string,
	int,
) ([]*models.Task, error) {
	return []*models.Task{}, nil
}

func (r *unarchiveWorkspaceRepo) ListChildrenIncludingArchivedByCascadeLimited(
	context.Context,
	string,
	string,
	int,
) ([]*models.Task, error) {
	return []*models.Task{}, nil
}

type recordingWorkspaceRestorer struct {
	calls  []string
	result storageworkspaces.WorkspaceRecovery
}

type blockingWorkspaceRestorer struct {
	contextErr chan error
}

type branchFirstWorktreeCleanup struct {
	called       chan struct{}
	worktrees    []*worktree.Worktree
	historyErr   error
	branchStatus string
	getAllCalls  int
	historyCalls int
	statusCalls  int
}

func (c *branchFirstWorktreeCleanup) OnTaskDeleted(context.Context, string) error { return nil }
func (c *branchFirstWorktreeCleanup) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	c.getAllCalls++
	select {
	case <-c.called:
	default:
		close(c.called)
	}
	return nil, nil
}
func (c *branchFirstWorktreeCleanup) ListBranchHistoryByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	c.historyCalls++
	select {
	case <-c.called:
	default:
		close(c.called)
	}
	return c.worktrees, c.historyErr
}
func (c *branchFirstWorktreeCleanup) BranchRecoveryStatus(context.Context, string, string) string {
	c.statusCalls++
	if c.branchStatus != "" {
		return c.branchStatus
	}
	return worktree.BranchStatusMissing
}

type orderingWorkspaceRestorer struct {
	branchCalled <-chan struct{}
	wrongOrder   bool
}

func (r *orderingWorkspaceRestorer) RestoreTask(_ context.Context, taskID string) storageworkspaces.WorkspaceRecovery {
	select {
	case <-r.branchCalled:
	default:
		r.wrongOrder = true
	}
	return storageworkspaces.WorkspaceRecovery{TaskID: taskID, Status: "restored"}
}

func (r *blockingWorkspaceRestorer) RestoreTask(ctx context.Context, taskID string) storageworkspaces.WorkspaceRecovery {
	<-ctx.Done()
	r.contextErr <- ctx.Err()
	return storageworkspaces.WorkspaceRecovery{TaskID: taskID, Status: "failed", Message: ctx.Err().Error()}
}

func (r *recordingWorkspaceRestorer) RestoreTask(_ context.Context, taskID string) storageworkspaces.WorkspaceRecovery {
	r.calls = append(r.calls, taskID)
	result := r.result
	result.TaskID = taskID
	return result
}

func TestHTTPUnarchiveReportsWorkspaceRestoreFailureWithoutBlocking(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{archived: true}
	taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
	handler := &TaskHandlers{
		service: taskSvc, handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger: newTestLogger(t),
	}
	restorer := &recordingWorkspaceRestorer{result: storageworkspaces.WorkspaceRecovery{
		Status: "failed", Message: "restore path conflict",
	}}
	handler.SetWorkspaceQuarantineRestorer(restorer)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	if recorder.Code != 200 || repo.archived {
		t.Fatalf("unarchive response code=%d archived=%v body=%s", recorder.Code, repo.archived, recorder.Body.String())
	}
	if len(restorer.calls) != 1 || restorer.calls[0] != "task-1" {
		t.Fatalf("restore calls = %v", restorer.calls)
	}
	var response struct {
		WorkspaceRecovery []storageworkspaces.WorkspaceRecovery `json:"workspace_recovery"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.WorkspaceRecovery) != 1 || response.WorkspaceRecovery[0].Status != "failed" {
		t.Fatalf("workspace recovery response = %#v", response.WorkspaceRecovery)
	}
}

func TestHTTPUnarchiveBoundsDetachedWorkspaceRecovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{archived: true}
	taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
	handler := &TaskHandlers{
		service: taskSvc, handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger: newTestLogger(t), unarchiveRecoveryTimeout: 20 * time.Millisecond,
	}
	restorer := &blockingWorkspaceRestorer{contextErr: make(chan error, 1)}
	handler.SetWorkspaceQuarantineRestorer(restorer)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	done := make(chan struct{})
	go func() {
		handler.httpUnarchiveTask(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("unarchive remained blocked after detached recovery timeout")
	}
	if recorder.Code != 200 || repo.archived {
		t.Fatalf("unarchive response code=%d archived=%v body=%s", recorder.Code, repo.archived, recorder.Body.String())
	}
	select {
	case err := <-restorer.contextErr:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("blocking restorer context error = %v", err)
		}
	default:
		t.Fatal("blocking restorer did not observe bounded context cancellation")
	}
}

func TestHTTPUnarchiveRecoversBranchesBeforeWorkspaceIO(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{
		archived: true,
		taskRepositories: []*models.TaskRepository{{
			TaskID: "task-1", RepositoryID: "repo-1",
		}},
	}
	taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
	branchCleanup := &branchFirstWorktreeCleanup{called: make(chan struct{})}
	taskSvc.SetWorktreeCleanup(branchCleanup)
	restorer := &orderingWorkspaceRestorer{branchCalled: branchCleanup.called}
	handler := &TaskHandlers{
		service: taskSvc, handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger: newTestLogger(t),
	}
	handler.SetWorkspaceQuarantineRestorer(restorer)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	if restorer.wrongOrder {
		t.Fatal("workspace recovery ran before branch recovery")
	}
}

type partialUnarchiveWorkspaceRepo struct {
	*unarchiveWorkspaceRepo
	root  *models.Task
	child *models.Task
}

func (r *partialUnarchiveWorkspaceRepo) GetTask(_ context.Context, id string) (*models.Task, error) {
	switch id {
	case r.root.ID:
		return r.root, nil
	case r.child.ID:
		return r.child, nil
	default:
		return nil, nil
	}
}

func (r *partialUnarchiveWorkspaceRepo) GetTasksByIDs(
	_ context.Context,
	ids []string,
) ([]*models.Task, error) {
	tasks := make([]*models.Task, 0, len(ids))
	for _, id := range ids {
		if task, _ := r.GetTask(context.Background(), id); task != nil {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}

func (r *partialUnarchiveWorkspaceRepo) ListChildrenIncludingArchivedByCascadeLimited(
	_ context.Context,
	parentID, cascadeID string,
	_ int,
) ([]*models.Task, error) {
	if parentID == r.root.ID && r.child.ArchivedByCascadeID == cascadeID {
		return []*models.Task{r.child}, nil
	}
	return nil, nil
}

func (r *partialUnarchiveWorkspaceRepo) UnarchiveTaskByCascade(
	_ context.Context,
	taskID, cascadeID string,
) (bool, error) {
	if taskID != r.child.ID || r.child.ArchivedByCascadeID != cascadeID {
		return false, nil
	}
	r.child.ArchivedAt = nil
	r.child.ArchivedByCascadeID = ""
	return true, nil
}

func TestHTTPUnarchiveRecoversActiveDescendantsWhenRootStaysArchived(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Now().UTC()
	baseRepo := &unarchiveWorkspaceRepo{
		archived:  true,
		cascadeID: "cascade-1",
		taskRepositories: []*models.TaskRepository{{
			TaskID: "child-1", RepositoryID: "repo-child",
		}},
	}
	repo := &partialUnarchiveWorkspaceRepo{
		unarchiveWorkspaceRepo: baseRepo,
		root: &models.Task{
			ID: "task-1", WorkspaceID: "workspace-1", ArchivedAt: &now, ArchivedByCascadeID: "cascade-1",
		},
		child: &models.Task{
			ID: "child-1", ParentID: "task-1", WorkspaceID: "workspace-1",
			ArchivedAt: &now, ArchivedByCascadeID: "cascade-1",
		},
	}
	taskSvc := service.NewService(
		service.Repos{Tasks: repo, TaskRepos: baseRepo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{},
	)
	branchCleanup := &branchFirstWorktreeCleanup{
		called: make(chan struct{}),
		worktrees: []*worktree.Worktree{{
			TaskID: "child-1", RepositoryID: "repo-child", Branch: "feature/child",
		}},
	}
	taskSvc.SetWorktreeCleanup(branchCleanup)
	restorer := &recordingWorkspaceRestorer{result: storageworkspaces.WorkspaceRecovery{Status: "restored"}}
	handler := &TaskHandlers{
		service:    taskSvc,
		handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger:     newTestLogger(t),
	}
	handler.SetWorkspaceQuarantineRestorer(restorer)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	var response struct {
		ErrorCode         string                                `json:"error_code"`
		UnarchivedIDs     []string                              `json:"unarchived_ids"`
		Recovery          []service.BranchRecovery              `json:"recovery"`
		WorkspaceRecovery []storageworkspaces.WorkspaceRecovery `json:"workspace_recovery"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if recorder.Code != http.StatusServiceUnavailable || response.ErrorCode != "unarchive_not_restored" {
		t.Fatalf("response code=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if len(response.UnarchivedIDs) != 1 || response.UnarchivedIDs[0] != "child-1" {
		t.Fatalf("unarchived ids = %v, want the active child", response.UnarchivedIDs)
	}
	if len(response.Recovery) != 1 || response.Recovery[0].TaskID != "child-1" {
		t.Fatalf("branch recovery = %+v, want the active child recovery", response.Recovery)
	}
	if len(response.WorkspaceRecovery) != 1 || response.WorkspaceRecovery[0].TaskID != "child-1" {
		t.Fatalf("workspace recovery = %+v, want the active child recovery", response.WorkspaceRecovery)
	}
}

type blockingUnarchiveCleanup struct{}

func (blockingUnarchiveCleanup) CleanupTaskResources(context.Context, string, bool) {}

func (blockingUnarchiveCleanup) CancelArchiveTaskResourceCleanup(ctx context.Context, _ string) error {
	<-ctx.Done()
	return service.ErrCleanupCancellationRace
}

type unarchiveWorkspaceGroupLookupError struct {
	service.WorkspaceGroupRepo
}

func (unarchiveWorkspaceGroupLookupError) GetWorkspaceGroupForTask(
	context.Context,
	string,
) (*orchmodels.WorkspaceGroup, error) {
	return nil, errors.New("workspace group lookup failed")
}

type unarchiveWorkspaceGroupRestoreError struct {
	service.WorkspaceGroupRepo
}

func (unarchiveWorkspaceGroupRestoreError) GetWorkspaceGroupForTask(
	context.Context,
	string,
) (*orchmodels.WorkspaceGroup, error) {
	return &orchmodels.WorkspaceGroup{ID: "group-1"}, nil
}

func (unarchiveWorkspaceGroupRestoreError) RestoreWorkspaceGroupMemberByCascade(
	context.Context,
	string,
	string,
) error {
	return errors.New("membership restore failed")
}

func (unarchiveWorkspaceGroupRestoreError) GetWorkspaceGroup(
	_ context.Context,
	id string,
) (*orchmodels.WorkspaceGroup, error) {
	return &orchmodels.WorkspaceGroup{ID: id, CleanupStatus: orchmodels.WorkspaceCleanupStatusActive}, nil
}

func TestHTTPUnarchiveCleanupStillRunning(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{archived: true}
	taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
	handoff := service.NewHandoffService(repo, nil, nil, nil, nil, nil)
	handoff.SetTaskResourceCleaner(blockingUnarchiveCleanup{})
	handler := &TaskHandlers{service: taskSvc, handoffSvc: handoff, logger: newTestLogger(t)}
	requestCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil).WithContext(requestCtx)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	if recorder.Code != http.StatusConflict || !repo.archived {
		t.Fatalf("unarchive response code=%d archived=%v body=%s", recorder.Code, repo.archived, recorder.Body.String())
	}
	var response struct {
		ErrorCode string `json:"error_code"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ErrorCode != "archive_cleanup_in_progress" {
		t.Fatalf("error code = %q, want archive_cleanup_in_progress", response.ErrorCode)
	}
}

func TestHTTPUnarchiveAlreadyActive(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{
		taskRepositories: []*models.TaskRepository{{TaskID: "task-1", RepositoryID: "repo-1"}},
	}
	taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
	branchCleanup := &branchFirstWorktreeCleanup{
		called:       make(chan struct{}),
		branchStatus: worktree.BranchStatusLocal,
		worktrees: []*worktree.Worktree{{
			TaskID: "task-1", RepositoryID: "repo-1", Branch: "feature/one",
		}},
	}
	taskSvc.SetWorktreeCleanup(branchCleanup)
	handler := &TaskHandlers{
		service: taskSvc, handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger: newTestLogger(t),
	}
	restorer := &recordingWorkspaceRestorer{result: storageworkspaces.WorkspaceRecovery{Status: "restored"}}
	handler.SetWorkspaceQuarantineRestorer(restorer)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	var response struct {
		Success       bool     `json:"success"`
		AlreadyActive bool     `json:"already_active"`
		UnarchivedIDs []string `json:"unarchived_ids"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if recorder.Code != http.StatusOK || !response.Success || !response.AlreadyActive || len(response.UnarchivedIDs) != 0 {
		t.Fatalf("already-active response code=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if repo.readbackCalls != 1 {
		t.Fatalf("task readback calls = %d, want one", repo.readbackCalls)
	}
	if branchCleanup.getAllCalls != 0 || branchCleanup.historyCalls != 0 || branchCleanup.statusCalls != 0 {
		t.Fatalf("branch recovery ran for an active task: inventory=%d history=%d status=%d",
			branchCleanup.getAllCalls, branchCleanup.historyCalls, branchCleanup.statusCalls)
	}
	if len(repo.taskRepoUpdates) != 0 || len(restorer.calls) != 0 {
		t.Fatalf("recovery changed an active task: checkout updates=%+v workspace calls=%v",
			repo.taskRepoUpdates, restorer.calls)
	}
}

func TestHTTPUnarchiveMarksUnreadableBranchRecoveryIncomplete(t *testing.T) {
	gin.SetMode(gin.TestMode)
	repo := &unarchiveWorkspaceRepo{
		archived: true,
		taskRepositories: []*models.TaskRepository{{
			TaskID: "task-1", RepositoryID: "repo-1",
		}},
	}
	taskSvc := service.NewService(
		service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{},
	)
	branchCleanup := &branchFirstWorktreeCleanup{
		called:     make(chan struct{}),
		historyErr: errors.New("branch history unavailable"),
	}
	taskSvc.SetWorktreeCleanup(branchCleanup)
	handler := &TaskHandlers{
		service:    taskSvc,
		handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
		logger:     newTestLogger(t),
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
	ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

	handler.httpUnarchiveTask(ctx)

	var response struct {
		Success            bool                     `json:"success"`
		AlreadyActive      bool                     `json:"already_active"`
		FollowUpIncomplete bool                     `json:"follow_up_incomplete"`
		Recovery           []service.BranchRecovery `json:"recovery"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if recorder.Code != http.StatusOK || !response.Success || response.AlreadyActive || !response.FollowUpIncomplete {
		t.Fatalf("response code=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if response.Recovery == nil || len(response.Recovery) != 0 {
		t.Fatalf("branch recovery = %+v, want an empty result after the failed history read", response.Recovery)
	}
}

func TestHTTPUnarchiveRetriesReadbackBeforeRecovery(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Run("first read fails then succeeds in the same request", func(t *testing.T) {
		repo := &unarchiveWorkspaceRepo{
			archived:       true,
			readbackErrors: []error{errors.New("temporary task read failure")},
			taskRepositories: []*models.TaskRepository{{
				TaskID: "task-1", RepositoryID: "repo-1",
			}},
		}
		taskSvc := service.NewService(
			service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{},
		)
		branchCleanup := &branchFirstWorktreeCleanup{
			called:       make(chan struct{}),
			branchStatus: worktree.BranchStatusLocal,
			worktrees: []*worktree.Worktree{{
				TaskID: "task-1", RepositoryID: "repo-1", Branch: "feature/one",
			}},
		}
		taskSvc.SetWorktreeCleanup(branchCleanup)
		restorer := &recordingWorkspaceRestorer{result: storageworkspaces.WorkspaceRecovery{Status: "restored"}}
		handler := &TaskHandlers{
			service:    taskSvc,
			handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
			logger:     newTestLogger(t),
		}
		handler.SetWorkspaceQuarantineRestorer(restorer)
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
		ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

		handler.httpUnarchiveTask(ctx)

		var response struct {
			Success           bool                                  `json:"success"`
			AlreadyActive     bool                                  `json:"already_active"`
			Recovery          []service.BranchRecovery              `json:"recovery"`
			WorkspaceRecovery []storageworkspaces.WorkspaceRecovery `json:"workspace_recovery"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if recorder.Code != http.StatusOK || !response.Success || response.AlreadyActive {
			t.Fatalf("response code=%d body=%s", recorder.Code, recorder.Body.String())
		}
		if repo.readbackCalls != 2 {
			t.Fatalf("task readback calls = %d, want first failed read plus one retry", repo.readbackCalls)
		}
		if len(response.Recovery) != 1 || response.Recovery[0].Branch != "feature/one" {
			t.Fatalf("branch recovery = %+v, want feature/one", response.Recovery)
		}
		if len(response.WorkspaceRecovery) != 1 || response.WorkspaceRecovery[0].TaskID != "task-1" {
			t.Fatalf("workspace recovery = %+v, want root recovery", response.WorkspaceRecovery)
		}
	})

	t.Run("all reads fail without recovery", func(t *testing.T) {
		readErr := errors.New("task read unavailable")
		repo := &unarchiveWorkspaceRepo{
			archived:       true,
			readbackErrors: []error{readErr, readErr, readErr},
			taskRepositories: []*models.TaskRepository{{
				TaskID: "task-1", RepositoryID: "repo-1",
			}},
		}
		taskSvc := service.NewService(
			service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{},
		)
		branchCleanup := &branchFirstWorktreeCleanup{
			called:       make(chan struct{}),
			branchStatus: worktree.BranchStatusLocal,
			worktrees: []*worktree.Worktree{{
				TaskID: "task-1", RepositoryID: "repo-1", Branch: "feature/one",
			}},
		}
		taskSvc.SetWorktreeCleanup(branchCleanup)
		restorer := &recordingWorkspaceRestorer{result: storageworkspaces.WorkspaceRecovery{Status: "restored"}}
		handler := &TaskHandlers{
			service:    taskSvc,
			handoffSvc: service.NewHandoffService(repo, nil, nil, nil, nil, nil),
			logger:     newTestLogger(t),
		}
		handler.SetWorkspaceQuarantineRestorer(restorer)
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
		ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

		handler.httpUnarchiveTask(ctx)

		var response struct {
			ErrorCode string `json:"error_code"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if recorder.Code != http.StatusServiceUnavailable || response.ErrorCode != "unarchive_not_restored" {
			t.Fatalf("response code=%d error_code=%q body=%s", recorder.Code, response.ErrorCode, recorder.Body.String())
		}
		if repo.archived {
			t.Fatal("task remained archived after unarchive")
		}
		if repo.readbackCalls != unarchiveReadbackMaxAttempts {
			t.Fatalf("task readback calls = %d, want %d", repo.readbackCalls, unarchiveReadbackMaxAttempts)
		}
		if branchCleanup.getAllCalls != 0 || branchCleanup.historyCalls != 0 || branchCleanup.statusCalls != 0 {
			t.Fatalf("branch recovery ran after failed reads: inventory=%d history=%d status=%d",
				branchCleanup.getAllCalls, branchCleanup.historyCalls, branchCleanup.statusCalls)
		}
		if len(repo.taskRepoUpdates) != 0 || len(restorer.calls) != 0 {
			t.Fatalf("recovery ran after failed reads: checkout updates=%+v workspace calls=%v",
				repo.taskRepoUpdates, restorer.calls)
		}
	})
}

func TestHTTPUnarchiveReportsActualState(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Run("active after follow-up failure", func(t *testing.T) {
		repo := &unarchiveWorkspaceRepo{archived: true}
		taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
		handoff := service.NewHandoffService(repo, nil, nil, nil, unarchiveWorkspaceGroupLookupError{}, nil)
		handler := &TaskHandlers{service: taskSvc, handoffSvc: handoff, logger: newTestLogger(t)}
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
		ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

		handler.httpUnarchiveTask(ctx)

		var response struct {
			Success            bool     `json:"success"`
			FollowUpIncomplete bool     `json:"follow_up_incomplete"`
			UnarchivedIDs      []string `json:"unarchived_ids"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if recorder.Code != http.StatusOK || !response.Success || !response.FollowUpIncomplete ||
			len(response.UnarchivedIDs) != 1 || response.UnarchivedIDs[0] != "task-1" {
			t.Fatalf("active follow-up response code=%d body=%s", recorder.Code, recorder.Body.String())
		}
	})
	t.Run("archived after failed membership restore", func(t *testing.T) {
		repo := &unarchiveWorkspaceRepo{archived: true, cascadeID: "cascade-1"}
		taskSvc := service.NewService(service.Repos{Tasks: repo, TaskRepos: repo}, nil, newTestLogger(t), service.RepositoryDiscoveryConfig{})
		handoff := service.NewHandoffService(repo, nil, nil, nil, unarchiveWorkspaceGroupRestoreError{}, nil)
		handler := &TaskHandlers{service: taskSvc, handoffSvc: handoff, logger: newTestLogger(t)}
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequest("POST", "/api/v1/tasks/task-1/unarchive", nil)
		ctx.Params = gin.Params{{Key: "id", Value: "task-1"}}

		handler.httpUnarchiveTask(ctx)

		var response struct {
			ErrorCode     string   `json:"error_code"`
			UnarchivedIDs []string `json:"unarchived_ids"`
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if recorder.Code != http.StatusServiceUnavailable || response.ErrorCode != "unarchive_not_restored" ||
			len(response.UnarchivedIDs) != 0 || !repo.archived {
			t.Fatalf("archived follow-up response code=%d archived=%v body=%s", recorder.Code, repo.archived, recorder.Body.String())
		}
	})
}
