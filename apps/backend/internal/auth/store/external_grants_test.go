package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestExternalAgentGrantPersistsWithoutChangingLegacyTokenColumns(t *testing.T) {
	ctx := context.Background()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)

	s, err := New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}

	expires := time.Now().UTC().Add(time.Hour)
	token := &APIToken{
		UserID: "u1", Name: "manager", Prefix: "kandev_agent_abc",
		TokenHash: "digest", ExpiresAt: &expires,
	}
	grant := ExternalAgentGrant{
		WorkspaceScope: ExternalAgentWorkspaceScope{Mode: ExternalAgentWorkspaceModeSelected, WorkspaceIDs: []string{"ws-a", "ws-b"}},
		Access:         ExternalAgentAccessManage,
		ManagementGrants: []string{
			ExternalAgentGrantTasks,
			ExternalAgentGrantSessions,
		},
	}
	if err := s.CreateAPITokenWithExternalGrant(ctx, token, grant); err != nil {
		t.Fatal(err)
	}

	var stored struct {
		ID         string     `db:"id"`
		UserID     string     `db:"user_id"`
		Name       string     `db:"name"`
		Prefix     string     `db:"prefix"`
		TokenHash  string     `db:"token_sha256"`
		CreatedAt  time.Time  `db:"created_at"`
		LastUsedAt *time.Time `db:"last_used_at"`
		ExpiresAt  *time.Time `db:"expires_at"`
	}
	if err := conn.GetContext(ctx, &stored, `SELECT * FROM auth_api_tokens WHERE id = ?`, token.ID); err != nil {
		t.Fatalf("pre-upgrade token projection: %v", err)
	}
	if stored.TokenHash != token.TokenHash {
		t.Fatalf("token digest was not preserved")
	}
	got, err := s.GetExternalAgentGrant(ctx, token.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.WorkspaceScope.Mode != grant.WorkspaceScope.Mode ||
		got.Access != grant.Access ||
		len(got.WorkspaceScope.WorkspaceIDs) != 2 ||
		got.WorkspaceScope.WorkspaceIDs[0] != "ws-a" ||
		got.WorkspaceScope.WorkspaceIDs[1] != "ws-b" ||
		len(got.ManagementGrants) != 2 ||
		got.ManagementGrants[0] != ExternalAgentGrantTasks ||
		got.ManagementGrants[1] != ExternalAgentGrantSessions {
		t.Fatalf("grant round trip = %+v, want %+v", got, grant)
	}
}

func TestExternalAgentGrantInsertRollsBackTokenRow(t *testing.T) {
	ctx := context.Background()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)

	s, err := New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TRIGGER reject_external_grant BEFORE INSERT ON auth_external_agent_grants BEGIN SELECT RAISE(ABORT, 'grant unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	token := &APIToken{UserID: "u1", Name: "manager", Prefix: "p", TokenHash: "digest"}
	grant := ExternalAgentGrant{
		WorkspaceScope:   ExternalAgentWorkspaceScope{Mode: ExternalAgentWorkspaceModeAllAccessible, WorkspaceIDs: []string{}},
		Access:           ExternalAgentAccessManage,
		ManagementGrants: []string{ExternalAgentGrantTasks},
	}
	if err := s.CreateAPITokenWithExternalGrant(ctx, token, grant); err == nil {
		t.Fatal("grant insert failure unexpectedly succeeded")
	}
	if _, err := s.GetAPITokenByHash(ctx, "digest"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("token after failed grant insert = err %v, want ErrNotFound", err)
	}
}

func TestExternalAgentGrantMigrationKeepsConflictingBindingInvalid(t *testing.T) {
	ctx := context.Background()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	s, err := New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	token := &APIToken{UserID: "u1", Name: "conflicted", Prefix: "p", TokenHash: "digest"}
	grant := ExternalAgentGrant{
		WorkspaceScope:   ExternalAgentWorkspaceScope{Mode: ExternalAgentWorkspaceModeAllAccessible},
		Access:           ExternalAgentAccessManage,
		ManagementGrants: []string{ExternalAgentGrantTasks},
	}
	if err := s.CreateAPITokenWithExternalGrant(ctx, token, grant); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`ALTER TABLE auth_api_tokens ADD COLUMN workspace_id TEXT`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`UPDATE auth_api_tokens SET workspace_id = 'ws-a' WHERE id = ?`, token.ID); err != nil {
		t.Fatal(err)
	}

	s, err = New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetExternalAgentGrant(ctx, token.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.LegacyBinding || len(got.WorkspaceScope.WorkspaceIDs) != 0 || got.Access != "" {
		t.Fatal("migration restored access to a token with conflicting bindings")
	}
}

func TestExternalAgentGrantDeletesWithToken(t *testing.T) {
	ctx := context.Background()
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)

	s, err := New(conn, conn)
	if err != nil {
		t.Fatal(err)
	}
	token := &APIToken{UserID: "u1", Name: "manager", Prefix: "p", TokenHash: "digest"}
	grant := ExternalAgentGrant{
		WorkspaceScope:   ExternalAgentWorkspaceScope{Mode: ExternalAgentWorkspaceModeAllAccessible, WorkspaceIDs: []string{}},
		Access:           ExternalAgentAccessManage,
		ManagementGrants: []string{ExternalAgentGrantTasks},
	}
	if err := s.CreateAPITokenWithExternalGrant(ctx, token, grant); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAPIToken(ctx, token.ID, token.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetExternalAgentGrant(ctx, token.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("grant after token deletion = err %v, want ErrNotFound", err)
	}
}
