package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kdlbs/kandev/apps/backend/internal/auth/authn"
	"github.com/kdlbs/kandev/apps/backend/internal/authz"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/db"
	"github.com/kdlbs/kandev/apps/backend/internal/secrets"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	sqliterepo "github.com/kdlbs/kandev/apps/backend/internal/task/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/task/service"
)

type bindingHTTPFixture struct {
	router  *gin.Engine
	repo    *sqliterepo.Repository
	service *service.Service
	owner   context.Context
	member  context.Context
	secret  string
}

func newBindingHTTPFixture(t *testing.T) *bindingHTTPFixture {
	t.Helper()
	raw, err := db.OpenSQLite(filepath.Join(t.TempDir(), "bindings.db"))
	require.NoError(t, err)
	pool := sqlx.NewDb(raw, "sqlite3")
	pool.SetMaxOpenConns(4)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	require.NoError(t, err)
	repo, err := sqliterepo.NewWithDB(pool, pool, log)
	require.NoError(t, err)
	svc := service.NewService(service.Repos{Workspaces: repo, Executors: repo, Tasks: repo}, nil, log, service.RepositoryDiscoveryConfig{})
	crypto, err := secrets.NewMasterKeyProvider(t.TempDir())
	require.NoError(t, err)
	store, closeStore, err := secrets.Provide(pool, pool, crypto)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeStore()) })
	visible := secrets.NewUserVisibleStore(store)
	secretService := secrets.NewService(visible, log)
	secretService.SetAuthEnabled(func() bool { return true })
	secretService.SetSharedSecretAuthority(func(ctx context.Context, workspace, user string) (authz.Decision, error) {
		if user != "" {
			ctx = authn.WithIdentity(ctx, authn.Identity{UserID: user, Role: authn.RoleMember})
		}
		return svc.WorkspaceDecisionByID(ctx, workspace)
	})
	svc.SetSecretStore(visible)
	svc.SetWorkspaceProfileSecretAuthority(secretService)
	owner := authn.WithIdentity(t.Context(), authn.Identity{UserID: "owner", Role: authn.RoleMember})
	member := authn.WithIdentity(t.Context(), authn.Identity{UserID: "member", Role: authn.RoleMember})
	require.NoError(t, repo.CreateWorkspace(owner, &models.Workspace{ID: "workspace", Name: "Slots", OwnerID: "owner"}))
	require.NoError(t, repo.UpsertWorkspaceMember(owner, &models.WorkspaceMember{WorkspaceID: "workspace", UserID: "member", Role: "collaborator", AddedBy: "owner"}))
	require.NoError(t, repo.CreateExecutor(owner, &models.Executor{ID: "executor", Name: "Local", Type: models.ExecutorTypeLocal}))
	require.NoError(t, repo.CreateExecutorProfile(owner, &models.ExecutorProfile{ID: "profile", ExecutorID: "executor", Name: "Inputs", EnvVars: []models.ProfileEnvVar{{Key: "TOKEN_A", WorkspaceSecretSlotID: "slot-a"}, {Key: "TOKEN_B", WorkspaceSecretSlotID: "slot-b"}}}))
	secret, err := secretService.Create(owner, &secrets.CreateSecretRequest{Name: "Synthetic", Value: "synthetic-http-value", Scope: secrets.ScopeWorkspace, WorkspaceID: "workspace", OwnerKind: secrets.OwnerKindWorkspace, UsePolicy: secrets.UsePolicyCollaborators})
	require.NoError(t, err)
	router := gin.New()
	NewWorkspaceHandlers(svc, log).registerHTTP(router)
	return &bindingHTTPFixture{router: router, repo: repo, service: svc, owner: owner, member: member, secret: secret.ID}
}

func (f *bindingHTTPFixture) request(ctx context.Context, method, workspace, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/workspaces/"+workspace+"/profile-secret-bindings", strings.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	return rec
}

