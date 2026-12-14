package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	settingsmodels "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/models"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/events/bus"
	officemodels "github.com/kdlbs/kandev/apps/backend/internal/office/models"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/repository"
	taskrepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
	wfmodels "github.com/kdlbs/kandev/apps/backend/internal/workflow/models"
)

// assigneeContractProfileReader is a fixed lookup table standing in for the
// agent-settings store: production's AgentProfileReader is satisfied by any
// type with this one method, so the HTTP contract test does not need the
// real settings-store package to exercise the new validation.
type assigneeContractProfileReader struct {
	profiles map[string]*settingsmodels.AgentProfile
	// storeErrors lets a single ID simulate a transient lookup failure (e.g.
	// a DB error unrelated to the profile actually existing), distinct from
	// "not found" (sql.ErrNoRows), so R1-F2 can be exercised without a real
	// database.
	storeErrors map[string]error
}

func (r assigneeContractProfileReader) GetAgentProfile(_ context.Context, id string) (*settingsmodels.AgentProfile, error) {
	if err, ok := r.storeErrors[id]; ok {
		return nil, err
	}
	return r.profiles[id], nil
}

type assigneeContractStepGetter struct {
	steps map[string]*wfmodels.WorkflowStep
}

func (g assigneeContractStepGetter) GetStep(_ context.Context, id string) (*wfmodels.WorkflowStep, error) {
	step, ok := g.steps[id]
	if !ok {
		return nil, taskrepo.ErrTaskNotFound
	}
	return step, nil
}

func (g assigneeContractStepGetter) GetNextStepByPosition(context.Context, string, int) (*wfmodels.WorkflowStep, error) {
	return nil, nil
}

// assigneeContractFixture is the real-sqlite-backed harness this contract
// needs: the assignee_agent_profile_id column task.go exposes is a computed
// projection over workflow_step_participants (runnerProjection), not a
// stored column, so only a real repository's GetTask/ListTasksByWorkflowStep
// can prove the runner seat actually landed. A mock repository would just
// echo back whatever struct field was set, which is exactly the kind of
// false-positive this regression test must not produce.
type assigneeContractFixture struct {
	handlers    *TaskHandlers
	repo        *taskrepo.Repository
	db          *sqlx.DB
	workspaceID string
	workflowID  string
	stepID      string
}

func newAssigneeContractFixture(t *testing.T, profiles map[string]*settingsmodels.AgentProfile) assigneeContractFixture {
	t.Helper()
	return newAssigneeContractFixtureWithStoreErrors(t, profiles, nil)
}

