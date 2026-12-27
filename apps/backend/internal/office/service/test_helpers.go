package service

import (
	"context"
	"expvar"
	"fmt"
	"testing"
	"time"

	runsmodels "github.com/kandev/kandev/internal/runs/models"

	"github.com/kandev/kandev/internal/office/models"
	"github.com/kandev/kandev/internal/office/repository/sqlite"
)

// ListRunEventsForTest exposes the repo's ListRunEvents query so the
// run-lifecycle integration tests can verify per-run event emission.
func (s *Service) ListRunEventsForTest(
	ctx context.Context, runID string,
) ([]*runsmodels.RunEvent, error) {
	return s.repo.ListRunEvents(ctx, runID, -1, 0)
}

// RecheckPendingAgentFailureForTest drives the same bounded re-check the
// deferred-failure timer runs, so tests can order it against session events
// without wall-clock sleeps.
func (s *Service) RecheckPendingAgentFailureForTest(ctx context.Context, sessionID string) {
	value, ok := s.agentErrorVerdict.pending.Load(sessionID)
	if !ok {
		return
	}
	pending, ok := value.(*pendingAgentFailure)
	if !ok {
		return
	}
	s.recheckPendingAgentFailure(ctx, sessionID, pending)
}

// GetContinuationSummaryForTest exposes the repo's continuation-summary
// read so tests can verify refreshContinuationSummary's upsert without
// duplicating the raw agent_continuation_summaries query.
func (s *Service) GetContinuationSummaryForTest(
	ctx context.Context, agentProfileID, scope string,
) (*sqlite.AgentContinuationSummary, error) {
	return s.repo.GetContinuationSummary(ctx, agentProfileID, scope)
}

// LoadContinuationSummaryForTest exposes SchedulerIntegration's private
// loadContinuationSummary so tests can drive the real reader path
// (as assembleAgentPrompt calls it) without duplicating its scope logic.
func (si *SchedulerIntegration) LoadContinuationSummaryForTest(
	ctx context.Context, run *runsmodels.Run, agentID, taskID string,
) string {
	return si.loadContinuationSummary(ctx, run, agentID, taskID)
}

// ListTasksTouchedByRunForTest exposes the repo's read query so the
// run-lifecycle integration tests can verify run_id plumbing on the
// activity log.
func (s *Service) ListTasksTouchedByRunForTest(
	ctx context.Context, runID string,
) ([]string, error) {
	return s.repo.ListTasksTouchedByRun(ctx, runID)
}

// ListRunSkillSnapshotsForTest exposes skill snapshots captured at launch.
func (s *Service) ListRunSkillSnapshotsForTest(
	ctx context.Context, runID string,
) ([]models.RunSkillSnapshot, error) {
	return s.repo.ListRunSkillSnapshots(ctx, runID)
}

// IsRateLimitErrorForTest exposes isRateLimitError for external test packages.
func IsRateLimitErrorForTest(errMsg string) bool {
	return isRateLimitError(errMsg)
}

// ParseRateLimitResetTimeForTest exposes parseRateLimitResetTime for external test packages.
func ParseRateLimitResetTimeForTest(errMsg string, now time.Time) *time.Time {
	return parseRateLimitResetTime(errMsg, now)
}

// BuildPromptContextForTest builds a PromptContext for testing.
// This is exposed so integration tests in the _test package can verify prompt building.
func BuildPromptContextForTest(svc *Service, ctx context.Context, reason, payload string) *PromptContext {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	return si.buildPromptContext(ctx, reason, payload, "")
}

// BuildPromptContextWithSnapshotForTest is BuildPromptContextForTest plus
// contextSnapshot (run.ContextSnapshot), the run-reason-gated source for
// the routine catch-up gap fields (AC-OFFICE-ROUTINE-CATCHUP-002.5). A
// separate helper, rather than extending BuildPromptContextForTest's
// signature, so its nine existing callers stay untouched.
func BuildPromptContextWithSnapshotForTest(svc *Service, ctx context.Context, reason, payload, contextSnapshot string) *PromptContext {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	return si.buildPromptContext(ctx, reason, payload, contextSnapshot)
}

