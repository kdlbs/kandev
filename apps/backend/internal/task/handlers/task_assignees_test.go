package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/auth/authn"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/orgunit"
	"github.com/kandev/kandev/internal/task/models"
	taskrepository "github.com/kandev/kandev/internal/task/repository"
	sqlitetaskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
)

type taskAssigneeAccount struct {
	id, name, org, status, role string
}

type taskAssigneeDirectory struct {
	accounts       []taskAssigneeAccount
	listErr        error
	lookupErr      error
	listCalls      int
	lookupStatuses [][]string
	lookupCalls    []string
}

func (d *taskAssigneeDirectory) ListDirectory(_ context.Context, orgID string) ([]service.DirectoryUser, error) {
	d.listCalls++
	if d.listErr != nil {
		return nil, d.listErr
	}
	out := make([]service.DirectoryUser, 0, len(d.accounts))
	for _, account := range d.accounts {
		if account.status == "disabled" || (orgID != "" && account.org != orgID) {
			continue
		}
		out = append(out, service.DirectoryUser{ID: account.id, DisplayName: account.name})
	}
	return out, nil
}

func (d *taskAssigneeDirectory) LookupStatus(_ context.Context, userID string) (string, string, bool, error) {
	d.lookupCalls = append(d.lookupCalls, userID)
	if d.lookupErr != nil {
		return "", "", false, d.lookupErr
	}
	for _, account := range d.accounts {
		if account.id != userID {
			continue
		}
		role := account.role
		if role == "" {
			role = "member"
		}
		return account.status, role, true, nil
	}
	return "", "", false, nil
}

func (d *taskAssigneeDirectory) LookupAccount(
	_ context.Context, userID string,
) (service.UserAccountStatus, bool, error) {
	if d.lookupErr != nil {
		return service.UserAccountStatus{}, false, d.lookupErr
	}
	for _, account := range d.accounts {
		if account.id != userID {
			continue
		}
		role := account.role
		if role == "" {
			role = "member"
		}
		return service.UserAccountStatus{Status: account.status, Role: role, OrgID: account.org}, true, nil
	}
	return service.UserAccountStatus{}, false, nil
}

func (d *taskAssigneeDirectory) LookupStatuses(
	_ context.Context, userIDs []string,
) (map[string]service.UserAccountStatus, error) {
	d.lookupStatuses = append(d.lookupStatuses, append([]string(nil), userIDs...))
	if d.lookupErr != nil {
		return nil, d.lookupErr
	}
	wanted := make(map[string]struct{}, len(userIDs))
	for _, userID := range userIDs {
		wanted[userID] = struct{}{}
	}
	out := make(map[string]service.UserAccountStatus, len(wanted))
	for _, account := range d.accounts {
		if _, ok := wanted[account.id]; !ok {
			continue
		}
		role := account.role
		if role == "" {
			role = "member"
		}
		out[account.id] = service.UserAccountStatus{
			Status: account.status,
			Role:   role,
			OrgID:  account.org,
		}
	}
	return out, nil
}

func (d *taskAssigneeDirectory) orgFor(_ context.Context, userID string) (string, error) {
	for _, account := range d.accounts {
		if account.id == userID {
			return account.org, nil
		}
	}
	return "", nil
}

type countingWorkspaceRepo struct {
	taskrepository.WorkspaceRepository
	getWorkspaceCalls int
	listMembersCalls  int
}

func (r *countingWorkspaceRepo) GetWorkspace(ctx context.Context, id string) (*models.Workspace, error) {
	r.getWorkspaceCalls++
	return r.WorkspaceRepository.GetWorkspace(ctx, id)
}

func (r *countingWorkspaceRepo) ListWorkspaceMembers(ctx context.Context, workspaceID string) ([]*models.WorkspaceMember, error) {
	r.listMembersCalls++
	return r.WorkspaceRepository.ListWorkspaceMembers(ctx, workspaceID)
}

type failingTaskAssigneeUnitReach struct {
	service.UnitReachResolver
	err error
}

func (f failingTaskAssigneeUnitReach) UnitReaders(context.Context, string) ([]string, error) {
	return nil, f.err
}

type taskAssigneeFixture struct {
	router     *gin.Engine
	service    *service.Service
	repo       *sqlitetaskrepo.Repository
	workspaces *countingWorkspaceRepo
	directory  *taskAssigneeDirectory
	units      *orgunit.Service
}

