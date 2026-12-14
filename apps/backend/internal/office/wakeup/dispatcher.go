package wakeup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"

	"go.uber.org/zap"

	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/models"
	"github.com/kdlbs/kandev/apps/backend/internal/office/pause"
	officesqlite "github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	"github.com/kdlbs/kandev/apps/backend/internal/office/shared"
)

// Concurrency policy values stored on office_routines.concurrency_policy.
// The agent-level heartbeat columns that used to back these values were
// retired alongside the agent-heartbeat cron — every scheduled wake now
// flows through a routine, so the routine row is the policy authority
// for source="routine" wakeups, and the dispatcher defaults to
// coalesce_if_active for every other source.
const (
	PolicyCoalesceIfActive = "coalesce_if_active"
	PolicyAlwaysEnqueue    = "always_enqueue"
	PolicySkipIfActive     = "skip_if_active"
)

// AgentReader is retained for symmetry — the dispatcher no longer
// reads per-agent policy fields, but downstream callers may still want
// to look up the agent for context. The office sqlite repo's
// GetAgentInstance method satisfies this directly.
type AgentReader interface {
	GetAgentInstance(ctx context.Context, id string) (*models.AgentInstance, error)
}

// RunQueuer is the seam Dispatcher uses to enqueue a fresh run through
// the authoritative runs queue (runs/service.Service.QueueRun) instead of
// inserting into the runs table directly
// (AC-OFFICE-ENQUEUE-CONSOLIDATION-001.2). A direct insert bypasses every
// causation/priority/workspace resolution runs/service.QueueRun performs
// — the run silently gets PriorityClass=PriorityClassHuman (the Go zero
// value, the *highest* claim preference, exactly inverted from the
// periodic class a routine/heartbeat wake should get),
// WorkspaceID="" (excluded from every real workspace's ceiling/budget
// accounting), and ActorKind="" (not "system"). Satisfied in production
// by *office/service.Service, wired post-construction via SetRunQueuer
// the same way SetRoutineLookup is (breaking the office/wakeup ←
// office/service construction cycle: office/service's TaskCreator/other
// dependencies are wired before the wakeup dispatcher exists).
type RunQueuer interface {
	QueueRunFromWakeup(ctx context.Context, agentProfileID, reason, routineID, contextSnapshot, causationID, idempotencyKey string) (runID string, err error)
}

// RoutineLookup is the slim interface the dispatcher uses to look up
// per-routine concurrency policy when processing a routine-sourced
// wakeup-request. Defined here (not in the routines package) to keep the
// dependency direction wakeup ← routines: the dispatcher must not import
// routines, but routines must satisfy this contract. The office sqlite
// repo's GetRoutine method satisfies this directly.
type RoutineLookup interface {
	GetRoutine(ctx context.Context, id string) (*models.Routine, error)
}

// Dispatcher processes one queued wakeup-request at a time, applying
// the three-layer coalesce model from the office-heartbeat-rework spec:
//
//  1. Source-level dedup happens on insert (UNIQUE idempotency_key).
//  2. Claim-time merge: when an in-flight run exists for the same
//     agent, mark this request "coalesced" + bump the run's
//     coalesced_count + JSON-merge this request's payload into the
//     existing run's context_snapshot.
//  3. Otherwise, create a fresh runs row (taskless: payload.task_id
//     empty, agent_profile_id set, reason = the request's reason or
//     source) and mark the request claimed.
//
// Concurrency policy applies BEFORE step 2:
//   - skip_if_active: any in-flight run → mark request skipped.
//   - coalesce_if_active: behave as step 2 (default).
//   - always_enqueue: skip step 2, always create a fresh run.
type Dispatcher struct {
	repo      *officesqlite.Repository
	agents    AgentReader
	routines  RoutineLookup
	runQueuer RunQueuer
	log       *logger.Logger
	pauseGate shared.PauseGate
}

