package backendapp

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/db"
	officemodels "github.com/kandev/kandev/internal/office/models"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	taskrepo "github.com/kandev/kandev/internal/task/repository"
)

func TestOfficeAppsSwitchSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "office-switch.db")
	open := func() (*sqlx.DB, func()) {
		raw, err := db.OpenSQLite(path)
		require.NoError(t, err)
		conn := sqlx.NewDb(raw, "sqlite3")
		return conn, func() { require.NoError(t, conn.Close()) }
	}

	first, closeFirst := open()
	repo, cleanup, err := taskrepo.Provide(first, first, nil)
	require.NoError(t, err)
	for _, id := range []string{"ws-off", "ws-on", "ws-broken"} {
		require.NoError(t, repo.CreateWorkspace(ctx, &taskmodels.Workspace{ID: id, Name: id}))
	}
	resumed := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	_, err = first.Exec(`UPDATE workspaces SET app_preferences = ? WHERE id = 'ws-off'`,
		`{"enabled":{"office":false}}`)
	require.NoError(t, err)
	_, err = first.Exec(`UPDATE workspaces SET app_preferences = ? WHERE id = 'ws-on'`,
		`{"enabled":{"office":true},"office_resumed_at":"2026-12-30T12:00:00Z"}`)
	require.NoError(t, err)
	_, err = first.Exec(`UPDATE workspaces SET app_preferences = 'not json' WHERE id = 'ws-broken'`)
	require.NoError(t, err)
	require.NoError(t, cleanup())
	closeFirst()

	second, closeSecond := open()
	defer closeSecond()
	restarted, restartedCleanup, err := taskrepo.Provide(second, second, nil)
	require.NoError(t, err)
	defer func() { require.NoError(t, restartedCleanup()) }()

	off, err := restarted.OfficeApp(ctx, "ws-off")
	require.NoError(t, err)
	require.True(t, off.Off)
	on, err := restarted.OfficeApp(ctx, "ws-on")
	require.NoError(t, err)
	require.False(t, on.Off)
	require.True(t, on.ResumedAt.Equal(resumed))
	missing, err := restarted.OfficeApp(ctx, "ws-missing")
	require.NoError(t, err)
	require.False(t, missing.Off)
	_, err = restarted.OfficeApp(ctx, "ws-broken")
	require.Error(t, err)

	ids, err := restarted.OfficeOffWorkspaceIDs(ctx)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"ws-off", "ws-broken"}, ids)
}

type staticOfficeGate struct{ off string }

func (g staticOfficeGate) OfficeApp(_ context.Context, id string) (taskmodels.OfficeApp, error) {
	return taskmodels.OfficeApp{Off: id == g.off}, nil
}

func (g staticOfficeGate) OfficeOffWorkspaceIDs(context.Context) ([]string, error) {
	return []string{g.off}, nil
}

func TestOfficeAppsHeartbeatStopsOnlyForOffWorkspace(t *testing.T) {
	repo, _ := newTestOfficeRepoForCron(t)
	ctx := context.Background()
	runtime := &heartbeatAgentRuntime{office: repo, officeApps: staticOfficeGate{off: "ws-off"}}
	for _, ws := range []string{"ws-off", "ws-on"} {
		require.NoError(t, repo.CreateAgentInstance(ctx, &officemodels.AgentInstance{
			ID: "agent-" + ws, WorkspaceID: ws, Name: ws,
			Role: officemodels.AgentRoleWorker, Status: officemodels.AgentStatusIdle,
		}))
	}

	allowed, err := runtime.AllowFire(ctx, "agent-ws-off", time.Now().UTC())
	require.NoError(t, err)
	require.False(t, allowed)
	allowed, err = runtime.AllowFire(ctx, "agent-ws-on", time.Now().UTC())
	require.NoError(t, err)
	require.True(t, allowed)
}
