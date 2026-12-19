package orchestrator

import (
	"context"
	"errors"
	"testing"

	"github.com/kandev/kandev/internal/task/models"
)

func TestQueuedDispatchAwaitingInitialAdmissionSurvivesWorkerCleanup(t *testing.T) {
	svc := createTestService(setupTestRepo(t), newMockStepGetter(), newMockTaskRepo())
	reservation := svc.markQueuedDispatchInFlight("session-admission", "queued-entry")
	claimed, err := svc.claimQueuedDispatchForExecution("session-admission", "queued-entry", reservation)
	if err != nil || !claimed {
		t.Fatalf("claim queued dispatch: claimed=%v err=%v", claimed, err)
	}

	guard := svc.lockCancelInFlightGuard("session-admission")
	defer guard.release()
	if retained := svc.retainQueuedDispatchForInitialAdmissionLocked("session-admission", "queued-entry"); retained != reservation {
		t.Fatalf("retained reservation = %p, want %p", retained, reservation)
	}

	// The async model-switch worker returns before lifecycle reaches its initial
	// prompt. Its deferred cleanup must leave the queue ownership in place.
	svc.clearQueuedDispatchInFlightIfCurrent("session-admission", reservation)
	if got := svc.acceptedQueuedDispatchForSession("session-admission"); got != reservation {
		t.Fatalf("accepted reservation after worker cleanup = %p, want %p", got, reservation)
	}
	if got := reservation.currentPhase(); got != queuedDispatchAwaitingAdmission {
		t.Fatalf("reservation phase after worker cleanup = %v, want awaiting admission", got)
	}
	if !svc.isQueuedDispatchAccepted("session-admission") {
		t.Fatal("awaiting initial admission did not block a competing Send Now")
	}
	if _, err := svc.pendingQueuedDispatchForSendNow("session-admission"); !errors.Is(err, ErrSendNowConflict) {
		t.Fatalf("Send Now result while initial prompt awaits admission = %v, want conflict", err)
	}

	svc.acceptRetainedQueuedDispatchLocked("session-admission", reservation)
	if got := reservation.currentPhase(); got != queuedDispatchLive {
		t.Fatalf("reservation phase after provider acceptance = %v, want live", got)
	}
	if svc.isQueuedDispatchAccepted("session-admission") {
		t.Fatal("provider-accepted queued dispatch still reported an admission conflict")
	}
	if _, err := svc.pendingQueuedDispatchForSendNow("session-admission"); err != nil {
		t.Fatalf("live reservation blocked Send Now: %v", err)
	}
}

func TestSessionShutdownQueuedDispatchAdmissionRefusalClearsReservation(t *testing.T) {
	ctx := context.Background()
	const (
		taskID    = "task-queued-admission-refusal"
		sessionID = "session-queued-admission-refusal"
	)
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, taskID, sessionID, models.TaskSessionStateWaitingForInput)
	svc := createTestServiceWithAgent(repo, newMockStepGetter(), newMockTaskRepo(), &mockAgentManager{})
	if _, err := svc.messageQueue.QueueMessage(
		ctx, sessionID, taskID, "restore after refusal", "", "user", false, nil,
	); err != nil {
		t.Fatalf("queue message: %v", err)
	}
	identity, err := svc.messageQueue.ResolveSessionIdentity(ctx, taskID, sessionID)
	if err != nil {
		t.Fatalf("resolve session identity: %v", err)
	}
	queued, ok, _, err := svc.messageQueue.ReserveQueuedWithAutoRunForSession(ctx, identity)
	if err != nil || !ok || queued == nil {
		t.Fatalf("reserve queued message: ok=%v queued=%v err=%v", ok, queued, err)
	}
	reservation := svc.markQueuedDispatchInFlightWithIdentityLocked(ctx, identity, queued.ID, queued)
	if reservation == nil {
		t.Fatal("mark queued dispatch in flight returned nil")
	}
	releaseDeletion, _, err := svc.sessionAdmissions.claimDeletion(sessionID)
	if err != nil {
		t.Fatalf("claim deletion: %v", err)
	}
	defer releaseDeletion()

	svc.executeQueuedMessageWithReservation(sessionID, queued, reservation)

	if svc.pendingQueuedDispatch(sessionID) != nil || svc.acceptedQueuedDispatchForSession(sessionID) != nil {
		t.Fatal("admission refusal retained the queued dispatch reservation")
	}
	status := svc.messageQueue.GetStatus(ctx, sessionID)
	if status.Count != 1 {
		t.Fatalf("restored queue count = %d, want 1", status.Count)
	}
}