func newAssigneeContractFixtureWithStoreErrors(
	t *testing.T,
	profiles map[string]*settingsmodels.AgentProfile,
	storeErrors map[string]error,
) assigneeContractFixture {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	repo, cleanup, err := repository.Provide(sqlxDB, sqlxDB, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })

	workspaceID := "ws-assignee-contract"
	workflowID := "wf-assignee-contract"
	stepID := "step-assignee-contract"

	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: workspaceID, Name: "Workspace"}))
	require.NoError(t, repo.CreateWorkflow(ctx, &models.Workflow{ID: workflowID, WorkspaceID: workspaceID, Name: "Workflow"}))
	_, err = repo.DB().Exec(`UPDATE workspaces SET office_workflow_id = ? WHERE id = ?`, workflowID, workspaceID)
	require.NoError(t, err)
	now := time.Now().UTC()
	_, err = repo.DB().Exec(`INSERT INTO workflow_steps
		(id, workflow_id, name, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		stepID, workflowID, stepID, 0, now, now)
	require.NoError(t, err)

	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: repo, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews:       repo,
		AgentProfiles: assigneeContractProfileReader{profiles: profiles, storeErrors: storeErrors},
	}, bus.NewMemoryEventBus(log), log, service.RepositoryDiscoveryConfig{})
	svc.SetWorkflowStepGetter(assigneeContractStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		stepID: {ID: stepID, WorkflowID: workflowID, Name: stepID, Position: 0},
	}})
	return assigneeContractFixture{
		handlers:    &TaskHandlers{service: svc, logger: log},
		repo:        repo,
		db:          sqlxDB,
		workspaceID: workspaceID,
		workflowID:  workflowID,
		stepID:      stepID,
	}
}

// pauseWorkspace records an active office workspace pause directly against
// the fixture's own database (the same shared writer/reader pool production
// wires both repositories onto — internal/backendapp/storage.go), the same
// pattern internal/office/repository/sqlite/workspace_group_runner_switch_test.go
// uses to combine the two repositories. Task creation and the runner-seat
// write are unconditional on pause state — PR #3947's workspace kill switch
// gates run/launch admission, not the create-task path — so this only needs
// an active pause row to exist; it does not exercise the halt sweep.
func (f assigneeContractFixture) pauseWorkspace(t *testing.T) {
	t.Helper()
	officeRepo, err := officesqlite.NewWithDB(f.db, f.db, nil)
	require.NoError(t, err)
	pause := &officemodels.WorkspacePause{
		WorkspaceID:   f.workspaceID,
		Reason:        "regression test pause",
		CreatedBy:     "test-user",
		CreatedByKind: "user",
	}
	activity := &officemodels.ActivityEntry{
		WorkspaceID: f.workspaceID,
		ActorType:   officemodels.ActivityActorUser,
		ActorID:     "test-user",
		Action:      officemodels.ActivityActionWorkspacePaused,
		TargetType:  officemodels.ActivityTargetWorkspace,
		TargetID:    f.workspaceID,
		Details:     "regression test pause",
	}
	require.NoError(t, officeRepo.CreateWorkspacePauseWithActivity(context.Background(), pause, activity))
}

func (f assigneeContractFixture) createTaskBody(title, assigneeAgentProfileID, externalID string) string {
	return f.createTaskBodyForWorkflow(title, assigneeAgentProfileID, externalID, f.workflowID, f.stepID)
}

func (f assigneeContractFixture) createTaskBodyForWorkflow(
	title, assigneeAgentProfileID, externalID, workflowID, stepID string,
) string {
	body := map[string]any{
		"workspace_id":     f.workspaceID,
		"workflow_id":      workflowID,
		"workflow_step_id": stepID,
		"title":            title,
	}
	if assigneeAgentProfileID != "" {
		body["assignee_agent_profile_id"] = assigneeAgentProfileID
	}
	if externalID != "" {
		body["external_id"] = externalID
	}
	data, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func TestCreateTaskRejectsOfficeAssigneeForKanbanWorkflow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	f := newAssigneeContractFixture(t, map[string]*settingsmodels.AgentProfile{
		"agent-office-1": {ID: "agent-office-1", WorkspaceID: "ws-assignee-contract"},
	})
	kanbanWorkflowID := "wf-kanban-assignee-contract"
	kanbanStepID := "step-kanban-assignee-contract"
	require.NoError(t, f.repo.CreateWorkflow(context.Background(), &models.Workflow{
		ID: kanbanWorkflowID, WorkspaceID: f.workspaceID, Name: "Kanban workflow",
	}))
	now := time.Now().UTC()
	_, err := f.repo.DB().Exec(`INSERT INTO workflow_steps
		(id, workflow_id, name, position, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		kanbanStepID, kanbanWorkflowID, kanbanStepID, 0, now, now)
	require.NoError(t, err)
	f.handlers.service.SetWorkflowStepGetter(assigneeContractStepGetter{steps: map[string]*wfmodels.WorkflowStep{
		f.stepID:     {ID: f.stepID, WorkflowID: f.workflowID, Name: f.stepID, Position: 0},
		kanbanStepID: {ID: kanbanStepID, WorkflowID: kanbanWorkflowID, Name: kanbanStepID, Position: 0},
	}})

	rec := doCreateTask(f.handlers, f.createTaskBodyForWorkflow(
		"Kanban task", "agent-office-1", "", kanbanWorkflowID, kanbanStepID,
	))
	assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())

	tasks, err := f.repo.ListTasks(context.Background(), kanbanWorkflowID)
	require.NoError(t, err)
	assert.Empty(t, tasks, "a rejected Office assignment must not leave a Kanban task")
}

