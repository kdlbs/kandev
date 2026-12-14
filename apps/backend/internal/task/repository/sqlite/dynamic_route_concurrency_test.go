package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	dynamicruntime "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/dynamic"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingpolicy"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
)

// TestConcurrentResumePendingClaimsExactlyOneGeneration reproduces the
// duplicate-launch race: two callers that both observe a due retry_wait state
// at the same generation must not both receive a decision. The durable claim
// predicate is the authority, so exactly one caller succeeds and the other
// gets ErrStaleGeneration.
func TestConcurrentResumePendingClaimsExactlyOneGeneration(t *testing.T) {
	repo := newRepoForSessionTests(t)
	ctx := context.Background()
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-race", Title: "Race"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-race", TaskID: "task-race", State: models.TaskSessionStateWaitingForInput,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	elapsedDeadline := time.Now().UTC().Add(-time.Minute)
	state := dynamicruntime.RouteState{
		SessionID: "session-race", LogicalProfileID: "dynamic-1",
		ExecutionProfileID: "concrete-1", Generation: 4, ProfileVersion: 1,
		Status:          "retry_wait",
		PolicyStateJSON: `{"deadline":"` + elapsedDeadline.Format(time.RFC3339Nano) + `"}`,
		UpdatedAt:       time.Now().UTC(),
	}
	if err := repo.SaveRouteState(ctx, state); err != nil {
		t.Fatalf("SaveRouteState: %v", err)
	}

	// Each caller gets its own Engine, cache-warmed independently via
	// LoadState below, so neither caller's in-memory cache reflects the
	// other's claim. Both are therefore guaranteed to reach the durable
	// ClaimRouteStateFrom call regardless of goroutine scheduling, making the
	// SQL CAS predicate the sole discriminator without needing a rendezvous
	// barrier here.
	const callers = 2
	engines := make([]*dynamicruntime.Engine, callers)
	for i := range engines {
		engines[i] = dynamicruntime.NewEngine(
			dynamicruntime.WithPersistence(repo),
			dynamicruntime.WithStateLoader(repo),
		)
		if _, _, err := engines[i].LoadState(ctx, "session-race"); err != nil {
			t.Fatalf("warm engine cache %d: %v", i, err)
		}
	}

	var wg sync.WaitGroup
	decisions := make([]dynamicruntime.RouteDecision, callers)
	errs := make([]error, callers)
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func(i int) {
			defer wg.Done()
			decisions[i], errs[i] = engines[i].ResumePending(ctx, "session-race", 4)
		}(i)
	}
	wg.Wait()

	successes := 0
	staleCount := 0
	for _, err := range errs {
		if err == nil {
			successes++
			continue
		}
		if errors.Is(err, dynamicruntime.ErrStaleGeneration) || errors.Is(err, dynamicruntime.ErrRecoveryPending) {
			staleCount++
			continue
		}
		t.Fatalf("unexpected ResumePending error: %v", err)
	}
	if successes != 1 {
		t.Fatalf("successful claims = %d, errors = %v (want exactly 1 success)", successes, errs)
	}
	if staleCount != callers-1 {
		t.Fatalf("stale/rejected claims = %d, want %d", staleCount, callers-1)
	}
}

func TestUnclassifiedFailureClaimOnce(t *testing.T) {
	ctx := context.Background()
	repo := newRepoForSessionTests(t)
	if err := repo.CreateTask(ctx, &models.Task{ID: "task-unclassified-race", Title: "Race"}); err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: "session-unclassified-race", TaskID: "task-unclassified-race", State: models.TaskSessionStateRunning,
	}); err != nil {
		t.Fatalf("CreateTaskSession: %v", err)
	}
	state := dynamicruntime.RouteState{
		SessionID: "session-unclassified-race", LogicalProfileID: "dynamic",
		ExecutionProfileID: "candidate-a", Generation: 1, ProfileVersion: 1,
		Status: "active", UpdatedAt: time.Now().UTC(),
	}
	if err := repo.SaveRouteState(ctx, state); err != nil {
		t.Fatalf("SaveRouteState: %v", err)
	}
	profile := dynamicruntime.Profile{ID: "dynamic", Version: 1, Candidates: []dynamicruntime.Candidate{
		{ID: "candidate-a", Enabled: true, Policies: unclassifiedConcurrencyPolicy(3)},
		{ID: "candidate-b", Enabled: true},
	}}
	failure := &routingerr.Error{Code: routingerr.CodeUnknownProvider, Class: routingerr.ClassUnclassified, Phase: routingerr.PhasePromptSend}
	evidence := dynamicruntime.UnclassifiedFailureEvidence{
		TaskScope: true, TaskID: "task-unclassified-race", SessionID: state.SessionID,
		LogicalProfileID: profile.ID, ExecutionProfileID: "candidate-a", RouteGeneration: 1,
		StepKnown: true, AttemptID: "same-terminal-event", Origin: dynamicruntime.UnclassifiedOriginTerminalProvider,
		Phase: routingerr.PhasePromptSend, ProviderID: "provider-x", DiagnosticText: "unsupported response",
		DiagnosticComplete: true, CurrentAttempt: true, EvidenceKnown: true,
	}
	engines := []*dynamicruntime.Engine{
		dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo), dynamicruntime.WithStateLoader(repo)),
		dynamicruntime.NewEngine(dynamicruntime.WithPersistence(repo), dynamicruntime.WithStateLoader(repo)),
	}
	for i, engine := range engines {
		if _, _, err := engine.LoadState(ctx, state.SessionID); err != nil {
			t.Fatalf("warm engine %d: %v", i, err)
		}
	}
	var wg sync.WaitGroup
	decisions := make([]dynamicruntime.RouteDecision, len(engines))
	errs := make([]error, len(engines))
	wg.Add(len(engines))
	for i, engine := range engines {
		go func(i int, engine *dynamicruntime.Engine) {
			defer wg.Done()
			decisions[i], errs[i] = engine.ApplyUnclassifiedFailureContext(
				ctx, state.SessionID, profile, 1, "candidate-a", failure, evidence,
			)
		}(i, engine)
	}
	wg.Wait()
	successes, stale := 0, 0
	for _, err := range errs {
		switch {
		case errors.Is(err, dynamicruntime.ErrRecoveryPending):
			successes++
		case errors.Is(err, dynamicruntime.ErrStaleGeneration):
			stale++
		default:
			t.Fatalf("unexpected unclassified failure claim error: %v", err)
		}
	}
	if successes != 1 || stale != len(engines)-1 {
		t.Fatalf("snapshot claims = success %d, stale %d, errors %v; want one winner", successes, stale, errs)
	}
	loaded, err := repo.LoadRouteState(ctx, state.SessionID)
	if err != nil {
		t.Fatalf("LoadRouteState: %v", err)
	}
	var persisted dynamicruntime.PolicyState
	if err := json.Unmarshal([]byte(loaded.PolicyStateJSON), &persisted); err != nil {
		t.Fatalf("decode policy state: %v", err)
	}
	if persisted.Unclassified == nil || persisted.Unclassified.Count != 1 {
		t.Fatalf("durable streak = %+v, want exactly one claimed failure", persisted.Unclassified)
	}
}

func unclassifiedConcurrencyPolicy(threshold int64) routingpolicy.Document {
	document := routingpolicy.DefaultDocument()
	document.Unclassified = &routingpolicy.UnclassifiedPolicy{Enabled: true, ConsecutiveFailureThreshold: threshold}
	return document
}
