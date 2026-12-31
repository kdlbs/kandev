package orchestrator

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	agentsettingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

// TestConcurrentDynamicPolicyRecoveryLaunchesExactlyOnce reproduces two
// recovery-timer fires racing on the same due generation (e.g. a duplicate
// schedule or a backend-restart reschedule overlapping a still-live timer)
// within one Service. Both goroutines share the session route-operation lock,
// so the loser's fresh loadDueDynamicPolicyState re-read sees the winner's
// "retrying" status and returns early. The exact-status CAS in
// ClaimRouteStateFrom is never exercised here — see
// TestConcurrentDynamicPolicyRecoveryClaimContendsOnSQLCAS for the independent
// Service case.
func TestConcurrentDynamicPolicyRecoveryLaunchesExactlyOnce(t *testing.T) {
	ctx := context.Background()
	const (
		taskID            = "task-policy-race"
		sessionID         = "session-policy-race"
		executionID       = "execution-policy-race"
		dynamicProfileID  = "profile-dynamic-race"
		concreteProfileID = "profile-concrete-race"
	)

	repo := setupTestRepo(t)
	resolver := newDynamicPolicyRaceResolver(t, repo, dynamicProfileID, concreteProfileID)
	seedDynamicPolicyRecoveryState(t, repo, taskID, sessionID, executionID, dynamicProfileID, concreteProfileID)
	warmDynamicPolicyRecoveryState(t, resolver, sessionID, "warm engine cache")

	var launches int32
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			atomic.AddInt32(&launches, 1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "relaunch-" + req.SessionID}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-race"] = &wfmodels.WorkflowStep{ID: "step-race", WorkflowID: "wf1", Name: "Work"}

	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver.ProfileExecutionResolver)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry the task"})

	var wg sync.WaitGroup
	wg.Add(2)
	for i := 0; i < 2; i++ {
		go func() {
			defer wg.Done()
			svc.runDynamicPolicyRecovery(ctx, sessionID, 4)
		}()
	}
	wg.Wait()

	if got := atomic.LoadInt32(&launches); got != 1 {
		t.Fatalf("successor launches = %d, want exactly 1 (duplicate prompt delivery)", got)
	}
	agentManager.mu.Lock()
	stopCalls := len(agentManager.stopAgentWithReasonArgs)
	agentManager.mu.Unlock()
	if stopCalls != 1 {
		t.Fatalf("predecessor stop calls = %d, want exactly 1", stopCalls)
	}
}

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.8
func TestDynamicPolicyRecoveryDoesNotContinueCompletedTask(t *testing.T) {
	ctx := context.Background()
	const (
		taskID            = "task-policy-completed"
		sessionID         = "session-policy-completed"
		dynamicProfileID  = "profile-policy-completed"
		concreteProfileID = "concrete-policy-completed"
	)
	repo := setupTestRepo(t)
	resolver := newDynamicPolicyRaceResolver(t, repo, dynamicProfileID, concreteProfileID)
	seedDynamicPolicyRecoveryState(t, repo, taskID, sessionID, "execution-policy-completed", dynamicProfileID, concreteProfileID)
	warmDynamicPolicyRecoveryState(t, resolver, sessionID, "warm completed-task policy route")
	require.NoError(t, repo.UpdateTaskState(ctx, taskID, v1.TaskStateCompleted))

	var launches int32
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, _ *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			atomic.AddInt32(&launches, 1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "unexpected-policy-successor"}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateCompleted)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-race"] = &wfmodels.WorkflowStep{ID: "step-race", WorkflowID: "wf1", Name: "Work"}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentManager)
	svc.SetProfileExecutionResolver(resolver.ProfileExecutionResolver)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry the task"})

	svc.runDynamicPolicyRecovery(ctx, sessionID, 4)

	require.Zero(t, atomic.LoadInt32(&launches), "a due policy retry cannot continue a completed task")
	session, err := repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	require.Equal(t, dynamicRouteStatusActionRequired, session.RouteState)
	task, err := repo.GetTask(ctx, taskID)
	require.NoError(t, err)
	require.Equal(t, v1.TaskStateCompleted, task.State)
}

