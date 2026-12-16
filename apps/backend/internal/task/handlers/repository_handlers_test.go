package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	taskrepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"github.com/kandev/kandev/internal/task/service"
	ws "github.com/kandev/kandev/pkg/websocket"
	"github.com/stretchr/testify/require"
)

func TestHTTPCreateRepositoryRejectsInvalidLocalPathWithoutPersistence(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	body, err := json.Marshal(httpCreateRepositoryRequest{
		Name:       "Not Git",
		SourceType: "local",
		LocalPath:  t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/repositories", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, req)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
	repositories, err := repo.ListRepositories(context.Background(), "ws-1")
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	if len(repositories) != 0 {
		t.Fatalf("invalid repository was persisted: %+v", repositories)
	}
}

func TestHTTPInitializeLocalRepositoryCreatesRepository(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	parentPath := trustedRepositoryParent(t)
	body := []byte(`{"name":"new-project","parent_path":` + strconv.Quote(parentPath) + `}`)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/workspaces/ws-1/repositories/initialize-local",
		bytes.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusCreated, response.Body.String())
	}
	var created struct {
		ID            string `json:"id"`
		WorkspaceID   string `json:"workspace_id"`
		Name          string `json:"name"`
		SourceType    string `json:"source_type"`
		LocalPath     string `json:"local_path"`
		DefaultBranch string `json:"default_branch"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatalf("Unmarshal response: %v", err)
	}
	wantPath := filepath.Join(parentPath, "new-project")
	if created.WorkspaceID != "ws-1" || created.Name != "new-project" || created.SourceType != "local" ||
		created.LocalPath != wantPath || created.DefaultBranch != "main" {
		t.Fatalf("created repository = %+v, want workspace ws-1 local repository at %q on main", created, wantPath)
	}
	stored, err := repo.GetRepository(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetRepository: %v", err)
	}
	if stored.LocalPath != wantPath || stored.DefaultBranch != "main" {
		t.Fatalf("stored repository = %+v, want path %q on main", stored, wantPath)
	}
}

func TestHTTPInitializeLocalRepositoryMapsClientErrors(t *testing.T) {
	t.Run("invalid input", func(t *testing.T) {
		router, _ := newRepositoryHTTPTestRouter(t)
		response := performInitializeLocalRepositoryRequest(t, router, "ws-1", `{"name":"nested/name","parent_path":"/tmp"}`)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
		}
	})

	t.Run("unknown workspace before mutation", func(t *testing.T) {
		router, _ := newRepositoryHTTPTestRouter(t)
		parent := t.TempDir()
		body := `{"name":"new-project","parent_path":` + strconv.Quote(parent) + `}`
		response := performInitializeLocalRepositoryRequest(t, router, "missing", body)
		if response.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusNotFound, response.Body.String())
		}
		if _, err := os.Stat(filepath.Join(parent, "new-project")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("target stat error = %v, want not exist", err)
		}
	})

	t.Run("existing target", func(t *testing.T) {
		router, repo := newRepositoryHTTPTestRouter(t)
		parent := trustedRepositoryParent(t)
		target := filepath.Join(parent, "existing")
		if err := os.Mkdir(target, 0o755); err != nil {
			t.Fatalf("Mkdir target: %v", err)
		}
		marker := filepath.Join(target, "marker")
		if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
			t.Fatalf("WriteFile marker: %v", err)
		}
		body := `{"name":"existing","parent_path":` + strconv.Quote(parent) + `}`
		response := performInitializeLocalRepositoryRequest(t, router, "ws-1", body)
		if response.Code != http.StatusConflict {
			t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusConflict, response.Body.String())
		}
		content, err := os.ReadFile(marker)
		if err != nil || string(content) != "keep" {
			t.Fatalf("marker = %q, error %v; existing target was modified", content, err)
		}
		repositories, err := repo.ListRepositories(context.Background(), "ws-1")
		if err != nil || len(repositories) != 0 {
			t.Fatalf("repositories = %+v, error %v; want none", repositories, err)
		}
	})
}

func performInitializeLocalRepositoryRequest(
	t *testing.T,
	router *gin.Engine,
	workspaceID string,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/workspaces/"+workspaceID+"/repositories/initialize-local",
		strings.NewReader(body),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func TestHTTPCreateRepositoryIgnoresRemoteURL(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/workspaces/ws-1/repositories",
		strings.NewReader(`{"name":"owner/repo","source_type":"provider","remote_url":"https://github.com/owner/repo.git"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusCreated, response.Body.String())
	}
	repositories, err := repo.ListRepositories(context.Background(), "ws-1")
	if err != nil {
		t.Fatalf("ListRepositories: %v", err)
	}
	if len(repositories) != 1 {
		t.Fatalf("repositories = %d, want 1", len(repositories))
	}
	if repositories[0].RemoteURL != "" {
		t.Errorf("RemoteURL = %q, want empty; generic repository creation must not accept clone URLs", repositories[0].RemoteURL)
	}
}

