package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

// sessionIncarnation reads the incarnation a block must carry to be current
// for the session (an empty queue_incarnation_id falls back to the id).
func sessionIncarnation(t *testing.T, repo *Repository, sessionID string) string {
	t.Helper()
	var incarnation string
	if err := repo.db.QueryRow(repo.db.Rebind(
		`SELECT COALESCE(NULLIF(queue_incarnation_id, ''), id) FROM task_sessions WHERE id = ?`), sessionID,
	).Scan(&incarnation); err != nil {
		t.Fatalf("read incarnation %s: %v", sessionID, err)
	}
	return incarnation
}

func seedHarnessGeneration(t *testing.T, repo *Repository, sessionID, incarnation string, generation int64) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := repo.db.Exec(repo.db.Rebind(`
		INSERT INTO harness_session_generations
			(session_id, incarnation_id, generation, native_session_id, created_at, committed_at)
		VALUES (?, ?, ?, 'native', ?, ?)`), sessionID, incarnation, generation, now, now); err != nil {
		t.Fatalf("seed generation %s/%d: %v", sessionID, generation, err)
	}
}

func seedRecoveryBlock(t *testing.T, repo *Repository, id, sessionID, incarnation string, generation int64, state string, at time.Time) {
	t.Helper()
	if _, err := repo.db.Exec(repo.db.Rebind(`
		INSERT INTO session_recovery_blocks
			(id, session_id, incarnation_id, expected_generation, reason, state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`), id, sessionID, incarnation, generation, "reason-"+id, state, at, at); err != nil {
		t.Fatalf("seed recovery block %s: %v", id, err)
	}
}

// seedRecoverySession creates a task in workspace ws with one session at the
// given state and a committed generation 2, returning the incarnation.
func seedRecoverySession(t *testing.T, repo *Repository, taskID, sessionID, ws string, state models.TaskSessionState) string {
	t.Helper()
	seedBundleTask(t, repo, taskID, ws)
	seedBundleSessionWithState(t, repo, sessionID, taskID, state)
	incarnation := sessionIncarnation(t, repo, sessionID)
	seedHarnessGeneration(t, repo, sessionID, incarnation, 1)
	seedHarnessGeneration(t, repo, sessionID, incarnation, 2)
	return incarnation
}

func assertWorkspaceRecoveryBlocksMatchSessionProjections(
	t *testing.T,
	repo *Repository,
	ctx context.Context,
	blocks []models.WorkspaceRecoveryBlockSummary,
	sessionIDs []string,
) {
	t.Helper()
	blocksBySession := make(map[string][]string)
	for _, block := range blocks {
		blocksBySession[block.SessionID] = append(blocksBySession[block.SessionID], block.BlockID)
	}
	for _, sessionID := range sessionIDs {
		session, err := repo.GetTaskSession(ctx, sessionID)
		if err != nil {
			t.Fatalf("GetTaskSession(%s): %v", sessionID, err)
		}
		incarnationID := session.QueueIncarnationID
		if incarnationID == "" {
			incarnationID = session.ID
		}
		generation, err := repo.GetCurrentHarnessSessionGeneration(ctx, session.ID, incarnationID)
		if err != nil {
			t.Fatalf("GetCurrentHarnessSessionGeneration(%s): %v", sessionID, err)
		}
		var projectedIDs []string
		if generation != nil {
			projectedBlocks, err := repo.ListOpenSessionRecoveryBlocks(ctx, session.ID, incarnationID, generation.Generation)
			if err != nil {
				t.Fatalf("ListOpenSessionRecoveryBlocks(%s): %v", sessionID, err)
			}
			for _, block := range projectedBlocks {
				if block.State == models.RecoveryBlockOpen {
					projectedIDs = append(projectedIDs, block.ID)
				}
			}
		}
		listedIDs := blocksBySession[sessionID]
		if len(listedIDs) != len(projectedIDs) {
			t.Fatalf("session %s list IDs = %v, chat projection IDs = %v", sessionID, listedIDs, projectedIDs)
		}
		for i, listedID := range listedIDs {
			if listedID != projectedIDs[i] {
				t.Fatalf("session %s list IDs = %v, chat projection IDs = %v", sessionID, listedIDs, projectedIDs)
			}
		}
	}
}