// CoalesceRoutineWakeupForTest creates a wakeup-request carrying the
// given routine_id and coalesces it into an already-claimed run, exactly
// as the wakeup dispatcher does when a routine fire lands on an
// in-flight run (wakeup.Dispatcher.Dispatch -> MarkWakeupRequestCoalesced).
// Used by WO-16's continuation-scope regression tests to reproduce the
// claim-time vs completion-time snapshot drift without standing up the
// full wakeup dispatcher.
func (s *Service) CoalesceRoutineWakeupForTest(
	ctx context.Context, t *testing.T, agentProfileID, runID, routineID string,
) {
	t.Helper()
	req := &sqlite.WakeupRequest{
		ID:             "wakeup-" + runID + "-" + routineID,
		AgentProfileID: agentProfileID,
		Source:         "routine",
		Reason:         "routine_trigger",
		Payload:        fmt.Sprintf(`{"routine_id":%q}`, routineID),
	}
	if err := s.repo.CreateWakeupRequest(ctx, req); err != nil {
		t.Fatalf("create wakeup request: %v", err)
	}
	if err := s.repo.MarkWakeupRequestCoalesced(ctx, req.ID, runID); err != nil {
		t.Fatalf("coalesce wakeup request into run: %v", err)
	}
}

// RepoForTest exposes the service's underlying repository so external test
// packages can share its DB connection with another package's store (e.g.
// configsync.NewStore) instead of standing up a second, disconnected schema.
func (s *Service) RepoForTest() *sqlite.Repository {
	return s.repo
}

// ExecSQL executes raw SQL against the service's database for test setup.
func (s *Service) ExecSQL(t *testing.T, query string, args ...interface{}) {
	t.Helper()
	if _, err := s.repo.ExecRaw(context.Background(), query, args...); err != nil {
		t.Fatalf("exec sql: %v", err)
	}
}

// GetTaskSessionRollupForTest reads task_sessions' AC-10 rollup columns
// directly, so tests can assert the Office cost subscriber never writes them
// (docs/specs/task-cost-ledger/spec.md AC-21).
func (s *Service) GetTaskSessionRollupForTest(t *testing.T, sessionID string) (tokensIn, tokensCachedIn, tokensOut, costSubcents int64) {
	t.Helper()
	if err := s.repo.ReaderDB().QueryRowx(
		`SELECT tokens_in, tokens_cached_in, tokens_out, cost_subcents FROM task_sessions WHERE id = ?`,
		sessionID,
	).Scan(&tokensIn, &tokensCachedIn, &tokensOut, &costSubcents); err != nil {
		t.Fatalf("read task_sessions rollup: %v", err)
	}
	return
}

// GetWorkspaceGroupForTest exposes workspace-group rows for deletion-order tests.
func (s *Service) GetWorkspaceGroupForTest(ctx context.Context, id string) (*models.WorkspaceGroup, error) {
	return s.repo.GetWorkspaceGroup(ctx, id)
}

// GetTaskExecutionFieldsForTest exposes task execution fields for service package tests.
func (s *Service) GetTaskExecutionFieldsForTest(
	ctx context.Context,
	taskID string,
) (*sqlite.TaskExecutionFields, error) {
	return s.repo.GetTaskExecutionFields(ctx, taskID)
}

// GetTaskAssigneeForTest exposes the task's assigned agent instance id
// for service package tests. Used by the queueRunDispatcher test
// helper to mimic the engine's queue_run target resolution.
func (s *Service) GetTaskAssigneeForTest(ctx context.Context, taskID string) (string, error) {
	return s.repo.GetTaskAssignee(ctx, taskID)
}

// GetAgentRuntimeForTest exposes the repo's runtime lookup for service
// package tests asserting the last_run_finished_at stamp.
func (s *Service) GetAgentRuntimeForTest(ctx context.Context, agentID string) (*sqlite.RuntimeState, error) {
	return s.repo.GetAgentRuntime(ctx, agentID)
}

