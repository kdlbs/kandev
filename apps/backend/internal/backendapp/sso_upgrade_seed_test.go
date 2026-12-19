package backendapp

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/kandev/kandev/internal/auth"
	"github.com/kandev/kandev/internal/persistence/requiredstores"
	pluginmanifest "github.com/kandev/kandev/internal/plugins/manifest"
	pluginstore "github.com/kandev/kandev/internal/plugins/store"
	usermodels "github.com/kandev/kandev/internal/user/models"
)

const (
	ssoSeedAdminUserID   = "seed-user-admin"
	ssoSeedMemberUserID  = "seed-user-member"
	ssoSeedDisabledID    = "seed-user-disabled"
	ssoSeedLegacyUserID  = "seed-user-legacy"
	ssoSeedForeignUserID = "seed-user-org-b"
	ssoSeedValidSession  = "seed-valid-admin-session-token"
	ssoSeedExpiredSess   = "seed-expired-admin-session-token"
	ssoSeedDisabledSess  = "seed-disabled-user-session-token"
	ssoSeedRevokedSess   = "seed-revoked-admin-session-token"
	ssoSeedValidPAT      = "kandev_pat_12345678_seedvalidpatsecret000000000000000000000000000"
	ssoSeedExpiredPAT    = "kandev_pat_deadbeef_seedexpiredpatsecret00000000000000000000000000"
	ssoSeedDisabledPAT   = "kandev_pat_cafebabe_seeddisabledpatsecret0000000000000000000000000"
	ssoSeedRevokedPAT    = "kandev_pat_00000000_seedrevokedpatsecret00000000000000000000000000"
	ssoLegacyProvider    = "oidc:legacy-issuer"
	ssoLegacySubject     = "legacy-subject"
)

