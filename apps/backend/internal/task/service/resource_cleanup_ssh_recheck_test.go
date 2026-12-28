package service

import (
	"context"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-EXECUTORS-SSH-WORKSPACES-002.4
func TestSSHReclaimRechecksLateBorrower(t *testing.T) {
	svc, repo := setupOfficeTest(t)
	svc.StopTaskResourceCleanupWorker()
	owner, env := newReclaimTask(t, svc, "Owner")
	borrower, _ := newReclaimTask(t, svc, "Borrower")
	reclaimer := &fakeSSHTaskDirReclaimer{respond: func(req SSHTaskDirReclaimRequest) (SSHTaskDirReclaimResult, error) {
		if req.CheckOwnership == nil {
			t.Fatal("missing locked ownership check")
		}
		if err := repo.CreateTaskSession(t.Context(), &models.TaskSession{ID: "late-borrower", TaskID: borrower, TaskEnvironmentID: env.ID, State: models.TaskSessionStateRunning}); err != nil {
			t.Fatal(err)
		}
		owned, detail, err := req.CheckOwnership(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if owned {
			t.Fatal("late borrower did not preserve workspace")
		}
		return SSHTaskDirReclaimResult{SkipReason: sshReclaimSkipShared, Detail: detail}, nil
	}}
	svc.SetSSHTaskDirReclaimer(reclaimer)
	snapshot := taskResourceCleanupSnapshot{TaskEnvironment: env, SSHTaskDirs: []sshReclaimTarget{enabledReclaimTarget()}}
	errs := svc.reclaimSSHTaskDirs(t.Context(), &models.TaskResourceCleanupJob{TaskID: owner}, &snapshot)
	if len(errs) != 0 || len(reclaimer.calls()) != 1 || snapshot.SSHTaskDirs[0].SkipReason != sshReclaimSkipShared {
		t.Fatalf("errs=%v targets=%+v", errs, snapshot.SSHTaskDirs)
	}
}