// createTaskBodyNoStep omits workflow_step_id so CreateTask must resolve the
// step itself (the New Task dialog never sends one). The fixture wires no
// startStepResolver, which reproduces "resolution unavailable" the same way a
// misconfigured/stepless workflow would: resolveWorkflowStep falls through to
// an empty workflowStepID.
func (f assigneeContractFixture) createTaskBodyNoStep(title, assigneeAgentProfileID string) string {
	body := map[string]any{
		"workspace_id": f.workspaceID,
		"workflow_id":  f.workflowID,
		"title":        title,
	}
	if assigneeAgentProfileID != "" {
		body["assignee_agent_profile_id"] = assigneeAgentProfileID
	}
	data, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// TestBetaOfficeCreateContract pins ISSUE-7: the New Task dialog's assignee
// pick must reach the backend as a top-level, validated field rather than
// being silently dropped inside metadata. Before this fix,
// httpCreateTaskRequest had no assignee_agent_profile_id field at all, so
// every case below either 500s on an unknown field (n/a — JSON silently
// drops it) or, worse, would let an arbitrary/foreign-workspace string
// through untouched once the field existed but was unvalidated.
func TestBetaOfficeCreateContract(t *testing.T) {
	gin.SetMode(gin.TestMode)

	validProfile := &settingsmodels.AgentProfile{ID: "agent-office-1", Enabled: true, WorkspaceID: "ws-assignee-contract"}
	foreignProfile := &settingsmodels.AgentProfile{ID: "agent-foreign", Enabled: true, WorkspaceID: "ws-some-other-workspace"}
	disabledProfile := &settingsmodels.AgentProfile{ID: "agent-disabled", Enabled: false, WorkspaceID: "ws-assignee-contract"}
	globalProfile := &settingsmodels.AgentProfile{ID: "agent-global", Enabled: true, WorkspaceID: ""}
	profiles := map[string]*settingsmodels.AgentProfile{
		validProfile.ID:    validProfile,
		foreignProfile.ID:  foreignProfile,
		disabledProfile.ID: disabledProfile,
		globalProfile.ID:   globalProfile,
	}

	t.Run("valid office assignee seats the runner", func(t *testing.T) {
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Assigned", validProfile.ID, ""))
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var resp map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		taskID, _ := resp["id"].(string)
		require.NotEmpty(t, taskID)

		stored, err := f.repo.GetTask(context.Background(), taskID)
		require.NoError(t, err)
		assert.Equal(t, validProfile.ID, stored.AssigneeAgentProfileID,
			"the runner participant row must exist before any assignment wake can fire")
	})

	t.Run("nonexistent profile is rejected before any task row is written", func(t *testing.T) {
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Bad assignee", "does-not-exist", ""))
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())

		tasks, err := f.repo.ListTasksByWorkflowStep(context.Background(), f.stepID)
		require.NoError(t, err)
		assert.Empty(t, tasks)
	})

	t.Run("profile scoped to another workspace is rejected", func(t *testing.T) {
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Foreign assignee", foreignProfile.ID, ""))
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())

		tasks, err := f.repo.ListTasksByWorkflowStep(context.Background(), f.stepID)
		require.NoError(t, err)
		assert.Empty(t, tasks)
	})

	t.Run("disabled profile still seats the runner", func(t *testing.T) {
		// Regression for R1-F1: every Office agent row created before
		// a5416cadd was persisted with enabled=0, and the assignee picker
		// (ListAgentInstances) never filters on that column either — so
		// validation must not reject a profile the picker still offers.
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Disabled assignee", disabledProfile.ID, ""))
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var resp map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		taskID, _ := resp["id"].(string)
		require.NotEmpty(t, taskID)

		stored, err := f.repo.GetTask(context.Background(), taskID)
		require.NoError(t, err)
		assert.Equal(t, disabledProfile.ID, stored.AssigneeAgentProfileID)
	})

	t.Run("global (kanban-legacy) profile without a workspace is rejected", func(t *testing.T) {
		// Office eligibility per selectOfficeAgentProfiles/ListAgentInstances
		// is a non-empty workspace_id match, not "empty or matching" — a
		// global profile is not something the New Task dialog ever offers as
		// an assignee, so it must not validate as one either.
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Global assignee", globalProfile.ID, ""))
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
	})

	t.Run("duplicate external_id short-circuits before re-validating the assignee", func(t *testing.T) {
		f := newAssigneeContractFixture(t, profiles)
		first := doCreateTask(f.handlers, f.createTaskBody("First", validProfile.ID, "ext-assignee-1"))
		require.Equal(t, http.StatusOK, first.Code, "body: %s", first.Body.String())
		var firstResp map[string]interface{}
		require.NoError(t, json.Unmarshal(first.Body.Bytes(), &firstResp))

		// The retry names a profile that would fail validation on its own,
		// proving the Found-outcome path returns the existing task rather
		// than re-running create-time validation.
		retry := doCreateTask(f.handlers, f.createTaskBody("Retry", "does-not-exist", "ext-assignee-1"))
		require.Equal(t, http.StatusOK, retry.Code, "body: %s", retry.Body.String())
		var retryResp map[string]interface{}
		require.NoError(t, json.Unmarshal(retry.Body.Bytes(), &retryResp))
		assert.Equal(t, firstResp["id"], retryResp["id"])
		assert.Equal(t, true, retryResp["deduplicated"])

		tasks, err := f.repo.ListTasksByWorkflowStep(context.Background(), f.stepID)
		require.NoError(t, err)
		assert.Len(t, tasks, 1, "no duplicate task should exist")
	})

	t.Run("a transient store error is not reported as an invalid assignee", func(t *testing.T) {
		// Regression for R1-F2: only "not found" should read as an invalid
		// assignee (400). Any other lookup failure (e.g. a DB error) must
		// propagate unwrapped so it surfaces as a server error instead of
		// telling the user their assignee choice was invalid.
		f := newAssigneeContractFixtureWithStoreErrors(t, profiles, map[string]error{
			validProfile.ID: errors.New("database is locked"),
		})
		rec := doCreateTask(f.handlers, f.createTaskBody("Store error", validProfile.ID, ""))
		assert.Equal(t, http.StatusInternalServerError, rec.Code, "body: %s", rec.Body.String())

		tasks, err := f.repo.ListTasksByWorkflowStep(context.Background(), f.stepID)
		require.NoError(t, err)
		assert.Empty(t, tasks)
	})

	t.Run("creating with an assignee while the workspace is paused still seats the runner", func(t *testing.T) {
		// The card asked to cover "creation while the workspace is paused":
		// PR #3947's workspace kill switch gates run/launch admission, not
		// task creation, so an active pause must not change this contract's
		// outcome. This does not assert anything about pause/halt semantics
		// themselves (out of scope here) — only that this create path is
		// unaffected by them.
		f := newAssigneeContractFixture(t, profiles)
		f.pauseWorkspace(t)
		rec := doCreateTask(f.handlers, f.createTaskBody("Assigned while paused", validProfile.ID, ""))
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var resp map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		taskID, _ := resp["id"].(string)
		require.NotEmpty(t, taskID)

		stored, err := f.repo.GetTask(context.Background(), taskID)
		require.NoError(t, err)
		assert.Equal(t, validProfile.ID, stored.AssigneeAgentProfileID,
			"the runner seat must persist even while the workspace is paused")
	})

	t.Run("assignee is rejected, not silently unseated, when no workflow step resolves", func(t *testing.T) {
		// Review-round finding: upsertRunnerInTx only writes the runner seat
		// when both an assignee and a workflow step ID are present
		// (task.go:447). Before the fix, an unresolvable step (no
		// startStepResolver wired, or a workflow with no steps) left
		// workflowStepID empty and CreateTask still returned 200 — the
		// assignee was validated but the runner seat was silently never
		// written, reproducing ISSUE-7's "success with no runner" through a
		// second path than the one the dialog itself takes.
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBodyNoStep("Unresolvable step", validProfile.ID))
		assert.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())

		tasks, err := f.repo.ListTasks(context.Background(), f.workflowID)
		require.NoError(t, err)
		assert.Empty(t, tasks, "no task should exist when the runner seat could not be written")
	})

	t.Run("a padded assignee ID is normalized before both validation and the runner seat", func(t *testing.T) {
		// Review-round finding: ValidateAssigneeAgentProfile trims before
		// lookup, but task creation previously stored the untrimmed request
		// value — a profile ID with incidental whitespace could validate
		// successfully and then be written to the runner seat under a value
		// no exact-ID lookup would ever resolve. The HTTP handler now trims
		// once, before either use.
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("Padded assignee", "  "+validProfile.ID+"  ", ""))
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var resp map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		taskID, _ := resp["id"].(string)
		require.NotEmpty(t, taskID)

		stored, err := f.repo.GetTask(context.Background(), taskID)
		require.NoError(t, err)
		assert.Equal(t, validProfile.ID, stored.AssigneeAgentProfileID,
			"the stored assignee must match the exact ID an agent lookup would use, not the padded input")
	})

	t.Run("no assignee is unaffected", func(t *testing.T) {
		f := newAssigneeContractFixture(t, profiles)
		rec := doCreateTask(f.handlers, f.createTaskBody("No assignee", "", ""))
		require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

		var resp map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		taskID, _ := resp["id"].(string)
		stored, err := f.repo.GetTask(context.Background(), taskID)
		require.NoError(t, err)
		assert.Empty(t, stored.AssigneeAgentProfileID)
	})
}