// NewDispatcher builds a Dispatcher. log MUST be non-nil; the agents
// reader and repo are required. Routine lookup is optional — when nil
// the dispatcher falls back to coalesce_if_active for routine-sourced
// wakeups (the safe default).
func NewDispatcher(
	repo *officesqlite.Repository,
	agents AgentReader,
	log *logger.Logger,
) *Dispatcher {
	return &Dispatcher{
		repo:     repo,
		agents:   agents,
		routines: nil,
		log:      log.WithFields(zap.String("component", "wakeup-dispatcher")),
	}
}

// SetRoutineLookup wires a RoutineLookup so the dispatcher can resolve
// per-routine concurrency policy for source="routine" wakeups. Optional
// — when not set the dispatcher uses coalesce_if_active for routines.
// Callers wire this after the routines service is constructed (the
// routines service depends on the office repo, which the dispatcher
// already holds — so the cycle is broken by setting this post-build).
func (d *Dispatcher) SetRoutineLookup(routines RoutineLookup) {
	d.routines = routines
}

// SetRunQueuer wires the authoritative enqueue seam createFreshRun uses
// to insert a run (AC-OFFICE-ENQUEUE-CONSOLIDATION-001.2). Required in
// production; callers wire this post-build the same way SetRoutineLookup
// is. createFreshRun fails closed if this is never set — see RunQueuer's
// doc comment for why there is no inline fallback insert here.
func (d *Dispatcher) SetRunQueuer(runQueuer RunQueuer) {
	d.runQueuer = runQueuer
}

// SetPauseGate wires the workspace-pause read used to block the
// taskless-run creation path (createFreshRun). Optional — when nil the
// gate is not enforced.
func (d *Dispatcher) SetPauseGate(g shared.PauseGate) {
	d.pauseGate = g
}

// Dispatch processes one wakeup-request by id. The flow is:
//
//  1. Load the request; bail if it's not queued.
//  2. Resolve the agent's concurrency policy (heartbeat for source=
//     "heartbeat"; routine for source="routine" — defaulted to
//     coalesce_if_active until PR 3 wires routine-level policies; for
//     all other sources the agent's heartbeat_concurrency is used).
//  3. Look up an in-flight run for the agent.
//  4. Apply the policy:
//     - skip_if_active + in-flight → mark skipped, return.
//     - coalesce_if_active + in-flight → mark coalesced, return.
//     - always_enqueue OR no in-flight → create fresh run, mark claimed.
//
// Errors that prevent persistence are returned to the caller; bookkeeping
// failures (logging the run event, etc.) are logged at warn and swallowed.
func (d *Dispatcher) Dispatch(ctx context.Context, requestID string) error {
	req, err := d.repo.GetWakeupRequest(ctx, requestID)
	if err != nil {
		return fmt.Errorf("get wakeup request %s: %w", requestID, err)
	}
	if req.Status != officesqlite.WakeupStatusQueued {
		// Already processed (or skipped) — idempotent no-op.
		return nil
	}

	policy, err := d.resolvePolicy(ctx, req)
	if err != nil {
		return err
	}

	if policy == PolicyAlwaysEnqueue {
		return d.createFreshRun(ctx, req)
	}

	inflight, err := d.repo.FindInflightRunForAgent(ctx, req.AgentProfileID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("find inflight run: %w", err)
	}
	if inflight == nil {
		return d.createFreshRun(ctx, req)
	}

	switch policy {
	case PolicySkipIfActive:
		return d.repo.MarkWakeupRequestSkipped(ctx, req.ID, "policy:skip_if_active")
	case PolicyCoalesceIfActive:
		return d.coalesceIntoInflightRun(ctx, req, inflight)
	}
	// Unknown policies fall back to coalesce — the safest "do something"
	// behaviour. Surface a warning so misconfigured rows are visible.
	d.log.Warn("unknown wakeup concurrency policy; coalescing",
		zap.String("policy", policy),
		zap.String("agent_id", req.AgentProfileID))
	return d.coalesceIntoInflightRun(ctx, req, inflight)
}