// dynamicPolicyRaceResolver exposes the underlying engine so the test can
// warm its in-memory cache exactly as production restart-recovery does via
// LoadState, before firing the two racing claims.
type dynamicPolicyRaceResolver struct {
	*agentruntime.ProfileExecutionResolver
	engine *dynamicruntime.Engine
}

func (r *dynamicPolicyRaceResolver) EngineForTest() *dynamicruntime.Engine { return r.engine }

func newDynamicPolicyRaceResolver(
	t *testing.T, repo *sqliterepo.Repository, dynamicProfileID, concreteProfileID string,
) *dynamicPolicyRaceResolver {
	return newDynamicPolicyRaceResolverWithPersistence(t, repo, dynamicProfileID, concreteProfileID, repo)
}

// newDynamicPolicyRaceResolverWithPersistence lets a caller substitute the
// engine's durable persistence (e.g. a rendezvous barrier around
// ClaimRouteStateFrom) while state reads still go through the real repo.
func newDynamicPolicyRaceResolverWithPersistence(
	t *testing.T, repo *sqliterepo.Repository, dynamicProfileID, concreteProfileID string,
	persistence dynamicruntime.Persistence,
) *dynamicPolicyRaceResolver {
	t.Helper()
	dbPath := t.TempDir() + "/agent-settings.db"
	db, err := sqlx.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	profileRepo, cleanup, err := agentsettingsstore.Provide(db, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cleanup() })
	ctx := context.Background()
	for _, agent := range []*agentsettingsmodels.Agent{
		{ID: "dynamic", Name: "dynamic"},
		{ID: "concrete-agent", Name: "concrete-agent"},
	} {
		if err := profileRepo.CreateAgent(ctx, agent); err != nil {
			t.Fatal(err)
		}
	}
	for _, profile := range []*agentsettingsmodels.AgentProfile{
		{ID: dynamicProfileID, AgentID: "dynamic", Name: "Cascade", Enabled: true},
		{ID: concreteProfileID, AgentID: "concrete-agent", Name: "Concrete", Enabled: true},
	} {
		if err := profileRepo.CreateAgentProfile(ctx, profile); err != nil {
			t.Fatal(err)
		}
	}
	if err := profileRepo.CreateDynamicAgentProfile(ctx,
		&agentsettingsmodels.DynamicAgentProfile{ProfileID: dynamicProfileID, Version: 1},
		[]agentsettingsmodels.DynamicAgentRoute{{
			DynamicProfileID:   dynamicProfileID,
			ExecutionProfileID: concreteProfileID,
			Enabled:            true,
		}},
	); err != nil {
		t.Fatal(err)
	}
	engine := dynamicruntime.NewEngine(
		dynamicruntime.WithPersistence(persistence),
		dynamicruntime.WithStateLoader(repo),
	)
	return &dynamicPolicyRaceResolver{
		ProfileExecutionResolver: agentruntime.NewProfileExecutionResolver(profileRepo, engine, true),
		engine:                   engine,
	}
}

// seedDynamicPolicyRecoveryState creates one due route state and its session projection.
func seedDynamicPolicyRecoveryState(
	t *testing.T,
	repo *sqliterepo.Repository,
	taskID, sessionID, executionID, dynamicProfileID, concreteProfileID string,
) {
	t.Helper()
	ctx := context.Background()
	seedSession(t, repo, taskID, sessionID, "step-race")
	session, err := repo.GetTaskSession(ctx, sessionID)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	session.AgentProfileID = dynamicProfileID
	session.ExecutionProfileID = concreteProfileID
	session.RouteGeneration = 4
	if err := repo.UpdateTaskSession(ctx, session); err != nil {
		t.Fatalf("update session: %v", err)
	}
	seedExecutorRunning(t, repo, sessionID, taskID, executionID)

	elapsedDeadline := time.Now().UTC().Add(-time.Minute)
	if err := repo.SaveRouteState(ctx, dynamicruntime.RouteState{
		SessionID: sessionID, LogicalProfileID: dynamicProfileID,
		ExecutionProfileID: concreteProfileID, Generation: 4, ProfileVersion: 1,
		Status:          routeStatusRetryWait,
		PolicyStateJSON: `{"deadline":"` + elapsedDeadline.Format(time.RFC3339Nano) + `"}`,
		UpdatedAt:       time.Now().UTC(),
	}); err != nil {
		t.Fatalf("SaveRouteState: %v", err)
	}
}

