package service

import (
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.3, AC-EXECUTORS-SSH-WORKSPACES-002.5
func TestSSHWorkspaceRemovalRechecksOwnerAndIdleBorrower(t *testing.T) {
	svc, repo := setupOfficeTest(t)
	svc.StopTaskResourceCleanupWorker()
	svc.SetSSHWorkspaceRepository(repo)
	owner, env := newReclaimTask(t, svc, "workspace owner")
	borrower, _ := newReclaimTask(t, svc, "idle borrower")
	if err := repo.CreateTaskEnvironment(t.Context(), env); err != nil {
		t.Fatal(err)
	}
	row := models.SSHWorkspace{Root: testReclaimRoot, Name: "task-" + owner, OwnerTaskID: owner, State: "archived"}
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	check := func(want string) {
		t.Helper()
		reason, err := svc.CheckSSHWorkspaceRemoval(t.Context(), host, []models.SSHWorkspaceRoot{{Path: testReclaimRoot}}, row, false)
		if err != nil || reason != want {
			t.Fatalf("reason=%q err=%v want=%q", reason, err, want)
		}
	}
	archive := func(id string) {
		t.Helper()
		if err := repo.ArchiveTask(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	check("active_task")
	archive(owner)
	check("")
	if err := repo.CreateTaskSession(t.Context(), &models.TaskSession{ID: "idle-workspace-borrower", TaskID: borrower, TaskEnvironmentID: env.ID, State: models.TaskSessionStateCompleted}); err != nil {
		t.Fatal(err)
	}
	check("active_task")
	archive(borrower)
	check("")
	row = models.SSHWorkspace{Root: testReclaimRoot, Name: "foreign", State: "unknown"}
	check("acknowledgement_required")
	if reason, err := svc.CheckSSHWorkspaceRemoval(t.Context(), host, nil, row, true); err != nil || reason != "" {
		t.Fatalf("acknowledged unknown: %q %v", reason, err)
	}
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.3
func TestSSHWorkspaceRemovalFollowsTransferredHistoricalEnvironment(t *testing.T) {
	svc, repo := setupOfficeTest(t)
	svc.StopTaskResourceCleanupWorker()
	svc.SetSSHWorkspaceRepository(repo)
	owner, env := newReclaimTask(t, svc, "original owner")
	successor, _ := newReclaimTask(t, svc, "current owner")
	if err := repo.CreateTaskEnvironment(t.Context(), env); err != nil {
		t.Fatal(err)
	}
	if err := repo.ArchiveTask(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	target := enabledReclaimTarget()
	target.TaskDir = testReclaimRoot + "/tasks/task-" + owner
	job := newReclaimJob(t, repo, owner, models.TaskResourceCleanupTriggerArchive, taskResourceCleanupSnapshot{TaskEnvironment: env, SSHTaskDirs: []sshReclaimTarget{target}})
	if claimed, err := repo.MarkTaskResourceCleanupJobRunning(t.Context(), job.ID); err != nil || !claimed {
		t.Fatalf("claim cleanup: %v %v", claimed, err)
	}
	if err := repo.CompleteTaskResourceCleanupJob(t.Context(), job.ID, models.TaskResourceCleanupStateSucceeded, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.TransferTaskEnvironmentOwnership(t.Context(), env.ID, owner, env.OwnershipGeneration, successor); err != nil {
		t.Fatal(err)
	}
	row := models.SSHWorkspace{Root: testReclaimRoot, Name: "task-" + owner, OwnerTaskID: owner, State: "archived"}
	host := models.SSHWorkspaceRemovalHost{Host: testReclaimHost, Port: 2222, SSHUser: "dev", HostFingerprint: "SHA256:pinned"}
	check := func(want string) {
		t.Helper()
		reason, err := svc.CheckSSHWorkspaceRemoval(t.Context(), host, nil, row, false)
		if err != nil || reason != want {
			t.Fatalf("reason=%q err=%v want=%q", reason, err, want)
		}
	}
	check("active_task")
	if err := repo.ArchiveTask(t.Context(), successor); err != nil {
		t.Fatal(err)
	}
	check("")
	borrower, _ := newReclaimTask(t, svc, "idle borrower")
	if err := repo.CreateTaskSession(t.Context(), &models.TaskSession{ID: "transferred-idle-borrower", TaskID: borrower, TaskEnvironmentID: env.ID, State: models.TaskSessionStateCompleted}); err != nil {
		t.Fatal(err)
	}
	check("active_task")
}
