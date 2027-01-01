package projects

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func configureArchiveWorkspace(f *workerLifecycleFixture, workerID string, workspace taskservice.ProjectWorkerArchiveWorkspace) {
	if f.tasks.workspaces == nil {
		f.tasks.workspaces = map[string][]taskservice.ProjectWorkerArchiveWorkspace{}
	}
	f.tasks.workspaces[workerID] = []taskservice.ProjectWorkerArchiveWorkspace{workspace}
}

func TestProjectArchiveSafe(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Title: "Safe worker", Prompt: "Publish", AutoArchive: true,
	})
	sibling := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{Title: "Failed sibling", Prompt: "Fail"})
	checkout, remote, source := makePublishedClone(t)
	configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
		RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
	})
	artifact := filepath.Join(checkout, "README.md")
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-safe", "sub-safe", "Published", []string{artifact})

	view, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "accept-safe",
	})
	if err != nil {
		t.Fatalf("accept safe worker: %v", err)
	}
	if view.ReviewState != WorkerStateArchived || view.BlockedReason != nil {
		t.Fatalf("archived worker view = %#v", view)
	}
	task, err := f.tasks.GetTask(ctx, worker.WorkerTaskID)
	if err != nil || task.ArchivedAt == nil {
		t.Fatalf("worker task not archived: %#v %v", task, err)
	}
	if len(f.lifecycle.archiveCalls) != 1 {
		t.Fatalf("archive calls = %d, want 1", len(f.lifecycle.archiveCalls))
	}
	guard := f.lifecycle.archiveCalls[0]
	if guard.TaskID != worker.WorkerTaskID || guard.ProjectID != project.ID ||
		guard.ParentID != project.MainTaskID || guard.ReportID != report.ReportID ||
		guard.Generation != report.Generation || guard.CleanupEpoch != 0 {
		t.Fatalf("archive guard = %#v", guard)
	}

	history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].ArchiveState != "archived" || history[0].Summary != "Published" {
		t.Fatalf("archive history = %#v", history)
	}
	if len(history[0].Artifacts) != 1 || history[0].Artifacts[0] == artifact {
		t.Fatalf("handoff artifacts not retained independently: %#v", history[0].Artifacts)
	}
	retained, err := os.ReadFile(history[0].Artifacts[0])
	if err != nil || string(retained) != "hello\n" {
		t.Fatalf("read retained artifact = %q, %v", retained, err)
	}
	// History stays readable and a stale retry cannot archive again.
	if _, err := f.service.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "retry-archived",
	}); !errors.Is(err, ErrStaleWorkerState) {
		t.Fatalf("retry archived worker = %v, want ErrStaleWorkerState", err)
	}
	if len(f.lifecycle.archiveCalls) != 1 {
		t.Fatalf("retry repeated archive: %v", f.lifecycle.archiveCalls)
	}
	siblingTask, err := f.tasks.GetTask(ctx, sibling.WorkerTaskID)
	if err != nil {
		t.Fatal(err)
	}
	if siblingTask.ArchivedAt != nil {
		t.Fatalf("sibling was archived: %#v", siblingTask)
	}
	siblingView, err := f.service.GetWorker(ctx, project.MainTaskID, sibling.WorkerTaskID)
	if err != nil || siblingView.ReviewState != WorkerStateWorking {
		t.Fatalf("sibling changed: %#v %v", siblingView, err)
	}
}