// warmDynamicPolicyRecoveryState loads the route into one engine's local cache.
func warmDynamicPolicyRecoveryState(t *testing.T, resolver *dynamicPolicyRaceResolver, sessionID, label string) {
	t.Helper()
	if _, _, err := resolver.EngineForTest().LoadState(context.Background(), sessionID); err != nil {
		t.Fatalf("%s: %v", label, err)
	}
}

// claimRendezvousBarrier wraps the real repository's durable claim so the
// first two concurrent callers are guaranteed to both arrive at
// ClaimRouteStateFrom before either one executes it, rather than leaving
// that to goroutine scheduling luck. Only that first pair rendezvous: a
// buggy claim can let both callers proceed to a downstream recovery path
// (e.g. markDynamicRouteActionRequired) that reaches this same method again,
// and those later calls pass straight through rather than waiting for a
// third party that will never arrive. repoDouble sends every other
// Persistence/StateLoader method straight to the repository.
type claimRendezvousBarrier struct {
	Repository *sqliterepo.Repository
	t          *testing.T

	mu      sync.Mutex
	seen    int
	release chan struct{}
}

func newClaimRendezvousBarrier(t *testing.T, repo *sqliterepo.Repository) *claimRendezvousBarrier {
	return &claimRendezvousBarrier{Repository: repo, t: t}
}

// rendezvous blocks the first arrival until a second one arrives, then
// releases both together; the third and any later arrival never blocks. It
// reports (via t.Errorf, safe from any goroutine) and returns false if no
// second caller shows up within the timeout, so a regression that stops a
// caller short of the claim fails the test instead of hanging it.
func (b *claimRendezvousBarrier) rendezvous() bool {
	b.mu.Lock()
	b.seen++
	seen := b.seen
	if seen == 1 {
		b.release = make(chan struct{})
	}
	release := b.release
	if seen == 2 {
		close(release)
	}
	b.mu.Unlock()
	if seen != 1 {
		return true
	}
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	select {
	case <-release:
		return true
	case <-timer.C:
		b.t.Errorf("claim rendezvous timed out waiting for a second caller")
		return false
	}
}

func (b *claimRendezvousBarrier) ClaimRouteStateFrom(
	ctx context.Context,
	expectedGeneration int64,
	expectedStatus string,
	state dynamicruntime.RouteState,
) (bool, error) {
	if !b.rendezvous() {
		return false, errors.New("claim rendezvous timed out waiting for a second caller")
	}
	return b.Repository.ClaimRouteStateFrom(ctx, expectedGeneration, expectedStatus, state)
}

