package executor

import (
	"context"
	"errors"
	"expvar"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
)

// newSessionCoresidencyTestExecutor is newTestExecutor plus an in-memory log
// sink and direct access to the mock repository, so tests can seed sibling
// sessions and assert on the AC-004 log fields observeSessionCoresidency
// emits.
func newSessionCoresidencyTestExecutor(t *testing.T) (*Executor, *mockRepository, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	repo := newMockRepository()
	exec := NewExecutor(&mockAgentManager{}, repo, log, ExecutorConfig{
		ShellPrefs: &mockShellPrefs{},
	})
	exec.SetCapabilities(&mockCapabilities{})
	return exec, repo, logs
}

// counterValue reads the current int64 stored under key in an expvar.Map, or
// 0 if the key has never been touched. Tests compare before/after deltas
// rather than absolute values because the map is process-global state shared
// across the whole test binary.
func counterValue(m *expvar.Map, key string) int64 {
	v := m.Get(key)
	if v == nil {
		return 0
	}
	iv, ok := v.(*expvar.Int)
	if !ok {
		return 0
	}
	return iv.Value()
}

// TestObserveSessionCoresidency_SolitarySessionRecordsNothing pins
// AC-TASKS-ADDITIONAL-SESSION-WORKSPACE-REUSE-004.2: a session starting alone
// on its task leaves both counters untouched and logs nothing.
func TestObserveSessionCoresidency_SolitarySessionRecordsNothing(t *testing.T) {
	exec, repo, logs := newSessionCoresidencyTestExecutor(t)
	repo.sessions["session-123"] = &models.TaskSession{
		ID: "session-123", TaskID: "task-123", State: models.TaskSessionStateStarting,
	}
	before := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch)

	exec.observeSessionCoresidency(context.Background(), sessionCoresidencySiteLaunch, "task-123", "session-123")

	if logs.Len() != 0 {
		t.Fatalf("expected no log entries for a solitary session, got %d: %v", logs.Len(), logs.All())
	}
	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch); after != before {
		t.Fatalf("admitted[launch] counter changed for a solitary session: before=%d after=%d", before, after)
	}
}

// TestObserveSessionCoresidency_WorkingSiblingLogsWarningAndIncrementsCounter
// pins AC-004.1: a session starting while another session of the same task is
// already in a working runtime state records exactly one structured warning
// naming the site, the starting session, and the sibling session IDs, and
// increments the admitted counter once for the admitting site.
func TestObserveSessionCoresidency_WorkingSiblingLogsWarningAndIncrementsCounter(t *testing.T) {
	exec, repo, logs := newSessionCoresidencyTestExecutor(t)
	repo.sessions["session-123"] = &models.TaskSession{
		ID: "session-123", TaskID: "task-123", State: models.TaskSessionStateStarting,
	}
	repo.sessions["session-sibling"] = &models.TaskSession{
		ID: "session-sibling", TaskID: "task-123", State: models.TaskSessionStateRunning,
	}
	before := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch)

	exec.observeSessionCoresidency(context.Background(), sessionCoresidencySiteLaunch, "task-123", "session-123")

	warnings := logs.FilterLevelExact(zapcore.WarnLevel).All()
	if len(warnings) != 1 {
		t.Fatalf("warning entries = %d, want 1; all=%v", len(warnings), logs.All())
	}
	fields := warnings[0].ContextMap()
	if fields["site"] != sessionCoresidencySiteLaunch {
		t.Fatalf("site field = %v, want %q", fields["site"], sessionCoresidencySiteLaunch)
	}
	if fields["task_id"] != "task-123" || fields["session_id"] != "session-123" {
		t.Fatalf("unexpected identity fields: %+v", fields)
	}
	siblingIDs, ok := fields["sibling_session_ids"].([]interface{})
	if !ok || len(siblingIDs) != 1 || siblingIDs[0] != "session-sibling" {
		t.Fatalf("sibling_session_ids field = %#v, want [session-sibling]", fields["sibling_session_ids"])
	}
	lowerMsg := strings.ToLower(warnings[0].Message)
	if !strings.Contains(lowerMsg, "permit") {
		t.Fatalf("warning message = %q, want wording that reads as permitted rather than a failure to prevent", warnings[0].Message)
	}
	if strings.Contains(lowerMsg, "fail") {
		t.Fatalf("warning message = %q, must not read as Kandev failing to prevent something it permits", warnings[0].Message)
	}
	// Other tests can still emit asynchronous observations into the global counter.
	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch); after < before+1 {
		t.Fatalf("admitted[launch] counter = %d, want at least %d", after, before+1)
	}
}