// coalesceIntoInflightRun merges req into inflight, promoting the run's
// reason first when the merge would otherwise let a periodic
// classification survive on top of an event/user-triggered request —
// see docs/specs/office/scheduler.md ("Event-triggered wakeups always
// proceed"). Promotion is monotonic (periodic → event only): a
// periodic request coalescing into an already event-classified run
// never demotes it back to periodic.
//
// The inflight run's Status field reflects a read taken before this
// call, not the row's current state: the scheduler can claim it
// concurrently. processRun evaluates checkIdleSkip against the
// *models.Run it captured at claim time and never re-reads Reason, so
// promoting a row the scheduler already claimed would race a decision
// already in flight and could still let the event trigger be silently
// idle-skipped. PromoteRunAndCoalesceWakeupIfQueued makes the run
// status update, request transition, count increment, and payload merge
// one transaction. Its conditional UPDATE only lands while the row is
// still 'queued'. When it does not land (claimed out from under us),
// route the event to its own fresh run instead of trusting the stale
// in-memory status.
func (d *Dispatcher) coalesceIntoInflightRun(
	ctx context.Context, req *officesqlite.WakeupRequest, inflight *runsmodels.Run,
) error {
	if requestRoutineID := routineIDFromPayload(req); requestRoutineID != "" && requestRoutineID != routineIDFromRun(inflight) {
		return d.createFreshRun(ctx, req)
	}
	reason := effectiveReason(req)
	if reason != "" &&
		shared.IsPeriodicTasklessWake(inflight.Reason) &&
		!shared.IsPeriodicTasklessWake(reason) {
		promoted, err := d.repo.PromoteRunAndCoalesceWakeupIfQueued(
			ctx, req.ID, inflight.ID, reason,
		)
		if err != nil {
			return fmt.Errorf("promote run and coalesce wakeup into %s: %w", inflight.ID, err)
		}
		if !promoted {
			return d.createFreshRun(ctx, req)
		}
		return nil
	}
	return d.repo.MarkWakeupRequestCoalesced(ctx, req.ID, inflight.ID)
}

func routineIDFromRun(run *runsmodels.Run) string {
	if run.RoutineID != "" {
		return run.RoutineID
	}
	var payload RoutinePayload
	if UnmarshalPayload(run.ContextSnapshot, &payload) != nil {
		return ""
	}
	return payload.RoutineID
}

// routineIDFromPayload extracts routine_id from req's payload for a
// source="routine" wakeup, so a fresh run created for it is attributed to
// that routine (AC-OFFICE-RUN-CAUSATION-001.14, the routine launch
// budget's REQ-OFFICE-LAUNCH-SAFETY-005 accounting key). Empty for every
// other source, or when the payload is missing/malformed — the safe
// default, matching resolveRoutinePolicy's own fallback.
func routineIDFromPayload(req *officesqlite.WakeupRequest) string {
	if req.Source != SourceRoutine {
		return ""
	}
	var p RoutinePayload
	if err := UnmarshalPayload(req.Payload, &p); err != nil {
		return ""
	}
	return p.RoutineID
}

// effectiveReason returns the reason a run derived from req should carry:
// req.Reason when set, else req.Source — mirroring createFreshRun's
// fallback so a request is classified the same way whether it lands on
// a fresh run or merges into an in-flight one.
func effectiveReason(req *officesqlite.WakeupRequest) string {
	if req.Reason != "" {
		return req.Reason
	}
	return req.Source
}

// resolvePolicy returns the concurrency policy for a wakeup-request.
//
// For source="routine" it reads office_routines.concurrency_policy via
// the RoutinePayload's RoutineID. Every other source defaults to
// coalesce_if_active — there is no per-agent policy column anymore now
// that the agent-level heartbeat path is gone. A future spec can wire
// per-agent overrides if a concrete need emerges.
func (d *Dispatcher) resolvePolicy(
	ctx context.Context, req *officesqlite.WakeupRequest,
) (string, error) {
	if req.Source == SourceRoutine {
		return d.resolveRoutinePolicy(ctx, req)
	}
	return PolicyCoalesceIfActive, nil
}