// TestConcurrentDynamicPolicyRecoveryClaimContendsOnSQLCAS complements
// TestConcurrentDynamicPolicyRecoveryLaunchesExactlyOnce: that test's two
// goroutines share one Service, so the session route-operation lock serializes
// them before either reaches the durable claim and the SQL CAS in
// ClaimRouteStateFrom is never the discriminator. This test uses two
// independent Service instances -- as two separate backend processes racing
// the same durable row would -- each with its own cancelInFlight map and its
// own Engine (cache-warmed independently), sharing only the underlying
// repository. A rendezvous barrier around ClaimRouteStateFrom forces both to
// arrive at the durable claim before either executes it, so only the SQL
// predicate decides the winner.
func TestConcurrentDynamicPolicyRecoveryClaimContendsOnSQLCAS(t *testing.T) {
	ctx := context.Background()
	const (
		taskID            = "task-policy-race-cas"
		sessionID         = "session-policy-race-cas"
		executionID       = "execution-policy-race-cas"
		dynamicProfileID  = "profile-dynamic-race-cas"
		concreteProfileID = "profile-concrete-race-cas"
	)

	repo := setupTestRepo(t)
	barrier := newClaimRendezvousBarrier(t, repo)
	resolverA := newDynamicPolicyRaceResolverWithPersistence(t, repo, dynamicProfileID, concreteProfileID, newRepoDouble(barrier))
	resolverB := newDynamicPolicyRaceResolverWithPersistence(t, repo, dynamicProfileID, concreteProfileID, newRepoDouble(barrier))
	seedDynamicPolicyRecoveryState(t, repo, taskID, sessionID, executionID, dynamicProfileID, concreteProfileID)
	warmDynamicPolicyRecoveryState(t, resolverA, sessionID, "warm engine A cache")
	warmDynamicPolicyRecoveryState(t, resolverB, sessionID, "warm engine B cache")

	var launches int32
	agentManager := &mockAgentManager{
		launchAgentFunc: func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
			atomic.AddInt32(&launches, 1)
			return &executor.LaunchAgentResponse{AgentExecutionID: "relaunch-" + req.SessionID}, nil
		},
	}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-race"] = &wfmodels.WorkflowStep{ID: "step-race", WorkflowID: "wf1", Name: "Work"}

	svcA := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentManager)
	svcA.SetProfileExecutionResolver(resolverA.ProfileExecutionResolver)
	svcA.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry the task"})

	svcB := createTestServiceWithScheduler(repo, stepGetter, taskRepo, agentManager)
	svcB.SetProfileExecutionResolver(resolverB.ProfileExecutionResolver)
	svcB.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry the task"})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		svcA.runDynamicPolicyRecovery(ctx, sessionID, 4)
	}()
	go func() {
		defer wg.Done()
		svcB.runDynamicPolicyRecovery(ctx, sessionID, 4)
	}()
	wg.Wait()

	if got := atomic.LoadInt32(&launches); got != 1 {
		t.Fatalf("successor launches = %d, want exactly 1 (duplicate prompt delivery)", got)
	}
	agentManager.mu.Lock()
	stopCalls := len(agentManager.stopAgentWithReasonArgs)
	agentManager.mu.Unlock()
	if stopCalls != 1 {
		t.Fatalf("predecessor stop calls = %d, want exactly 1", stopCalls)
	}
}

type dynamicPolicySessionWriteBarrier struct {
	Repository *sqliterepo.Repository
	prepared   chan struct{}
	release    <-chan struct{}
	once       sync.Once
}

func (r *dynamicPolicySessionWriteBarrier) UpdateTaskSession(ctx context.Context, session *models.TaskSession) error {
	if err := r.Repository.UpdateTaskSession(ctx, session); err != nil {
		return err
	}
	if session.RouteState == "retrying" && session.State == models.TaskSessionStateCreated {
		r.once.Do(func() { close(r.prepared) })
		<-r.release
	}
	return nil
}

func TestDynamicPolicyRecoveryWaitsForExplicitRouteOperation(t *testing.T) {
	ctx := context.Background()
	const (
		taskID            = "task-policy-lock-explicit-first"
		sessionID         = "session-policy-lock-explicit-first"
		dynamicProfileID  = "profile-policy-lock-explicit-first"
		concreteProfileID = "concrete-policy-lock-explicit-first"
	)
	repo := setupTestRepo(t)
	resolver := newDynamicPolicyRaceResolver(t, repo, dynamicProfileID, concreteProfileID)
	seedDynamicPolicyRecoveryState(t, repo, taskID, sessionID, "execution-lock-first", dynamicProfileID, concreteProfileID)
	warmDynamicPolicyRecoveryState(t, resolver, sessionID, "warm explicit-first route")
	svc := newPolicyRecoveryLockTestService(t, repo, resolver, taskID, sessionID)

	releaseExplicit := svc.acquireSessionRouteOperationLock(sessionID)
	policyDone := make(chan struct{})
	go func() {
		defer close(policyDone)
		svc.runDynamicPolicyRecovery(ctx, sessionID, 4)
	}()
	t.Cleanup(func() {
		releaseExplicit()
		<-policyDone
	})
	waitForRouteOperationLockRefs(t, svc, sessionID, 2)
	state, err := repo.LoadRouteState(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, routeStatusRetryWait, state.Status, "the timer must not claim or reset the route while explicit recovery owns the session")
	releaseExplicit()
	<-policyDone

	state, err = repo.LoadRouteState(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, dynamicRouteStatusActionRequired, state.Status, "the failed policy launch must leave one recoverable outcome")
}