func newTaskAssigneeFixture(t *testing.T) *taskAssigneeFixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "task-assignees.db"))
	require.NoError(t, err)
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })
	repo, cleanup, err := taskrepository.Provide(sqlxDB, sqlxDB, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	sqliteRepo := sqlitetaskrepo.NewWithInitializedDB(sqlxDB, sqlxDB, nil)

	unitStore, err := orgunit.NewStore(db.NewPool(sqlxDB, sqlxDB))
	require.NoError(t, err)
	units := orgunit.NewService(unitStore, nil)
	units.SetWorkspaceCounter(sqliteRepo)

	directory := &taskAssigneeDirectory{accounts: []taskAssigneeAccount{
		{id: "ana", name: "Ana Ferreira", org: "org-a", status: "active", role: "admin"},
		{id: "eve", name: "Eve Unrelated", org: "org-a", status: "active"},
		{id: "bruno", name: "Bruno Costa", org: "org-a", status: "active"},
		{id: "carla", name: "Carla Nunes", org: "org-a", status: "active"},
		{id: "dana", name: "Dana Disabled", org: "org-a", status: "disabled"},
		{id: "frank", name: "Frank Foreign", org: "org-b", status: "active"},
	}}
	workspaces := &countingWorkspaceRepo{WorkspaceRepository: repo}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{
		Workspaces: workspaces, Tasks: repo, TaskRepos: repo,
		Workflows: repo, Messages: repo, Turns: repo,
		Sessions: repo, GitSnapshots: repo, RepoEntities: repo,
		Executors: repo, Environments: repo, TaskEnvironments: repo,
		Reviews: repo, ResourceCleanups: repo, Usage: repo, BackgroundWork: repo,
	}, bus.NewMemoryEventBus(log), log, service.RepositoryDiscoveryConfig{})
	svc.SetUserDirectory(directory)
	svc.SetUserOrgResolver(directory.orgFor)
	svc.SetUnitReach(units)

	router := gin.New()
	RegisterMemberRoutes(router, svc, log)
	return &taskAssigneeFixture{
		router: router, service: svc, repo: sqliteRepo, workspaces: workspaces,
		directory: directory, units: units,
	}
}

func (f *taskAssigneeFixture) seed(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	root, err := f.units.EnsureRoot(ctx, "org-a", "Org A")
	require.NoError(t, err)
	dept, err := f.units.Create(ctx, root.ID, "Platform")
	require.NoError(t, err)
	team, err := f.units.Create(ctx, dept.ID, "Runtime")
	require.NoError(t, err)
	require.NoError(t, f.units.SetMember(ctx, dept.ID, "carla", "collaborator", "ana"))
	require.NoError(t, f.repo.CreateWorkspace(ctx, &models.Workspace{
		ID: "ws-1", Name: "Team", OwnerID: "ana", OrgID: "org-a", UnitID: team.ID,
	}))
	for _, member := range []*models.WorkspaceMember{
		{WorkspaceID: "ws-1", UserID: "bruno", Role: "collaborator"},
		{WorkspaceID: "ws-1", UserID: "dana", Role: "collaborator"},
		{WorkspaceID: "ws-1", UserID: "frank", Role: "collaborator"},
	} {
		require.NoError(t, f.repo.UpsertWorkspaceMember(ctx, member))
	}
	require.NoError(t, f.repo.CreateTask(ctx, &models.Task{
		ID: "task-1", WorkspaceID: "ws-1", Title: "Owned task", State: "TODO", Priority: "medium",
	}))
}

