package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

func newArchivedRecoveryBlockFixture(t *testing.T, taskID, sessionID, blockID string, sessionState models.TaskSessionState) *Repository {
	t.Helper()
	return newArchivedRecoveryBlockFixtureWithRepo(
		t, newRepoForSessionTests(t), taskID, sessionID, blockID, sessionState, "",
	)
}

func newArchivedRecoveryBlockFixtureWithRepo(
	t *testing.T,
	repo *Repository,
	taskID, sessionID, blockID string,
	sessionState models.TaskSessionState,
	submissionID string,
) *Repository {
	t.Helper()
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: sessionID, TaskID: taskID, State: sessionState,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	if err := repo.UpsertSessionRecoveryBlock(ctx, &models.SessionRecoveryBlock{
		ID: blockID, SessionID: sessionID, IncarnationID: "incarnation-1",
		ExpectedGeneration: 0, Reason: "unknown_prompt_outcome",
		State: models.RecoveryBlockOpen, ConsumerReference: "agent_delivery",
		DeliverySubmissionID: submissionID, DeliveryStreamID: "stream-" + blockID,
		DeliverySequence: 1, DeliveryTurnID: "turn-" + blockID, DeliveryOutcome: "pending",
	}); err != nil {
		t.Fatalf("UpsertSessionRecoveryBlock: %v", err)
	}
	return repo
}

func TestArchivedRecoveryBlockRepeatedWritesKeepCanonicalIdentity(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			for _, unarchivePath := range []string{"ordinary", "cascade"} {
				t.Run(unarchivePath, func(t *testing.T) {
					suffix := engine + "-" + unarchivePath
					taskID := "task-archived-repeated-" + suffix
					sessionID := "session-archived-repeated-" + suffix
					blockID := "block-archived-repeated-" + suffix
					submissionID := "submission-archived-repeated-" + suffix
					repo := newArchivedRecoveryBlockFixtureWithRepo(
						t, newRetentionTestRepo(t, engine), taskID, sessionID, blockID,
						models.TaskSessionStateCancelled, submissionID,
					)
					ctx := context.Background()
					if unarchivePath == "cascade" {
						if changed, err := repo.ArchiveTaskIfActive(ctx, taskID, "cascade-"+suffix); err != nil || !changed {
							t.Fatalf("ArchiveTaskIfActive = %v, %v; want true", changed, err)
						}
					} else if err := repo.ArchiveTask(ctx, taskID); err != nil {
						t.Fatalf("ArchiveTask: %v", err)
					}
					changed, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
						ctx, blockID, models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
					)
					if err != nil || !changed {
						t.Fatalf("archive close = %v, %v; want true", changed, err)
					}

					for _, writeID := range []string{blockID + "-late-1", blockID + "-late-2"} {
						late := &models.SessionRecoveryBlock{
							ID: writeID, SessionID: sessionID, IncarnationID: "incarnation-1",
							ExpectedGeneration: 0, Reason: "unknown_prompt_outcome",
							State: models.RecoveryBlockOpen, ConsumerReference: "agent_delivery",
							DeliverySubmissionID: submissionID, DeliveryStreamID: "stream-" + blockID,
							DeliverySequence: 1, DeliveryTurnID: "turn-" + blockID, DeliveryOutcome: "pending",
						}
						if err := repo.UpsertSessionRecoveryBlock(ctx, late); err != nil {
							t.Fatalf("upsert repeated archived recovery block %q: %v", writeID, err)
						}
						if late.ID != blockID {
							t.Fatalf("canonical recovery block ID after %q = %q, want %q", writeID, late.ID, blockID)
						}
					}

					var count int
					if err := repo.db.GetContext(ctx, &count, repo.db.Rebind(
						"SELECT COUNT(*) FROM session_recovery_blocks WHERE session_id = ? AND incarnation_id = ? AND expected_generation = ? AND reason = ?",
					), sessionID, "incarnation-1", 0, "unknown_prompt_outcome"); err != nil {
						t.Fatalf("count recovery blocks after repeated writes: %v", err)
					}
					if count != 1 {
						t.Fatalf("recovery block count after repeated writes = %d, want one", count)
					}
					closed, err := repo.GetSessionRecoveryBlock(ctx, blockID)
					if err != nil {
						t.Fatalf("load canonical archived block: %v", err)
					}
					if closed.State != models.RecoveryBlockResolved ||
						closed.AuthorizedAction != models.RecoveryBlockActionTaskArchived ||
						closed.ExpectedGeneration != 0 || closed.DeliverySubmissionID != submissionID ||
						closed.DeliverySequence != 1 || closed.DeliveryTurnID != "turn-"+blockID ||
						closed.DeliveryOutcome != "pending" {
						t.Fatalf("canonical archived block lost state or evidence: %+v", closed)
					}

					if unarchivePath == "cascade" {
						changed, err := repo.UnarchiveTaskByCascade(ctx, taskID, "cascade-"+suffix)
						if err != nil || !changed {
							t.Fatalf("UnarchiveTaskByCascade = %v, %v; want true", changed, err)
						}
					} else {
						changed, err := repo.UnarchiveTask(ctx, taskID)
						if err != nil || !changed {
							t.Fatalf("UnarchiveTask = %v, %v; want true", changed, err)
						}
					}

					reopened, err := repo.GetSessionRecoveryBlock(ctx, blockID)
					if err != nil {
						t.Fatalf("load canonical block after unarchive: %v", err)
					}
					if reopened.State != models.RecoveryBlockOpen || reopened.AuthorizedAction != "" || reopened.ResolvedAt != nil ||
						reopened.DeliverySubmissionID != submissionID || reopened.DeliverySequence != 1 ||
						reopened.DeliveryTurnID != "turn-"+blockID || reopened.DeliveryOutcome != "pending" {
						t.Fatalf("canonical block after unarchive = %+v, want open with preserved delivery evidence", reopened)
					}
				})
			}
		})
	}
}