// TestObserveSessionCoresidency_SiblingReadFailureRecordsSkipNotAbsence pins
// AC-004.3: a failed sibling-session read records a skip with its reason
// rather than reporting an absence of co-residency, and never blocks the
// caller — observeSessionCoresidency itself has no error return.
func TestObserveSessionCoresidency_SiblingReadFailureRecordsSkipNotAbsence(t *testing.T) {
	exec, repo, logs := newSessionCoresidencyTestExecutor(t)
	readErr := errors.New("transient sibling-session read failure")
	repo.listTaskSessionsFunc = func(context.Context, string) ([]*models.TaskSession, error) {
		return nil, readErr
	}
	admittedBefore := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch)
	skippedBefore := counterValue(sessionCoresidencyObservationSkippedTotalVar, sessionCoresidencySkipReadFailed)

	exec.observeSessionCoresidency(context.Background(), sessionCoresidencySiteLaunch, "task-123", "session-123")

	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch); after != admittedBefore {
		t.Fatalf("admitted[launch] counter changed on a read failure: before=%d after=%d", admittedBefore, after)
	}
	if after := counterValue(sessionCoresidencyObservationSkippedTotalVar, sessionCoresidencySkipReadFailed); after != skippedBefore+1 {
		t.Fatalf("skipped[%s] counter = %d, want %d", sessionCoresidencySkipReadFailed, after, skippedBefore+1)
	}
	warnings := logs.FilterLevelExact(zapcore.WarnLevel).All()
	if len(warnings) != 1 {
		t.Fatalf("warning entries = %d, want 1; all=%v", len(warnings), logs.All())
	}
	fields := warnings[0].ContextMap()
	if fields["site"] != sessionCoresidencySiteLaunch || fields["task_id"] != "task-123" || fields["session_id"] != "session-123" {
		t.Fatalf("unexpected identity fields: %+v", fields)
	}
}

