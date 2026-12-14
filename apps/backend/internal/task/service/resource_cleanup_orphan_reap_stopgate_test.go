package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kdlbs/kandev/apps/backend/internal/agentruntime"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

// failingSessionStopper is a TaskExecutionStopper whose StopSession always
// fails with a genuine (non-"already complete") error, forcing
// executeTaskResourceCleanupJob's failedStops set to be non-empty.
type failingSessionStopper struct{}

func (failingSessionStopper) StopTask(context.Context, string, string, bool) error { return nil }
func (failingSessionStopper) RegisterExecutionStopOwner(string, string, bool)      {}
func (failingSessionStopper) StopSession(context.Context, string, string, bool) error {
	return errors.New("stop failed")
}
func (failingSessionStopper) StopExecution(context.Context, string, string, bool) error { return nil }

// sessionSelectiveFailingStopper fails StopSession only for the named
// session, so a test can exercise a mixed stop outcome on one attempt.
type sessionSelectiveFailingStopper struct{ failSessionID string }

func (sessionSelectiveFailingStopper) StopTask(context.Context, string, string, bool) error {
	return nil
}
func (sessionSelectiveFailingStopper) RegisterExecutionStopOwner(string, string, bool) {}
func (s sessionSelectiveFailingStopper) StopSession(_ context.Context, sessionID, _ string, _ bool) error {
	if sessionID == s.failSessionID {
		return errors.New("stop failed")
	}
	return nil
}
func (sessionSelectiveFailingStopper) StopExecution(context.Context, string, string, bool) error {
	return nil
}

// AC-TASKS-ORPHAN-REAP-006.2: a failed runtime stop gates the reap
// phase off entirely for this attempt — no host snapshot read, no roots, no
// candidate records or skips.
func TestExecuteTaskResourceCleanupJobSkipsReapPhaseOnFailedStop(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const taskID = "task-failed-stop"
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "ws-orphan-reap", Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
		ID: "exec-failed-stop", SessionID: "sess-failed-stop", TaskID: taskID, ExecutorID: "executor-1",
		Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning,
	}); err != nil {
		t.Fatalf("UpsertExecutorRunning: %v", err)
	}
	svc.executionStopper = failingSessionStopper{}
	svc.orphanReapHostSnapshotter = poisonOrphanReapHostSnapshotter{t: t}

	job := &models.TaskResourceCleanupJob{
		ID: "job-failed-stop", TaskID: taskID, Trigger: models.TaskResourceCleanupTriggerDelete,
	}
	snapshot := &taskResourceCleanupSnapshot{ArchiveSourceManifestCaptured: true}
	err := svc.executeTaskResourceCleanupJob(ctx, job, snapshot)

	if err == nil {
		t.Fatal("expected an error reporting the failed runtime stop")
	}
	if !strings.Contains(err.Error(), "runtime stop operations failed") {
		t.Fatalf("cleanup error = %v, want the stable runtime stop failure description", err)
	}
	if len(snapshot.OrphanReapRoots) != 0 {
		t.Fatalf("expected no reap roots recorded when a stop failed, got %+v", snapshot.OrphanReapRoots)
	}
	if len(snapshot.OrphanReapRecords) != 0 {
		t.Fatalf("expected no candidate records when a stop failed, got %+v", snapshot.OrphanReapRecords)
	}
	if len(snapshot.OrphanReapSkips) != 0 {
		t.Fatalf("expected no skips when a stop failed, got %+v", snapshot.OrphanReapSkips)
	}
}