func (target *ssoUpgradeTarget) seed(t *testing.T, cell ssoUpgradeCell) {
	t.Helper()
	raw := target.rawDB(t)
	tx, err := raw.Beginx()
	require.NoError(t, err)
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	insert := func(table string, row map[string]any) {
		t.Helper()
		columns := make([]string, 0, len(row))
		for column := range row {
			columns = append(columns, column)
		}
		sort.Strings(columns)
		quoted := make([]string, len(columns))
		placeholders := make([]string, len(columns))
		values := make([]any, len(columns))
		for index, column := range columns {
			quoted[index] = quoteSQLIdentifier(column)
			placeholders[index] = "?"
			values[index] = row[column]
		}
		query := tx.Rebind(`INSERT INTO ` + quoteSQLIdentifier(table) + ` (` + strings.Join(quoted, ", ") +
			`) VALUES (` + strings.Join(placeholders, ", ") + `)`)
		if _, err := tx.ExecContext(context.Background(), query, values...); err != nil {
			t.Fatalf("seed %s: %v", table, err)
		}
	}
	passwordHash := ssoHashPassword(t, ssoUpgradeSeedPassword)
	orgA, orgB := "", ""
	if cell.Mode.MultiTenancy {
		orgA, orgB = "seed-org-a", "seed-org-b"
	}
	ts := ssoSeedTime()
	// Pre-auth default singleton plus populated active, disabled and external accounts.
	insert("users", map[string]any{
		"id": "default-user", "email": "default@kandev.local", "display_name": "Default", "role": string(usermodels.RoleAdmin),
		"org_id": orgA, "is_operator": 0, "status": string(usermodels.StatusActive), "settings": "{}",
		"settings_revision": 0, "created_at": ts, "updated_at": ts,
	})
	for _, row := range []map[string]any{
		ssoSeedUserRow(ssoSeedAdminUserID, "admin@example.test", string(usermodels.RoleAdmin), string(usermodels.StatusActive), orgA, cell.Mode.MultiTenancy),
		ssoSeedUserRow(ssoSeedMemberUserID, "member@example.test", string(usermodels.RoleMember), string(usermodels.StatusActive), orgA, false),
		ssoSeedUserRow(ssoSeedDisabledID, "disabled@example.test", string(usermodels.RoleMember), string(usermodels.StatusDisabled), orgA, false),
		ssoSeedUserRow(ssoSeedLegacyUserID, "legacy@example.test", string(usermodels.RoleMember), string(usermodels.StatusActive), orgA, false),
		ssoSeedUserRow(ssoSeedForeignUserID, "foreign@example.test", string(usermodels.RoleMember), string(usermodels.StatusActive), orgB, false),
	} {
		insert("users", row)
	}
	for _, identity := range []struct{ id, userID, provider, subject, email string }{
		{"seed-id-local-admin", ssoSeedAdminUserID, "local", "admin@example.test", ""},
		{"seed-id-local-member", ssoSeedMemberUserID, "local", "member@example.test", ""},
		{"seed-id-local-disabled", ssoSeedDisabledID, "local", "disabled@example.test", ""},
		{"seed-id-local-foreign", ssoSeedForeignUserID, "local", "foreign@example.test", ""},
	} {
		insert("auth_identities", map[string]any{
			"id": identity.id, "user_id": identity.userID, "provider": identity.provider,
			"subject": identity.subject, "password_hash": passwordHash, "created_at": ts, "updated_at": ts,
		})
	}
	insert("auth_identities", map[string]any{
		"id": "seed-id-external-legacy", "user_id": ssoSeedLegacyUserID,
		"provider": ssoLegacyProvider, "subject": ssoLegacySubject, "password_hash": "",
		"created_at": ts, "updated_at": ts,
	})
	insert("auth_sessions", map[string]any{
		"id": "seed-session-valid", "user_id": ssoSeedAdminUserID, "token_sha256": auth.HashToken(ssoSeedValidSession),
		"created_at": ts, "expires_at": ts.AddDate(10, 0, 0), "last_seen_at": ts, "user_agent": "seed", "ip": "127.0.0.1",
	})
	insert("auth_sessions", map[string]any{
		"id": "seed-session-expired", "user_id": ssoSeedAdminUserID, "token_sha256": auth.HashToken(ssoSeedExpiredSess),
		"created_at": ts, "expires_at": ts.AddDate(-1, 0, 0), "last_seen_at": ts.AddDate(-1, 0, 0), "user_agent": "seed", "ip": "127.0.0.1",
	})
	insert("auth_sessions", map[string]any{
		"id": "seed-session-disabled", "user_id": ssoSeedDisabledID, "token_sha256": auth.HashToken(ssoSeedDisabledSess),
		"created_at": ts, "expires_at": ts.AddDate(10, 0, 0), "last_seen_at": ts, "user_agent": "seed", "ip": "127.0.0.1",
	})
	insert("auth_sessions", map[string]any{
		"id": "seed-session-revoked", "user_id": ssoSeedAdminUserID, "token_sha256": auth.HashToken(ssoSeedRevokedSess),
		"created_at": ts, "expires_at": ts.AddDate(10, 0, 0), "last_seen_at": ts, "user_agent": "seed", "ip": "127.0.0.1",
	})
	insert("auth_api_tokens", map[string]any{
		"id": "seed-pat-valid", "user_id": ssoSeedAdminUserID, "name": "seed valid", "prefix": "12345678",
		"token_sha256": auth.HashToken(ssoSeedValidPAT), "created_at": ts, "last_used_at": nil, "expires_at": ts.AddDate(10, 0, 0),
	})
	insert("auth_api_tokens", map[string]any{
		"id": "seed-pat-expired", "user_id": ssoSeedMemberUserID, "name": "seed expired", "prefix": "deadbeef",
		"token_sha256": auth.HashToken(ssoSeedExpiredPAT), "created_at": ts, "last_used_at": nil, "expires_at": ts.AddDate(-1, 0, 0),
	})
	insert("auth_api_tokens", map[string]any{
		"id": "seed-pat-disabled", "user_id": ssoSeedDisabledID, "name": "seed disabled", "prefix": "cafebabe",
		"token_sha256": auth.HashToken(ssoSeedDisabledPAT), "created_at": ts, "last_used_at": nil, "expires_at": ts.AddDate(10, 0, 0),
	})
	insert("auth_api_tokens", map[string]any{
		"id": "seed-pat-revoked", "user_id": ssoSeedAdminUserID, "name": "seed revoked", "prefix": "00000000",
		"token_sha256": auth.HashToken(ssoSeedRevokedPAT), "created_at": ts, "last_used_at": nil, "expires_at": ts.AddDate(10, 0, 0),
	})
	insert("agent_delivery_retention_state", map[string]any{
		"id": 1, "format_version": 1, "updated_at": ts,
	})
	insert("settings", map[string]any{"key": "seed.setting.theme", "value": "dark", "updated_at": ts})
	insert("settings", map[string]any{"key": "seed.setting.workspace_order", "value": "manual", "updated_at": ts})
	if cell.Mode.UsageHistory {
		var priorCursorRows int
		require.NoError(t, tx.GetContext(context.Background(), &priorCursorRows, `SELECT COUNT(*) FROM usage_history_migration_state`))
		require.Zero(t, priorCursorRows, "pinned historical usage-history cursor fixture starts empty")
		for _, cursor := range []struct{ key, highWater string }{
			{key: "source-adoption"}, {key: "native", highWater: "0"}, {key: "measurements"}, {key: "buckets"},
		} {
			insert("usage_history_migration_state", map[string]any{
				"source_key": cursor.key, "high_water": cursor.highWater, "last_key": "", "complete": 1,
				"updated_at": ts,
			})
		}
	}

	sharedUnit, childUnit := "seed-unit-shared-global", "seed-unit-child-global"
	if cell.Mode.MultiTenancy {
		insert("orgs", map[string]any{
			"id": orgA, "name": "Organization A", "slug": "organization-a", "status": "active",
			"is_default": 1, "created_at": ts, "updated_at": ts,
		})
		insert("orgs", map[string]any{
			"id": orgB, "name": "Organization B", "slug": "organization-b", "status": "suspended",
			"is_default": 0, "created_at": ts, "updated_at": ts,
		})
		insert("org_units", map[string]any{
			"id": "seed-unit-root-a", "org_id": orgA, "parent_id": "", "kind": "root",
			"owner_user_id": "", "name": "Organization A", "path": "/seed-unit-root-a/", "created_at": ts, "updated_at": ts,
		})
		insert("org_units", map[string]any{
			"id": "seed-unit-root-b", "org_id": orgB, "parent_id": "", "kind": "root",
			"owner_user_id": "", "name": "Organization B", "path": "/seed-unit-root-b/", "created_at": ts, "updated_at": ts,
		})
		sharedUnit, childUnit = "seed-unit-shared-a", "seed-unit-child-a"
		insert("org_units", map[string]any{
			"id": sharedUnit, "org_id": orgA, "parent_id": "seed-unit-root-a", "kind": "standard",
			"owner_user_id": "", "name": "Shared", "path": "/seed-unit-root-a/seed-unit-shared-a/", "created_at": ts, "updated_at": ts,
		})
		insert("org_units", map[string]any{
			"id": childUnit, "org_id": orgA, "parent_id": sharedUnit, "kind": "standard",
			"owner_user_id": "", "name": "Child", "path": "/seed-unit-root-a/seed-unit-shared-a/seed-unit-child-a/", "created_at": ts, "updated_at": ts,
		})
	} else {
		insert("org_units", map[string]any{
			"id": "seed-unit-root-global", "org_id": "", "parent_id": "", "kind": "root",
			"owner_user_id": "", "name": "Global", "path": "/seed-unit-root-global/", "created_at": ts, "updated_at": ts,
		})
		insert("org_units", map[string]any{
			"id": sharedUnit, "org_id": "", "parent_id": "seed-unit-root-global", "kind": "standard",
			"owner_user_id": "", "name": "Shared", "path": "/seed-unit-root-global/seed-unit-shared-global/", "created_at": ts, "updated_at": ts,
		})
		insert("org_units", map[string]any{
			"id": childUnit, "org_id": "", "parent_id": sharedUnit, "kind": "standard",
			"owner_user_id": "", "name": "Child", "path": "/seed-unit-root-global/seed-unit-shared-global/seed-unit-child-global/", "created_at": ts, "updated_at": ts,
		})
	}
	insert("unit_members", map[string]any{
		"unit_id": sharedUnit, "user_id": ssoSeedMemberUserID, "role": "viewer", "added_by": "seed", "created_at": ts,
	})
	insert("unit_members", map[string]any{
		"unit_id": childUnit, "user_id": ssoSeedMemberUserID, "role": "collaborator", "added_by": "seed", "created_at": ts,
	})
	insert("workspaces", map[string]any{
		"id": "seed-workspace-shared", "name": "Shared", "description": "seed shared workspace",
		"owner_id": ssoSeedAdminUserID, "org_id": orgA, "unit_id": sharedUnit, "created_at": ts, "updated_at": ts,
	})
	insert("workspaces", map[string]any{
		"id": "seed-workspace-child", "name": "Child", "description": "seed child workspace",
		"owner_id": ssoSeedAdminUserID, "org_id": orgA, "unit_id": childUnit, "created_at": ts, "updated_at": ts,
	})
	insert("workspaces", map[string]any{
		"id": "seed-workspace-personal", "name": "Personal", "description": "seed personal workspace",
		"owner_id": ssoSeedMemberUserID, "org_id": orgA, "unit_id": "", "created_at": ts, "updated_at": ts,
	})
	insert("workspaces", map[string]any{
		"id": "seed-workspace-foreign", "name": "Foreign", "description": "seed foreign workspace",
		"owner_id": ssoSeedForeignUserID, "org_id": orgB, "unit_id": "", "created_at": ts, "updated_at": ts,
	})
	insert("workspace_members", map[string]any{
		"workspace_id": "seed-workspace-shared", "user_id": ssoSeedMemberUserID, "role": "viewer", "added_by": "seed", "created_at": ts,
	})
	insert("workspace_members", map[string]any{
		"workspace_id": "seed-workspace-shared", "user_id": ssoSeedLegacyUserID, "role": "collaborator", "added_by": "seed", "created_at": ts,
	})
	insert("workflows", map[string]any{
		"id": "seed-workflow", "workspace_id": "seed-workspace-shared", "name": "Seed workflow",
		"description": "prompt", "prompt": "keep", "created_at": ts, "updated_at": ts,
	})
	insert("workflow_steps", map[string]any{
		"id": "seed-step", "workflow_id": "seed-workflow", "name": "Seed step", "position": 0,
		"created_at": ts, "updated_at": ts,
	})
	insert("tasks", map[string]any{
		"id": "seed-task", "workspace_id": "seed-workspace-shared", "workflow_id": "seed-workflow",
		"workflow_step_id": "seed-step", "title": "Seed task", "description": "seed data",
		"created_at": ts, "updated_at": ts,
	})
	insert("task_sessions", map[string]any{
		"id": "seed-session", "task_id": "seed-task", "started_at": ts, "updated_at": ts,
	})
	var priorBackgroundWorkRows int
	require.NoError(t, tx.GetContext(context.Background(), &priorBackgroundWorkRows,
		`SELECT COUNT(*) FROM task_session_background_work`))
	require.Zero(t, priorBackgroundWorkRows, "historical background-work fixture starts empty")
	insert("task_session_background_work", map[string]any{
		"id": "seed-background-work", "task_id": "seed-task", "session_id": "seed-session",
		"kind": "shell", "title": "Seed background command", "state": "completed",
		"output": "seed output", "revision": 1, "created_at": ts, "updated_at": ts,
	})
	insert("task_session_turns", map[string]any{
		"id": "seed-turn", "task_session_id": "seed-session", "task_id": "seed-task",
		"started_at": ts, "created_at": ts, "updated_at": ts,
	})
	insert("task_session_messages", map[string]any{
		"id": "seed-message", "task_session_id": "seed-session", "task_id": "seed-task",
		"turn_id": "seed-turn", "content": "Seed message", "created_at": ts, "updated_at": ts,
	})
	require.NoError(t, tx.Commit())
	committed = true
	if cell.Mode.UsageHistory {
		assertSSOUsageHistoryFixture(t, raw)
	}
	configPath := filepath.Join(target.home, "config.yaml")
	configBytes := []byte(fmt.Sprintf("features:\n  auth: %t\n  multi_tenancy: %t\n  usage_history: %t\n",
		cell.Mode.Auth, cell.Mode.MultiTenancy, cell.Mode.UsageHistory))
	require.NoError(t, os.WriteFile(configPath, configBytes, 0o600))
	if cell.Mode.LegacyPlugin {
		target.seedLegacyPlugin(t)
	}
}

