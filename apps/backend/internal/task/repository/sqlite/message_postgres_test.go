package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/testutil"
)

// TestPostgresPermissionClaimIgnoresEmptyMetadataRows exercises the real
// PostgreSQL JSONB predicate. It skips unless KANDEV_TEST_POSTGRES_DSN is set.
func TestPostgresPermissionClaimIgnoresEmptyMetadataRows(t *testing.T) {
	db := testutil.OpenIsolatedPostgres(t, testutil.PostgresDSNFromEnv(t))
	repo, err := NewWithDB(db, db, nil)
	if err != nil {
		t.Fatalf("init postgres schema: %v", err)
	}
	ctx := context.Background()
	const (
		taskID    = "task-permission-empty-metadata-pg"
		sessionID = "session-permission-empty-metadata-pg"
		turnID    = "turn-permission-empty-metadata-pg"
	)
	seedPostgresTask(t, repo, taskID)
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{ID: sessionID, TaskID: taskID}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	if err := repo.CreateTurn(ctx, &models.Turn{ID: turnID, TaskSessionID: sessionID, TaskID: taskID}); err != nil {
		t.Fatalf("CreateTurn: %v", err)
	}
	if err := repo.CreateMessage(ctx, &models.Message{
		ID: "permission-valid-pg", TaskID: taskID, TaskSessionID: sessionID, TurnID: turnID,
		AuthorType: models.MessageAuthorAgent, Type: models.MessageTypePermissionRequest,
		Metadata: map[string]any{"request_id": "request-1", "pending_id": "pending-1"},
	}); err != nil {
		t.Fatalf("CreateMessage(valid permission): %v", err)
	}
	// Simulate a legacy database from before the metadata expression indexes.
	// Current indexes correctly reject malformed metadata before claim lookup,
	// but the claim still needs to tolerate historical empty rows.
	dropPostgresMetadataIndexes(t, repo.db)
	now := time.Now().UTC()
	if _, err := repo.db.Exec(repo.db.Rebind(`
		INSERT INTO task_session_messages
			(id, task_session_id, task_id, turn_id, author_type, author_id, content,
			 requests_input, type, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'agent', '', '', 0, 'permission_request', '', ?, ?)
	`), "permission-empty-metadata-pg", sessionID, taskID, turnID, now, now); err != nil {
		t.Fatalf("seed empty-metadata permission: %v", err)
	}

	claimed, err := repo.ClaimPermissionResolution(ctx, models.PermissionResolutionClaimRequest{
		TaskID: taskID, SessionID: sessionID,
		Audit: models.PermissionResolutionAudit{
			ClaimID: "claim-pg", ActorKind: models.PermissionActorPersonalAccessToken,
			Source: models.PermissionSourceExternalMCP, RequestID: "request-1", PendingID: "pending-1",
			OptionID: "allow-once", OptionKind: "allow_once", SelectedAt: now,
		},
	})
	if err != nil || claimed == nil || claimed.Outcome != models.PermissionClaimed || claimed.Message == nil || claimed.Message.ID != "permission-valid-pg" {
		t.Fatalf("claim = %+v, err=%v, want the valid permission row", claimed, err)
	}
}

// dropPostgresMetadataIndexes removes every task_session_messages index whose
// definition reads metadata. Postgres evaluates those expression indexes on
// insert, so a literal empty-string metadata row can only be seeded once they
// are gone, which matches a legacy database that predates them.
func dropPostgresMetadataIndexes(t *testing.T, db *sqlx.DB) {
	t.Helper()
	var names []string
	if err := db.Select(&names, `
		SELECT indexname FROM pg_indexes
		WHERE schemaname = current_schema()
		  AND tablename = 'task_session_messages'
		  AND indexdef LIKE '%metadata%'`); err != nil {
		t.Fatalf("list metadata indexes: %v", err)
	}
	for _, name := range names {
		if _, err := db.Exec(`DROP INDEX ` + name); err != nil {
			t.Fatalf("drop metadata index %s: %v", name, err)
		}
	}
}