// AC-TASKS-ORPHAN-REAP-006.2: completed session cleanup still runs after a
// partial stop, while the running session and orphan reap phase are gated.
func TestExecuteTaskResourceCleanupJobRecordsReapRootForSucceededSessionDespiteMixedStopOutcome(t *testing.T) {
	svc, _, repo := createTestService(t)
	ctx := context.Background()
	const taskID = "task-mixed-stop"
	const failSessionID = "sess-mixed-fail"
	const okSessionID = "sess-mixed-ok"

	quickChatDir := t.TempDir()
	svc.SetQuickChatDir(quickChatDir)
	if err := repo.CreateTask(ctx, &models.Task{ID: taskID, WorkspaceID: "ws-orphan-reap", Title: taskID}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	for _, sessionID := range []string{failSessionID, okSessionID} {
		if err := repo.UpsertExecutorRunning(ctx, &models.ExecutorRunning{
			ID: "exec-" + sessionID, SessionID: sessionID, TaskID: taskID, ExecutorID: "executor-1",
			Runtime: agentruntime.RuntimeStandalone, Status: models.ExecutorRunningStatusRunning,
		}); err != nil {
			t.Fatalf("UpsertExecutorRunning(%s): %v", sessionID, err)
		}
		if err := os.MkdirAll(filepath.Join(quickChatDir, sessionID), 0o755); err != nil {
			t.Fatalf("mkdir session dir: %v", err)
		}
	}
	svc.executionStopper = sessionSelectiveFailingStopper{failSessionID: failSessionID}
	svc.orphanReapHostSnapshotter = poisonOrphanReapHostSnapshotter{t: t}

	okDir := filepath.Join(quickChatDir, okSessionID)
	wantRoot := resolveOrphanReapPathBestEffort(okDir)

	job := &models.TaskResourceCleanupJob{
		ID: "job-mixed-stop", TaskID: taskID, Trigger: models.TaskResourceCleanupTriggerDelete,
	}
	snapshot := &taskResourceCleanupSnapshot{ArchiveSourceManifestCaptured: true}
	err := svc.executeTaskResourceCleanupJob(ctx, job, snapshot)

	if err == nil {
		t.Fatal("expected an error reporting the failed runtime stop")
	}
	if _, statErr := os.Stat(okDir); !os.IsNotExist(statErr) {
		t.Fatalf("expected the succeeded session's directory to be removed, got %v", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(quickChatDir, failSessionID)); statErr != nil {
		t.Fatalf("expected the failed session's directory to remain: %v", statErr)
	}
	found := false
	for _, root := range snapshot.OrphanReapRoots {
		if root == wantRoot {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the removed session directory to be recorded as a reap root, got %+v", snapshot.OrphanReapRoots)
	}
	// The signal-sending phase itself is still gated off this attempt
	// (AC-TASKS-ORPHAN-REAP-006.2): no candidate records or skips yet, and
	// the poison snapshotter above would have failed the test had the host
	// snapshot been read.
	if len(snapshot.OrphanReapRecords) != 0 {
		t.Fatalf("expected no candidate records this attempt, got %+v", snapshot.OrphanReapRecords)
	}
}

// cancellingWorktreeCleanup really removes a worktree directory the way the
// production cleaner would, then cancels the job's own context mid-call —
// the same race an unarchive racing a running archive cleanup produces via
// CancelArchiveTaskResourceCleanup -> cancelAndJoinArchiveTaskResourceCleanupRuns.
type cancellingWorktreeCleanup struct {
	realPath string
	cancel   context.CancelFunc
}

func (c *cancellingWorktreeCleanup) OnTaskDeleted(context.Context, string) error { return nil }
func (c *cancellingWorktreeCleanup) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return nil, nil
}
func (c *cancellingWorktreeCleanup) CaptureArchiveSourceManifests(
	ctx context.Context, worktrees []*worktree.Worktree,
) (map[string]worktree.ArchiveSourceManifest, error) {
	return (&recordingWorktreeCleanup{}).CaptureArchiveSourceManifests(ctx, worktrees)
}
func (c *cancellingWorktreeCleanup) CleanupWorktrees(_ context.Context, _ []*worktree.Worktree) error {
	if err := os.RemoveAll(c.realPath); err != nil {
		return err
	}
	c.cancel()
	return nil
}

// AC-TASKS-ORPHAN-REAP-001.1: recording a removed path as a reap root has no
// cancellation gate, matching its "no clean-stop gate" posture. A directory
// performTaskCleanup actually removed must be recorded even when the job's
// own context is cancelled immediately afterward — the pre-existing
// context.Cause(ctx) checks between performTaskCleanup and root recording
// must not skip recording, or the removed path can never be recorded on any
// later attempt either, since gatherOrphanReapRootCandidates only considers
// paths that still exist on disk.
func TestExecuteTaskResourceCleanupJobRecordsReapRootDespiteCancellationDuringCleanup(t *testing.T) {
	svc, _, repo := createTestService(t)
	const taskID = "task-cancel-during-cleanup"
	if err := repo.CreateTask(context.Background(), &models.Task{
		ID: taskID, WorkspaceID: "ws-orphan-reap", Title: taskID,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	wtPath := filepath.Join(t.TempDir(), "wt-cancel-during-cleanup")
	if err := os.MkdirAll(wtPath, 0o755); err != nil {
		t.Fatalf("mkdir worktree dir: %v", err)
	}
	// Resolve while it still exists -- resolveOrphanReapPathBestEffort falls
	// back to an unresolved absolute path once it is gone.
	wantRoot := resolveOrphanReapPathBestEffort(wtPath)

	svc.orphanReapHostSnapshotter = poisonOrphanReapHostSnapshotter{t: t}
	ctx, cancel := context.WithCancel(context.Background())
	svc.SetWorktreeCleanup(&cancellingWorktreeCleanup{realPath: wtPath, cancel: cancel})

	job := &models.TaskResourceCleanupJob{
		ID: "job-cancel-during-cleanup", TaskID: taskID, Trigger: models.TaskResourceCleanupTriggerDelete,
	}
	snapshot := &taskResourceCleanupSnapshot{
		ArchiveSourceManifestCaptured: true,
		Worktrees:                     []*worktree.Worktree{{ID: "wt-cancel-during-cleanup", TaskID: taskID, Path: wtPath}},
	}
	err := svc.executeTaskResourceCleanupJob(ctx, job, snapshot)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("executeTaskResourceCleanupJob err = %v, want context cancellation", err)
	}
	if _, statErr := os.Stat(wtPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected the worktree directory to be really removed, got statErr=%v", statErr)
	}
	found := false
	for _, root := range snapshot.OrphanReapRoots {
		if root == wantRoot {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the removed directory %q to be recorded as a reap root despite the "+
			"job's context being cancelled during cleanup; got roots=%+v", wantRoot, snapshot.OrphanReapRoots)
	}
}

// cancellingWorktreeCleanupParent is cancellingWorktreeCleanup's sibling for
// exercising the full processTaskResourceCleanupJob entry point: it cancels
// the PARENT context passed into that function (registerTaskResourceCleanupRun
// derives runCtx from it via context.WithCancel), the same way
// CancelArchiveTaskResourceCleanup -> cancelAndJoinArchiveTaskResourceCleanupRuns
// -> run.cancel() observes it from inside a running attempt.
type cancellingWorktreeCleanupParent struct {
	realPath string
	cancel   context.CancelFunc
}

func (c *cancellingWorktreeCleanupParent) OnTaskDeleted(context.Context, string) error {
	return nil
}
func (c *cancellingWorktreeCleanupParent) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return nil, nil
}
func (c *cancellingWorktreeCleanupParent) CaptureArchiveSourceManifests(
	ctx context.Context, worktrees []*worktree.Worktree,
) (map[string]worktree.ArchiveSourceManifest, error) {
	return (&recordingWorktreeCleanup{}).CaptureArchiveSourceManifests(ctx, worktrees)
}
func (c *cancellingWorktreeCleanupParent) CleanupWorktrees(_ context.Context, _ []*worktree.Worktree) error {
	if err := os.RemoveAll(c.realPath); err != nil {
		return err
	}
	c.cancel()
	return nil
}

// AC-TASKS-ORPHAN-REAP-001.1 + AC-TASKS-ORPHAN-REAP-006.3: a reap root
// recorded in memory during a cancelled attempt must actually reach durable
// storage, not just the in-memory snapshot struct
// TestExecuteTaskResourceCleanupJobRecordsReapRootDespiteCancellationDuringCleanup
// checks. processTaskResourceCleanupJob is the only path that can persist it
// on a cancelled attempt (persistOrphanReapProgressBestEffort), and it must
// not silently drop the write because the context it was handed is the very
// one that was just cancelled.
func TestProcessTaskResourceCleanupJobPersistsReapRootDespiteCancellationDuringCleanup(t *testing.T) {
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()
	const taskID = "task-cancel-full-run"
	if err := repo.CreateTask(context.Background(), &models.Task{
		ID: taskID, WorkspaceID: "ws-orphan-reap", Title: taskID,
	}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	wtPath := filepath.Join(t.TempDir(), "wt-cancel-full-run")
	if err := os.MkdirAll(wtPath, 0o755); err != nil {
		t.Fatalf("mkdir worktree dir: %v", err)
	}
	wantRoot := resolveOrphanReapPathBestEffort(wtPath)

	svc.orphanReapHostSnapshotter = poisonOrphanReapHostSnapshotter{t: t}
	parentCtx, cancelParent := context.WithCancel(context.Background())
	svc.SetWorktreeCleanup(&cancellingWorktreeCleanupParent{realPath: wtPath, cancel: cancelParent})

	snapshot, err := json.Marshal(taskResourceCleanupSnapshot{
		Worktrees: []*worktree.Worktree{{ID: "wt-cancel-full-run", TaskID: taskID, Path: wtPath}},
	})
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	job := &models.TaskResourceCleanupJob{
		ID: "job-cancel-full-run", OperationID: "delete:job-cancel-full-run",
		TaskID: taskID, Trigger: models.TaskResourceCleanupTriggerDelete,
		State: models.TaskResourceCleanupStatePending, ResourceSnapshot: string(snapshot),
	}
	if err := repo.CreateTaskResourceCleanupJob(context.Background(), job); err != nil {
		t.Fatalf("create cleanup job: %v", err)
	}

	if err := svc.processTaskResourceCleanupJob(parentCtx, job.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("processTaskResourceCleanupJob err = %v, want context cancellation", err)
	}
	if _, statErr := os.Stat(wtPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected the worktree directory to be really removed, got statErr=%v", statErr)
	}

	var encodedSnapshot string
	if err := repo.DB().QueryRowContext(context.Background(), `
		SELECT resource_snapshot FROM task_resource_cleanup_jobs WHERE id = ?
	`, job.ID).Scan(&encodedSnapshot); err != nil {
		t.Fatalf("load persisted cleanup snapshot: %v", err)
	}
	var persisted taskResourceCleanupSnapshot
	if err := json.Unmarshal([]byte(encodedSnapshot), &persisted); err != nil {
		t.Fatalf("decode persisted cleanup snapshot: %v", err)
	}
	found := false
	for _, root := range persisted.OrphanReapRoots {
		if root == wantRoot {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected the removed directory %q to survive as a persisted reap root despite "+
			"cancellation during the full job run; persisted roots=%+v", wantRoot, persisted.OrphanReapRoots)
	}
}