func TestHTTPUpdateRepositoryValidatesRemoteURL(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	if err := repo.CreateRepository(context.Background(), &models.Repository{
		ID: "provider-repo", WorkspaceID: "ws-1", Name: "owner/repo", SourceType: "provider",
		Provider: "github", ProviderHost: "https://github.com", ProviderOwner: "owner", ProviderName: "repo",
		RemoteURL: "https://github.com/owner/old.git",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	request := httptest.NewRequest(
		http.MethodPatch,
		"/api/v1/repositories/provider-repo",
		strings.NewReader(`{"remote_url":"git@github.com:owner/repo.git"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	repository, err := repo.GetRepository(context.Background(), "provider-repo")
	if err != nil {
		t.Fatalf("GetRepository: %v", err)
	}
	if repository.RemoteURL != "git@github.com:owner/repo.git" {
		t.Errorf("RemoteURL = %q, want validated replacement", repository.RemoteURL)
	}
}

func TestHTTPListRepositoriesIncludesRemoteURL(t *testing.T) {
	router, repo := newRepositoryHTTPTestRouter(t)
	if err := repo.CreateRepository(context.Background(), &models.Repository{
		ID: "remote-repository", WorkspaceID: "ws-1", Name: "api", RemoteURL: "https://git.example.com/acme/api.git",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/repositories", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		Repositories []struct {
			RemoteURL string `json:"remote_url"`
		} `json:"repositories"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(body.Repositories) != 1 || body.Repositories[0].RemoteURL != "https://git.example.com/acme/api.git" {
		t.Fatalf("remote_url missing from response: %s", response.Body.String())
	}
}

type repositoryHandlerRemoteLister struct {
	calls               int
	expectedWorkspaceID string
}

func (l *repositoryHandlerRemoteLister) ListRepoBranches(_ context.Context, source service.RemoteBranchSource) ([]service.Branch, error) {
	l.calls++
	if source.WorkspaceID != l.expectedWorkspaceID || source.Provider != "github" || source.Owner != "owner" || source.Name != "repo" {
		return nil, errors.New("unexpected provider identity")
	}
	return []service.Branch{{Name: "main", Type: "remote"}}, nil
}

func TestHTTPListRepositoryBranchesUsesRepositoryIdentity(t *testing.T) {
	router, repo, svc := newRepositoryHTTPTestRouterWithService(t)
	if err := repo.CreateRepository(context.Background(), &models.Repository{
		ID:            "provider-repo",
		WorkspaceID:   "ws-1",
		Name:          "owner/repo",
		SourceType:    "provider",
		LocalPath:     t.TempDir(),
		Provider:      "github",
		ProviderOwner: "owner",
		ProviderName:  "repo",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	svc.SetRemoteBranchLister(&repositoryHandlerRemoteLister{expectedWorkspaceID: "ws-1"})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/repositories/provider-repo/branches", nil)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"name":"main"`) {
		t.Fatalf("response missing remote main branch: %s", response.Body.String())
	}
}

func TestHTTPListDirectoryIncludesChoosableContract(t *testing.T) {
	router, _ := newRepositoryHTTPTestRouter(t)
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/fs/list-dir?path="+url.QueryEscape(t.TempDir()),
		nil,
	)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	var body struct {
		Choosable *bool `json:"choosable"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Choosable == nil || !*body.Choosable {
		t.Fatalf("choosable = %v, want true; body = %s", body.Choosable, response.Body.String())
	}
}

func TestHTTPCreateDirectoryCreatesFolder(t *testing.T) {
	router, _ := newRepositoryHTTPTestRouter(t)
	parent := trustedRepositoryParent(t)
	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/fs/create-dir",
		strings.NewReader(`{"parent_path":`+strconv.Quote(parent)+`,"name":"projects"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusCreated, response.Body.String())
	}
	wantPath := filepath.Join(parent, "projects")
	if info, err := os.Stat(wantPath); err != nil || !info.IsDir() {
		t.Fatalf("created directory %q: info=%v error=%v", wantPath, info, err)
	}
	if !strings.Contains(response.Body.String(), strconv.Quote(wantPath)) {
		t.Fatalf("response missing created path %q: %s", wantPath, response.Body.String())
	}
}

func trustedRepositoryParent(t *testing.T) string {
	t.Helper()
	directory := canonicalTempDir(t)
	if err := os.Chmod(directory, 0o700); err != nil {
		t.Fatalf("chmod trusted repository parent: %v", err)
	}
	return directory
}

func TestHTTPListBranchesRejectsRepositoryFromAnotherWorkspace(t *testing.T) {
	router, repo, svc := newRepositoryHTTPTestRouterWithService(t)
	for _, workspaceID := range []string{"ws-a", "ws-b"} {
		if err := repo.CreateWorkspace(context.Background(), &models.Workspace{ID: workspaceID, Name: workspaceID}); err != nil {
			t.Fatalf("CreateWorkspace %s: %v", workspaceID, err)
		}
	}
	if err := repo.CreateRepository(context.Background(), &models.Repository{
		ID:            "provider-repo",
		WorkspaceID:   "ws-b",
		Name:          "owner/repo",
		SourceType:    "provider",
		Provider:      "github",
		ProviderOwner: "owner",
		ProviderName:  "repo",
	}); err != nil {
		t.Fatalf("CreateRepository: %v", err)
	}
	lister := &repositoryHandlerRemoteLister{expectedWorkspaceID: "ws-b"}
	svc.SetRemoteBranchLister(lister)

	crossWorkspace := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/ws-a/branches?repository_id=provider-repo",
		nil,
	)
	crossResponse := httptest.NewRecorder()
	router.ServeHTTP(crossResponse, crossWorkspace)
	if crossResponse.Code != http.StatusNotFound {
		t.Fatalf("cross-workspace status = %d, want %d; body = %s", crossResponse.Code, http.StatusNotFound, crossResponse.Body.String())
	}
	if lister.calls != 0 {
		t.Fatalf("provider lister calls after rejected cross-workspace request = %d, want 0", lister.calls)
	}

	sameWorkspace := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/ws-b/branches?repository_id=provider-repo",
		nil,
	)
	sameResponse := httptest.NewRecorder()
	router.ServeHTTP(sameResponse, sameWorkspace)
	if sameResponse.Code != http.StatusOK {
		t.Fatalf("same-workspace status = %d, want %d; body = %s", sameResponse.Code, http.StatusOK, sameResponse.Body.String())
	}
	if lister.calls != 1 {
		t.Fatalf("provider lister calls = %d, want 1", lister.calls)
	}
}

func TestHTTPListBranchesRejectsInvalidExplicitPath(t *testing.T) {
	router, _ := newRepositoryHTTPTestRouter(t)
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/ws-1/branches?path="+url.QueryEscape(t.TempDir()),
		nil,
	)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
}

func TestHTTPDesktopDiscoveryRootLifecycle(t *testing.T) {
	router, repo, _ := newDesktopRepositoryHTTPTestRouter(t)
	rootPath := canonicalTempDir(t)

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/repositories/discovery/roots",
		strings.NewReader(`{"path":`+strconv.Quote(rootPath)+`}`),
	)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("add status = %d, want %d; body = %s", response.Code, http.StatusCreated, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), strconv.Quote(rootPath)) {
		t.Fatalf("add response does not contain root path %q: %s", rootPath, response.Body.String())
	}

	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, httptest.NewRequest(http.MethodGet, "/api/v1/repositories/discovery/roots", nil))
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), strconv.Quote(rootPath)) {
		t.Fatalf("list status/body = %d/%s", listResponse.Code, listResponse.Body.String())
	}

	snapshotResponse := httptest.NewRecorder()
	router.ServeHTTP(snapshotResponse, httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/ws-1/repositories/discovery",
		nil,
	))
	if snapshotResponse.Code != http.StatusOK || !strings.Contains(snapshotResponse.Body.String(), `"desktop_runtime":true`) {
		t.Fatalf("snapshot status/body = %d/%s", snapshotResponse.Code, snapshotResponse.Body.String())
	}

	removeResponse := httptest.NewRecorder()
	router.ServeHTTP(removeResponse, httptest.NewRequest(
		http.MethodDelete,
		"/api/v1/repositories/discovery/roots?path="+url.QueryEscape(rootPath),
		nil,
	))
	if removeResponse.Code != http.StatusNoContent {
		t.Fatalf("remove status = %d, want %d; body = %s", removeResponse.Code, http.StatusNoContent, removeResponse.Body.String())
	}
	roots, err := repo.ListDesktopDiscoveryRoots(context.Background())
	if err != nil {
		t.Fatalf("list roots after remove: %v", err)
	}
	if len(roots) != 0 {
		t.Fatalf("roots after remove = %+v, want none", roots)
	}
}