func TestListOpenWorkspaceRecoveryBlocks_ListsOnlyCurrentOpenBlocks(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	base := time.Now().UTC().Add(-time.Hour)

	inc := seedRecoverySession(t, repo, "task-R1", "sess-R1", "ws-R", models.TaskSessionStateWaitingForInput)
	seedRecoveryBlock(t, repo, "blk-current", "sess-R1", inc, 2, models.RecoveryBlockOpen, base)
	seedRecoveryBlock(t, repo, "blk-old-generation", "sess-R1", inc, 1, models.RecoveryBlockOpen, base)
	seedRecoveryBlock(t, repo, "blk-resolved", "sess-R1", inc, 2, "resolved", base.Add(time.Second))
	seedRecoveryBlock(t, repo, "blk-other-incarnation", "sess-R1", "stale-incarnation", 2, models.RecoveryBlockOpen, base)

	failedInc := seedRecoverySession(t, repo, "task-R2", "sess-R2", "ws-R", models.TaskSessionStateFailed)
	seedRecoveryBlock(t, repo, "blk-failed", "sess-R2", failedInc, 2, models.RecoveryBlockOpen, base)

	archivedInc := seedRecoverySession(t, repo, "task-R3", "sess-R3", "ws-R", models.TaskSessionStateWaitingForInput)
	seedRecoveryBlock(t, repo, "blk-archived", "sess-R3", archivedInc, 2, models.RecoveryBlockOpen, base)
	if err := repo.ArchiveTask(ctx, "task-R3"); err != nil {
		t.Fatalf("archive task: %v", err)
	}

	completedInc := seedRecoverySession(t, repo, "task-R5", "sess-R5", "ws-R", models.TaskSessionStateCompleted)
	seedRecoveryBlock(t, repo, "blk-completed", "sess-R5", completedInc, 2, models.RecoveryBlockOpen, base)
	cancelledInc := seedRecoverySession(t, repo, "task-R6", "sess-R6", "ws-R", models.TaskSessionStateCancelled)
	seedRecoveryBlock(t, repo, "blk-cancelled", "sess-R6", cancelledInc, 2, models.RecoveryBlockOpen, base)

	otherInc := seedRecoverySession(t, repo, "task-R4", "sess-R4", "ws-other", models.TaskSessionStateWaitingForInput)
	seedRecoveryBlock(t, repo, "blk-other-workspace", "sess-R4", otherInc, 2, models.RecoveryBlockOpen, base)

	blocks, hasMore, err := repo.ListOpenWorkspaceRecoveryBlocks(ctx, models.ListWorkspaceRecoveryBlocksOptions{
		WorkspaceID: "ws-R",
		Limit:       50,
	})
	if err != nil {
		t.Fatalf("ListOpenWorkspaceRecoveryBlocks: %v", err)
	}
	wantIDs := []string{"blk-archived", "blk-cancelled", "blk-completed", "blk-current", "blk-failed"}
	if hasMore || len(blocks) != len(wantIDs) {
		t.Fatalf("blocks = %+v (hasMore=%v), want %v", blocks, hasMore, wantIDs)
	}
	visibleBlocks, visibleMore, err := repo.ListOpenWorkspaceRecoveryBlocks(ctx, models.ListWorkspaceRecoveryBlocksOptions{
		WorkspaceID: "ws-R", Limit: 50, ExcludeArchivedTasks: true,
	})
	if err != nil {
		t.Fatalf("ListOpenWorkspaceRecoveryBlocks excluding archived: %v", err)
	}
	if visibleMore || len(visibleBlocks) != len(wantIDs)-1 {
		t.Fatalf("Inbox blocks = %+v (hasMore=%v), want archived block excluded", visibleBlocks, visibleMore)
	}
	for _, block := range visibleBlocks {
		if block.BlockID == "blk-archived" {
			t.Fatal("Inbox recovery read included archived task")
		}
	}
	for i, block := range blocks {
		if block.BlockID != wantIDs[i] {
			t.Fatalf("block IDs = %+v, want %v", blocks, wantIDs)
		}
	}
	got := blocks[3]
	if got.TaskID != "task-R1" || got.SessionID != "sess-R1" || got.TaskTitle != "bundle task" ||
		got.SessionState != string(models.TaskSessionStateWaitingForInput) || got.Reason != "reason-blk-current" {
		t.Fatalf("block = %+v, want task-R1/sess-R1 identity and fields", got)
	}
	if got.CreatedAt.IsZero() {
		t.Fatalf("CreatedAt is zero")
	}
	assertWorkspaceRecoveryBlocksMatchSessionProjections(
		t, repo, ctx, blocks, []string{"sess-R1", "sess-R2", "sess-R3", "sess-R5", "sess-R6"},
	)
}