func TestProjectArchiveDirty(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		prepare   func(t *testing.T, checkout string)
		wantError string
	}{
		{
			name: "untracked file",
			prepare: func(t *testing.T, checkout string) {
				if err := os.WriteFile(filepath.Join(checkout, "notes.local"), []byte("dirty\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "untracked",
		},
		{
			name: "stash",
			prepare: func(t *testing.T, checkout string) {
				if err := os.WriteFile(filepath.Join(checkout, "stashed.txt"), []byte("saved\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				runGit(t, checkout, "stash", "push", "--include-untracked", "-m", "wip")
			},
			wantError: "stash",
		},
		{
			name: "unpublished commit",
			prepare: func(t *testing.T, checkout string) {
				if err := os.WriteFile(filepath.Join(checkout, "local.txt"), []byte("local only\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				runGit(t, checkout, "add", "local.txt")
				runGit(t, checkout, "commit", "-m", "unpublished")
			},
			wantError: "unpublished",
		},
		{
			name: "assume-unchanged tracked edit",
			prepare: func(t *testing.T, checkout string) {
				runGit(t, checkout, "update-index", "--assume-unchanged", "README.md")
				if err := os.WriteFile(filepath.Join(checkout, "README.md"), []byte("hidden local output\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "hidden",
		},
		{
			name: "skip-worktree tracked edit",
			prepare: func(t *testing.T, checkout string) {
				runGit(t, checkout, "update-index", "--skip-worktree", "README.md")
				if err := os.WriteFile(filepath.Join(checkout, "README.md"), []byte("hidden local output\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantError: "hidden",
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			f := newWorkerLifecycleFixture(t)
			project := f.createProject(t, DelegationModeAdvisory)
			worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
			checkout, remote, source := makePublishedClone(t)
			configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
				RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
			})
			workspace := taskservice.ProjectWorkerArchiveWorkspace{
				RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
			}
			if err := preflightArchiveWorkspace(ctx, workspace); err != nil {
				t.Fatalf("clean baseline preflight: %v", err)
			}
			session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
			report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-dirty", "sub-dirty", "Dirty", nil)
			tt.prepare(t, checkout)
			if err := preflightArchiveWorkspace(ctx, workspace); !errors.Is(err, ErrCleanupBlocked) || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("dirty preflight = %v, want blocked with %q", err, tt.wantError)
			}
			view, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
				WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
				RequestID: "accept-dirty",
			})
			if err != nil {
				t.Fatalf("accept dirty worker: %v", err)
			}
			if view.ReviewState != WorkerStateArchiveBlocked || view.BlockedReason == nil ||
				!strings.Contains(*view.BlockedReason, tt.wantError) {
				t.Fatalf("dirty worker view = %#v", view)
			}
			task, _ := f.tasks.GetTask(ctx, worker.WorkerTaskID)
			if task.ArchivedAt != nil {
				t.Fatalf("dirty worker archived: %#v", task)
			}
			if len(f.lifecycle.archiveCalls) != 0 {
				t.Fatalf("dirty preflight reached archive: %v", f.lifecycle.archiveCalls)
			}
			history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
			if err != nil || len(history) != 1 || history[0].ArchiveState != "blocked" {
				t.Fatalf("blocked history = %#v, %v", history, err)
			}
			if _, _, _, err := f.service.ResolveTaskLaunch(ctx, task, session, "", "", ""); !errors.Is(err, ErrCleanupBlocked) {
				t.Fatalf("blocked worker launch = %v, want ErrCleanupBlocked", err)
			}
			// Direct chat is fenced while cleanup is blocked.
			if err := f.service.AdmitOperatorWorkerInput(ctx, project.WorkspaceID, project.ID, worker.WorkerTaskID, "draft"); !errors.Is(err, ErrCleanupBlocked) {
				t.Fatalf("blocked direct chat = %v, want ErrCleanupBlocked", err)
			}
		})
	}

	t.Run("retry after removing dirty work", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
		checkout, remote, source := makePublishedClone(t)
		configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
			RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
		})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-retry", "sub-retry", "Retry", nil)
		untracked := filepath.Join(checkout, "dirty.txt")
		if err := os.WriteFile(untracked, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		blocked, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-retry",
		})
		if err != nil || blocked.ReviewState != WorkerStateArchiveBlocked {
			t.Fatalf("accept before retry = %#v, %v", blocked, err)
		}
		if err := os.Remove(untracked); err != nil {
			t.Fatal(err)
		}
		retried, err := f.service.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "retry-clean",
		})
		if err != nil || retried.ReviewState != WorkerStateArchived {
			t.Fatalf("retry after clean = %#v, %v", retried, err)
		}
		if len(f.lifecycle.archiveCalls) != 1 {
			t.Fatalf("successful retry archive calls = %d, want 1", len(f.lifecycle.archiveCalls))
		}
	})
}