// RunSchedulerTick runs a single scheduler tick for testing.
// This exercises the full processRun pipeline including task launch.
func RunSchedulerTick(svc *Service, ctx context.Context) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	si.tick(ctx)
}

// ProcessRunForTest exposes processRun directly for external test packages
// that need to drive a specific run through the pipeline after mutating
// state RunSchedulerTick's atomic claim+process cannot isolate — e.g. the
// agent-inactive race window, where ClaimNextRun's own query already
// excludes non-idle/working agents so the run must be claimed first and the
// agent paused afterward, then handed to processRun directly.
func ProcessRunForTest(svc *Service, ctx context.Context, run *runsmodels.Run) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	si.processRun(ctx, run)
}

// Exported mirrors of resolveRunProject's unexported projectResolution
// values, for external test packages using ResolveRunProjectForTest.
const (
	ProjectResolutionNoneForTest         = int(projectResolutionNone)
	ProjectResolutionFoundForTest        = int(projectResolutionFound)
	ProjectResolutionLookupErrorForTest  = int(projectResolutionLookupError)
	ProjectResolutionUnparseableForTest  = int(projectResolutionUnparseable)
	ProjectResolutionTaskNotFoundForTest = int(projectResolutionTaskNotFound)
)

// ResolveRunProjectForTest exposes resolveRunProject for external test
// packages, so gate 4's project-resolution outcomes
// (AC-OFFICE-BUDGET-006.7) can be tested directly rather than through the
// full scheduler pipeline, which independently gates on task existence in
// checkoutTask before admitRun/resolveRunProject ever runs.
func ResolveRunProjectForTest(svc *Service, ctx context.Context, payload string) (projectID string, resolution int) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	pid, res := si.resolveRunProject(ctx, payload)
	return pid, int(res)
}

// AdmitRunForTest exposes admitRun directly for external test packages, so
// gate 1's "agent found but carries no workspace identifier" branch
// (AC-OFFICE-BUDGET-001.13) can be tested against a constructed
// *models.AgentInstance rather than through the full scheduler pipeline.
// The repository's own agentInstanceFilter (workspace_id must be non-empty) makes an
// empty-WorkspaceID agent unreachable via GetAgentFromConfig, the only real
// caller processRun uses to obtain admitRun's agent argument -- the same
// "structurally unreachable via the full pipeline, but a real and correctly
// implemented branch of the function itself" situation already recorded for
// resolveRunProject's task-not-found and lookup-error outcomes.
func AdmitRunForTest(svc *Service, ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance) bool {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	return si.admitRun(ctx, run, agent)
}

// DeferWorkspaceLookupFailureForTest exposes deferWorkspaceLookupFailure
// directly for external test packages, so its MaxRetryCount-exhausted
// lost-race path (another writer already made the run terminal before
// this call's FailRun runs) can be driven without reproducing a transient
// GetAgentFromConfig lookup error through the full scheduler pipeline.
func DeferWorkspaceLookupFailureForTest(svc *Service, ctx context.Context, run *runsmodels.Run) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	si.deferWorkspaceLookupFailure(ctx, run)
}

// FailTasklessRunForTest exposes failTasklessRun directly for external test
// packages, so the lost-race path (another writer already made the run
// terminal before this call runs) can be driven without the scheduler's
// atomic claim+launch pipeline standing in the way.
func FailTasklessRunForTest(svc *Service, ctx context.Context, run *runsmodels.Run, agent *models.AgentInstance, msg string) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	si.failTasklessRun(ctx, run, agent, msg)
}