func TestExplicitRecoveryWaitsForPolicyRouteOperation(t *testing.T) {
	ctx := context.Background()
	const (
		taskID            = "task-policy-lock-policy-first"
		sessionID         = "session-policy-lock-policy-first"
		dynamicProfileID  = "profile-policy-lock-policy-first"
		concreteProfileID = "concrete-policy-lock-policy-first"
	)
	repo := setupTestRepo(t)
	resolver := newDynamicPolicyRaceResolver(t, repo, dynamicProfileID, concreteProfileID)
	seedDynamicPolicyRecoveryState(t, repo, taskID, sessionID, "execution-policy-first", dynamicProfileID, concreteProfileID)
	warmDynamicPolicyRecoveryState(t, resolver, sessionID, "warm policy-first route")
	svc := newPolicyRecoveryLockTestService(t, repo, resolver, taskID, sessionID)

	releasePolicy := make(chan struct{})
	var releaseOnce sync.Once
	releasePolicyAndWait := func() { releaseOnce.Do(func() { close(releasePolicy) }) }
	prepared := make(chan struct{})
	svc.repo = newRepoDouble(&dynamicPolicySessionWriteBarrier{Repository: repo, prepared: prepared, release: releasePolicy})
	policyDone := make(chan struct{})
	go func() {
		defer close(policyDone)
		svc.runDynamicPolicyRecovery(ctx, sessionID, 4)
	}()
	t.Cleanup(func() {
		releasePolicyAndWait()
		<-policyDone
	})
	select {
	case <-prepared:
	case <-time.After(5 * time.Second):
		t.Fatal("policy recovery did not reach its claimed session projection")
	}

	explicitDone := make(chan error, 1)
	explicitSettled := make(chan struct{})
	go func() {
		defer close(explicitSettled)
		_, err := svc.resumeTaskSessionWithContinuationAndReservation(ctx, taskID, sessionID,
			executor.ResumeOptions{RecoveryAction: "continue_from_history"}, nil, nil)
		explicitDone <- err
	}()
	t.Cleanup(func() {
		releasePolicyAndWait()
		<-policyDone
		<-explicitSettled
	})
	waitForRouteOperationLockRefs(t, svc, sessionID, 2)
	releasePolicyAndWait()
	<-policyDone

	explicitErr := <-explicitDone
	require.Error(t, explicitErr, "explicit recovery must re-read the policy result after it acquires the shared route lock")
	session, err := svc.repo.GetTaskSession(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
	require.Equal(t, dynamicRouteStatusActionRequired, session.RouteState)
	state, err := svc.repo.(dynamicRouteStateLoader).LoadRouteState(ctx, sessionID)
	require.NoError(t, err)
	require.Equal(t, dynamicRouteStatusActionRequired, state.Status)
}

func newPolicyRecoveryLockTestService(
	t *testing.T,
	repo *sqliterepo.Repository,
	resolver *dynamicPolicyRaceResolver,
	taskID, sessionID string,
) *Service {
	t.Helper()
	manager := &mockAgentManager{launchAgentFunc: func(context.Context, *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		return nil, errors.New("expected recovery launch failure")
	}}
	taskRepo := newMockTaskRepo()
	seedMockTaskState(taskRepo, taskID, v1.TaskStateInProgress)
	stepGetter := newMockStepGetter()
	stepGetter.steps["step-race"] = &wfmodels.WorkflowStep{ID: "step-race", WorkflowID: "wf1", Name: "Work"}
	svc := createTestServiceWithScheduler(repo, stepGetter, taskRepo, manager)
	svc.SetProfileExecutionResolver(resolver.ProfileExecutionResolver)
	svc.lastTurnPrompt.Store(sessionID, capturedPrompt{text: "retry the task"})
	return svc
}

func waitForRouteOperationLockRefs(t *testing.T, svc *Service, sessionID string, expected int) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		svc.routeActionLocksMu.Lock()
		lock := svc.routeActionLocks[sessionID]
		refs := 0
		if lock != nil {
			refs = lock.refs
		}
		svc.routeActionLocksMu.Unlock()
		if refs == expected {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline.C:
			t.Fatalf("route operation lock refs = %d, want %d", refs, expected)
		}
	}
}