func TestProjectArchiveCancel(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
	checkout, remote, source := makePublishedClone(t)
	configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
		RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
	})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-cancel-archive", "sub-cancel-archive", "Cancel", nil)
	untracked := filepath.Join(checkout, "dirty.txt")
	if err := os.WriteFile(untracked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "accept-cancel",
	})
	if err != nil || blocked.ReviewState != WorkerStateArchiveBlocked {
		t.Fatalf("accept blocked = %#v, %v", blocked, err)
	}
	cancelled, err := f.service.CancelCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "cancel-cleanup",
	})
	if err != nil {
		t.Fatalf("CancelCleanupByCoordinator: %v", err)
	}
	if cancelled.ReviewState != WorkerStateAccepted || cancelled.BlockedReason != nil ||
		!containsAction(cancelled.AllowedActions, ActionAllowedRequestChanges) {
		t.Fatalf("cancelled cleanup view = %#v", cancelled)
	}
	review, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
	if err != nil || review.CleanupEpoch != 1 || review.State != WorkerStateAccepted {
		t.Fatalf("review after cancel = %#v, %v", review, err)
	}
	history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil || len(history) != 1 || history[0].ArchiveState != "retained" {
		t.Fatalf("history after cancel = %#v, %v", history, err)
	}
	revised, err := f.service.RequestChangesByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "revise-after-cancel", Message: "Change and reaccept",
	})
	if err != nil || revised.Generation != report.Generation+1 || revised.ReviewState != WorkerStateWorking {
		t.Fatalf("revise after cancel = %#v, %v", revised, err)
	}
	if _, err := f.service.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "stale-retry",
	}); !errors.Is(err, ErrStaleWorkerState) {
		t.Fatalf("stale retry after cancel/revise = %v, want ErrStaleWorkerState", err)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("stale retry archived worker: %v", f.lifecycle.archiveCalls)
	}

	// A new acceptance under the original worker setting can opt into cleanup.
	if err := os.Remove(untracked); err != nil {
		t.Fatal(err)
	}
	report2 := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-cancel-2", "sub-cancel-2", "Revised", nil)
	archived, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report2.ReportID, Generation: report2.Generation,
		RequestID: "accept-after-cancel",
	})
	if err != nil || archived.ReviewState != WorkerStateArchived {
		t.Fatalf("new acceptance cleanup = %#v, %v", archived, err)
	}
	if len(f.lifecycle.archiveCalls) != 1 || f.lifecycle.archiveCalls[0].CleanupEpoch != 1 {
		t.Fatalf("new acceptance archive guard = %#v", f.lifecycle.archiveCalls)
	}
}

func containsAction(actions []string, action string) bool {
	for _, candidate := range actions {
		if candidate == action {
			return true
		}
	}
	return false
}