func TestArchivedRecoveryBlockClosesAndUnarchiveReopens(t *testing.T) {
	repo := newArchivedRecoveryBlockFixture(t, "task-archived-block", "session-archived-block", "block-archived", models.TaskSessionStateCancelled)
	ctx := context.Background()
	if err := repo.ArchiveTask(ctx, "task-archived-block"); err != nil {
		t.Fatalf("ArchiveTask: %v", err)
	}

	ids, err := repo.ListOpenRecoveryBlocksForArchivedTasks(ctx, 10)
	if err != nil {
		t.Fatalf("ListOpenRecoveryBlocksForArchivedTasks: %v", err)
	}
	if len(ids) != 1 || ids[0] != "block-archived" {
		t.Fatalf("archived open blocks = %v, want [block-archived]", ids)
	}

	changed, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
		ctx, "block-archived", models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
	)
	if err != nil || !changed {
		t.Fatalf("ResolveSessionRecoveryBlockForArchivedTask = %v, %v; want true", changed, err)
	}
	block, err := repo.GetSessionRecoveryBlock(ctx, "block-archived")
	if err != nil {
		t.Fatalf("GetSessionRecoveryBlock: %v", err)
	}
	if block.State != models.RecoveryBlockResolved || block.AuthorizedAction != models.RecoveryBlockActionTaskArchived || block.ResolvedAt == nil {
		t.Fatalf("archived block after close = %+v", block)
	}

	restored, err := repo.UnarchiveTask(ctx, "task-archived-block")
	if err != nil || !restored {
		t.Fatalf("UnarchiveTask = %v, %v; want true", restored, err)
	}
	block, err = repo.GetSessionRecoveryBlock(ctx, "block-archived")
	if err != nil {
		t.Fatalf("GetSessionRecoveryBlock after unarchive: %v", err)
	}
	if block.State != models.RecoveryBlockOpen || block.AuthorizedAction != "" || block.ResolvedAt != nil {
		t.Fatalf("block after unarchive = %+v, want open with cleared action", block)
	}
}

func TestArchivedRecoveryBlockCascadeUnarchiveReopens(t *testing.T) {
	repo := newArchivedRecoveryBlockFixture(t, "task-cascade-block", "session-cascade-block", "block-cascade", models.TaskSessionStateCancelled)
	ctx := context.Background()
	changed, err := repo.ArchiveTaskIfActive(ctx, "task-cascade-block", "cascade-1")
	if err != nil || !changed {
		t.Fatalf("ArchiveTaskIfActive = %v, %v; want true", changed, err)
	}
	if _, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
		ctx, "block-cascade", models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
	); err != nil {
		t.Fatalf("ResolveSessionRecoveryBlockForArchivedTask: %v", err)
	}
	restored, err := repo.UnarchiveTaskByCascade(ctx, "task-cascade-block", "cascade-1")
	if err != nil || !restored {
		t.Fatalf("UnarchiveTaskByCascade = %v, %v; want true", restored, err)
	}
	block, err := repo.GetSessionRecoveryBlock(ctx, "block-cascade")
	if err != nil {
		t.Fatalf("GetSessionRecoveryBlock: %v", err)
	}
	if block.State != models.RecoveryBlockOpen || block.AuthorizedAction != "" || block.ResolvedAt != nil {
		t.Fatalf("cascade block after unarchive = %+v, want open with cleared action", block)
	}
}

func TestArchivedRecoveryBlockLeavesLiveNonPrimaryAndActiveSessionsOpen(t *testing.T) {
	t.Run("unarchived non-primary", func(t *testing.T) {
		repo := newArchivedRecoveryBlockFixture(t, "task-live-nonprimary", "session-live-nonprimary", "block-live-nonprimary", models.TaskSessionStateCancelled)
		ctx := context.Background()
		ids, err := repo.ListOpenRecoveryBlocksForArchivedTasks(ctx, 10)
		if err != nil {
			t.Fatalf("ListOpenRecoveryBlocksForArchivedTasks: %v", err)
		}
		if len(ids) != 0 {
			t.Fatalf("unarchived task blocks = %v, want none", ids)
		}
		changed, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
			ctx, "block-live-nonprimary", models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
		)
		if err != nil || changed {
			t.Fatalf("resolve unarchived block = %v, %v; want false", changed, err)
		}
	})
	t.Run("archived active session", func(t *testing.T) {
		repo := newArchivedRecoveryBlockFixture(t, "task-live-session", "session-live-session", "block-live-session", models.TaskSessionStateRunning)
		ctx := context.Background()
		if err := repo.ArchiveTask(ctx, "task-live-session"); err != nil {
			t.Fatalf("ArchiveTask: %v", err)
		}
		ids, err := repo.ListOpenRecoveryBlocksForArchivedTasks(ctx, 10)
		if err != nil {
			t.Fatalf("ListOpenRecoveryBlocksForArchivedTasks: %v", err)
		}
		if len(ids) != 0 {
			t.Fatalf("active-session blocks = %v, want none", ids)
		}
		changed, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
			ctx, "block-live-session", models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
		)
		if err != nil || changed {
			t.Fatalf("resolve active-session block = %v, %v; want false", changed, err)
		}
	})
}