func TestConfirmHomeDiscoveryHTTPUsesBackendHomeAndIsIdempotent(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve Home: %v", err)
	}
	t.Setenv("HOME", home)
	router, repo, _ := newDesktopRepositoryHTTPTestRouter(t)
	if err := repo.SetDesktopDiscoveryMigration(context.Background(), &models.DesktopDiscoveryMigration{
		HomeConfirmationRequired: true,
	}); err != nil {
		t.Fatalf("set migration state: %v", err)
	}

	confirm := func(target *gin.Engine) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		target.ServeHTTP(response, httptest.NewRequest(
			http.MethodPost,
			"/api/v1/repositories/discovery/roots/confirm-home",
			nil,
		))
		return response
	}
	first := confirm(router)
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"path":"`+home+`"`) {
		t.Fatalf("first confirmation = %d/%s", first.Code, first.Body.String())
	}
	second := confirm(router)
	if second.Code != http.StatusOK {
		t.Fatalf("retry confirmation status = %d, want %d: %s", second.Code, http.StatusOK, second.Body.String())
	}
	roots, err := repo.ListDesktopDiscoveryRoots(context.Background())
	if err != nil {
		t.Fatalf("list roots: %v", err)
	}
	if len(roots) != 1 || roots[0].Path != home {
		t.Fatalf("roots = %+v, want one backend Home root", roots)
	}

	serverRouter, _, _ := newRepositoryHTTPTestRouterWithService(t)
	serverResponse := confirm(serverRouter)
	if serverResponse.Code != http.StatusConflict {
		t.Fatalf("server mode status = %d, want %d: %s", serverResponse.Code, http.StatusConflict, serverResponse.Body.String())
	}
}

func TestHTTPLocalRepositoryStatusRejectsInvalidExplicitPath(t *testing.T) {
	router, _ := newRepositoryHTTPTestRouter(t)
	request := httptest.NewRequest(
		http.MethodGet,
		"/api/v1/workspaces/ws-1/repositories/local-status?path="+url.QueryEscape(t.TempDir()),
		nil,
	)
	response := httptest.NewRecorder()

	router.ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusBadRequest, response.Body.String())
	}
}

func newRepositoryHTTPTestRouter(t *testing.T) (*gin.Engine, *taskrepo.Repository) {
	t.Helper()
	router, repo, _ := newRepositoryHTTPTestRouterWithService(t)
	return router, repo
}

func newRepositoryHTTPTestRouterWithService(t *testing.T) (*gin.Engine, *taskrepo.Repository, *service.Service) {
	return newRepositoryHTTPTestRouterWithConfig(t, service.RepositoryDiscoveryConfig{})
}

func newDesktopRepositoryHTTPTestRouter(t *testing.T) (*gin.Engine, *taskrepo.Repository, *service.Service) {
	return newRepositoryHTTPTestRouterWithConfig(t, service.RepositoryDiscoveryConfig{DesktopRuntime: true})
}

func newRepositoryHTTPTestRouterWithConfig(t *testing.T, discoveryConfig service.RepositoryDiscoveryConfig) (*gin.Engine, *taskrepo.Repository, *service.Service) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	repo, cleanup, err := repository.Provide(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("repository.Provide: %v", err)
	}
	t.Cleanup(func() {
		if err := cleanup(); err != nil {
			t.Errorf("cleanup repository: %v", err)
		}
		if err := sqlxDB.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
	if err := repo.CreateWorkspace(context.Background(), &models.Workspace{ID: "ws-1", Name: "Workspace"}); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	if err != nil {
		t.Fatalf("NewLogger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	svc := service.NewService(service.Repos{
		Workspaces:     repo,
		RepoEntities:   repo,
		DiscoveryRoots: repo,
	}, eventBus, log, discoveryConfig)
	router := gin.New()
	NewRepositoryHandlers(svc, log).registerHTTP(router)
	return router, repo, svc
}

type remoteSelectionResolverStub struct {
	calls int
}

func (*remoteSelectionResolverStub) DiscoverRepositorySelections(
	_ context.Context, _ string, _ service.TaskRepositoryInput,
) (service.RepositorySelectionDiscoveryResult, error) {
	return service.RepositorySelectionDiscoveryResult{}, nil
}

func (r *remoteSelectionResolverStub) ResolveRepositorySelection(
	_ context.Context, _ string, input service.TaskRepositoryInput,
) (service.TaskRepositoryInput, error) {
	r.calls++
	return service.TaskRepositoryInput{
		RemoteURL: "https://forge.example.test/scm/team/app.git", Provider: input.Provider,
		ProviderHost: "https://forge.example.test", ProviderScope: "workspace-a",
		ProviderRepoID: "repo-42", ProviderOwner: "team", ProviderName: "app",
		DefaultBranch: "trunk", TrustedProviderDescriptor: true,
	}, nil
}

func TestHTTPRemoteRepositorySelectionInspectsAndRegistersWithoutTaskSideEffects(t *testing.T) {
	router, repo, svc := newRepositoryHTTPTestRouterWithService(t)
	resolver := &remoteSelectionResolverStub{}
	svc.SetRepositorySelectionResolver(resolver)
	before := countRepositorySelectionSideEffects(t, repo)
	body := `{"remote_url":"https://forge.example.test/projects/team/app","provider":"forge"}`
	request := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		return response
	}

	inspection := request("/api/v1/workspaces/ws-1/repositories/remote-selection/inspect")
	if inspection.Code != http.StatusOK {
		t.Fatalf("inspect status = %d, body = %s", inspection.Code, inspection.Body.String())
	}
	var inspected struct {
		RemoteURL      string `json:"remote_url"`
		ProviderScope  string `json:"provider_scope"`
		ProviderRepoID string `json:"provider_repo_id"`
		DefaultBranch  string `json:"default_branch"`
	}
	if err := json.Unmarshal(inspection.Body.Bytes(), &inspected); err != nil {
		t.Fatalf("decode inspect response: %v", err)
	}
	if inspected.RemoteURL != "https://forge.example.test/scm/team/app.git" ||
		inspected.ProviderScope != "workspace-a" || inspected.ProviderRepoID != "repo-42" || inspected.DefaultBranch != "trunk" {
		t.Fatalf("inspect response = %+v", inspected)
	}
	repositories, err := repo.ListRepositories(context.Background(), "ws-1")
	if err != nil || len(repositories) != 0 {
		t.Fatalf("inspection wrote repository rows=%d err=%v", len(repositories), err)
	}

	first := request("/api/v1/workspaces/ws-1/repositories/remote-selection")
	second := request("/api/v1/workspaces/ws-1/repositories/remote-selection")
	if first.Code != http.StatusCreated || second.Code != http.StatusCreated {
		t.Fatalf("registration statuses = %d, %d; bodies = %s / %s", first.Code, second.Code, first.Body.String(), second.Body.String())
	}
	var firstRepository struct {
		ID        string `json:"id"`
		RemoteURL string `json:"remote_url"`
	}
	var secondRepository struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &firstRepository); err != nil {
		t.Fatalf("decode first registration: %v", err)
	}
	if err := json.Unmarshal(second.Body.Bytes(), &secondRepository); err != nil {
		t.Fatalf("decode retry registration: %v", err)
	}
	if firstRepository.ID == "" || secondRepository.ID != firstRepository.ID || firstRepository.RemoteURL != "https://forge.example.test/scm/team/app.git" {
		t.Fatalf("first repository=%+v, retry=%+v", firstRepository, secondRepository)
	}
	repositories, err = repo.ListRepositories(context.Background(), "ws-1")
	if err != nil || len(repositories) != 1 {
		t.Fatalf("registered repository rows=%d err=%v", len(repositories), err)
	}
	if resolver.calls != 3 {
		t.Fatalf("provider verification calls = %d, want inspect plus two registration verifications", resolver.calls)
	}
	if after := countRepositorySelectionSideEffects(t, repo); after != before {
		t.Fatalf("task/session/start side effects changed: before=%+v after=%+v", before, after)
	}
}

type repositorySelectionSideEffectCounts struct {
	tasks        int
	sessions     int
	environments int
}

func countRepositorySelectionSideEffects(t *testing.T, repo *taskrepo.Repository) repositorySelectionSideEffectCounts {
	t.Helper()
	var counts repositorySelectionSideEffectCounts
	for table, target := range map[string]*int{
		"tasks":             &counts.tasks,
		"task_sessions":     &counts.sessions,
		"task_environments": &counts.environments,
	} {
		if err := repo.DB().QueryRow("SELECT COUNT(*) FROM " + table).Scan(target); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
	}
	return counts
}

// TestRepositoryCreateRequestJSONIncludesCopyFiles verifies that the
// copy_files field is wired through the JSON encoding/decoding for both the
// HTTP and WS create-repository request shapes. Failure here means the
// handler will silently drop a `copy_files` value sent by the client.
func TestRepositoryCreateRequestJSONIncludesCopyFiles(t *testing.T) {
	t.Run("http_marshal_contains_copy_files", func(t *testing.T) {
		req := httpCreateRepositoryRequest{Name: "r", CopyFiles: ".env"}
		b, err := json.Marshal(&req)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if !strings.Contains(string(b), `"copy_files":".env"`) {
			t.Errorf("missing copy_files in JSON: %s", b)
		}
	})

	t.Run("http_unmarshal_populates_copy_files", func(t *testing.T) {
		var req httpCreateRepositoryRequest
		if err := json.Unmarshal([]byte(`{"name":"r","copy_files":".env, *.local"}`), &req); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if req.CopyFiles != ".env, *.local" {
			t.Errorf("CopyFiles = %q, want %q", req.CopyFiles, ".env, *.local")
		}
	})

	t.Run("ws_unmarshal_populates_copy_files", func(t *testing.T) {
		var req wsCreateRepositoryRequest
		if err := json.Unmarshal([]byte(`{"workspace_id":"w","name":"r","copy_files":".env"}`), &req); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if req.CopyFiles != ".env" {
			t.Errorf("CopyFiles = %q, want %q", req.CopyFiles, ".env")
		}
	})
}

// TestRepositoryUpdateRequestJSONCopyFilesPointer verifies the pointer-style
// copy_files field on update requests round-trips correctly — nil when
// omitted, non-nil and dereferenceable to the supplied value when present.
func TestRepositoryUpdateRequestJSONCopyFilesPointer(t *testing.T) {
	t.Run("http_unmarshal_sets_pointer", func(t *testing.T) {
		var req httpUpdateRepositoryRequest
		if err := json.Unmarshal([]byte(`{"copy_files":".env, *.local"}`), &req); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if req.CopyFiles == nil {
			t.Fatal("CopyFiles is nil, want non-nil")
		}
		if *req.CopyFiles != ".env, *.local" {
			t.Errorf("*CopyFiles = %q, want %q", *req.CopyFiles, ".env, *.local")
		}
	})

	t.Run("http_omitted_leaves_nil", func(t *testing.T) {
		var req httpUpdateRepositoryRequest
		if err := json.Unmarshal([]byte(`{"name":"r"}`), &req); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if req.CopyFiles != nil {
			t.Errorf("CopyFiles = %v, want nil", req.CopyFiles)
		}
	})

	t.Run("ws_unmarshal_sets_pointer", func(t *testing.T) {
		var req wsUpdateRepositoryRequest
		if err := json.Unmarshal([]byte(`{"id":"x","copy_files":""}`), &req); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if req.CopyFiles == nil {
			t.Fatal("CopyFiles is nil, want non-nil pointer to empty string")
		}
		if *req.CopyFiles != "" {
			t.Errorf("*CopyFiles = %q, want empty string", *req.CopyFiles)
		}
	})
}

func TestRepositoryMutationsRejectedInImproveKandevWorkspace(t *testing.T) {
	router, repo, _ := newRepositoryHTTPTestRouterWithService(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-improve", Name: "Improve Kandev"}))

	// Create repository -> 409.
	body := strings.NewReader(`{"name":"new-repo","source_type":"local","local_path":"/tmp/x"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-improve/repositories", body)
	req.Header.Set("Content-Type", "application/json")
	res := httptest.NewRecorder()
	router.ServeHTTP(res, req)
	require.Equal(t, http.StatusConflict, res.Code, res.Body.String())

	// Initialize-local -> 409.
	body2 := strings.NewReader(`{"name":"proj","parent_path":"/tmp"}`)
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-improve/repositories/initialize-local", body2)
	req2.Header.Set("Content-Type", "application/json")
	res2 := httptest.NewRecorder()
	router.ServeHTTP(res2, req2)
	require.Equal(t, http.StatusConflict, res2.Code, res2.Body.String())

	// A normal workspace keeps working (initialize-local succeeds).
	okPath := trustedRepositoryParent(t)
	body3 := strings.NewReader(`{"name":"ok-repo","parent_path":` + strconv.Quote(okPath) + `}`)
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/repositories/initialize-local", body3)
	req3.Header.Set("Content-Type", "application/json")
	res3 := httptest.NewRecorder()
	router.ServeHTTP(res3, req3)
	require.Equal(t, http.StatusCreated, res3.Code, res3.Body.String())

	// Update/delete of a repo in the improve workspace -> 409.
	created := &models.Repository{ID: "repo-improve", WorkspaceID: "ws-improve", Name: "kandev"}
	require.NoError(t, repo.CreateRepository(ctx, created))
	req4 := httptest.NewRequest(http.MethodPatch, "/api/v1/repositories/repo-improve", strings.NewReader(`{"name":"renamed"}`))
	req4.Header.Set("Content-Type", "application/json")
	res4 := httptest.NewRecorder()
	router.ServeHTTP(res4, req4)
	require.Equal(t, http.StatusConflict, res4.Code, res4.Body.String())

	req5 := httptest.NewRequest(http.MethodDelete, "/api/v1/repositories/repo-improve", nil)
	res5 := httptest.NewRecorder()
	router.ServeHTTP(res5, req5)
	require.Equal(t, http.StatusConflict, res5.Code, res5.Body.String())
}