func TestProjectArchiveRecovery(t *testing.T) {
	ctx := context.Background()

	t.Run("before stamp restart waits for retry", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
		checkout, remote, source := makePublishedClone(t)
		configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
			RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
		})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-rec-1", "sub-rec-1", "Recover", nil)
		// Persist an accepted pending cleanup as if the backend crashed before stamping.
		review, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
		if err != nil {
			t.Fatal(err)
		}
		review.State = WorkerStateArchivePending
		review.LatestReportID = report.ReportID
		if err := f.service.store.UpdateReview(ctx, review); err != nil {
			t.Fatal(err)
		}
		if err := f.service.store.AcceptReport(ctx, review, &WorkerReport{
			ID: report.ReportID, ProjectID: project.ID, WorkerTaskID: worker.WorkerTaskID,
			Generation: report.Generation, Summary: "Recover",
		}, "pending"); err != nil {
			t.Fatal(err)
		}
		restarted := f.newService()
		restarted.RecoverProjectArchive(ctx)
		if len(f.lifecycle.archiveCalls) != 0 {
			t.Fatalf("recovery archived before stamp without retry: %v", f.lifecycle.archiveCalls)
		}
		afterRecovery, _ := restarted.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
		if afterRecovery.ReviewState != WorkerStateArchivePending {
			t.Fatalf("pending recovery state = %s", afterRecovery.ReviewState)
		}
		retried, err := restarted.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "retry-after-crash",
		})
		if err != nil || retried.ReviewState != WorkerStateArchived {
			t.Fatalf("retry after crash = %#v, %v", retried, err)
		}
		if len(f.lifecycle.archiveCalls) != 1 {
			t.Fatalf("archive calls after retry = %d, want 1", len(f.lifecycle.archiveCalls))
		}
	})

	t.Run("after stamp reconciles without second archive or notification", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-rec-2", "sub-rec-2", "Stamped", nil)
		review, err := f.service.store.GetReview(ctx, worker.WorkerTaskID)
		if err != nil {
			t.Fatal(err)
		}
		review.State = WorkerStateArchivePending
		review.LatestReportID = report.ReportID
		if err := f.service.store.UpdateReview(ctx, review); err != nil {
			t.Fatal(err)
		}
		if err := f.service.store.AcceptReport(ctx, review, &WorkerReport{
			ID: report.ReportID, ProjectID: project.ID, WorkerTaskID: worker.WorkerTaskID,
			Generation: report.Generation, Summary: "Stamped",
		}, "pending"); err != nil {
			t.Fatal(err)
		}
		f.tasks.mu.Lock()
		now := time.Now().UTC()
		f.tasks.tasks[worker.WorkerTaskID].ArchivedAt = &now
		f.tasks.mu.Unlock()
		f.changes = nil
		restarted := f.newService()
		restarted.RecoverProjectArchive(ctx)
		after, err := restarted.GetWorker(ctx, project.MainTaskID, worker.WorkerTaskID)
		if err != nil {
			t.Fatal(err)
		}
		if after.ReviewState != WorkerStateArchived || after.BlockedReason != nil {
			t.Fatalf("recovery state = %#v", after)
		}
		history, _, err := restarted.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
		if err != nil || len(history) != 1 || history[0].ArchiveState != "archived" {
			t.Fatalf("recovered history = %#v, %v", history, err)
		}
		if len(f.lifecycle.archiveCalls) != 0 {
			t.Fatalf("recovery re-ran archive: %v", f.lifecycle.archiveCalls)
		}
		if len(f.changes) != 0 {
			t.Fatalf("recovery emitted duplicate notifications: %v", f.changes)
		}
		restarted.RecoverProjectArchive(ctx)
		if len(f.changes) != 0 || len(f.lifecycle.archiveCalls) != 0 {
			t.Fatalf("second recovery was not idempotent: changes=%v calls=%v", f.changes, f.lifecycle.archiveCalls)
		}
	})
}