// TestLaunchPreparedSession_ObservesWorkingSiblingOnAgentStart pins the
// wiring half of AC-004.1: LaunchPreparedSession calls the observation
// before the agent process starts, for a real launch that otherwise
// succeeds, not just the extracted helper. The process-start callback
// synchronizes the assertion after the observation seam has run.
func TestLaunchPreparedSession_ObservesWorkingSiblingOnAgentStart(t *testing.T) {
	repo := newMockRepository()
	repo.tasks["task-123"] = &models.Task{ID: "task-123", State: v1.TaskStateScheduling}
	repo.sessions["session-123"] = &models.TaskSession{
		ID:             "session-123",
		TaskID:         "task-123",
		AgentProfileID: "profile-123",
		State:          models.TaskSessionStateCreated,
	}
	repo.sessions["session-sibling"] = &models.TaskSession{
		ID: "session-sibling", TaskID: "task-123", State: models.TaskSessionStateRunning,
	}

	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	processStarted := make(chan struct{}, 1)
	agentManager := &mockAgentManager{
		launchAgentFunc: func(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			return &LaunchAgentResponse{
				AgentExecutionID: "exec-123",
				ContainerID:      "container-123",
			}, nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			processStarted <- struct{}{}
			return nil
		},
	}
	executor := NewExecutor(agentManager, repo, log, ExecutorConfig{ShellPrefs: &mockShellPrefs{}})
	executor.SetCapabilities(&mockCapabilities{})

	task := &v1.Task{
		ID:          "task-123",
		WorkspaceID: "workspace-123",
		Title:       "Test Task",
		Description: "Test description",
	}
	before := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch)
	if _, err := executor.LaunchPreparedSession(context.Background(), task, "session-123", LaunchOptions{
		AgentProfileID: "profile-123",
		Prompt:         "test prompt",
		StartAgent:     true,
	}); err != nil {
		t.Fatalf("LaunchPreparedSession failed: %v", err)
	}
	select {
	case <-processStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the agent process to start")
	}

	// Other tests can still emit asynchronous observations into the global counter.
	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch); after < before+1 {
		t.Fatalf("admitted[launch] counter = %d, want at least %d", after, before+1)
	}
	warnings := logs.FilterMessageSnippet("starting an agent while another session").All()
	if len(warnings) != 1 {
		t.Fatalf("warning entries = %d, want 1; all=%v", len(warnings), logs.All())
	}
	if !strings.Contains(warnings[0].Message, "starting an agent while another session") {
		t.Fatalf("warning message = %q, want the co-residency warning", warnings[0].Message)
	}
	fields := warnings[0].ContextMap()
	if fields["site"] != sessionCoresidencySiteLaunch {
		t.Fatalf("site field = %v, want %q", fields["site"], sessionCoresidencySiteLaunch)
	}
}

// TestResumeSession_ObservesWorkingSiblingOnAgentStart pins the wiring
// half of AC-004.1 for the resume seam. The process-start callback
// synchronizes the assertion after the observation seam has run.
func TestResumeSession_ObservesWorkingSiblingOnAgentStart(t *testing.T) {
	repo := newMockRepository()
	setupLiveResumeTestFixture(repo)
	repo.sessions["sess-1"].State = models.TaskSessionStateFailed
	repo.sessions["sess-sibling"] = &models.TaskSession{
		ID: "sess-sibling", TaskID: "task-1", State: models.TaskSessionStateRunning,
	}

	core, logs := observer.New(zapcore.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	if err != nil {
		t.Fatalf("NewFromZap: %v", err)
	}
	observedAtStart := make(chan int, 1)
	finished := make(chan struct{})
	agentMgr := &mockAgentManager{
		launchAgentFunc: func(ctx context.Context, req *LaunchAgentRequest) (*LaunchAgentResponse, error) {
			return &LaunchAgentResponse{AgentExecutionID: "exec-new"}, nil
		},
		startAgentProcessFunc: func(context.Context, string) error {
			observedAtStart <- logs.FilterMessageSnippet("starting an agent while another session").Len()
			return nil
		},
	}
	exec := NewExecutor(agentMgr, repo, log, ExecutorConfig{ShellPrefs: &mockShellPrefs{}})
	exec.SetCapabilities(&mockCapabilities{})
	exec.SetOnAgentProcessStarted(func(context.Context, string, string, string) { close(finished) })
	before := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteResume)

	if _, err := exec.ResumeSession(context.Background(), repo.sessions["sess-1"], true); err != nil {
		t.Fatalf("ResumeSession: %v", err)
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for resumed agent startup")
	}
	if observed := <-observedAtStart; observed != 1 {
		t.Fatalf("co-residency observations before process start = %d, want 1", observed)
	}

	// Other tests can still emit asynchronous observations into the global counter.
	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteResume); after < before+1 {
		t.Fatalf("admitted[resume] counter = %d, want at least %d", after, before+1)
	}
	warnings := logs.FilterMessageSnippet("starting an agent while another session").All()
	if len(warnings) != 1 {
		t.Fatalf("warning entries = %d, want 1; all=%v", len(warnings), logs.All())
	}
	if !strings.Contains(warnings[0].Message, "starting an agent while another session") {
		t.Fatalf("warning message = %q, want the co-residency warning", warnings[0].Message)
	}
	fields := warnings[0].ContextMap()
	if fields["site"] != sessionCoresidencySiteResume {
		t.Fatalf("site field = %v, want %q", fields["site"], sessionCoresidencySiteResume)
	}
}