// TestWSRepositoryMutationsRejectedInImproveKandevWorkspace verifies the
// WebSocket repository mutation handlers carry the same Improve Kandev
// read-only guard as their HTTP counterparts: create by workspace id, and
// update/delete (plus repository-script mutations) by repository workspace.
func TestWSRepositoryMutationsRejectedInImproveKandevWorkspace(t *testing.T) {
	_, repo, svc := newRepositoryHTTPTestRouterWithService(t)
	ctx := context.Background()
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws-improve", Name: "Improve Kandev"}))
	require.NoError(t, repo.CreateRepository(ctx, &models.Repository{
		ID: "repo-improve", WorkspaceID: "ws-improve", Name: "kandev",
	}))
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	require.NoError(t, err)
	h := NewRepositoryHandlers(svc, log)

	assertConflict := func(t *testing.T, resp *ws.Message, err error) {
		t.Helper()
		require.NoError(t, err)
		require.NotNil(t, resp)
		require.Equal(t, ws.MessageTypeError, resp.Type)
		var payload ws.ErrorPayload
		require.NoError(t, json.Unmarshal(resp.Payload, &payload))
		require.Equal(t, ws.ErrorCodeConflict, payload.Code)
		require.Contains(t, payload.Message, "managed by Improve Kandev")
	}

	t.Run("create_rejected", func(t *testing.T) {
		msg := &ws.Message{ID: "1", Action: ws.ActionRepositoryCreate,
			Payload: json.RawMessage(`{"workspace_id":"ws-improve","name":"new-repo","source_type":"local","local_path":"/tmp/x"}`)}
		resp, err := h.wsCreateRepository(ctx, msg)
		assertConflict(t, resp, err)
	})

	t.Run("update_rejected", func(t *testing.T) {
		msg := &ws.Message{ID: "2", Action: ws.ActionRepositoryUpdate,
			Payload: json.RawMessage(`{"id":"repo-improve","name":"renamed"}`)}
		resp, err := h.wsUpdateRepository(ctx, msg)
		assertConflict(t, resp, err)
	})

	t.Run("delete_rejected", func(t *testing.T) {
		msg := &ws.Message{ID: "3", Action: ws.ActionRepositoryDelete,
			Payload: json.RawMessage(`{"id":"repo-improve"}`)}
		resp, err := h.wsDeleteRepository(ctx, msg)
		assertConflict(t, resp, err)
	})

	t.Run("script_create_rejected", func(t *testing.T) {
		msg := &ws.Message{ID: "4", Action: ws.ActionRepositoryScriptCreate,
			Payload: json.RawMessage(`{"repository_id":"repo-improve","name":"dev","command":"npm run dev"}`)}
		resp, err := h.wsCreateRepositoryScript(ctx, msg)
		assertConflict(t, resp, err)
	})

	t.Run("script_update_rejected", func(t *testing.T) {
		script := &models.RepositoryScript{ID: "script-1", RepositoryID: "repo-improve", Name: "dev", Command: "npm run dev"}
		require.NoError(t, repo.CreateRepositoryScript(ctx, script))
		msg := &ws.Message{ID: "5", Action: ws.ActionRepositoryScriptUpdate,
			Payload: json.RawMessage(`{"id":"script-1","command":"npm test"}`)}
		resp, err := h.wsUpdateRepositoryScript(ctx, msg)
		assertConflict(t, resp, err)
	})

	t.Run("script_delete_rejected", func(t *testing.T) {
		msg := &ws.Message{ID: "6", Action: ws.ActionRepositoryScriptDelete,
			Payload: json.RawMessage(`{"id":"script-1"}`)}
		resp, err := h.wsDeleteRepositoryScript(ctx, msg)
		assertConflict(t, resp, err)
	})
}