func TestProjectArchiveOwnership(t *testing.T) {
	ctx := context.Background()

	t.Run("shared checkout retains hashes", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
		shared := t.TempDir()
		sharedFile := filepath.Join(shared, "shared.txt")
		if err := os.WriteFile(sharedFile, []byte("shared payload\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		before := fileHash(t, sharedFile)
		configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
			RepositoryID: "repo-1", SourcePath: shared, RemoteURL: "https://github.com/acme/repo.git",
			CheckoutPath: shared, Owned: true,
		})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-shared", "sub-shared", "Shared", nil)
		view, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-shared",
		})
		if err != nil {
			t.Fatal(err)
		}
		if view.ReviewState != WorkerStateArchiveBlocked || view.BlockedReason == nil ||
			!strings.Contains(*view.BlockedReason, "shared checkout storage") {
			t.Fatalf("shared checkout view = %#v", view)
		}
		if after := fileHash(t, sharedFile); after != before {
			t.Fatalf("shared file hash changed: %s -> %s", before, after)
		}
		if len(f.lifecycle.archiveCalls) != 0 {
			t.Fatalf("shared checkout archived: %v", f.lifecycle.archiveCalls)
		}
	})

	t.Run("local-only and unverified ownership retained", func(t *testing.T) {
		f := newWorkerLifecycleFixture(t)
		project := f.createProject(t, DelegationModeAdvisory)
		worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
		checkout, _, source := makePublishedClone(t)
		configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
			RepositoryID: "repo-1", SourcePath: source, RemoteURL: "", CheckoutPath: checkout, Owned: true,
		})
		session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
		report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-local", "sub-local", "Local only", nil)
		view, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "accept-local",
		})
		if err != nil {
			t.Fatal(err)
		}
		if view.ReviewState != WorkerStateArchiveBlocked || view.BlockedReason == nil ||
			!strings.Contains(*view.BlockedReason, "local-only") {
			t.Fatalf("local-only view = %#v", view)
		}
		if _, err := os.Stat(filepath.Join(checkout, "README.md")); err != nil {
			t.Fatalf("local-only checkout removed: %v", err)
		}
		configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
			RepositoryID: "repo-1", SourcePath: source, RemoteURL: "https://example.com/repo.git",
			CheckoutPath: checkout, Owned: false,
		})
		retried, err := f.service.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
			WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
			RequestID: "retry-unowned",
		})
		if err != nil {
			t.Fatal(err)
		}
		if retried.ReviewState != WorkerStateArchiveBlocked || retried.BlockedReason == nil ||
			!strings.Contains(*retried.BlockedReason, "ownership could not be verified") {
			t.Fatalf("unowned retry view = %#v", retried)
		}
		if len(f.lifecycle.archiveCalls) != 0 {
			t.Fatalf("unowned checkout archived: %v", f.lifecycle.archiveCalls)
		}
	})
}

func TestProjectArchiveParent(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	pendingWorker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
	reviewableWorker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{})

	// Pending handoff is blocked on dirty work and must not be retried while
	// the project archive suspends cleanup.
	checkout, remote, source := makePublishedClone(t)
	configureArchiveWorkspace(f, pendingWorker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
		RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
	})
	if err := os.WriteFile(filepath.Join(checkout, "dirty.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pendingSession := f.addWorkerSession(pendingWorker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	pendingReport := f.submitAndReadyReport(t, pendingWorker.WorkerTaskID, pendingSession.ID, "turn-parent-1", "sub-parent-1", "Pending handoff", nil)
	if _, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: pendingWorker.WorkerTaskID, ReportID: pendingReport.ReportID, Generation: pendingReport.Generation,
		RequestID: "accept-parent-pending",
	}); err != nil {
		t.Fatal(err)
	}

	// A reviewable worker without acceptance must never become accepted by
	// project archive, restore, or deletion.
	reviewSession := f.addWorkerSession(reviewableWorker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	reviewReport := f.submitAndReadyReport(t, reviewableWorker.WorkerTaskID, reviewSession.ID, "turn-parent-2", "sub-parent-2", "Unaccepted", nil)

	if _, err := f.service.Archive(ctx, project.WorkspaceID, project.ID); err != nil {
		t.Fatalf("Archive project: %v", err)
	}
	history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil || len(history) != 1 || history[0].ReportID != pendingReport.ReportID {
		t.Fatalf("history after archive = %#v, %v", history, err)
	}
	if _, err := f.service.RetryCleanupByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: pendingWorker.WorkerTaskID, ReportID: pendingReport.ReportID, Generation: pendingReport.Generation,
		RequestID: "retry-while-archived",
	}); !errors.Is(err, ErrInvalidProject) {
		t.Fatalf("retry while project archived = %v, want ErrInvalidProject", err)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("project archive triggered worker cleanup: %v", f.lifecycle.archiveCalls)
	}

	if _, err := f.service.Restore(ctx, project.WorkspaceID, project.ID); err != nil {
		t.Fatalf("Restore project: %v", err)
	}
	restoredPending, err := f.service.GetWorker(ctx, project.MainTaskID, pendingWorker.WorkerTaskID)
	if err != nil || restoredPending.ReviewState != WorkerStateArchiveBlocked {
		t.Fatalf("pending worker after restore = %#v, %v", restoredPending, err)
	}
	restoredReviewable, err := f.service.GetWorker(ctx, project.MainTaskID, reviewableWorker.WorkerTaskID)
	if err != nil || restoredReviewable.ReviewState != WorkerStateReviewable || restoredReviewable.LatestReportID == nil ||
		*restoredReviewable.LatestReportID != reviewReport.ReportID {
		t.Fatalf("reviewable worker after restore = %#v, %v", restoredReviewable, err)
	}
	history, _, err = f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil || len(history) != 1 {
		t.Fatalf("restore changed acceptance history: %#v, %v", history, err)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("project restore triggered worker cleanup: %v", f.lifecycle.archiveCalls)
	}

	if err := f.service.Delete(ctx, project.WorkspaceID, project.ID, false, false); err != nil {
		t.Fatalf("Delete project: %v", err)
	}
	if len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("project delete triggered worker archive cleanup: %v", f.lifecycle.archiveCalls)
	}
	if _, err := f.service.store.Get(ctx, project.WorkspaceID, project.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("project after delete = %v, want ErrNotFound", err)
	}
}

