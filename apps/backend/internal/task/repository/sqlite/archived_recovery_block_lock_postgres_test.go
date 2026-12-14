package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/testutil"
)

func TestPostgresUnarchiveLocksSessionsBeforeArchivedRecoveryBlocks(t *testing.T) {
	for _, path := range []string{"ordinary", "cascade"} {
		t.Run(path, func(t *testing.T) {
			db := openIsolatedPostgresMultiConn(t, testutil.PostgresDSNFromEnv(t), 4)
			repo, err := NewWithDB(db, db, nil)
			if err != nil {
				t.Fatalf("initialize postgres schema: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			t.Cleanup(cancel)
			suffix := "archived-recovery-lock-" + path
			taskID := "task-" + suffix
			sessionID := "session-" + suffix
			blockID := "block-" + suffix
			cascadeID := "cascade-" + suffix
			newArchivedRecoveryBlockFixtureWithRepo(
				t, repo, taskID, sessionID, blockID, models.TaskSessionStateCancelled, "",
			)
			if path == "cascade" {
				changed, err := repo.ArchiveTaskIfActive(ctx, taskID, cascadeID)
				if err != nil || !changed {
					t.Fatalf("archive task by cascade = %v, %v; want true", changed, err)
				}
			} else if err := repo.ArchiveTask(ctx, taskID); err != nil {
				t.Fatalf("archive task: %v", err)
			}
			closed, err := repo.ResolveSessionRecoveryBlockForArchivedTask(
				ctx, blockID, models.RecoveryBlockActionTaskArchived, time.Now().UTC(),
			)
			if err != nil || !closed {
				t.Fatalf("archive-only close = %v, %v; want true", closed, err)
			}

			holder, err := db.BeginTxx(ctx, nil)
			if err != nil {
				t.Fatalf("begin session lock holder: %v", err)
			}
			defer func() { _ = holder.Rollback() }()
			var lockedSession string
			if err := holder.QueryRowxContext(ctx, db.Rebind(
				`SELECT id FROM task_sessions WHERE id = ? FOR UPDATE`,
			), sessionID).Scan(&lockedSession); err != nil {
				t.Fatalf("lock task session: %v", err)
			}
			var holderPID int
			if err := holder.QueryRowxContext(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
				t.Fatalf("load session lock holder PID: %v", err)
			}

			unarchiveDone := make(chan error, 1)
			go func() {
				if path == "cascade" {
					_, err := repo.UnarchiveTaskByCascade(ctx, taskID, cascadeID)
					unarchiveDone <- err
					return
				}
				_, err := repo.UnarchiveTask(ctx, taskID)
				unarchiveDone <- err
			}()
			joined := false
			defer func() {
				cancel()
				_ = holder.Rollback()
				if !joined {
					<-unarchiveDone
				}
			}()
			waitForArchivedRecoverySessionLockWait(t, ctx, db, holderPID)

			probeCtx, cancelProbe := context.WithTimeout(ctx, time.Second)
			probe, err := db.BeginTxx(probeCtx, nil)
			if err != nil {
				cancelProbe()
				t.Fatalf("begin recovery block probe: %v", err)
			}
			_, probeErr := probe.ExecContext(probeCtx, db.Rebind(
				`UPDATE session_recovery_blocks SET updated_at = updated_at WHERE id = ?`,
			), blockID)
			_ = probe.Rollback()
			cancelProbe()

			if err := holder.Commit(); err != nil {
				t.Fatalf("release session lock: %v", err)
			}
			unarchiveErr := <-unarchiveDone
			joined = true
			if unarchiveErr != nil {
				t.Fatalf("unarchive after session lock release: %v", unarchiveErr)
			}
			if probeErr != nil {
				t.Fatalf("unarchive locked the recovery block before waiting for its session: %v", probeErr)
			}
			block, err := repo.GetSessionRecoveryBlock(ctx, blockID)
			if err != nil {
				t.Fatalf("load reopened recovery block: %v", err)
			}
			if block.State != models.RecoveryBlockOpen || block.AuthorizedAction != "" {
				t.Fatalf("unarchived recovery block = %+v, want open without archive action", block)
			}
		})
	}
}

func waitForArchivedRecoverySessionLockWait(t *testing.T, ctx context.Context, db *sqlx.DB, holderPID int) {
	t.Helper()
	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var waiting bool
		err := db.QueryRowxContext(waitCtx, `
			SELECT EXISTS (
				SELECT 1 FROM pg_stat_activity
				WHERE datname = current_database() AND pid <> pg_backend_pid()
				  AND state = 'active' AND wait_event_type = 'Lock'
				  AND query LIKE '%UPDATE task_sessions SET updated_at = updated_at%'
				  AND $1 = ANY(pg_blocking_pids(pid))
			)
		`, holderPID).Scan(&waiting)
		if err != nil {
			t.Fatalf("inspect archived recovery session lock wait: %v", err)
		}
		if waiting {
			return
		}
		select {
		case <-waitCtx.Done():
			t.Fatal("timed out waiting for unarchive to block on the held session row")
		case <-ticker.C:
		}
	}
}
