package store

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

func TestExternalAgentTokenColumnsMigrateLegacyTable(t *testing.T) {
	conn, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Exec(`CREATE TABLE users (
		id TEXT PRIMARY KEY, email TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'admin',
		status TEXT NOT NULL DEFAULT 'active')`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`CREATE TABLE auth_api_tokens (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		name TEXT NOT NULL,
		prefix TEXT NOT NULL,
		token_sha256 TEXT NOT NULL UNIQUE,
		created_at DATETIME NOT NULL,
		last_used_at DATETIME,
		expires_at DATETIME
	)`); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := conn.Exec(`INSERT INTO auth_api_tokens
		(id, user_id, name, prefix, token_sha256, created_at)
		VALUES ('legacy', 'u1', 'old pat', 'deadbeef', 'hash', ?)`, now); err != nil {
		t.Fatal(err)
	}

	s, err := New(conn, conn)
	if err != nil {
		t.Fatalf("new store after legacy schema: %v", err)
	}
	legacy, err := s.GetAPITokenByHash(context.Background(), "hash")
	if err != nil {
		t.Fatal(err)
	}
	if legacy.IsExternalAgent() || legacy.WorkspaceID != nil || legacy.Access != nil {
		t.Fatalf("legacy PAT gained an external binding: %+v", legacy)
	}

	workspace, access := "ws-1", ExternalAgentAccessCreate
	external := &APIToken{
		UserID: "u1", Name: "Dot", Prefix: "feedface", TokenHash: "hash-2",
		WorkspaceID: &workspace, Access: &access,
		ExpiresAt: func() *time.Time { value := now.Add(time.Hour); return &value }(),
	}
	if err := s.CreateAPIToken(context.Background(), external); err != nil {
		t.Fatalf("create external token after migration: %v", err)
	}
	got, err := s.GetAPITokenByHash(context.Background(), "hash-2")
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsExternalAgent() || *got.WorkspaceID != workspace || *got.Access != access {
		t.Fatalf("external token = %+v", got)
	}
}