func TestProjectArchiveRejectsHostArtifact(t *testing.T) {
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{AutoArchive: true})
	checkout, remote, source := makePublishedClone(t)
	configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
		RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
	})
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-host", "sub-host", "Result", []string{filepath.Join(source, "README.md")})
	view, err := f.service.AcceptWorkerByCoordinator(context.Background(), project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation, RequestID: "outside",
	})
	if err != nil || view.ReviewState != WorkerStateArchiveBlocked || len(f.lifecycle.archiveCalls) != 0 {
		t.Fatalf("out-of-scope artifact must prevent archive: %#v, %v", view, err)
	}
}

func TestProjectArchiveUnverifiedSubmodule(t *testing.T) {
	checkout, _, _ := makePublishedClone(t)
	_, remote, _ := makePublishedClone(t)
	runGit(t, checkout, "-c", "protocol.file.allow=always", "submodule", "add", remote, "nested")
	runGit(t, checkout, "commit", "-m", "add submodule")
	if err := requireCleanGitCheckout(context.Background(), checkout, "repo"); !errors.Is(err, ErrCleanupBlocked) ||
		!strings.Contains(err.Error(), "submodule publication") {
		t.Fatalf("unverified nested repository = %v", err)
	}
}

func TestProjectArchivePartial(t *testing.T) {
	ctx := context.Background()
	f := newWorkerLifecycleFixture(t)
	project := f.createProject(t, DelegationModeAdvisory)
	worker := f.createWorker(t, project.MainTaskID, CreateWorkerRequest{
		Title: "Safe worker", Prompt: "Publish", AutoArchive: true,
	})
	f.lifecycle.postCommitErr = &taskservice.CascadePostCommitError{Err: errors.New("cleanup failed")}
	checkout, remote, source := makePublishedClone(t)
	configureArchiveWorkspace(f, worker.WorkerTaskID, taskservice.ProjectWorkerArchiveWorkspace{
		RepositoryID: "repo-1", SourcePath: source, RemoteURL: remote, CheckoutPath: checkout, Owned: true,
	})
	artifact := filepath.Join(checkout, "README.md")
	session := f.addWorkerSession(worker.WorkerTaskID, models.TaskSessionStateWaitingForInput)
	report := f.submitAndReadyReport(t, worker.WorkerTaskID, session.ID, "turn-safe", "sub-safe", "Published", []string{artifact})

	view, err := f.service.AcceptWorkerByCoordinator(ctx, project.MainTaskID, WorkerActionRequest{
		WorkerTaskID: worker.WorkerTaskID, ReportID: report.ReportID, Generation: report.Generation,
		RequestID: "accept-safe",
	})
	if err != nil {
		t.Fatalf("accept safe worker: %v", err)
	}
	if view.ReviewState != WorkerStateArchived || view.BlockedReason != nil {
		t.Fatalf("archived worker view = %#v", view)
	}
	history, _, err := f.service.WorkerHistory(ctx, project.WorkspaceID, project.ID, "", 50)
	if err != nil || len(history) != 1 || history[0].ArchiveState != "partial" {
		t.Fatalf("partial cleanup history = %#v, %v", history, err)
	}
}