func assertSSOUsageHistoryFixture(t *testing.T, database *sqlx.DB) {
	t.Helper()
	require.NoError(t, validateSSOUsageHistoryFixture(database))
}

func validateSSOUsageHistoryFixture(database *sqlx.DB) error {
	var rows []struct {
		SourceKey string `db:"source_key"`
		HighWater string `db:"high_water"`
		LastKey   string `db:"last_key"`
		Complete  int    `db:"complete"`
	}
	if err := database.SelectContext(context.Background(), &rows,
		`SELECT source_key, high_water, last_key, complete FROM usage_history_migration_state ORDER BY source_key`); err != nil {
		return fmt.Errorf("read usage-history cursors: %w", err)
	}
	expected := []struct {
		SourceKey string `db:"source_key"`
		HighWater string `db:"high_water"`
		LastKey   string `db:"last_key"`
		Complete  int    `db:"complete"`
	}{
		{SourceKey: "buckets", HighWater: "", LastKey: "", Complete: 1},
		{SourceKey: "measurements", HighWater: "", LastKey: "", Complete: 1},
		{SourceKey: "native", HighWater: "0", LastKey: "", Complete: 1},
		{SourceKey: "source-adoption", HighWater: "", LastKey: "", Complete: 1},
	}
	if !reflect.DeepEqual(expected, rows) {
		return fmt.Errorf("usage-history cursor rows changed: got %+v", rows)
	}
	for _, key := range []string{"buckets", "measurements", "native", "source-adoption"} {
		var updatedAt time.Time
		if err := database.GetContext(context.Background(), &updatedAt,
			database.Rebind(`SELECT updated_at FROM usage_history_migration_state WHERE source_key = ?`), key); err != nil {
			return fmt.Errorf("read %s migration cursor timestamp: %w", key, err)
		}
		if !updatedAt.Equal(ssoSeedTime()) {
			return fmt.Errorf("%s migration cursor timestamp = %s, want %s", key, updatedAt, ssoSeedTime())
		}
	}
	var disabledMarker int
	if err := database.GetContext(context.Background(), &disabledMarker,
		`SELECT COUNT(*) FROM usage_history_migration_state WHERE source_key = 'usage-history-disabled'`); err != nil {
		return fmt.Errorf("read disabled usage-history marker: %w", err)
	}
	if disabledMarker != 0 {
		return fmt.Errorf("enabled compatibility fixture has %d disabled-period markers", disabledMarker)
	}
	return nil
}

