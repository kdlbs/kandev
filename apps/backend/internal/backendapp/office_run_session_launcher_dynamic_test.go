package backendapp

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/jmoiron/sqlx"

	agentruntime "github.com/kandev/kandev/internal/agent/runtime"
	dynamicruntime "github.com/kandev/kandev/internal/agent/runtime/dynamic"
	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	agentsettingsmodels "github.com/kandev/kandev/internal/agent/settings/models"
	settingsstore "github.com/kandev/kandev/internal/agent/settings/store"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	officecosts "github.com/kandev/kandev/internal/office/costs"
	officemodels "github.com/kandev/kandev/internal/office/models"
	officesqlite "github.com/kandev/kandev/internal/office/repository/sqlite"
	officeservice "github.com/kandev/kandev/internal/office/service"
	"github.com/kandev/kandev/internal/office/shared"
	runsmodels "github.com/kandev/kandev/internal/runs/models"
	taskreposqlite "github.com/kandev/kandev/internal/task/repository/sqlite"
)

// TestTasklessRunResolvesBoundDynamicProfile reproduces the Office defect where
// the first heartbeat of a CEO row bound to a dynamic profile failed with
// "agent profile belongs to a virtual execution family" because the taskless
// launch passed the virtual family ID as the execution profile. With the
// Office binding the launcher resolves a concrete candidate while the run
// session keeps the Office ID as its owner.
func TestTasklessRunResolvesBoundDynamicProfile(t *testing.T) {
	_, session := startTasklessDynamicSession(t, true)
	if session.ExecutionProfileID != "concrete-profile" {
		t.Fatalf("execution profile = %q, want the bound concrete candidate", session.ExecutionProfileID)
	}
	if session.Adapter != "concrete-agent" || session.Model != "opus" {
		t.Fatalf("adapter/model = %q/%q, want concrete-agent/opus", session.Adapter, session.Model)
	}
	if session.AgentProfileID != "ceo-dynamic" {
		t.Fatalf("run session owner = %q, want the Office ID ceo-dynamic", session.AgentProfileID)
	}
}

func TestTasklessRunNodeDynamicDisabledUsesFirstEnabledCandidate(t *testing.T) {
	_, session := startTasklessDynamicSession(t, false)
	if session.ExecutionProfileID != "concrete-profile" {
		t.Fatalf("execution profile = %q, want first enabled concrete candidate", session.ExecutionProfileID)
	}
	if session.Adapter != "concrete-agent" || session.Model != "opus" {
		t.Fatalf("adapter/model = %q/%q, want concrete-agent/opus", session.Adapter, session.Model)
	}
}

