package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/worktree"
)

type inspectionFailingWorktreeCleanup struct {
	inspErr    *worktree.CleanupInspectionError
	cleanupErr error
}

func (f inspectionFailingWorktreeCleanup) cleanupError() error {
	if f.cleanupErr != nil {
		return f.cleanupErr
	}
	if f.inspErr == nil {
		return nil
	}
	return f.inspErr
}

func (f inspectionFailingWorktreeCleanup) OnTaskDeleted(context.Context, string) error {
	return f.cleanupError()
}

func (f inspectionFailingWorktreeCleanup) GetAllByTaskID(context.Context, string) ([]*worktree.Worktree, error) {
	return nil, nil
}

func (f inspectionFailingWorktreeCleanup) CleanupWorktrees(context.Context, []*worktree.Worktree) error {
	return f.cleanupError()
}

func (f inspectionFailingWorktreeCleanup) CleanupWorktreesWithOptions(context.Context, []*worktree.Worktree, worktree.WorktreeCleanupOptions) error {
	return f.cleanupError()
}

// @covers AC-PLATFORM-RUNTIME-FAILURE-ATTRIBUTION-001.6
// @covers AC-TASKS-RUNTIME-CLEANUP-001.9
// @covers AC-TASKS-RUNTIME-CLEANUP-001.32
func TestResourceCleanupInspectionFailureAttributesStageAndReason(t *testing.T) {
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()
	log, logs := newObservedServiceLogger(t)
	svc.logger = log

	inspErr := &worktree.CleanupInspectionError{
		Stage:  worktree.CleanupInspectionStageBranch,
		Reason: worktree.CleanupInspectionReasonRepoUnavailable,
		Err:    errors.New("simulated repo unavailable"),
	}
	svc.SetWorktreeCleanup(inspectionFailingWorktreeCleanup{inspErr: inspErr})

	snapshot, err := json.Marshal(taskResourceCleanupSnapshot{
		Worktrees:                     []*worktree.Worktree{{ID: "wt-insp", TaskID: "task-insp"}},
		ArchiveSourceManifestCaptured: true,
	})
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}

	job := &models.TaskResourceCleanupJob{
		ID:               "job-insp-fail",
		OperationID:      "delete:job-insp-fail",
		TaskID:           "task-insp",
		Trigger:          models.TaskResourceCleanupTriggerDelete,
		State:            models.TaskResourceCleanupStatePending,
		ResourceSnapshot: string(snapshot),
	}
	if err := repo.CreateTaskResourceCleanupJob(ctx, job); err != nil {
		t.Fatalf("create cleanup job: %v", err)
	}

	err = svc.processTaskResourceCleanupJob(ctx, job.ID)
	if err == nil {
		t.Fatal("processTaskResourceCleanupJob succeeded, want error")
	}

	var gotInspErr *worktree.CleanupInspectionError
	if !errors.As(err, &gotInspErr) {
		t.Fatalf("error %v does not unwrap to CleanupInspectionError", err)
	}
	if gotInspErr.Stage != worktree.CleanupInspectionStageBranch {
		t.Fatalf("stage = %q, want %q", gotInspErr.Stage, worktree.CleanupInspectionStageBranch)
	}
	if gotInspErr.Reason != worktree.CleanupInspectionReasonRepoUnavailable {
		t.Fatalf("reason = %q, want %q", gotInspErr.Reason, worktree.CleanupInspectionReasonRepoUnavailable)
	}

	reloaded, err := repo.GetTaskResourceCleanupJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("get job: %v", err)
	}
	if reloaded.State != models.TaskResourceCleanupStateRetryWait {
		t.Fatalf("job state = %q, want retry_wait", reloaded.State)
	}

	entries := logs.FilterMessage("task resource cleanup job entered retry wait or failed").All()
	if len(entries) != 1 {
		t.Fatalf("logged retry entries = %d, want 1", len(entries))
	}
	ctxMap := entries[0].ContextMap()
	if ctxMap["job_id"] != job.ID || ctxMap["task_id"] != job.TaskID {
		t.Fatalf("context map = %+v, want job_id=%s task_id=%s", ctxMap, job.ID, job.TaskID)
	}
	if ctxMap["attempt"] != int64(reloaded.Attempts) && ctxMap["attempt"] != reloaded.Attempts {
		t.Fatalf("logged attempt = %v, want %d", ctxMap["attempt"], reloaded.Attempts)
	}
	if ctxMap["stage"] != worktree.CleanupInspectionStageBranch || ctxMap["reason"] != worktree.CleanupInspectionReasonRepoUnavailable {
		t.Fatalf("logged stage/reason = %v/%v, want %s/%s", ctxMap["stage"], ctxMap["reason"],
			worktree.CleanupInspectionStageBranch, worktree.CleanupInspectionReasonRepoUnavailable)
	}
}