func (target *ssoUpgradeTarget) seedLegacyPlugin(t *testing.T) {
	t.Helper()
	pluginID := "legacy-sso-plugin"
	version := "1.0.0"
	installPath := filepath.Join(target.home, "plugins", pluginID, version)
	require.NoError(t, os.MkdirAll(filepath.Join(installPath, "server"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(installPath, "server", "plugin"), []byte(legacySSOExecutable), 0o755))
	record := &pluginstore.Record{
		Manifest: pluginmanifest.Manifest{
			ID: pluginID, APIVersion: pluginmanifest.CurrentAPIVersion, Version: version,
			DisplayName: "Legacy SSO Fixture", Capabilities: pluginmanifest.Capabilities{Auth: true},
			Webhooks: []pluginmanifest.Webhook{
				{Key: "initiate", Method: "GET", Access: pluginmanifest.WebhookAccessPublic},
				{Key: "callback", Method: "GET", Access: pluginmanifest.WebhookAccessPublic},
			},
			AuthProviders: []pluginmanifest.AuthProvider{
				{ID: "legacy-oidc", DisplayName: "Legacy OIDC", Initiate: "initiate"},
			},
			Runtime: pluginmanifest.Runtime{
				Type: "binary", Executables: map[string]string{runtime.GOOS + "-" + runtime.GOARCH: "server/plugin"},
			},
		},
		Status: pluginstore.StatusActive, InstallationID: "seed-installation-legacy",
		AgentToolPolicyVersion: "seed-revision-legacy", InstallPath: installPath,
		InstalledAt: ssoSeedTime(),
	}
	data, err := yaml.Marshal(record)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(target.home, "plugins", pluginID+".yml"), data, 0o600))
}