func startTasklessDynamicSession(t *testing.T, dynamicEnabled bool) (*officesqlite.Repository, *officemodels.RunSession) {
	t.Helper()
	ctx := context.Background()
	officeRepo, settingsRepo, taskRepo := openTasklessDynamicRepo(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	svc := officeservice.NewService(officeservice.ServiceOptions{
		Repo: officeRepo, Logger: log, EventBus: eventBus,
	})
	svc.SetSyncHandlers(true)
	if err := svc.RegisterEventSubscribers(eventBus); err != nil {
		t.Fatalf("register event subscribers: %v", err)
	}
	activity := shared.NewActivityLogger(officeRepo, log)
	svc.SetBudgetChecker(officecosts.NewCostService(officeRepo, log, activity, svc, svc))

	engine := dynamicruntime.NewEngine(
		dynamicruntime.WithPersistence(taskRepo),
		dynamicruntime.WithStateLoader(taskRepo),
	)
	resolver := agentruntime.NewProfileExecutionResolver(settingsRepo, engine, dynamicEnabled)
	launcher := newOfficeRunSessionLauncher(officeRepo, newFakeReconcileBackend(), resolver, log)
	svc.SetRunSessionLauncher(launcher)

	agent := &officemodels.AgentInstance{
		ID: "ceo-dynamic", WorkspaceID: "ws-1", Name: "CEO", AgentID: "dynamic",
		ExecutionAgentProfileID: "profile-dynamic",
		Role:                    officemodels.AgentRoleCEO,
		Status:                  officemodels.AgentStatusIdle,
		ExecutorPreference:      `{"type":"local_pc"}`,
	}
	if err := svc.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	if _, err := svc.QueueRun(ctx, agent.ID, officeservice.RunReasonRoutineTrigger, `{}`, "taskless-dynamic"); err != nil {
		t.Fatalf("queue run: %v", err)
	}
	claimedRun, err := officeRepo.ClaimNextEligibleRun(ctx)
	if err != nil || claimedRun == nil {
		t.Fatalf("claim run: run=%#v err=%v", claimedRun, err)
	}
	result, err := launcher.StartRunSession(ctx, claimedRun, agent, officeservice.LaunchContext{
		ProfileID: agent.ID, Prompt: "test taskless launch",
	})
	if err != nil {
		t.Fatalf("start taskless run: %v", err)
	}
	session, err := officeRepo.GetRunSession(ctx, result.SessionID)
	if err != nil || session == nil {
		t.Fatalf("get run session %q: %v", result.SessionID, err)
	}
	return officeRepo, session
}

func openTasklessDynamicRepo(
	t *testing.T,
) (*officesqlite.Repository, settingsstore.Repository, *taskreposqlite.Repository) {
	t.Helper()
	dbConn, err := db.OpenSQLite(filepath.Join(t.TempDir(), "taskless-dynamic.db"))
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	sqlxDB := sqlx.NewDb(dbConn, "sqlite3")
	t.Cleanup(func() { _ = sqlxDB.Close() })

	settingsRepo, cleanup, err := settingsstore.Provide(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("settings store init: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	officeRepo, err := officesqlite.NewWithDB(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("office repository: %v", err)
	}
	taskRepo, err := taskreposqlite.NewWithDB(sqlxDB, sqlxDB, nil)
	if err != nil {
		t.Fatalf("task repository: %v", err)
	}
	ctx := context.Background()
	for _, id := range []string{"dynamic", "concrete-agent", "next-agent"} {
		if _, err := sqlxDB.Exec(
			`INSERT INTO agents (id, name, created_at, updated_at) VALUES (?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
			id, id,
		); err != nil {
			t.Fatalf("seed agents row %q: %v", id, err)
		}
	}
	for _, profile := range []*agentsettingsmodels.AgentProfile{
		{ID: "profile-dynamic", AgentID: "dynamic", Name: "Cascade", Enabled: true},
		{ID: "concrete-profile", AgentID: "concrete-agent", Name: "Concrete", Model: "opus", Enabled: true},
		{ID: "disabled-profile", AgentID: "concrete-agent", Name: "Disabled", Model: "old", Enabled: true},
		{ID: "second-profile", AgentID: "next-agent", Name: "Second", Model: "sonnet", Enabled: true},
	} {
		if err := settingsRepo.CreateAgentProfile(ctx, profile); err != nil {
			t.Fatalf("create profile %q: %v", profile.ID, err)
		}
	}
	if err := settingsRepo.CreateDynamicAgentProfile(ctx,
		&agentsettingsmodels.DynamicAgentProfile{ProfileID: "profile-dynamic", Version: 1},
		[]agentsettingsmodels.DynamicAgentRoute{
			{DynamicProfileID: "profile-dynamic", Position: 0, ExecutionProfileID: "disabled-profile", Enabled: false},
			{DynamicProfileID: "profile-dynamic", Position: 1, ExecutionProfileID: "concrete-profile", Enabled: true,
				RulesJSON: `{"on_provider_error":"try_next"}`},
			{DynamicProfileID: "profile-dynamic", Position: 2, ExecutionProfileID: "second-profile", Enabled: true,
				RulesJSON: `{"on_provider_error":"try_next"}`},
		},
	); err != nil {
		t.Fatalf("create dynamic profile: %v", err)
	}
	return officeRepo, settingsRepo, taskRepo
}

type tasklessDynamicHarness struct {
	svc        *officeservice.Service
	officeRepo *officesqlite.Repository
	taskRepo   *taskreposqlite.Repository
	backend    *fakeReconcileBackend
	launcher   *officeRunSessionLauncher
	eventBus   bus.EventBus
	agent      *officemodels.AgentInstance
}

func newTasklessDynamicHarness(t *testing.T, dynamicEnabled bool) *tasklessDynamicHarness {
	t.Helper()
	ctx := context.Background()
	officeRepo, settingsRepo, taskRepo := openTasklessDynamicRepo(t)
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "json", OutputPath: "stdout"})
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	eventBus := bus.NewMemoryEventBus(log)
	svc := officeservice.NewService(officeservice.ServiceOptions{
		Repo: officeRepo, Logger: log, EventBus: eventBus,
	})
	svc.SetSyncHandlers(true)
	if err := svc.RegisterEventSubscribers(eventBus); err != nil {
		t.Fatalf("register event subscribers: %v", err)
	}
	activity := shared.NewActivityLogger(officeRepo, log)
	svc.SetBudgetChecker(officecosts.NewCostService(officeRepo, log, activity, svc, svc))
	engine := dynamicruntime.NewEngine(
		dynamicruntime.WithPersistence(taskRepo),
		dynamicruntime.WithStateLoader(taskRepo),
	)
	resolver := agentruntime.NewProfileExecutionResolver(settingsRepo, engine, dynamicEnabled)
	backend := newFakeReconcileBackend()
	launcher := newOfficeRunSessionLauncher(officeRepo, backend, resolver, log)
	svc.SetRunSessionLauncher(launcher)
	agent := &officemodels.AgentInstance{
		ID: "ceo-dynamic", WorkspaceID: "ws-1", Name: "CEO", AgentID: "dynamic",
		ExecutionAgentProfileID: "profile-dynamic",
		Role:                    officemodels.AgentRoleCEO,
		Status:                  officemodels.AgentStatusIdle,
		ExecutorPreference:      `{"type":"local_pc"}`,
	}
	if err := svc.CreateAgentInstance(ctx, agent); err != nil {
		t.Fatalf("create agent: %v", err)
	}
	return &tasklessDynamicHarness{
		svc: svc, officeRepo: officeRepo, taskRepo: taskRepo,
		backend: backend, launcher: launcher, eventBus: eventBus, agent: agent,
	}
}

func (h *tasklessDynamicHarness) queueRun(t *testing.T, key string) *runsmodels.Run {
	t.Helper()
	ctx := context.Background()
	if _, err := h.svc.QueueRun(ctx, h.agent.ID, officeservice.RunReasonRoutineTrigger, `{}`, key); err != nil {
		t.Fatalf("queue run: %v", err)
	}
	runs, err := h.svc.ListRuns(ctx, h.agent.WorkspaceID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("list runs: %#v err=%v", runs, err)
	}
	return runs[0]
}

func (h *tasklessDynamicHarness) claimRun(t *testing.T, key string) *runsmodels.Run {
	t.Helper()
	h.queueRun(t, key)
	run, err := h.svc.ClaimNextRun(context.Background())
	if err != nil || run == nil {
		t.Fatalf("claim run: %#v err=%v", run, err)
	}
	return run
}

func (h *tasklessDynamicHarness) publishAgentFailure(
	t *testing.T, run *runsmodels.Run, session officemodels.RunSession, message string,
) {
	t.Helper()
	err := h.eventBus.Publish(context.Background(), events.AgentFailed, bus.NewEvent(events.AgentFailed, "test", lifecycle.AgentEventPayload{
		AgentExecutionID: session.ExecutionID, AgentID: session.Adapter, AgentProfileID: h.agent.ID,
		RunID: run.ID, RunSessionID: session.ID, RunAttempt: session.Attempt,
		OwnerKind: lifecycle.ExecutionOwnerRun, WorkspaceID: h.agent.WorkspaceID,
		Status: "FAILED", ErrorMessage: message,
	}))
	if err != nil {
		t.Fatalf("publish agent failure: %v", err)
	}
}

func TestTasklessRunPreLaunchProviderFailureFallsBackToNextCandidate(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	ctx := context.Background()
	h.backend.startErrForProfile["concrete-profile"] = errors.New("Error: provider temporarily unavailable")
	run := h.queueRun(t, "taskless-prelaunch-fallback")

	officeservice.RunSchedulerTick(h.svc, ctx)

	runs, err := h.svc.ListRuns(ctx, h.agent.WorkspaceID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("list runs: %#v err=%v", runs, err)
	}
	if runs[0].Status != officeservice.RunStatusClaimed {
		t.Fatalf("run status = %q, want claimed after fallback launch", runs[0].Status)
	}
	sessions, err := h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("run sessions = %#v err=%v, want failed candidate and successor", sessions, err)
	}
	if sessions[0].Attempt != 1 || sessions[0].State != officemodels.RunSessionStateFailed {
		t.Fatalf("failed attempt = %#v, want attempt 1 failed", sessions[0])
	}
	successor := sessions[1]
	if successor.Attempt != 2 || successor.State != officemodels.RunSessionStateRunning ||
		successor.ExecutionProfileID != "second-profile" || successor.Adapter != "next-agent" ||
		successor.Model != "sonnet" {
		t.Fatalf("successor session = %#v, want attempt 2 second-profile/next-agent/sonnet running", successor)
	}
	if runs[0].SessionID != successor.ID {
		t.Fatalf("run session = %q, want successor %q", runs[0].SessionID, successor.ID)
	}
	routeID := "native:office-run-session:" + sessions[0].ID
	state, err := h.taskRepo.LoadRouteState(ctx, routeID)
	if err != nil || state == nil {
		t.Fatalf("load route state %q: %#v err=%v", routeID, state, err)
	}
	if state.Generation != 2 || state.ExecutionProfileID != "second-profile" || state.Status != "active" {
		t.Fatalf("route state = %#v, want generation 2 second-profile active", state)
	}
}

func TestTasklessRunPostStartProviderFailureFallsBackWithFreshSession(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	ctx := context.Background()
	run := h.queueRun(t, "taskless-poststart-fallback")

	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err := h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions after first launch = %#v err=%v", sessions, err)
	}
	first := sessions[0]
	if first.State != officemodels.RunSessionStateRunning || first.Adapter != "concrete-agent" {
		t.Fatalf("first session = %#v, want running concrete-agent", first)
	}

	h.publishAgentFailure(t, run, first, "Error: provider temporarily unavailable")
	failed, err := h.officeRepo.GetRunSession(ctx, first.ID)
	if err != nil || failed == nil || failed.State != officemodels.RunSessionStateFailed {
		t.Fatalf("first session after failure = %#v err=%v, want failed", failed, err)
	}
	queued, err := h.svc.GetRun(ctx, run.ID)
	if err != nil || queued == nil || queued.Status != officeservice.RunStatusQueued {
		t.Fatalf("run after post-start fallback = %#v err=%v, want queued without a second session yet", queued, err)
	}
	if sessions, _ := h.officeRepo.ListRunSessions(ctx, run.ID); len(sessions) != 1 {
		t.Fatalf("sessions before next tick = %#v, want only the failed attempt", sessions)
	}

	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err = h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions after fallback tick = %#v err=%v", sessions, err)
	}
	second := sessions[1]
	if second.Attempt != 2 || second.State != officemodels.RunSessionStateRunning ||
		second.ExecutionProfileID != "second-profile" || second.Adapter != "next-agent" ||
		second.Model != "sonnet" || second.ID == first.ID ||
		second.ExecutionID == first.ExecutionID || second.ACPSessionID == first.ACPSessionID {
		t.Fatalf("successor session = %#v, want fresh attempt 2 second-profile/next-agent/sonnet running", second)
	}
	current, err := h.svc.GetRun(ctx, run.ID)
	if err != nil || current == nil || current.Status != officeservice.RunStatusClaimed ||
		current.SessionID != second.ID {
		t.Fatalf("run after fallback launch = %#v err=%v, want claimed bound to %q", current, err, second.ID)
	}
	routeID := "native:office-run-session:" + first.ID
	state, err := h.taskRepo.LoadRouteState(ctx, routeID)
	if err != nil || state == nil {
		t.Fatalf("load route state %q: %#v err=%v", routeID, state, err)
	}
	if state.Generation != 2 || state.ExecutionProfileID != "second-profile" || state.Status != "active" {
		t.Fatalf("route state = %#v, want generation 2 second-profile active", state)
	}

	h.publishAgentFailure(t, run, first, "Error: provider temporarily unavailable")
	afterDuplicate, err := h.officeRepo.GetRunSession(ctx, second.ID)
	if err != nil || afterDuplicate == nil || afterDuplicate.State != officemodels.RunSessionStateRunning ||
		afterDuplicate.Version != second.Version {
		t.Fatalf("successor after stale failure = %#v err=%v, want unchanged running", afterDuplicate, err)
	}
	current, err = h.svc.GetRun(ctx, run.ID)
	if err != nil || current == nil || current.Status != officeservice.RunStatusClaimed {
		t.Fatalf("run after stale predecessor failure = %#v err=%v, want still claimed", current, err)
	}
}

type fixedRouteFailureResolver struct {
	nextProfile string
	generation  int64
	failureErr  error
}

func (fixedRouteFailureResolver) MarkRouteActive(context.Context, string, int64) error { return nil }
func (fixedRouteFailureResolver) NativeRouteOwnersEnabled() bool                       { return true }
func (fixedRouteFailureResolver) ResolveScheduledExecution(
	context.Context, string, string,
) (agentruntime.ProfileExecution, error) {
	return agentruntime.ProfileExecution{}, errors.New("unexpected scheduled resolution")
}
func (r fixedRouteFailureResolver) ResolveExecutionAfterFailureForRoute(
	_ context.Context, sessionID, profileID, _ string, _ *routingerr.Error,
) (agentruntime.ProfileExecution, error) {
	if r.failureErr != nil {
		return agentruntime.ProfileExecution{}, r.failureErr
	}
	return agentruntime.ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: r.nextProfile,
		AgentName: "concrete-agent", RouteSessionID: sessionID, Generation: r.generation,
		Profile: &agentsettingsmodels.AgentProfile{ID: r.nextProfile, AgentID: "concrete-agent", Model: "opus", Enabled: true},
	}, nil
}

func TestTasklessRunPostStartRepeatedCandidateUsesNormalFailureHandling(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	ctx := context.Background()
	run := h.queueRun(t, "taskless-poststart-repeated-candidate")
	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err := h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions after first launch = %#v err=%v", sessions, err)
	}
	h.launcher.resolver = fixedRouteFailureResolver{nextProfile: "concrete-profile", generation: 2}

	h.publishAgentFailure(t, run, sessions[0], "Error: provider temporarily unavailable")

	current, err := h.svc.GetRun(ctx, run.ID)
	if err != nil || current == nil || current.Status != officeservice.RunStatusFailed {
		t.Fatalf("run after repeated candidate = %#v err=%v, want normal failed handling", current, err)
	}
}

func TestTasklessRunRouterErrorFallsThroughToNormalFailureHandling(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	ctx := context.Background()
	run := h.queueRun(t, "taskless-router-error")
	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err := h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions after first launch = %#v err=%v", sessions, err)
	}
	h.launcher.resolver = fixedRouteFailureResolver{failureErr: errors.New("route lookup exploded")}

	h.publishAgentFailure(t, run, sessions[0], "Error: provider temporarily unavailable")

	current, err := h.svc.GetRun(ctx, run.ID)
	if err != nil || current == nil || current.Status != officeservice.RunStatusFailed {
		t.Fatalf("run after router error = %#v err=%v, want normal failed handling", current, err)
	}
}

func TestTasklessRunPostStartExhaustionUsesNormalFailureHandling(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	ctx := context.Background()
	run := h.queueRun(t, "taskless-poststart-exhausted")

	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err := h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions after first launch = %#v err=%v", sessions, err)
	}
	first := sessions[0]
	h.publishAgentFailure(t, run, first, "Error: provider temporarily unavailable")

	officeservice.RunSchedulerTick(h.svc, ctx)
	sessions, err = h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions after fallback tick = %#v err=%v", sessions, err)
	}
	second := sessions[1]
	if second.State != officemodels.RunSessionStateRunning {
		t.Fatalf("second session = %#v, want running", second)
	}

	h.publishAgentFailure(t, run, second, "Error: provider temporarily unavailable")

	sessions, err = h.officeRepo.ListRunSessions(ctx, run.ID)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("sessions after exhaustion = %#v err=%v, want both failed attempts", sessions, err)
	}
	for index, session := range sessions {
		if session.State != officemodels.RunSessionStateFailed {
			t.Fatalf("session %d = %#v, want failed", index, session)
		}
	}
	current, err := h.svc.GetRun(ctx, run.ID)
	if err != nil || current == nil || current.Status != officeservice.RunStatusFailed {
		t.Fatalf("run after exhaustion = %#v err=%v, want normal failed handling", current, err)
	}
}

func runTasklessPreLaunchFailure(t *testing.T, h *tasklessDynamicHarness, key string) ([]officemodels.RunSession, error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	launches := 0
	h.backend.onLaunch = func(string) {
		launches++
		if launches > 2 {
			cancel()
		}
	}
	defer func() { h.backend.onLaunch = nil }()

	run := h.claimRun(t, key)
	_, launchErr := h.launcher.StartRunSession(ctx, run, h.agent, officeservice.LaunchContext{
		ProfileID: h.agent.ID, Prompt: "test taskless launch",
	})
	sessions, err := h.officeRepo.ListRunSessions(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("list run sessions: %v", err)
	}
	return sessions, launchErr
}

func TestTasklessRunPreLaunchExhaustionStopsAfterTriedCandidates(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	startErr := &routingerr.Error{Code: routingerr.Code("non_circuit"), Class: routingerr.ClassTransient, FallbackAllowed: true}
	h.backend.startErrForProfile["concrete-profile"] = startErr
	h.backend.startErrForProfile["second-profile"] = startErr

	sessions, err := runTasklessPreLaunchFailure(t, h, "taskless-prelaunch-exhausted")
	if err == nil {
		t.Fatal("StartRunSession succeeded, want the last launch error after both candidates failed")
	}
	if len(sessions) != 2 {
		t.Fatalf("run sessions = %d (%#v), want exactly 2 tried candidates", len(sessions), sessions)
	}
	for index, session := range sessions {
		if session.State != officemodels.RunSessionStateFailed {
			t.Fatalf("session %d = %#v, want failed", index, session)
		}
	}
}

type retrySameResolver struct{}

func (retrySameResolver) MarkRouteActive(context.Context, string, int64) error { return nil }
func (retrySameResolver) NativeRouteOwnersEnabled() bool                       { return true }
func (retrySameResolver) ResolveScheduledExecution(
	_ context.Context, sessionID, profileID string,
) (agentruntime.ProfileExecution, error) {
	return agentruntime.ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: "concrete-profile",
		AgentName: "concrete-agent", RouteSessionID: sessionID, Generation: 1,
		Profile: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete-agent", Model: "opus", Enabled: true},
	}, nil
}
func (retrySameResolver) ResolveExecutionAfterFailureForRoute(
	_ context.Context, sessionID, profileID, currentExecutionProfileID string, _ *routingerr.Error,
) (agentruntime.ProfileExecution, error) {
	return agentruntime.ProfileExecution{
		LogicalProfileID: profileID, ExecutionProfileID: currentExecutionProfileID,
		AgentName: "concrete-agent", RouteSessionID: sessionID, Generation: 2,
		Profile: &agentsettingsmodels.AgentProfile{ID: "concrete-profile", AgentID: "concrete-agent", Model: "opus", Enabled: true},
	}, nil
}

func TestTasklessRunRetrySameStopsAfterTriedCandidate(t *testing.T) {
	h := newTasklessDynamicHarness(t, true)
	h.launcher.resolver = retrySameResolver{}
	h.backend.startErrForProfile["concrete-profile"] = errors.New("retry_same launch failure")

	sessions, err := runTasklessPreLaunchFailure(t, h, "taskless-retry-same")
	if err == nil {
		t.Fatal("StartRunSession succeeded, want the launch error after retry_same repeated")
	}
	if len(sessions) > 2 {
		t.Fatalf("run sessions = %d (%#v), want at most 2 sessions", len(sessions), sessions)
	}
	if len(sessions) != 1 || sessions[0].State != officemodels.RunSessionStateFailed {
		t.Fatalf("run sessions = %#v, want one failed attempt when retry_same repeats the tried candidate", sessions)
	}
}
