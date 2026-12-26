package lifecycle

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agent/executor"
	"github.com/kandev/kandev/internal/task/models"
)

type archiveResumeAdmissionReader struct {
	*fakeExecutorProfileReader
	taskReads int
	archiveAt int
}

func (r *archiveResumeAdmissionReader) GetTask(_ context.Context, id string) (*models.Task, error) {
	r.taskReads++
	task := &models.Task{ID: id}
	if r.archiveAt > 0 && r.taskReads >= r.archiveAt {
		now := time.Now().UTC()
		task.ArchivedAt = &now
	}
	return task, nil
}

func TestArchiveResumeConflict(t *testing.T) {
	t.Run("archived task is rejected before launch preparation", func(t *testing.T) {
		reader := &archiveResumeAdmissionReader{
			fakeExecutorProfileReader: &fakeExecutorProfileReader{
				session: &models.TaskSession{ID: "session-launch", TaskID: "task-launch", State: models.TaskSessionStateStarting},
			},
			archiveAt: 1,
		}
		log := newTestLogger()
		registry := NewExecutorRegistry(log)
		backend := &createInstanceExecutor{MockExecutor: MockExecutor{name: executor.NameStandalone}}
		registry.Register(backend)
		manager := NewManager(
			newTestRegistry(), &MockEventBus{}, registry,
			&MockCredentialsManager{}, &MockProfileResolver{}, nil,
			ExecutorFallbackWarn, "", log,
		)
		manager.dataDir = t.TempDir()
		cleanupManagerStopCh(t, manager)
		manager.SetExecutorProfileReader(reader)

		_, err := manager.Launch(context.Background(), &LaunchRequest{
			TaskID: "task-launch", SessionID: "session-launch", AgentProfileID: "profile-1", IsEphemeral: true,
		})
		if !errors.Is(err, ErrSessionTerminal) {
			t.Fatalf("Launch() error = %v, want wrapped ErrSessionTerminal", err)
		}
		if reader.taskReads != 1 {
			t.Fatalf("task reads = %d, want archived-task admission before preparation", reader.taskReads)
		}
		if got := backend.createCount.Load(); got != 0 {
			t.Fatalf("runtime CreateInstance calls = %d, want 0 for an archived task", got)
		}
	})

	t.Run("archived before resume admission", func(t *testing.T) {
		reader := &archiveResumeAdmissionReader{
			fakeExecutorProfileReader: &fakeExecutorProfileReader{
				session: &models.TaskSession{ID: "session-archive", TaskID: "task-archive", State: models.TaskSessionStateStarting},
			},
			archiveAt: 1,
		}
		manager := newExecutorProfileEnvManager(t, reader)

		err := manager.ensureLaunchSessionStillActive(context.Background(), "session-archive", executionAdmissionAgent)
		if !errors.Is(err, ErrSessionTerminal) {
			t.Fatalf("ensureLaunchSessionStillActive() error = %v, want wrapped ErrSessionTerminal", err)
		}
		if reader.taskReads != 1 {
			t.Fatalf("task reads = %d, want 1 before cleanup admission", reader.taskReads)
		}
	})

	t.Run("archive wins registration fence", func(t *testing.T) {
		reader := &archiveResumeAdmissionReader{
			fakeExecutorProfileReader: &fakeExecutorProfileReader{
				session: &models.TaskSession{ID: "session-race", TaskID: "task-race", State: models.TaskSessionStateStarting},
			},
			archiveAt: 2,
		}
		manager := newExecutorProfileEnvManager(t, reader)

		err := manager.ensureLaunchSessionStillActive(context.Background(), "session-race", executionAdmissionAgent)
		if !errors.Is(err, ErrSessionTerminal) {
			t.Fatalf("ensureLaunchSessionStillActive() error = %v, want wrapped ErrSessionTerminal", err)
		}
		if reader.taskReads != 2 {
			t.Fatalf("task reads = %d, want a check on both sides of cleanup admission", reader.taskReads)
		}
	})

	t.Run("cleanup begins before archive commit", func(t *testing.T) {
		reader := &archiveResumeAdmissionReader{
			fakeExecutorProfileReader: &fakeExecutorProfileReader{
				session:       &models.TaskSession{ID: "session-cleanup", TaskID: "task-cleanup", State: models.TaskSessionStateStarting},
				cleanupActive: true,
			},
		}
		manager := newExecutorProfileEnvManager(t, reader)

		err := manager.ensureLaunchSessionStillActive(context.Background(), "session-cleanup", executionAdmissionAgent)
		if !errors.Is(err, ErrTaskCleanupActive) {
			t.Fatalf("ensureLaunchSessionStillActive() error = %v, want typed cleanup conflict", err)
		}
		if reader.taskReads != 1 {
			t.Fatalf("task reads = %d, want archived-state read before cleanup fence", reader.taskReads)
		}
	})

	t.Run("unrelated cancelled session remains terminal", func(t *testing.T) {
		reader := &archiveResumeAdmissionReader{
			fakeExecutorProfileReader: &fakeExecutorProfileReader{
				session: &models.TaskSession{ID: "session-cancelled", TaskID: "task-cancelled", State: models.TaskSessionStateCancelled},
			},
		}
		manager := newExecutorProfileEnvManager(t, reader)

		err := manager.ensureLaunchSessionStillActive(context.Background(), "session-cancelled", executionAdmissionAgent)
		if !errors.Is(err, ErrSessionTerminal) {
			t.Fatalf("ensureLaunchSessionStillActive() error = %v, want wrapped ErrSessionTerminal", err)
		}
		if reader.taskReads != 2 {
			t.Fatalf("task reads = %d, want both task-admission checks", reader.taskReads)
		}
	})
}