type ssoCellProbes struct {
	Readiness       bool              `json:"readiness"`
	EngineVersion   string            `json:"engine_version"`
	AuthMode        string            `json:"auth_mode"`
	StateMode       string            `json:"state_mode"`
	AdminCount      string            `json:"admin_count"`
	Settings        map[string]string `json:"settings"`
	Logins          map[string]string `json:"logins"`
	Credentials     map[string]string `json:"credentials"`
	IdentityLinks   map[string]string `json:"identity_links"`
	Roles           []string          `json:"roles"`
	ManualGrants    []string          `json:"manual_grants"`
	WorkspaceAccess []string          `json:"workspace_access"`
	SSOProviders    []string          `json:"sso_providers"`
}

func (rt *ssoUpgradeRuntime) probes(t *testing.T, cell ssoUpgradeCell) *ssoCellProbes {
	t.Helper()
	ctx := t.Context()
	state := rt.authSvc.StateFor(ctx, nil)
	report := &ssoCellProbes{
		Settings: map[string]string{}, Logins: map[string]string{},
		Credentials: map[string]string{}, IdentityLinks: map[string]string{},
		AuthMode: string(rt.authSvc.Mode()), StateMode: state.Mode,
	}
	report.Readiness = rt.requireAuthStoreReadiness(t, ctx)
	wantMode := auth.ModeEnabled
	if !cell.Mode.Auth {
		wantMode = auth.ModeDisabled
	}
	require.Equal(t, string(wantMode), report.StateMode, "auth setup state")
	if rt.target.engine == "postgres" {
		require.NoError(t, rt.pool.Writer().QueryRowContext(ctx, `SHOW server_version`).Scan(&report.EngineVersion))
		report.EngineVersion = "postgres:" + report.EngineVersion
	} else {
		require.NoError(t, rt.pool.Writer().QueryRowContext(ctx, `SELECT sqlite_version()`).Scan(&report.EngineVersion))
		report.EngineVersion = "sqlite:" + report.EngineVersion
	}
	count, err := rt.repos.Auth.CountAdminIdentities(ctx)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	report.AdminCount = fmt.Sprintf("%d", count)
	for key, want := range map[string]string{"seed.setting.theme": "dark", "seed.setting.workspace_order": "manual"} {
		value, found, err := rt.repos.SystemSettings.Get(ctx, key)
		require.NoError(t, err)
		require.True(t, found, key)
		require.Equal(t, want, string(value), key)
		report.Settings[key] = string(value)
	}
	rt.probeLogins(t, ctx, cell, report)
	credentialProbes := []struct{ name, kind, token string }{
		{"session-valid", "session", ssoSeedValidSession},
		{"session-expired", "session", ssoSeedExpiredSess},
		{"session-disabled", "session", ssoSeedDisabledSess},
		{"session-revoked", "session", ssoSeedRevokedSess},
		{"session-missing", "session", "seed-missing-session-token"},
		{"pat-valid", "pat", ssoSeedValidPAT},
		{"pat-expired", "pat", ssoSeedExpiredPAT},
		{"pat-disabled", "pat", ssoSeedDisabledPAT},
		{"pat-revoked", "pat", ssoSeedRevokedPAT},
	}
	for _, probe := range credentialProbes {
		if !cell.Mode.Auth {
			report.Credentials[probe.name] = "auth-disabled"
			continue
		}
		identityUserID, ok, err := rt.resolveCredential(ctx, probe.kind, probe.token)
		require.NoError(t, err, probe.name)
		if probe.name == "session-valid" || probe.name == "pat-valid" {
			require.True(t, ok, probe.name)
			require.Equal(t, ssoSeedAdminUserID, identityUserID, probe.name)
			report.Credentials[probe.name] = "ok:" + identityUserID
		} else {
			require.False(t, ok, probe.name)
			require.Empty(t, identityUserID, probe.name)
			report.Credentials[probe.name] = "denied"
		}
	}
	identity, err := rt.repos.Auth.GetIdentityByProviderSubject(ctx, ssoLegacyProvider, ssoLegacySubject)
	require.NoError(t, err)
	require.NotNil(t, identity)
	require.Equal(t, ssoSeedLegacyUserID, identity.UserID)
	report.IdentityLinks["legacy-subject"] = "ok:" + identity.UserID
	users, err := rt.repos.UserAccounts.ListUsers(ctx)
	require.NoError(t, err)
	sort.Slice(users, func(i, j int) bool { return users[i].ID < users[j].ID })
	for _, user := range users {
		report.Roles = append(report.Roles, fmt.Sprintf("%s|%s|%s|%s|%t", user.ID, user.Role, user.Status, user.OrgID, user.IsOperator))
	}
	report.ManualGrants = rt.probeManualGrants(t)
	report.WorkspaceAccess = rt.probeWorkspaceAccess(t, users, cell)
	for _, provider := range rt.pluginSv.SSOProviders() {
		report.SSOProviders = append(report.SSOProviders, provider.ID+"|"+provider.InitiateURL)
	}
	sort.Strings(report.SSOProviders)
	return report
}

