package backendapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/auth/authn"
	authstore "github.com/kandev/kandev/internal/auth/store"
	"github.com/kandev/kandev/internal/common/config"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events/bus"
	mcpscope "github.com/kandev/kandev/internal/mcp/scope"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
	userstore "github.com/kandev/kandev/internal/user/store"
)

// newDisabledAuthService builds an auth service with the feature off, the
// pre-auth single-user state.
func newDisabledAuthService(t *testing.T) *auth.Service {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.New(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: &config.Config{}, Store: st, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	return svc
}

// newEnabledAuthService builds an auth service in ModeEnabled (features.auth
// on + an admin identity exists) over an in-memory store pair — the state the
// plugin SSO bridge requires.
func newEnabledAuthService(t *testing.T, cfg *config.Config) *auth.Service {
	t.Helper()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// A shared in-memory database exists per connection. Keep this fixture on
	// one connection so concurrent handler tests see one schema.
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.New(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: st, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	if _, _, err := svc.Setup(context.Background(), "admin@x.dev", "adminpass123", "Admin", "", ""); err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if svc.Mode() != auth.ModeEnabled {
		t.Fatalf("mode = %s, want enabled", svc.Mode())
	}
	return svc
}

func newEnabledSSOTestAuthService(t *testing.T, cfg *config.Config) *auth.Service {
	t.Helper()
	conn := openSSOTestDatabase(t)
	users, cleanup, err := userstore.Provide(conn, conn)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	st, err := authstore.NewWithLatestSSOSchema(conn, conn)
	if err != nil {
		t.Fatalf("auth store: %v", err)
	}
	svc, err := auth.NewService(context.Background(), auth.Deps{Cfg: cfg, Store: st, Users: users})
	if err != nil {
		t.Fatalf("auth service: %v", err)
	}
	if _, _, err := svc.Setup(context.Background(), "admin@x.dev", "adminpass123", "Admin", "", ""); err != nil {
		t.Fatalf("setup admin: %v", err)
	}
	if svc.Mode() != auth.ModeEnabled {
		t.Fatalf("mode = %s, want enabled", svc.Mode())
	}
	return svc
}

func TestProductionSSOModeAcceptsLegacyAndRefusesActive(t *testing.T) {
	for _, engine := range []string{"sqlite", "postgres"} {
		for _, version := range []int{1, 2, 3} {
			t.Run(fmt.Sprintf("%s/auth-v%d", engine, version), func(t *testing.T) {
				t.Setenv("KANDEV_SSO_TEST_ENGINE", engine)
				conn := openSSOTestDatabase(t)
				store, err := authstore.New(conn, conn)
				if err != nil {
					t.Fatal(err)
				}
				if version > 1 {
					tx, err := conn.BeginTxx(context.Background(), nil)
					if err != nil {
						t.Fatal(err)
					}
					if err := authstore.PrepareSSOSchemaInTransaction(context.Background(), tx, version); err != nil {
						_ = tx.Rollback()
						t.Fatalf("prepare auth v%d: %v", version, err)
					}
					if err := tx.Commit(); err != nil {
						t.Fatal(err)
					}
					store, err = authstore.New(conn, conn)
					if err != nil {
						t.Fatalf("reopen auth v%d: %v", version, err)
					}
				}
				if err := validateProductionSSOMode(context.Background(), store); err != nil {
					t.Fatalf("legacy mode on auth v%d: %v", version, err)
				}
				if _, err := conn.Exec(`UPDATE auth_sso_mode SET mode = 'active' WHERE id = 1`); err != nil {
					t.Fatal(err)
				}
				if err := validateProductionSSOMode(context.Background(), store); err == nil {
					t.Fatalf("active mode on auth v%d must be refused by production startup", version)
				}
			})
		}
	}
}

func TestValidateSSOStoragePair(t *testing.T) {
	for _, profile := range []struct {
		authVersion  int
		grantVersion int
		wantErr      bool
	}{
		{authVersion: 1, grantVersion: 1},
		{authVersion: 2, grantVersion: 2},
		{authVersion: 3, grantVersion: 2},
		{authVersion: 1, grantVersion: 2, wantErr: true},
		{authVersion: 2, grantVersion: 1, wantErr: true},
		{authVersion: 3, grantVersion: 1, wantErr: true},
		{authVersion: 3, grantVersion: 3, wantErr: true},
		{authVersion: 0, grantVersion: 0, wantErr: true},
		{authVersion: 99, grantVersion: 2, wantErr: true},
	} {
		err := validateSSOStoragePair(profile.authVersion, profile.grantVersion)
		if (err != nil) != profile.wantErr {
			t.Errorf("pair %d/%d error=%v, wantErr=%v", profile.authVersion, profile.grantVersion, err, profile.wantErr)
		}
	}
}

// ssoBridgeCookieNames runs the real pluginSSOBridge LoginExternal on a Gin
// context whose request Host carries the given host, and returns the session
// cookie names set on the response.
func ssoBridgeCookieNames(t *testing.T, svc *auth.Service, host string) []string {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/plugins/p/webhooks/cb", nil)
	c.Request.Host = host

	bridge := pluginSSOBridge{auth: svc}
	if err := bridge.LoginExternal(c, "oidc:iss", "sub-1", "alice@x.dev", "Alice"); err != nil {
		t.Fatalf("LoginExternal: %v", err)
	}
	var names []string
	for _, cookie := range rec.Result().Cookies() {
		names = append(names, cookie.Name)
	}
	return names
}

// TestPluginSSOBridgeSetsScopedSessionCookie drives the REAL bridge
// (backendapp/auth.go), not the plugins-package fake: LoginExternal on a Gin
// request Host 127.0.0.1:8443 must set kandev_session_8443. A stale bridge
// call to b.auth.CookieName() would pass resolver tests while emitting the
// plain name for ported SSO.
func TestPluginSSOBridgeSetsScopedSessionCookie(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc := newEnabledSSOTestAuthService(t, cfg)

	names := ssoBridgeCookieNames(t, svc, "127.0.0.1:8443")
	if len(names) != 1 || names[0] != "kandev_session_8443" {
		t.Fatalf("SSO Set-Cookie names = %v, want exactly [kandev_session_8443]", names)
	}
}

// TestPluginSSOBridgeCustomCookieNameVerbatim pins the custom-name contract
// through the real bridge: a configured auth.cookieName is set verbatim on a
// ported Host (never suffixed).
func TestPluginSSOBridgeCustomCookieNameVerbatim(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	cfg.Auth.CookieName = "sso_session"
	svc := newEnabledSSOTestAuthService(t, cfg)

	names := ssoBridgeCookieNames(t, svc, "127.0.0.1:8443")
	if len(names) != 1 || names[0] != "sso_session" {
		t.Fatalf("SSO Set-Cookie names = %v, want exactly [sso_session]", names)
	}
}

// TestPluginSSOBridgeDefaultPortPlainName pins the no-port branch through the
// real bridge: a default-port Host keeps the plain base name.
func TestPluginSSOBridgeDefaultPortPlainName(t *testing.T) {
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	svc := newEnabledSSOTestAuthService(t, cfg)

	names := ssoBridgeCookieNames(t, svc, "example.com")
	if len(names) != 1 || names[0] != "kandev_session" {
		t.Fatalf("SSO Set-Cookie names = %v, want exactly [kandev_session]", names)
	}
}

// newRunSubscriptionCheckHarness builds a task service, task repository, and
// office repository over one shared SQLite database, the same pairing
// gatewayAuthPolicy wires in production. WO-02 round 2's runSubscriptionCheck
// tests seed agent profiles and runs against it; round 3 also seeds owned
// workspaces via the returned task repository to drive real ownership
// decisions instead of the unscoped-caller shortcut.
func newRunSubscriptionCheckHarness(t *testing.T) (*taskservice.Service, *sqliterepo.Repository, *officesqlite.Repository) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "run-subscribe.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	database := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = database.Close() })
	taskRepo, cleanup, err := repository.Provide(database, database, nil)
	if err != nil {
		t.Fatalf("task repository: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	// agents/agent_profiles live in the settings store; officeRepo's runs
	// queue (GetRunWorkspaceID) joins against them.
	if _, _, err := settingsstore.Provide(database, database, nil); err != nil {
		t.Fatalf("settings store: %v", err)
	}
	officeRepo, err := officesqlite.NewWithDB(database, database, nil)
	if err != nil {
		t.Fatalf("office repository: %v", err)
	}
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	taskSvc := taskservice.NewService(taskservice.Repos{
		Workspaces:       taskRepo,
		Tasks:            taskRepo,
		TaskRepos:        taskRepo,
		Workflows:        taskRepo,
		Messages:         taskRepo,
		Turns:            taskRepo,
		Sessions:         taskRepo,
		GitSnapshots:     taskRepo,
		RepoEntities:     taskRepo,
		Executors:        taskRepo,
		Environments:     taskRepo,
		TaskEnvironments: taskRepo,
		Reviews:          taskRepo,
		ResourceCleanups: taskRepo,
	}, bus.NewMemoryEventBus(log), log, taskservice.RepositoryDiscoveryConfig{})
	return taskSvc, taskRepo, officeRepo
}

// seedOwnedWorkspace creates a real workspace row owned by ownerID and
// returns its id. Driven through taskSvc.CreateWorkspace on an identity-free
// context so the request-body OwnerID is honored (callerScope returns
// unscoped, exactly the "internal caller" path CreateWorkspace documents) --
// this seeds a real workspaces row rather than hand-writing SQL, so it stays
// correct if the schema changes.
func seedOwnedWorkspace(t *testing.T, taskSvc *taskservice.Service, ownerID string) string {
	t.Helper()
	workspace, err := taskSvc.CreateWorkspace(context.Background(), &taskservice.CreateWorkspaceRequest{
		Name:    "ws-" + ownerID,
		OwnerID: ownerID,
	})
	if err != nil {
		t.Fatalf("seed workspace owned by %q: %v", ownerID, err)
	}
	return workspace.ID
}

// seedRunForWorkspace inserts an agent + agent profile scoped to
// workspaceID (empty string reproduces an ordinary, non-Office Kanban agent
// profile — schema default, never backfilled) and a run against it,
// returning the run id.
func seedRunForWorkspace(t *testing.T, officeRepo *officesqlite.Repository, workspaceID string) string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	agentID := "agent-" + workspaceID
	if workspaceID == "" {
		agentID = "agent-unscoped"
	}
	if _, err := officeRepo.ExecRaw(ctx, `INSERT INTO agents
		(id, name, workspace_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		agentID, agentID, workspaceID, now, now); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	if _, err := officeRepo.ExecRaw(ctx, `INSERT INTO agent_profiles
		(id, agent_id, name, agent_display_name, workspace_id, role, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, '', ?, ?)`,
		agentID, agentID, "name", "display", workspaceID, now, now); err != nil {
		t.Fatalf("seed agent profile: %v", err)
	}
	runID := "run-" + agentID
	if err := officeRepo.CreateRun(ctx, &runsmodels.Run{
		ID:             runID,
		AgentProfileID: agentID,
		Reason:         "task_assigned",
		Status:         runsmodels.RunStatus("queued"),
		CoalescedCount: 1,
	}); err != nil {
		t.Fatalf("seed run: %v", err)
	}
	return runID
}

// TestRunSubscriptionCheckDeniesEmptyResolvedWorkspace pins WO-02 round 2's
// FINDING R1-1 fix: an ordinary (non-Office) Kanban agent profile resolves
// to workspace_id=” via GetRunWorkspaceID, which used to fall into
// AuthorizeWorkspaceAccess's unconditional-allow branch (workspaceID == ""
// => nil). The hook must deny outright instead of delegating — this is the
// dominant class of runs (workflow-engine queue_run against ordinary Kanban
// agent profiles), not an edge case.
func TestRunSubscriptionCheckDeniesEmptyResolvedWorkspace(t *testing.T) {
	taskSvc, _, officeRepo := newRunSubscriptionCheckHarness(t)
	runID := seedRunForWorkspace(t, officeRepo, "")

	check := runSubscriptionCheck(taskSvc, officeRepo)
	if err := check(context.Background(), runID); err == nil {
		t.Fatal("runSubscriptionCheck(empty workspace) = nil, want a denial error")
	}
}

// TestRunSubscriptionCheckAllowsResolvedWorkspace drives runSubscriptionCheck
// with the real WORKSPACE OWNER's scoped identity against a real owned
// workspace row, so the allow comes from AuthorizeWorkspaceAccess actually
// reading the workspace and matching OwnerID -- not from callerScope's
// unscoped short-circuit (authorizeWorkspaceID returns nil before ever
// reading the row when the context carries no identity, which made the
// original version of this test pass even with `return nil` substituted for
// AuthorizeWorkspaceAccess; see REVIEW ROUND 2 FINDING B2-1).
func TestRunSubscriptionCheckAllowsResolvedWorkspace(t *testing.T) {
	taskSvc, _, officeRepo := newRunSubscriptionCheckHarness(t)
	ownerID := "user-owner"
	workspaceID := seedOwnedWorkspace(t, taskSvc, ownerID)
	runID := seedRunForWorkspace(t, officeRepo, workspaceID)

	check := runSubscriptionCheck(taskSvc, officeRepo)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: ownerID, Role: authn.RoleMember})
	if err := check(ctx, runID); err != nil {
		t.Fatalf("runSubscriptionCheck(owner) = %v, want nil", err)
	}
}

// TestRunSubscriptionCheckDeniesForeignWorkspaceOwner is the ownership-denial
// half of B2-1's fix and directly verifies the card's own SCOPE item 4 ("a
// subscribe for a run the caller does not own must be refused") against the
// real runSubscriptionCheck -- the only existing foreign-owner coverage
// (gateway TestSubscriptionChecksDenyForeignTopics) exercises a hand-written
// fake Run hook, not this one.
func TestRunSubscriptionCheckDeniesForeignWorkspaceOwner(t *testing.T) {
	taskSvc, _, officeRepo := newRunSubscriptionCheckHarness(t)
	workspaceID := seedOwnedWorkspace(t, taskSvc, "user-owner")
	runID := seedRunForWorkspace(t, officeRepo, workspaceID)

	check := runSubscriptionCheck(taskSvc, officeRepo)
	ctx := authn.WithIdentity(context.Background(), authn.Identity{UserID: "user-other", Role: authn.RoleMember})
	if err := check(ctx, runID); err == nil {
		t.Fatal("runSubscriptionCheck(foreign owner) = nil, want a denial error")
	}
}

// TestRunSubscriptionCheckDeniesWhenOfficeRepoNil pins FINDING R1-2: the
// nil-officeRepo guard must fail closed, not open. Not reachable in the
// shipped binary (repos.Office is never nil), but the wrong default for a
// security check.
func TestRunSubscriptionCheckDeniesWhenOfficeRepoNil(t *testing.T) {
	taskSvc, _, _ := newRunSubscriptionCheckHarness(t)

	check := runSubscriptionCheck(taskSvc, nil)
	if err := check(context.Background(), "any-run"); err == nil {
		t.Fatal("runSubscriptionCheck(nil officeRepo) = nil, want a denial error")
	}
}

// TestGatewayAuthPolicyWiresRunSubscriptionCheck pins the production wiring
// site itself (auth.go's Subscriptions.Run: runSubscriptionCheck(...)),
// which nothing previously asserted: deleting that one line left every
// runSubscriptionCheck/gateway test green (B2-1). Scoped to the Run hook
// only, per the routing message -- Task/Session have no precedent test
// either and are not part of this card.
//
// Beyond the nil check, it also invokes the wired hook against a real
// empty-workspace run and asserts a denial -- this additionally catches a
// no-op substitution (e.g. `func(context.Context, string) error { return
// nil }`) that a bare non-nil assertion would miss.
func TestGatewayAuthPolicyWiresRunSubscriptionCheck(t *testing.T) {
	taskSvc, taskRepo, officeRepo := newRunSubscriptionCheckHarness(t)
	cfg := &config.Config{}
	cfg.Features.Auth = true
	cfg.Auth.SessionTTLHours = 720
	authSvc := newEnabledAuthService(t, cfg)

	policy := gatewayAuthPolicy(authSvc, taskSvc, taskRepo, officeRepo)
	if policy.Subscriptions.Run == nil {
		t.Fatal("gatewayAuthPolicy(...).Subscriptions.Run = nil, want runSubscriptionCheck wired")
	}

	runID := seedRunForWorkspace(t, officeRepo, "")
	if err := policy.Subscriptions.Run(context.Background(), runID); err == nil {
		t.Fatal("gatewayAuthPolicy(...).Subscriptions.Run(empty workspace) = nil, want a denial error")
	}
}

type fakeCollaborationLookup struct {
	task       *models.Task
	session    *models.TaskSession
	workspace  *models.Workspace
	grant      *models.WorkspaceCollaborationGrant
	grantErr   error
	sessionErr error
}

func (f *fakeCollaborationLookup) GetTask(context.Context, string) (*models.Task, error) {
	return f.task, nil
}

func (f *fakeCollaborationLookup) GetTaskSession(context.Context, string) (*models.TaskSession, error) {
	return f.session, f.sessionErr
}

func (f *fakeCollaborationLookup) GetWorkspace(context.Context, string) (*models.Workspace, error) {
	return f.workspace, nil
}

func (f *fakeCollaborationLookup) GetWorkspaceCollaborationGrant(context.Context, string, string, string) (*models.WorkspaceCollaborationGrant, error) {
	return f.grant, f.grantErr
}

func collaborationTestBoundary(enabled bool, grant *models.WorkspaceCollaborationGrant) (*workspaceCollaborationBoundary, context.Context) {
	lookup := &fakeCollaborationLookup{
		task:      &models.Task{ID: "caller-task", WorkspaceID: "source-ws"},
		session:   &models.TaskSession{ID: "caller-session", TaskID: "caller-task"},
		workspace: &models.Workspace{ID: "source-ws"},
		grant:     grant,
	}
	boundary := &workspaceCollaborationBoundary{enabled: enabled, store: lookup}
	ctx := mcpscope.WithPrincipal(context.Background(), mcpscope.Principal{
		WorkspaceID: "source-ws", CallerTaskID: "caller-task", CallerSessionID: "caller-session",
	})
	return boundary, ctx
}

func TestWorkspaceCollaborationDisabledAndNativeCallersKeepReach(t *testing.T) {
	boundary, ctx := collaborationTestBoundary(false, nil)
	require.NoError(t, boundary.Authorize(ctx, "target-ws", models.CollaborationControl))
	require.NoError(t, boundary.Authorize(context.Background(), "target-ws", models.CollaborationRead))

	boundary, ctx = collaborationTestBoundary(true, nil)
	require.NoError(t, boundary.Authorize(context.Background(), "target-ws", models.CollaborationControl))
	require.NoError(t, boundary.Authorize(ctx, "source-ws", models.CollaborationControl))
}

func TestWorkspaceCollaborationGrantsAreIndependent(t *testing.T) {
	boundary, ctx := collaborationTestBoundary(true, &models.WorkspaceCollaborationGrant{Read: true, Report: true})
	require.NoError(t, boundary.Authorize(ctx, "target-ws", models.CollaborationRead))
	require.NoError(t, boundary.Authorize(ctx, "target-ws", models.CollaborationReport))
	require.True(t, taskservice.IsForbidden(boundary.Authorize(ctx, "target-ws", models.CollaborationPrompt)))
	require.True(t, taskservice.IsForbidden(boundary.Authorize(ctx, "target-ws", models.CollaborationControl)))
}

func TestWorkspaceCollaborationFailsClosed(t *testing.T) {
	boundary, ctx := collaborationTestBoundary(true, nil)
	require.True(t, taskservice.IsForbidden(boundary.Authorize(ctx, "target-ws", models.CollaborationRead)))

	lookup := boundary.store.(*fakeCollaborationLookup)
	lookup.grantErr = errors.New("store unavailable")
	require.ErrorIs(t, boundary.Authorize(ctx, "target-ws", models.CollaborationRead), taskservice.ErrWorkspaceCollaborationUnavailable)

	lookup = &fakeCollaborationLookup{
		task:    &models.Task{ID: "caller-task", WorkspaceID: "source-ws"},
		session: &models.TaskSession{ID: "caller-session", TaskID: "other-task"},
	}
	boundary = &workspaceCollaborationBoundary{enabled: true, store: lookup}
	require.ErrorIs(t, boundary.Authorize(ctx, "target-ws", models.CollaborationRead), taskservice.ErrWorkspaceCollaborationUnavailable)

	lookup.session = &models.TaskSession{ID: "caller-session", TaskID: "caller-task"}
	lookup.sessionErr = errors.New("session unavailable")
	require.ErrorIs(t, boundary.Authorize(ctx, "target-ws", models.CollaborationRead), taskservice.ErrWorkspaceCollaborationUnavailable)
}

func TestWorkspaceCollaborationPluginCallRequiresConversationCaller(t *testing.T) {
	boundary, ctx := collaborationTestBoundary(true, nil)
	require.NoError(t, boundary.validatePluginCall(context.Background(), false))
	require.Error(t, boundary.validatePluginCall(context.Background(), true))
	require.NoError(t, boundary.validatePluginCall(ctx, true))
	require.NoError(t, boundary.validatePluginCall(ctx, false))
}