func TestCleanupConflictDeadline(t *testing.T) {
	ctx := context.Background()
	svc, _, repo := createTestService(t)
	svc.StopTaskResourceCleanupWorker()

	beforeDeadline := time.Now().UTC()
	nextAttemptAt := beforeDeadline.Add(time.Hour)
	snapshot, err := json.Marshal(taskResourceCleanupSnapshot{
		Worktrees:                     []*worktree.Worktree{{ID: "wt-deadline", TaskID: "task-deadline"}},
		ArchiveSourceManifestCaptured: true,
	})
	if err != nil {
		t.Fatalf("encode snapshot: %v", err)
	}
	job := &models.TaskResourceCleanupJob{
		ID: "job-conflict-deadline", OperationID: "delete:job-conflict-deadline", TaskID: "task-deadline",
		Trigger: models.TaskResourceCleanupTriggerDelete, State: models.TaskResourceCleanupStateRetryWait,
		Attempts: 3, NextAttemptAt: &nextAttemptAt, ResourceSnapshot: string(snapshot),
	}
	if err := repo.CreateTaskResourceCleanupJob(ctx, job); err != nil {
		t.Fatalf("create cleanup job: %v", err)
	}
	registrationConflict := &worktree.CleanupInspectionError{
		Stage: worktree.CleanupInspectionStageRegistration, Reason: worktree.CleanupInspectionReasonCompetingRegistration,
		WorktreeID: "wt-deadline", Comparison: worktree.CleanupComparisonRecordedRegistration,
		Action:           worktree.CleanupInspectionActionInspectRegistration,
		RecordedEvidence: true, ObservedEvidence: true, Err: errors.New("registration conflict"),
	}
	commitConflict := &worktree.CleanupInspectionError{
		Stage: worktree.CleanupInspectionStageCommit, Reason: worktree.CleanupInspectionReasonCommitMismatch,
		WorktreeID: "wt-commit", Comparison: worktree.CleanupComparisonRecordedCommit,
		Action:           worktree.CleanupInspectionActionCompareCommit,
		RecordedEvidence: true, ObservedEvidence: true, Err: errors.New("commit conflict"),
	}
	directoryConflict := &worktree.CleanupInspectionError{
		Stage:            worktree.CleanupInspectionStageOwnership,
		Reason:           worktree.CleanupInspectionReasonTaskDirectoryIdentityMismatch,
		Comparison:       worktree.CleanupComparisonRecordedDirectoryIdentity,
		Action:           worktree.CleanupInspectionActionInspectTaskDirectory,
		RecordedEvidence: true, ObservedEvidence: true,
		Err: errors.New("replacement task directory"),
	}
	cleanupConflict := errors.Join(registrationConflict, commitConflict, directoryConflict)
	svc.SetWorktreeCleanup(inspectionFailingWorktreeCleanup{cleanupErr: cleanupConflict})

	for restart := range 2 {
		restarted := newServiceOverRepository(t, repo)
		restarted.StopTaskResourceCleanupWorker()
		if err := restarted.resumeTaskResourceCleanupJobs(ctx, beforeDeadline); err != nil {
			t.Fatalf("restart %d before deadline: %v", restart+1, err)
		}
	}

	if err := svc.processTaskResourceCleanupJob(ctx, job.ID); err != nil {
		t.Fatalf("process future cleanup job: %v; future jobs must not be claimed", err)
	}
	persisted, err := repo.GetTaskResourceCleanupJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("reload cleanup job: %v", err)
	}
	if persisted.State != models.TaskResourceCleanupStateRetryWait || persisted.Attempts != 3 ||
		persisted.NextAttemptAt == nil || !persisted.NextAttemptAt.Equal(nextAttemptAt) {
		t.Fatalf("future cleanup job changed before its deadline: %#v", persisted)
	}

	if err := svc.processDueTaskResourceCleanupJobsAt(ctx, nextAttemptAt); err != nil {
		t.Fatalf("process cleanup at deadline: %v", err)
	}
	persisted, err = repo.GetTaskResourceCleanupJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("reload cleanup job after due conflict: %v", err)
	}
	if persisted.State != models.TaskResourceCleanupStateRetryWait || persisted.Attempts != 4 || persisted.NextAttemptAt == nil {
		t.Fatalf("due conflict did not retain one scheduled retry: %#v", persisted)
	}
	for _, detail := range []string{
		worktree.CleanupComparisonRecordedRegistration,
		worktree.CleanupInspectionActionInspectRegistration,
		worktree.CleanupComparisonRecordedCommit,
		worktree.CleanupInspectionActionCompareCommit,
		worktree.CleanupComparisonRecordedDirectoryIdentity,
		worktree.CleanupInspectionActionInspectTaskDirectory,
	} {
		if !strings.Contains(persisted.LastError, detail) {
			t.Fatalf("persisted conflict diagnostic %q missing from %q", detail, persisted.LastError)
		}
	}

	staleAttempt := persisted.Attempts
	svc.SetWorktreeCleanup(inspectionFailingWorktreeCleanup{})
	if err := svc.processDueTaskResourceCleanupJobsAt(ctx, *persisted.NextAttemptAt); err != nil {
		t.Fatalf("repair ownership and process next due attempt: %v", err)
	}
	recovered, err := repo.GetTaskResourceCleanupJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("reload recovered cleanup job: %v", err)
	}
	if recovered.State != models.TaskResourceCleanupStateSucceeded || recovered.Attempts != staleAttempt+1 {
		t.Fatalf("repaired ownership did not permit recovery: %#v", recovered)
	}
	updated, err := repo.CompleteClaimedTaskResourceCleanupJob(
		ctx, job.ID, staleAttempt, models.TaskResourceCleanupStateFailed, "stale claim", nil,
	)
	if err != nil || updated {
		t.Fatalf("stale attempt completion = %v, %v; want false, nil", updated, err)
	}
	afterStaleClaim, err := repo.GetTaskResourceCleanupJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("reload cleanup job after stale claim: %v", err)
	}
	if afterStaleClaim.State != models.TaskResourceCleanupStateSucceeded || afterStaleClaim.LastError != recovered.LastError {
		t.Fatalf("stale claim mutated recovered job: before=%#v after=%#v", recovered, afterStaleClaim)
	}
}