func (rt *ssoUpgradeRuntime) requireAuthStoreReadiness(t *testing.T, ctx context.Context) bool {
	t.Helper()
	// This compatibility harness initializes the auth dependency stores but
	// intentionally omits unrelated services such as delivery and storage.
	// Keep the readiness view scoped to auth's persistence dependencies; this
	// does not claim whole-process readiness.
	authStoreDependency := map[string]struct{}{
		"schema-meta": {}, "user": {}, "auth": {}, "auth-hostnames": {}, "organizations": {},
	}
	statuses := make(map[string]requiredstores.Status)
	for _, status := range rt.repos.RequiredStores.Snapshot() {
		statuses[status.ID] = status
	}
	var descriptors []requiredstores.Descriptor
	for _, descriptor := range requiredstores.Catalog() {
		if _, relevant := authStoreDependency[descriptor.ID]; !relevant {
			continue
		}
		status, ok := statuses[descriptor.ID]
		require.True(t, ok, "required auth store %q status", descriptor.ID)
		require.Equal(t, requiredstores.StateHealthy, status.State, "required auth store %q initialization", descriptor.ID)
		descriptors = append(descriptors, descriptor)
	}
	tracker, err := requiredstores.NewTracker(descriptors)
	require.NoError(t, err)
	for _, descriptor := range descriptors {
		// Carry initialization evidence forward from the live runtime tracker.
		// The production Health.Check below performs a fresh database and table probe.
		require.NoError(t, tracker.RecordSuccess(descriptor.ID))
	}
	health := requiredstores.NewHealth(tracker, rt.pool, nil)
	previousReady := ready.Load()
	t.Cleanup(func() { ready.Store(previousReady) })
	ready.Store(false)
	router := gin.New()
	router.GET(readyRoutePath, readyHandler(routeParams{persistenceHealth: health}))
	beforeProbe := httptest.NewRecorder()
	router.ServeHTTP(beforeProbe, httptest.NewRequest(http.MethodGet, readyRoutePath, nil))
	require.Equal(t, http.StatusServiceUnavailable, beforeProbe.Code, "production readiness handler before auth persistence probe")

	require.NoError(t, health.Check(ctx), "auth store database and table probe")
	require.True(t, health.Healthy(), "auth store runtime health")
	ready.Store(true)
	afterProbe := httptest.NewRecorder()
	router.ServeHTTP(afterProbe, httptest.NewRequest(http.MethodGet, readyRoutePath, nil))
	require.Equal(t, http.StatusOK, afterProbe.Code, "production readiness handler after auth persistence probe")
	return true
}

