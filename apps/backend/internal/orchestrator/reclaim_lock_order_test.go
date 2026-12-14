package orchestrator

import (
	"context"
	"testing"
	"time"

	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/messagequeue"
)

func TestReclaimIdleSessionSkipsBusyLifecycleLock(t *testing.T) {
	svc, _ := newServiceWithRealRepo(t)
	svc.messageQueue = messagequeue.NewServiceMemory(testLogger())
	const sessionID = "busy-lifecycle-reclaim"

	releaseLifecycle := svc.acquireSessionLifecycleLock(sessionID)
	lifecycleHeld := true
	defer func() {
		if lifecycleHeld {
			releaseLifecycle()
		}
	}()
	done := make(chan error, 1)
	go func() {
		done <- svc.reclaimIdleSession(context.Background(), sessionID)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("reclaimIdleSession: %v", err)
		}
	case <-time.After(5 * time.Second):
		releaseLifecycle()
		lifecycleHeld = false
		<-done
		t.Fatal("optional reclaim waited for the session lifecycle lock")
	}

	admissionDone := make(chan error, 1)
	go func() {
		admissionDone <- svc.messageQueue.WithSessionAdmission(context.Background(), sessionID, func(context.Context) error {
			return nil
		})
	}()
	select {
	case err := <-admissionDone:
		if err != nil {
			t.Fatalf("reacquire session admission: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reclaim kept session queue admission after skipping the busy lifecycle lock")
	}
}