// resolveRoutinePolicy reads the per-routine concurrency policy from
// office_routines via the routine_id carried on the wakeup request's
// payload. Falls back to coalesce_if_active when the lookup is not
// wired or the payload is malformed — the safe default.
//
// The dispatcher translates the routines package's legacy
// "always_create" enum value to the wakeup-layer "always_enqueue" so
// the policy switch in Dispatch handles both naming conventions
// without divergence.
func (d *Dispatcher) resolveRoutinePolicy(
	ctx context.Context, req *officesqlite.WakeupRequest,
) (string, error) {
	if d.routines == nil {
		return PolicyCoalesceIfActive, nil
	}
	var p RoutinePayload
	if err := UnmarshalPayload(req.Payload, &p); err != nil || p.RoutineID == "" {
		return PolicyCoalesceIfActive, nil
	}
	routine, err := d.routines.GetRoutine(ctx, p.RoutineID)
	if err != nil || routine == nil {
		return PolicyCoalesceIfActive, nil
	}
	return normaliseRoutinePolicy(string(routine.ConcurrencyPolicy)), nil
}

// normaliseRoutinePolicy maps the routines package's legacy enum values
// onto the wakeup-layer enum so a single switch in Dispatch handles
// both naming conventions. Empty / unknown values default to coalesce.
//
// Legacy mapping: routines.ConcurrencyAlwaysCreate → "always_create"
// translates to PolicyAlwaysEnqueue here.
func normaliseRoutinePolicy(p string) string {
	switch p {
	case PolicySkipIfActive:
		return PolicySkipIfActive
	case PolicyAlwaysEnqueue, "always_create":
		return PolicyAlwaysEnqueue
	case PolicyCoalesceIfActive:
		return PolicyCoalesceIfActive
	}
	return PolicyCoalesceIfActive
}

// createFreshRun enqueues a new run for the wakeup-request through the
// authoritative runs queue (RunQueuer) and marks the request claimed
// against it. The run is taskless (payload.task_id is omitted) and
// carries agent_profile_id + reason directly.
//
// Reason: prefer req.Reason; fall back to req.Source so the run is
// always tagged with something useful (e.g. "heartbeat" / "comment").
// Payload: the wakeup-request's payload is copied verbatim onto the
// run's context_snapshot — the same JSON shape the agent sees when
// reading the run's bag of inputs.
func (d *Dispatcher) createFreshRun(
	ctx context.Context, req *officesqlite.WakeupRequest,
) error {
	// checkPauseGate runs before the run-queuer nil check: it is
	// createFreshRun's sole gate insertion point, and a caller wired
	// with a pause gate but no run queuer (or vice versa) must still
	// observe the gate's fail-closed/skip outcome rather than an
	// unrelated configuration error masking it.
	if err := d.checkPauseGate(ctx, req); err != nil {
		return err
	}
	if d.runQueuer == nil {
		return fmt.Errorf("create run for wakeup %s: no run queuer configured", req.ID)
	}

	reason := effectiveReason(req)
	payload := req.Payload
	if payload == "" {
		payload = "{}"
	}
	// AC-OFFICE-LOOP-LIVENESS-002.3: req.CausationID is copied onto the
	// created run's own CausationID column, including on the lost-CAS
	// fresh-run path — that run still carries the requesting wake's id,
	// not a new one.
	//
	// wakeupRunIdempotencyKey(req.ID) makes this enqueue idempotent per
	// wakeup-request: enqueue and claim are two separate writes (no
	// shared transaction spans office/wakeup and runs/service), so a
	// second createFreshRun call for the same request — concurrent
	// dispatch, or a retry after MarkWakeupRequestClaimed below fails —
	// hits the runs table's idempotency-key uniqueness and is deduped
	// rather than creating a second, orphaned run.
	runID, err := d.runQueuer.QueueRunFromWakeup(ctx, req.AgentProfileID, reason, routineIDFromPayload(req), payload, req.CausationID, wakeupRunIdempotencyKey(req.ID))
	if err != nil {
		return fmt.Errorf("create run for wakeup %s: %w", req.ID, err)
	}
	if err := d.repo.MarkWakeupRequestClaimed(ctx, req.ID, runID); err != nil {
		// Best-effort cleanup: the run already exists; the caller will
		// see a queued run without a corresponding wakeup-request claim,
		// which is harmless but logged for visibility. A retry of this
		// same request now dedupes onto that same run instead of
		// minting another one, so the orphan stays singular.
		d.log.Warn("mark wakeup claimed failed (run already created)",
			zap.String("wakeup_id", req.ID),
			zap.String("run_id", runID),
			zap.Error(err))
		return err
	}
	d.log.Info("wakeup dispatched",
		zap.String("wakeup_id", req.ID),
		zap.String("run_id", runID),
		zap.String("agent_id", req.AgentProfileID),
		zap.String("source", req.Source),
		zap.String("reason", reason))
	return nil
}