func (rt *ssoUpgradeRuntime) resolveCredential(ctx context.Context, kind, token string) (string, bool, error) {
	switch kind {
	case "session":
		identity, valid, err := rt.authSvc.ResolveSessionToken(ctx, token, "127.0.0.1")
		return identity.UserID, valid, err
	default:
		identity, valid, err := rt.authSvc.ResolveBearer(ctx, token)
		return identity.UserID, valid, err
	}
}

func (rt *ssoUpgradeRuntime) revokeSeededCredentials(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	for _, probe := range []struct{ kind, token string }{
		{"session", ssoSeedRevokedSess},
		{"pat", ssoSeedRevokedPAT},
	} {
		userID, valid, err := rt.resolveCredential(ctx, probe.kind, probe.token)
		require.NoError(t, err, "%s credential before revocation", probe.kind)
		require.True(t, valid, "%s credential should resolve before revocation", probe.kind)
		require.Equal(t, ssoSeedAdminUserID, userID, "%s credential owner before revocation", probe.kind)
	}
	require.NoError(t, rt.authSvc.RevokeSession(ctx, "seed-session-revoked", ssoSeedAdminUserID))
	require.NoError(t, rt.authSvc.RevokeToken(ctx, "seed-pat-revoked", ssoSeedAdminUserID))
	for _, probe := range []struct{ kind, token string }{
		{"session", ssoSeedRevokedSess},
		{"pat", ssoSeedRevokedPAT},
	} {
		userID, valid, err := rt.resolveCredential(ctx, probe.kind, probe.token)
		require.NoError(t, err, "%s credential after revocation", probe.kind)
		require.False(t, valid, "%s raw credential should be denied after revocation", probe.kind)
		require.Empty(t, userID, "%s credential should not resolve a user after revocation", probe.kind)
	}
}

