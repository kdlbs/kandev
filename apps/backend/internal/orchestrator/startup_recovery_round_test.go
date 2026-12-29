package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/mattn/go-sqlite3"
)

func TestStartupRetryDisposition(t *testing.T) {
	for _, test := range []struct {
		err  error
		want bool
	}{
		{context.DeadlineExceeded, true},
		{sqlite3.Error{Code: sqlite3.ErrBusy}, true},
		{sqlite3.Error{Code: sqlite3.ErrLocked}, true},
		{lifecycle.ErrResumeWorkspaceStopping, true},
		{&lifecycle.BootstrapFailure{Code: models.AgentErrorCauseCodeRuntimeCleanupFailed, Cause: lifecycle.ErrResumeWorkspaceStopping}, true},
		{context.Canceled, false},
		{fmt.Errorf("previous operation: %w", ErrResumeAttemptCancelled), false},
		{errors.New("context deadline exceeded"), false},
		{&lifecycle.BootstrapFailure{Code: models.AgentErrorCauseCodeAuthenticationRequired, Cause: context.DeadlineExceeded}, false},
	} {
		if got := isRetryableStartupFailure(test.err); got != test.want {
			t.Errorf("retryable(%v) = %t, want %t", test.err, got, test.want)
		}
	}
}

func TestStartupRetryBudget(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		service := &Service{}
		started := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), startupRecoveryBudget)
		defer cancel()
		if !service.waitStartupRound(ctx, 2) || time.Since(started) != 5*time.Second {
			t.Fatal("second startup wait must take five seconds")
		}
		if !service.waitStartupRound(ctx, 3) || time.Since(started) != 20*time.Second {
			t.Fatal("third startup wait must take fifteen seconds")
		}
		remaining := startupRecoveryBudget - time.Since(started)
		time.Sleep(remaining - time.Second)
		if service.waitStartupRound(ctx, 3) || time.Since(started) != startupRecoveryBudget {
			t.Fatal("backoff must end with the startup round deadline")
		}
	})
}

func TestStartupRetryOwnership(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	round := &startupRecoveryRound{id: "winner", sessionID: "session", cancel: cancel}
	service := &Service{startupRecoveryRounds: map[string]*startupRecoveryRound{"session": round}}
	if service.cancelStartupRound("session", "superseded") || ctx.Err() != nil {
		t.Fatal("stale cancel affected a newer round")
	}
	service.removeStartupRound(&startupRecoveryRound{id: "superseded", sessionID: "session"})
	if service.startupRound("session") != round {
		t.Fatal("stale completion removed a newer round")
	}
	if !service.cancelStartupRound("session", "winner") || ctx.Err() == nil {
		t.Fatal("current round was not cancelled")
	}
}

type immediateStartupClock struct{}

func (immediateStartupClock) Now() time.Time { return time.Now() }
func (immediateStartupClock) WaitUntil(ctx context.Context, _ time.Time) bool {
	return ctx.Err() == nil
}

func TestStartupRetrySucceedsOnSecondAttempt(t *testing.T) {
	fixture := newRecoveryProjectionFixture(t, "startup-round")
	ctx := context.Background()
	service, _ := newTestServiceWithObservedLogger(t, fixture.repo)
	service.config.RetryClock = immediateStartupClock{}
	session, err := fixture.repo.GetTaskSession(ctx, fixture.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	round := &startupRecoveryRound{
		id: "startup-test", taskID: fixture.taskID, sessionID: fixture.sessionID,
		deadline: time.Now().Add(startupRecoveryBudget), nativeID: "native-startup-round",
		profileID: session.AgentProfileID, priorState: session.State,
	}
	service.startupRecoveryRounds = map[string]*startupRecoveryRound{session.ID: round}
	calls := 0
	service.runStartupRound(context.WithValue(ctx, startupRoundKey{}, round), fixture.repo, round, func(context.Context) (*LaunchSessionResponse, error) {
		calls++
		got, err := fixture.repo.GetTaskSession(ctx, session.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.State == models.TaskSessionStateFailed {
			t.Fatal("intermediate failure leaked into session state")
		}
		if calls == 1 {
			return nil, context.DeadlineExceeded
		}
		return &LaunchSessionResponse{Success: true, AgentExecutionID: "restored"}, nil
	})
	latest, err := fixture.repo.GetTaskSession(ctx, session.ID)
	if err != nil {
		t.Fatal(err)
	}
	marker, _ := latest.Metadata[startupRecoveryMetadata].(map[string]any)
	if calls != 2 || marker["phase"] != "restored" {
		t.Fatalf("calls = %d, outcome = %v", calls, marker)
	}
}

func TestStartupRetryAdmission(t *testing.T) {
	fixture := newRecoveryProjectionFixture(t, "retry-admission")
	ctx := context.Background()
	service, _ := newTestServiceWithObservedLogger(t, fixture.repo)
	if err := fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, models.SessionMetaKeyAgentDeliveryRecovery, models.AgentDeliveryRecovery{
		Phase: models.AgentDeliveryRecoveryUncertain, SessionID: fixture.sessionID,
		IncarnationID: fixture.incarnation, HarnessGeneration: 1,
	}); err != nil {
		t.Fatal(err)
	}
	response, err := service.startRecoveryRound(ctx, fixture.taskID, fixture.sessionID, "", true, func(context.Context) (*LaunchSessionResponse, error) {
		t.Error("startup recovery launched across an existing delivery recovery decision")
		return nil, nil
	})
	if err != nil || response != nil || service.startupRound(fixture.sessionID) != nil {
		t.Fatalf("delivery guard was intercepted by startup recovery: %+v, %v", response, err)
	}
}

func TestStartupRetryRestart(t *testing.T) {
	fixture := newRecoveryProjectionFixture(t, "retry-restart")
	ctx := context.Background()
	service, _ := newTestServiceWithObservedLogger(t, fixture.repo)
	if err := fixture.repo.SetSessionMetadataKey(ctx, fixture.sessionID, startupRecoveryMetadata, startupRecoveryStatus{
		ID: "previous-backend", Phase: "retrying", Try: 2, Total: 3,
	}); err != nil {
		t.Fatal(err)
	}
	_, _, eligible, err := service.loadSilentRestoreSession(ctx, models.SilentRestoreCandidate{
		SessionID: fixture.sessionID,
	}, fixture.taskID)
	if err != nil || eligible || service.startupRound(fixture.sessionID) != nil {
		t.Fatalf("restarted backend admitted an orphaned retry round: eligible=%v, error=%v", eligible, err)
	}
}