// wakeupRunIdempotencyKey derives the enqueue-side idempotency key for
// the run createFreshRun creates on behalf of requestID, matching the
// "<prefix>:<id>" convention other one-run-per-source-event keys use
// (e.g. office/approvals' "approval:"+approval.ID).
func wakeupRunIdempotencyKey(requestID string) string {
	return "wakeup:" + requestID
}

// wakeupPauseSkipReason is the skip reason MarkWakeupRequestSkipped
// writes when the pause gate blocks createFreshRun — matching the
// literal the other gate sites use for cross-site debugging
// consistency (routine skip_reason, halt-sweep cancel reason).
const wakeupPauseSkipReason = "workspace_paused"

// checkPauseGate is createFreshRun's sole gate insertion point (this is
// the only source= that reaches CreateRun directly — skip_if_active and
// coalesce_if_active resolve to either this path or a merge into an
// existing run, never a bare write of their own). Resolves the
// request's workspace via the agent it targets: GetAgentInstance's
// ErrAgentNotFound is deliberately NOT treated as a gate error — F41
// established this is the one wakeup-dispatch site that observes the
// wrapped sentinel (it bypasses GetAgentFromConfig), and an agent that
// no longer exists must not block on a workspace the dispatcher cannot
// even resolve; launch behaviour for that case is unchanged (proceeds
// ungated, exactly as before this gate existed). Any other lookup
// error, or a PauseState error, fails closed. A confirmed pause marks
// the request skipped so it does not stay perpetually "queued"; a
// gate-read error deliberately does not — nothing has been written yet,
// so the request is simply left queued for the next dispatch attempt.
func (d *Dispatcher) checkPauseGate(ctx context.Context, req *officesqlite.WakeupRequest) error {
	if d.pauseGate == nil {
		return nil
	}
	agent, err := d.agents.GetAgentInstance(ctx, req.AgentProfileID)
	if err != nil {
		if errors.Is(err, officesqlite.ErrAgentNotFound) {
			return nil
		}
		pause.RecordGateError("wakeup_dispatch")
		d.log.Warn("wakeup dispatch: pause gate agent lookup failed",
			zap.String("wakeup_id", req.ID), zap.Error(err))
		return shared.ErrPauseGateUnavailable
	}
	active, err := d.pauseGate.PauseState(ctx, agent.WorkspaceID)
	if err != nil {
		pause.RecordGateError("wakeup_dispatch")
		d.log.Warn("wakeup dispatch: pause gate read failed",
			zap.String("wakeup_id", req.ID), zap.Error(err))
		return shared.ErrPauseGateUnavailable
	}
	if active == nil {
		return nil
	}
	pause.RecordBlocked("wakeup_dispatch")
	if req.Source == SourceBlockerFailure {
		// A blocker failure is a durable alert. Keep it queued so resume or
		// the recovery tick can retry it after the workspace is available.
		return shared.ErrWorkspacePaused
	}
	if err := d.repo.MarkWakeupRequestSkipped(ctx, req.ID, wakeupPauseSkipReason); err != nil {
		d.log.Warn("wakeup dispatch: mark skipped (paused) failed",
			zap.String("wakeup_id", req.ID), zap.Error(err))
	}
	return shared.ErrWorkspacePaused
}