func TestListOpenWorkspaceRecoveryBlocks_LimitReportsMore(t *testing.T) {
	repo := newRepoForSessionTests(t)
	base := time.Now().UTC().Add(-time.Hour)
	inc := seedRecoverySession(t, repo, "task-L1", "sess-L1", "ws-L", models.TaskSessionStateRunning)
	seedRecoveryBlock(t, repo, "blk-a", "sess-L1", inc, 2, models.RecoveryBlockOpen, base)
	seedRecoveryBlock(t, repo, "blk-b", "sess-L1", inc, 2, models.RecoveryBlockOpen, base)
	seedRecoveryBlock(t, repo, "blk-c", "sess-L1", inc, 2, models.RecoveryBlockOpen, base)

	options := models.ListWorkspaceRecoveryBlocksOptions{WorkspaceID: "ws-L", Limit: 1}
	blocks, hasMore, err := repo.ListOpenWorkspaceRecoveryBlocks(context.Background(), options)
	if err != nil {
		t.Fatalf("ListOpenWorkspaceRecoveryBlocks: %v", err)
	}
	if !hasMore || len(blocks) != 1 || blocks[0].BlockID != "blk-a" {
		t.Fatalf("blocks = %+v (hasMore=%v), want blk-a with more", blocks, hasMore)
	}
	options.CursorCreatedAt = blocks[0].CreatedAt
	options.CursorBlockID = blocks[0].BlockID
	blocks, hasMore, err = repo.ListOpenWorkspaceRecoveryBlocks(context.Background(), options)
	if err != nil {
		t.Fatalf("ListOpenWorkspaceRecoveryBlocks after blk-a: %v", err)
	}
	if !hasMore || len(blocks) != 1 || blocks[0].BlockID != "blk-b" {
		t.Fatalf("blocks = %+v (hasMore=%v), want blk-b with more", blocks, hasMore)
	}
	options.CursorCreatedAt = blocks[0].CreatedAt
	options.CursorBlockID = blocks[0].BlockID
	blocks, hasMore, err = repo.ListOpenWorkspaceRecoveryBlocks(context.Background(), options)
	if err != nil {
		t.Fatalf("ListOpenWorkspaceRecoveryBlocks after blk-b: %v", err)
	}
	if hasMore || len(blocks) != 1 || blocks[0].BlockID != "blk-c" {
		t.Fatalf("blocks = %+v (hasMore=%v), want final blk-c", blocks, hasMore)
	}
	options.Limit = 0
	if _, _, err := repo.ListOpenWorkspaceRecoveryBlocks(context.Background(), options); err == nil {
		t.Fatalf("limit 0 accepted, want error")
	}
}