// LogPolicyObservabilityForTest exposes logPolicyObservability for external
// test packages, so the skip/degraded-admitted entries and their
// per-policy-per-day dedup (AC-OFFICE-BUDGET-002.13/-004.8) can be tested
// directly against a chosen set of PreLaunchPolicyResult values, without
// needing a real admission evaluation (stored policies, spend events) to
// produce them.
func LogPolicyObservabilityForTest(
	svc *Service, ctx context.Context, workspaceID, runID string, policies []models.PreLaunchPolicyResult, at time.Time,
) {
	si := &SchedulerIntegration{svc: svc, logger: svc.logger}
	si.logPolicyObservability(ctx, workspaceID, runID, policies, at)
}

// BuildEnvVarsForTest exposes buildEnvVars for external test packages.
func BuildEnvVarsForTest(
	si *SchedulerIntegration,
	run *runsmodels.Run,
	agent *models.AgentInstance,
	jwt, workspaceID string,
) map[string]string {
	return si.buildEnvVars(run, agent, jwt, workspaceID)
}

// GenerateSlugForTest exposes generateSlug for external test packages.
func GenerateSlugForTest(name string) string {
	return generateSlug(name)
}

// PrepareRuntimeForTest was removed in ADR 0005 Wave E with
// SchedulerIntegration.prepareRuntime; runtime export is now owned by
// internal/agent/runtime/lifecycle/skill.

// BuildSkillManifestForTest exposes buildSkillManifest for external test packages.
func BuildSkillManifestForTest(
	si *SchedulerIntegration,
	ctx context.Context,
	agent *models.AgentInstance,
	workspaceSlug string,
	availableActions ...string,
) *SkillManifest {
	return si.buildSkillManifest(ctx, agent, workspaceSlug, availableActions...)
}

// Skill delivery test helpers were removed in ADR 0005 Wave E along
// with the office-tier delivery code. Coverage moved into
// internal/agent/runtime/lifecycle/skill.

// BudgetMetricValueForTest reads the current value of an AC-OFFICE-BUDGET-
// 005.4 expvar counter for external test packages, by its published
// /debug/vars name (e.g. "office_budget_blocked_by_limit_total") and map
// key (e.g. "provenance=unattended"). Reading through the global expvar
// registry, rather than the package-private *expvar.Map vars directly,
// means a test also pins the exact published name a real /debug/vars
// scrape would see. Returns 0 for a key that hasn't been incremented yet.
func BudgetMetricValueForTest(t *testing.T, name, label string) int64 {
	t.Helper()
	v := expvar.Get(name)
	if v == nil {
		t.Fatalf("no expvar registered under %q", name)
	}
	m, ok := v.(*expvar.Map)
	if !ok {
		t.Fatalf("expvar %q is a %T, want *expvar.Map", name, v)
	}
	got := m.Get(label)
	if got == nil {
		return 0
	}
	i, ok := got.(*expvar.Int)
	if !ok {
		t.Fatalf("expvar %q[%q] is a %T, want *expvar.Int", name, label, got)
	}
	return i.Value()
}

// GetWakeReceiptForTest exposes the repo's parent_child_wake_receipts read
// so ParentWakeReconciler tests can assert a paused/unresolved-assignee
// skip leaves no partial receipt behind.
func (s *Service) GetWakeReceiptForTest(ctx context.Context, parentTaskID string) (*sqlite.WakeReceipt, error) {
	return s.repo.GetWakeReceipt(ctx, parentTaskID)
}

// QueueTaskAssignedRunForTest exposes queueTaskAssignedRun for external
// test packages, so a paused-workspace assignment-replay regression can
// drive the exact production entry point handleTaskCreated /
// handleTaskUpdated call (queueTaskAssignedRun) without standing up the
// full event bus.
func (s *Service) QueueTaskAssignedRunForTest(
	ctx context.Context, taskID, agentProfileID string, assignmentGeneration *int64,
) error {
	return s.queueTaskAssignedRun(ctx, taskID, agentProfileID, assignmentGeneration, false)
}

// SetTasklessPermissionRetryDelaysForTest shortens the waits between attempts
// to answer a taskless permission request.
func (s *Service) SetTasklessPermissionRetryDelaysForTest(delays []time.Duration) {
	s.permissionRetryDelays = delays
}