func (f *bindingHTTPFixture) patchBody(t *testing.T, first, second string, revision int64) string {
	t.Helper()
	patches := []models.ProfileSecretBindingPatch{{SlotID: first, ProfileKind: "executor", ProfileID: "profile", SecretID: second, ExpectedRevision: revision}}
	b, err := json.Marshal(map[string]any{"bindings": patches})
	require.NoError(t, err)
	return string(b)
}

func TestWorkspaceProfileBindingsHTTPRoutes(t *testing.T) {
	f := newBindingHTTPFixture(t)
	read := f.request(f.owner, http.MethodGet, "workspace", "")
	require.Equal(t, http.StatusOK, read.Code)
	require.Equal(t, "no-store", read.Header().Get("Cache-Control"))
	require.Contains(t, read.Body.String(), `"revision":0`)
	saved := f.request(f.owner, http.MethodPatch, "workspace", f.patchBody(t, "slot-a", f.secret, 0))
	require.Equal(t, http.StatusOK, saved.Code, saved.Body.String())
	var ack struct {
		Slots []service.ProfileSecretSlotView `json:"slots"`
	}
	require.NoError(t, json.Unmarshal(saved.Body.Bytes(), &ack))
	require.Len(t, ack.Slots, 1)
	require.Equal(t, int64(1), ack.Slots[0].Revision)
	require.Equal(t, f.secret, ack.Slots[0].SecretID)
	member := f.request(f.member, http.MethodGet, "workspace", "")
	require.Equal(t, http.StatusOK, member.Code)
	require.NotContains(t, member.Body.String(), f.secret)
	require.NotContains(t, member.Body.String(), "synthetic-http-value")
	conflict := f.request(f.owner, http.MethodPatch, "workspace", f.patchBody(t, "slot-a", "", 0))
	require.Equal(t, http.StatusConflict, conflict.Code)
	require.Contains(t, conflict.Body.String(), `"slot_id":"slot-a"`)
}

func TestWorkspaceProfileBindingsHTTPFailures(t *testing.T) {
	f := newBindingHTTPFixture(t)
	for _, tc := range []struct {
		name, method, workspace, body string
		ctx                           context.Context
		status                        int
	}{
		{"malformed", http.MethodPatch, "workspace", "{", f.owner, 400},
		{"denied", http.MethodPatch, "workspace", f.patchBody(t, "slot-a", f.secret, 0), f.member, 403},
		{"not found", http.MethodGet, "missing", "", f.owner, 404},
		{"unknown declaration", http.MethodPatch, "workspace", f.patchBody(t, "unknown-slot", f.secret, 0), f.owner, 409},
		{"unavailable selection", http.MethodPatch, "workspace", f.patchBody(t, "slot-b", "missing-private-secret", 0), f.owner, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := f.request(tc.ctx, tc.method, tc.workspace, tc.body)
			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			require.NotContains(t, rec.Body.String(), "missing-private-secret")
			if tc.name == "unavailable selection" {
				require.Contains(t, rec.Body.String(), `"slot_id":"slot-b"`)
			}
		})
	}
}

type bindingReadFailure struct{ *sqliterepo.Repository }

func (bindingReadFailure) ListProfileSecretBindings(context.Context, string) ([]models.ProfileSecretBinding, error) {
	return nil, errors.New("private storage diagnostic")
}

func TestWorkspaceProfileBindingsHTTPStorageFailure(t *testing.T) {
	f := newBindingHTTPFixture(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	require.NoError(t, err)
	svc := service.NewService(service.Repos{Workspaces: bindingReadFailure{f.repo}, Executors: f.repo, Tasks: f.repo}, nil, log, service.RepositoryDiscoveryConfig{})
	f.router = gin.New()
	NewWorkspaceHandlers(svc, log).registerHTTP(f.router)
	rec := f.request(f.owner, http.MethodGet, "workspace", "")
	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.NotContains(t, rec.Body.String(), "private storage diagnostic")
}