func (f *taskAssigneeFixture) list(t *testing.T, identity *authn.Identity, workspaceID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/task-assignees", nil)
	if identity != nil {
		req = req.WithContext(authn.WithIdentity(req.Context(), *identity))
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

type taskAssigneeResponse struct {
	Users []struct {
		ID          string `json:"id"`
		DisplayName string `json:"display_name"`
	} `json:"users"`
	Total int `json:"total"`
}

func anaIdentity() *authn.Identity {
	return &authn.Identity{UserID: "ana", Role: authn.RoleMember, OrgID: "org-a"}
}

func TestTaskAssignees(t *testing.T) {
	t.Run("reach", func(t *testing.T) {
		f := newTaskAssigneeFixture(t)
		f.seed(t)

		rec := f.list(t, anaIdentity(), "ws-1")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body taskAssigneeResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		ids := make([]string, 0, len(body.Users))
		names := map[string]string{}
		for _, user := range body.Users {
			ids = append(ids, user.ID)
			names[user.ID] = user.DisplayName
		}
		assert.Equal(t, []string{"ana", "bruno", "carla"}, ids)
		assert.Equal(t, len(body.Users), body.Total)
		assert.Equal(t, "Ana Ferreira", names["ana"])
		assert.Equal(t, "Bruno Costa", names["bruno"])
		assert.Equal(t, "Carla Nunes", names["carla"])
		t.Logf("reach response: 200 users=%v total=%d", ids, body.Total)
		assert.Equal(t, 1, f.directory.listCalls)
		assert.Equal(t, 1, f.workspaces.getWorkspaceCalls)
		assert.Equal(t, 1, f.workspaces.listMembersCalls)
		require.Len(t, f.directory.lookupStatuses, 1)
		assert.ElementsMatch(t, []string{"dana", "frank"}, f.directory.lookupStatuses[0])
		assert.Empty(t, f.directory.lookupCalls, "directory entries must not trigger per-user lookups")

		ctx := authn.WithIdentity(context.Background(), *anaIdentity())
		for _, eligible := range []string{"bruno", "carla", "ana"} {
			assignee := eligible
			updated, err := f.service.UpdateTask(ctx, "task-1", &service.UpdateTaskRequest{AssigneeUserID: &assignee})
			require.NoError(t, err, "eligible assignee %s must be accepted", eligible)
			assert.Equal(t, eligible, updated.AssigneeUserID)
		}
		for name, tc := range map[string]struct {
			userID string
			want   error
		}{
			"unrelated": {userID: "eve", want: service.ErrAssigneeCannotReachWorkspace},
			"disabled":  {userID: "dana", want: service.ErrMemberUserDisabled},
			"foreign":   {userID: "frank", want: service.ErrAssigneeCannotReachWorkspace},
		} {
			assignee := tc.userID
			_, err := f.service.UpdateTask(ctx, "task-1", &service.UpdateTaskRequest{AssigneeUserID: &assignee})
			assert.ErrorIs(t, err, tc.want, name)
		}
		persisted, err := f.repo.GetTask(context.Background(), "task-1")
		require.NoError(t, err)
		assert.Equal(t, "ana", persisted.AssigneeUserID)
	})

	t.Run("denied", func(t *testing.T) {
		f := newTaskAssigneeFixture(t)
		f.seed(t)

		outsider := &authn.Identity{UserID: "eve", Role: authn.RoleMember, OrgID: "org-a"}
		denied := f.list(t, outsider, "ws-1")
		missing := f.list(t, anaIdentity(), "ws-missing")
		assert.Equal(t, http.StatusNotFound, denied.Code)
		assert.Equal(t, http.StatusNotFound, missing.Code)
		assert.JSONEq(t, `{"error":"not found"}`, denied.Body.String())
		assert.Equal(t, missing.Body.String(), denied.Body.String())
		t.Logf("denied response: outsider=%d missing=%d body=%s", denied.Code, missing.Code, denied.Body.String())
		assert.NotContains(t, denied.Body.String(), `"users"`)
		assert.NotContains(t, denied.Body.String(), "ana")
		assert.Zero(t, f.directory.listCalls)
		assert.Zero(t, f.workspaces.listMembersCalls)

		f.directory.listErr = errors.New("directory unavailable")
		failed := f.list(t, anaIdentity(), "ws-1")
		assert.Equal(t, http.StatusInternalServerError, failed.Code)
		assert.NotContains(t, failed.Body.String(), `"users"`)
		assert.NotContains(t, failed.Body.String(), "directory unavailable")
		assert.NotContains(t, failed.Body.String(), "ana")
		t.Logf("directory failure response: %d body=%s", failed.Code, failed.Body.String())

		f.directory.listErr = nil
		f.service.SetUnitReach(failingTaskAssigneeUnitReach{
			UnitReachResolver: f.units,
			err:               errors.New("unit lookup failed"),
		})
		reachFailed := f.list(t, anaIdentity(), "ws-1")
		assert.Equal(t, http.StatusInternalServerError, reachFailed.Code)
		assert.NotContains(t, reachFailed.Body.String(), `"users"`)
		assert.NotContains(t, reachFailed.Body.String(), "unit lookup failed")
		t.Logf("unit reach failure response: %d body=%s", reachFailed.Code, reachFailed.Body.String())
	})
}