func (rt *ssoUpgradeRuntime) probeLogins(t *testing.T, ctx context.Context, cell ssoUpgradeCell, report *ssoCellProbes) {
	t.Helper()
	if !cell.Mode.Auth {
		for _, name := range []string{"admin-old", "member-new", "disabled", "wrong", "suspended-tenant", "legacy-plugin"} {
			report.Logins[name] = "auth-disabled"
		}
		return
	}
	const ip = "127.0.0.1"
	for _, probe := range []struct{ name, email, owner string }{
		{"admin-old", "admin@example.test", ssoSeedAdminUserID},
		{"member-new", "member@example.test", ssoSeedMemberUserID},
	} {
		user, token, err := rt.authSvc.Login(ctx, probe.email, ssoUpgradeSeedPassword, "upgrade-probe", ip)
		require.NoError(t, err, probe.name)
		require.NotNil(t, user)
		require.Equal(t, probe.owner, user.ID, probe.name)
		identity, valid, err := rt.authSvc.ResolveSessionToken(ctx, token, ip)
		require.NoError(t, err, probe.name)
		require.True(t, valid, probe.name)
		require.Equal(t, probe.owner, identity.UserID, probe.name)
		report.Logins[probe.name] = "ok:" + identity.UserID
	}
	checkDenied := func(email, password string, want error) {
		t.Helper()
		user, token, err := rt.authSvc.Login(ctx, email, password, "upgrade-probe", ip)
		require.ErrorIs(t, err, want)
		require.Nil(t, user)
		require.True(t, token == "", "denied login issued a session")
	}
	checkDenied("disabled@example.test", ssoUpgradeSeedPassword, auth.ErrInvalidCredentials)
	report.Logins["disabled"] = "invalid_credentials"
	checkDenied("admin@example.test", "wrong-password", auth.ErrInvalidCredentials)
	report.Logins["wrong"] = "invalid_credentials"
	report.Logins["suspended-tenant"] = "not-applicable"
	if cell.Mode.MultiTenancy {
		checkDenied("foreign@example.test", ssoUpgradeSeedPassword, auth.ErrOrgUnavailable)
		report.Logins["suspended-tenant"] = "org_unavailable"
	}
	report.Logins["legacy-plugin"] = "not-applicable"
	if cell.Mode.LegacyPlugin {
		report.Logins["legacy-plugin"] = rt.probeLegacyWebhookLogin(t, ctx)
	}
}

func (rt *ssoUpgradeRuntime) probeManualGrants(t *testing.T) []string {
	t.Helper()
	raw := rt.pool.Writer()
	var members []string
	require.NoError(t, raw.SelectContext(t.Context(), &members,
		`SELECT workspace_id || '|' || user_id || '|' || role FROM workspace_members ORDER BY workspace_id, user_id`))
	var units []string
	require.NoError(t, raw.SelectContext(t.Context(), &units,
		`SELECT unit_id || '|' || user_id || '|' || role FROM unit_members ORDER BY unit_id, user_id`))
	return append(members, units...)
}