// TestRunAgentProcessAsync_ObservesStartingSiblingsBeforeProcessStart pins
// the concurrent-start boundary: both sessions are durably STARTING before
// their process-start goroutines inspect siblings, and each observation runs
// before its own process-start call.
func TestRunAgentProcessAsync_ObservesStartingSiblingsBeforeProcessStart(t *testing.T) {
	exec, repo, logs := newSessionCoresidencyTestExecutor(t)
	repo.sessions["session-a"] = &models.TaskSession{
		ID: "session-a", TaskID: "task-123", State: models.TaskSessionStateStarting,
	}
	repo.sessions["session-b"] = &models.TaskSession{
		ID: "session-b", TaskID: "task-123", State: models.TaskSessionStateStarting,
	}

	// Return detached snapshots so the asynchronous RUNNING transitions cannot
	// race with the observer's sibling-state reads.
	repo.listTaskSessionsFunc = func(_ context.Context, _ string) ([]*models.TaskSession, error) {
		repo.mu.Lock()
		defer repo.mu.Unlock()
		return []*models.TaskSession{
			cloneMockTaskSession(repo.sessions["session-a"]),
			cloneMockTaskSession(repo.sessions["session-b"]),
		}, nil
	}

	var managerMu sync.Mutex
	startedWithoutObservation := make(map[string]int)
	started := make(chan string, 2)
	executionSessions := map[string]string{"exec-a": "session-a", "exec-b": "session-b"}
	manager := &mockAgentManager{
		startAgentProcessFunc: func(_ context.Context, agentExecutionID string) error {
			managerMu.Lock()
			sessionID := executionSessions[agentExecutionID]
			observed := false
			for _, entry := range logs.FilterLevelExact(zapcore.WarnLevel).All() {
				if entry.ContextMap()["session_id"] == sessionID {
					observed = true
					break
				}
			}
			if !observed {
				startedWithoutObservation[sessionID]++
			}
			managerMu.Unlock()
			started <- agentExecutionID
			return nil
		},
	}
	exec.agentManager = manager
	before := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch)

	exec.runAgentProcessAsyncWithObservation(
		context.Background(), "task-123", "session-a", "exec-a",
		sessionCoresidencySiteLaunch, func(context.Context) {}, false, false,
	)
	exec.runAgentProcessAsyncWithObservation(
		context.Background(), "task-123", "session-b", "exec-b",
		sessionCoresidencySiteLaunch, func(context.Context) {}, false, false,
	)

	for range 2 {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for both agent processes to start")
		}
	}

	managerMu.Lock()
	startedBeforeObservation := len(startedWithoutObservation)
	managerMu.Unlock()
	if startedBeforeObservation != 0 {
		t.Fatalf("agent process started before co-residency observation for %d session(s): %v", startedBeforeObservation, startedWithoutObservation)
	}
	// The expvar is process-global. Other asynchronous executor tests can
	// legitimately record an admission while this test is waiting for both
	// starts, so only assert that both observations made their increments. The
	// exact one-increment behavior is covered by the synchronous observation
	// tests above.
	if after := counterValue(sessionCoresidencyAdmittedTotalVar, sessionCoresidencySiteLaunch); after < before+2 {
		t.Fatalf("admitted[launch] counter = %d, want at least %d", after, before+2)
	}
	if warnings := logs.FilterLevelExact(zapcore.WarnLevel).All(); len(warnings) != 2 {
		t.Fatalf("warning entries = %d, want 2", len(warnings))
	}
}
