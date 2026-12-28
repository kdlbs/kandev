package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.2, AC-EXECUTORS-SSH-WORKSPACES-001.3, AC-EXECUTORS-SSH-WORKSPACES-001.7
func TestSSHWorkspaceAttribution(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	row := func(name string) models.SSHWorkspace {
		return models.SSHWorkspace{Root: testReclaimRoot, Name: name, State: "unknown"}
	}
	report := models.SSHWorkspaceScan{Roots: []models.SSHWorkspaceRoot{{Path: testReclaimRoot, Aliases: []string{"/alias"}}}, Workspaces: []models.SSHWorkspace{
		row("task-default"), row("task-archived"), row("custom-deleted"), row("task-private"), row("unmatched"), row("task-owner.kandev-removing-op"), row("unrecorded.kandev-removing-fake"),
	}}
	target := enabledReclaimTarget()
	target.TaskDir = testReclaimRoot + "/tasks/custom-deleted"
	target.Outcome = "skipped"
	target.SkipReason = "unpushed_commits"
	encoded, _ := json.Marshal(taskResourceCleanupSnapshot{SSHTaskDirs: []sshReclaimTarget{target}})
	jobs := []*models.TaskResourceCleanupJob{{TaskID: "deleted", ResourceSnapshot: string(encoded), UpdatedAt: now}}
	running := []*models.ExecutorRunning{{TaskID: "running-owner", Metadata: sshRunningMetadata("/alias/tasks/task-default", true)}}
	records := []*models.SSHWorkspaceRemoval{{ID: "op", Host: host.Host, Port: host.Port, SSHUser: host.SSHUser, HostFingerprint: host.HostFingerprint, Root: testReclaimRoot, Name: "task-owner", TaskID: "archived", Phase: "deleting"}}
	lookup := func(_ context.Context, id string) (*models.Task, bool, error) {
		switch id {
		case "running-owner":
			return &models.Task{ID: id, Title: "Running owner"}, true, nil
		case "archived":
			return &models.Task{ID: id, Title: "Archived task", ArchivedAt: &now}, true, nil
		case "private":
			return &models.Task{ID: id, Title: "Secret title"}, false, nil
		default:
			return nil, false, repoerrors.ErrTaskNotFound
		}
	}
	if err := attributeSSHWorkspaces(t.Context(), &report, host, running, jobs, records, lookup); err != nil {
		t.Fatal(err)
	}
	expected := []string{"active", "archived", "deleted", "active", "unknown", "archived", "unknown"}
	for i, state := range expected {
		if report.Workspaces[i].State != state {
			t.Fatalf("row %d: %+v", i, report.Workspaces[i])
		}
	}
	if report.Workspaces[0].Task == nil || report.Workspaces[0].Task.ID != "running-owner" {
		t.Fatal("exact running path must win over name")
	}
	if report.Workspaces[2].LastCleanup == nil || report.Workspaces[2].LastCleanup.Reason != "unpushed_commits" {
		t.Fatal("cleanup reason missing")
	}
	if report.Workspaces[3].Task != nil {
		t.Fatal("unreadable task disclosed")
	}
	if report.Workspaces[5].Name != "task-owner" || report.Workspaces[5].RemovalID != "op" || report.Workspaces[5].BlockedReason != "removal_incomplete" {
		t.Fatalf("lost removal provenance: %+v", report.Workspaces[5])
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.2
func TestSSHWorkspaceAttributionSharedByRunningTasks(t *testing.T) {
	now := time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	report := models.SSHWorkspaceScan{Workspaces: []models.SSHWorkspace{{Root: testReclaimRoot, Name: "shared"}}}
	path := testReclaimRoot + "/tasks/shared"
	running := []*models.ExecutorRunning{
		{TaskID: "archived", Metadata: sshRunningMetadata(path, true)},
		{TaskID: "borrower", Metadata: sshRunningMetadata(path, true)},
	}
	lookup := func(_ context.Context, id string) (*models.Task, bool, error) {
		task := &models.Task{ID: id}
		if id == "archived" {
			task.ArchivedAt = &now
		}
		return task, true, nil
	}

	if err := attributeSSHWorkspaces(t.Context(), &report, host, running, nil, nil, lookup); err != nil {
		t.Fatal(err)
	}
	row := report.Workspaces[0]
	if row.State != "active" || row.OwnerTaskID != "borrower" || row.BlockedReason != "active_task" {
		t.Fatalf("shared workspace must show its active user: %+v", row)
	}
}

func TestSSHWorkspaceAttributionLookupFailure(t *testing.T) {
	report := models.SSHWorkspaceScan{Workspaces: []models.SSHWorkspace{{Root: "/work", Name: "task-known"}}}
	err := attributeSSHWorkspaces(t.Context(), &report, models.SSHWorkspaceRemovalHost{}, nil, nil, nil, func(context.Context, string) (*models.Task, bool, error) {
		return nil, false, errors.New("database unavailable")
	})
	if err == nil {
		t.Fatal("database failure must not become unknown ownership")
	}
}

func TestSSHWorkspaceServiceReadsDurableHistory(t *testing.T) {
	svc, repo := setupOfficeTest(t)
	svc.SetSSHWorkspaceRepository(repo)
	target := enabledReclaimTarget()
	target.Outcome = "skipped"
	newReclaimJob(t, repo, "deleted-owner", models.TaskResourceCleanupTriggerDelete, taskResourceCleanupSnapshot{SSHTaskDirs: []sshReclaimTarget{target}})
	report := models.SSHWorkspaceScan{Workspaces: []models.SSHWorkspace{{Root: testReclaimRoot, Name: "task-abc123", State: "unknown"}}}
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	if err := svc.AnnotateSSHWorkspaces(t.Context(), host, &report); err != nil {
		t.Fatal(err)
	}
	if report.Workspaces[0].State != "deleted" || report.Workspaces[0].LastCleanup == nil {
		t.Fatalf("history was not loaded: %+v", report)
	}
	svc.SetSSHWorkspaceRepository(nil)
	if err := svc.AnnotateSSHWorkspaces(t.Context(), host, &report); err == nil {
		t.Fatal("missing repository must fail closed")
	}
}

func TestSSHWorkspaceServiceOmitsUnreadableTaskTitle(t *testing.T) {
	svc, _, repo := createTestService(t)
	seedScopedWorkspaces(t, repo)
	svc.SetSSHWorkspaceRepository(repo)
	for _, user := range []string{"user-a", "user-b"} {
		report := models.SSHWorkspaceScan{Workspaces: []models.SSHWorkspace{{Root: "/work", Name: "task-task-b"}}}
		if err := svc.AnnotateSSHWorkspaces(ctxAs(user), models.SSHWorkspaceRemovalHost{}, &report); err != nil {
			t.Fatal(err)
		}
		row := report.Workspaces[0]
		if row.State != "active" {
			t.Fatalf("owner state lost: %+v", row)
		}
		if user == "user-a" && row.Task != nil {
			t.Fatal("unreadable task title disclosed")
		}
		if user == "user-b" && (row.Task == nil || row.Task.Title != "B's task") {
			t.Fatal("readable task link missing")
		}
	}
}

func TestSSHWorkspacePendingCleanupHasNoOutcome(t *testing.T) {
	svc, repo := setupOfficeTest(t)
	svc.SetSSHWorkspaceRepository(repo)
	target := enabledReclaimTarget()
	newReclaimJob(t, repo, "not-yet-cleaned", models.TaskResourceCleanupTriggerDelete, taskResourceCleanupSnapshot{SSHTaskDirs: []sshReclaimTarget{target}})
	report := models.SSHWorkspaceScan{Workspaces: []models.SSHWorkspace{{Root: testReclaimRoot, Name: "task-abc123"}}}
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	if err := svc.AnnotateSSHWorkspaces(t.Context(), host, &report); err != nil {
		t.Fatal(err)
	}
	if report.Workspaces[0].State != "deleted" {
		t.Fatal("pending cleanup still establishes ownership")
	}
	if report.Workspaces[0].LastCleanup != nil {
		t.Fatal("a pending job has no completed cleanup outcome")
	}
}
