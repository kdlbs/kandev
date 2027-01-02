package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
)

type unarchiveCleanupWaitBarrier struct {
	started chan struct{}
	release chan struct{}
	mu      sync.Mutex
	calls   int
}

func (c *unarchiveCleanupWaitBarrier) CleanupTaskResources(context.Context, string, bool) {}

func (c *unarchiveCleanupWaitBarrier) PrepareTaskResourceCleanup(
	context.Context,
	string,
	models.TaskResourceCleanupTrigger,
	string,
	bool,
) error {
	return nil
}

func (c *unarchiveCleanupWaitBarrier) StartPreparedTaskResourceCleanup(context.Context, string) error {
	return nil
}

func (c *unarchiveCleanupWaitBarrier) CancelPreparedTaskResourceCleanup(
	ctx context.Context,
	_ string,
) error {
	c.mu.Lock()
	c.calls++
	call := c.calls
	c.mu.Unlock()
	if call != 1 {
		return nil
	}
	close(c.started)
	select {
	case <-c.release:
		return ErrCleanupCancellationRace
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestUnarchiveTaskTreeWaitsForRunningArchiveCleanup(t *testing.T) {
	ctx := context.Background()
	tasks := newFakeTaskRepo()
	tasks.addTask("root", "", "ws-1")
	tasks.addTask("child", "root", "ws-1")
	tasks.addTask("grandchild", "child", "ws-1")
	repo := newCascadeRepo(tasks)
	const cascadeID = "cascade-unarchive-wait"
	for _, taskID := range []string{"root", "child", "grandchild"} {
		changed, err := repo.ArchiveTaskIfActive(ctx, taskID, cascadeID)
		if err != nil || !changed {
			t.Fatalf("archive %s: changed=%v err=%v", taskID, changed, err)
		}
	}
	cleanup := &unarchiveCleanupWaitBarrier{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	handoff := NewHandoffService(repo, nil, nil, nil, nil, nil)
	handoff.SetTaskResourceCleaner(cleanup)

	result := make(chan error, 1)
	go func() {
		_, err := handoff.UnarchiveTaskTree(ctx, "root")
		result <- err
	}()
	select {
	case <-cleanup.started:
	case <-time.After(time.Second):
		t.Fatal("unarchive did not attempt to cancel archive cleanup")
	}
	for _, taskID := range []string{"root", "child", "grandchild"} {
		task, err := tasks.GetTask(ctx, taskID)
		if err != nil {
			t.Fatalf("load %s during cleanup: %v", taskID, err)
		}
		if task == nil || task.ArchivedAt == nil {
			t.Fatalf("task %s became active before cleanup stopped", taskID)
		}
	}
	close(cleanup.release)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("UnarchiveTaskTree after cleanup stopped: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("unarchive did not resume after cleanup stopped")
	}
	for _, taskID := range []string{"root", "child", "grandchild"} {
		task, err := tasks.GetTask(ctx, taskID)
		if err != nil {
			t.Fatalf("load restored %s: %v", taskID, err)
		}
		if task == nil || task.ArchivedAt != nil {
			t.Fatalf("task %s remains archived after cleanup stopped", taskID)
		}
	}
}

type unarchiveCleanupTimeoutController struct {
	blockedOperationID string
	started            chan struct{}
	restored           []string
	mu                 sync.Mutex
}

type delayedUnarchiveRepository struct {
	*fakeCascadeRepo
	delay time.Duration
}

func (r *delayedUnarchiveRepository) UnarchiveTaskByCascade(
	ctx context.Context,
	id, cascadeID string,
) (bool, error) {
	if err := waitForUnarchiveDelay(ctx, r.delay); err != nil {
		return false, err
	}
	return r.fakeCascadeRepo.UnarchiveTaskByCascade(ctx, id, cascadeID)
}

func (r *delayedUnarchiveRepository) UnarchiveTask(ctx context.Context, id string) (bool, error) {
	if err := waitForUnarchiveDelay(ctx, r.delay); err != nil {
		return false, err
	}
	return r.fakeCascadeRepo.UnarchiveTask(ctx, id)
}

func waitForUnarchiveDelay(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestUnarchiveRestoreUsesOperationDeadlineAfterCleanupWait(t *testing.T) {
	for _, test := range []struct {
		name    string
		cascade bool
	}{
		{name: "manual root"},
		{name: "cascade", cascade: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			tasks := newFakeTaskRepo()
			cascadeID := ""
			if test.cascade {
				cascadeID = "cascade-delayed-restore"
			}
			tasks.addArchivedTask("root", "", "ws-1", cascadeID)
			base := newCascadeRepo(tasks)
			repo := &delayedUnarchiveRepository{fakeCascadeRepo: base, delay: 40 * time.Millisecond}
			handoff := NewHandoffService(repo, nil, nil, nil, nil, nil)
			handoff.unarchiveCleanupWaitTimeout = 10 * time.Millisecond

			if _, err := handoff.UnarchiveTaskTree(context.Background(), "root"); err != nil {
				t.Fatalf("unarchive past cleanup wait deadline: %v", err)
			}
			task, err := tasks.GetTask(context.Background(), "root")
			if err != nil {
				t.Fatalf("load restored root: %v", err)
			}
			if task == nil || task.ArchivedAt != nil {
				t.Fatal("root remains archived after restoration exceeded cleanup wait deadline")
			}
		})
	}
}

func (c *unarchiveCleanupTimeoutController) CleanupTaskResources(context.Context, string, bool) {}

func (c *unarchiveCleanupTimeoutController) PrepareTaskResourceCleanup(
	context.Context,
	string,
	models.TaskResourceCleanupTrigger,
	string,
	bool,
) error {
	return nil
}

func (c *unarchiveCleanupTimeoutController) StartPreparedTaskResourceCleanup(context.Context, string) error {
	return nil
}

func (c *unarchiveCleanupTimeoutController) CancelPreparedTaskResourceCleanup(
	ctx context.Context,
	operationID string,
) error {
	if operationID != c.blockedOperationID {
		return nil
	}
	select {
	case <-c.started:
	default:
		close(c.started)
	}
	<-ctx.Done()
	return ErrCleanupCancellationRace
}

func (c *unarchiveCleanupTimeoutController) RestoreCancelledTaskResourceCleanup(
	_ context.Context,
	operationID string,
) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.restored = append(c.restored, operationID)
	return nil
}

func TestUnarchiveTaskTreeCleanupTimeoutRestoresJobs(t *testing.T) {
	tasks := newFakeTaskRepo()
	tasks.addTask("root", "", "ws-1")
	tasks.addTask("child", "root", "ws-1")
	tasks.addTask("grandchild", "child", "ws-1")
	repo := newCascadeRepo(tasks)
	const cascadeID = "cascade-unarchive-timeout"
	for _, taskID := range []string{"root", "child", "grandchild"} {
		changed, err := repo.ArchiveTaskIfActive(context.Background(), taskID, cascadeID)
		if err != nil || !changed {
			t.Fatalf("archive %s: changed=%v err=%v", taskID, changed, err)
		}
	}
	rootOperationID := string(models.TaskResourceCleanupTriggerCascadeArchive) + ":" + cascadeID + ":root"
	blockedOperationID := string(models.TaskResourceCleanupTriggerCascadeArchive) + ":" + cascadeID + ":child"
	cleanup := &unarchiveCleanupTimeoutController{
		blockedOperationID: blockedOperationID,
		started:            make(chan struct{}),
	}
	handoff := NewHandoffService(repo, nil, nil, nil, nil, nil)
	handoff.SetTaskResourceCleaner(cleanup)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	result := make(chan error, 1)
	go func() {
		_, err := handoff.UnarchiveTaskTree(ctx, "root")
		result <- err
	}()
	select {
	case <-cleanup.started:
	case <-time.After(time.Second):
		t.Fatal("unarchive did not reach blocked cleanup")
	}
	select {
	case err := <-result:
		if !errors.Is(err, ErrArchiveCleanupStillRunning) {
			t.Fatalf("UnarchiveTaskTree error = %v, want archive cleanup still running", err)
		}
		if !errors.Is(err, ErrCleanupCancellationRace) {
			t.Fatalf("UnarchiveTaskTree error = %v, want cleanup cancellation race preserved", err)
		}
	case <-time.After(time.Second):
		t.Fatal("unarchive did not stop at its short cleanup wait deadline")
	}
	for _, taskID := range []string{"root", "child", "grandchild"} {
		task, err := tasks.GetTask(context.Background(), taskID)
		if err != nil {
			t.Fatalf("load %s after timeout: %v", taskID, err)
		}
		if task == nil || task.ArchivedAt == nil {
			t.Fatalf("task %s became active after cleanup timeout", taskID)
		}
	}
	cleanup.mu.Lock()
	defer cleanup.mu.Unlock()
	if len(cleanup.restored) != 1 || cleanup.restored[0] != rootOperationID {
		t.Fatalf("restored cleanup operations = %v, want [%s]", cleanup.restored, rootOperationID)
	}
}
