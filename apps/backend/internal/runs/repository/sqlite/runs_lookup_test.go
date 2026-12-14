package sqlite_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"
)

// TestFindInflightRunForAgent_ReturnsTheNewestQueuedOrClaimedRun pins
// both the in-flight status set and the newest-first ordering.
func TestFindInflightRunForAgent_ReturnsTheNewestQueuedOrClaimedRun(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	queueRunAt(t, repo, "older-queued", "a1", base)
	newest := queueRunAt(t, repo, "newer-claimed", "a1", base.Add(time.Minute))
	setStatus(t, repo, newest.ID, "claimed", timePtr(base.Add(time.Minute)), nil)
	// Newer still, but terminal — must not be reported as in-flight.
	terminal := queueRunAt(t, repo, "newest-finished", "a1", base.Add(2*time.Minute))
	setStatus(t, repo, terminal.ID, "finished", nil, timePtr(base.Add(3*time.Minute)))
	// Newest of all, but a different agent.
	queueRunAt(t, repo, "other-agent", "a2", base.Add(4*time.Minute))

	got, err := repo.FindInflightRunForAgent(ctx, "a1")
	if err != nil {
		t.Fatalf("find inflight: %v", err)
	}
	if got.ID != newest.ID {
		t.Errorf("inflight = %q, want %q", got.ID, newest.ID)
	}
	checkString(t, "status", string(got.Status), "claimed")
}

// TestFindInflightRunForAgent_TerminalRunsAreNotInflight covers the
// negative half: every terminal status must yield the sentinel.
func TestFindInflightRunForAgent_TerminalRunsAreNotInflight(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	for _, status := range []string{"finished", "failed", "cancelled"} {
		run := queueRunAt(t, repo, "run-"+status, "a1", now)
		setStatus(t, repo, run.ID, status, timePtr(now), timePtr(now))
	}

	if _, err := repo.FindInflightRunForAgent(ctx, "a1"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows", err)
	}
}

// TestGetClaimedRunByTaskID_MatchesThePayloadTaskAndPrefersTheLatestClaim
// pins the payload lookup plus the claimed_at ordering.
func TestGetClaimedRunByTaskID_MatchesThePayloadTaskAndPrefersTheLatestClaim(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	older := seedTaskRun(t, repo, "older-claim", "a1", "t1", "queued")
	setStatus(t, repo, older.ID, "claimed", timePtr(base), nil)
	newer := seedTaskRun(t, repo, "newer-claim", "a2", "t1", "queued")
	setStatus(t, repo, newer.ID, "claimed", timePtr(base.Add(time.Hour)), nil)
	// Same task but still queued, and another task's claimed run.
	seedTaskRun(t, repo, "queued-same-task", "a3", "t1", "queued")
	otherTask := seedTaskRun(t, repo, "other-task", "a4", "t2", "queued")
	setStatus(t, repo, otherTask.ID, "claimed", timePtr(base.Add(2*time.Hour)), nil)

	got, err := repo.GetClaimedRunByTaskID(ctx, "t1")
	if err != nil {
		t.Fatalf("get claimed run: %v", err)
	}
	if got.ID != newer.ID {
		t.Errorf("claimed run = %q, want %q (most recent claim for t1)", got.ID, newer.ID)
	}

	if _, err := repo.GetClaimedRunByTaskID(ctx, "t-unknown"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown task err = %v, want sql.ErrNoRows", err)
	}
}

// TestGetClaimedRunByTaskAndAgent_ScopesToTheAgentEvenWhenAnotherAgentsClaimIsNewer
// pins the Review round-4 BLOCKING FINDING 2 fix: two different agents can
// each have a claimed run on the same task at once (ClaimNextEligibleRun's
// busy-lock is per-agent, not per-task), so a caller that knows which
// agent's lifecycle event it is handling must not fall back to "most
// recently claimed" like GetClaimedRunByTaskID does.
func TestGetClaimedRunByTaskAndAgent_ScopesToTheAgentEvenWhenAnotherAgentsClaimIsNewer(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	wantAgent := seedTaskRun(t, repo, "older-claim-a1", "a1", "t1", "queued")
	setStatus(t, repo, wantAgent.ID, "claimed", timePtr(base), nil)
	otherAgent := seedTaskRun(t, repo, "newer-claim-a2", "a2", "t1", "queued")
	setStatus(t, repo, otherAgent.ID, "claimed", timePtr(base.Add(time.Hour)), nil)

	got, err := repo.GetClaimedRunByTaskAndAgent(ctx, "t1", "a1")
	if err != nil {
		t.Fatalf("get claimed run: %v", err)
	}
	if got.ID != wantAgent.ID {
		t.Errorf("claimed run = %q, want %q (a1's own claim, not a2's newer one)", got.ID, wantAgent.ID)
	}

	if _, err := repo.GetClaimedRunByTaskAndAgent(ctx, "t1", "a-unknown"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown agent err = %v, want sql.ErrNoRows", err)
	}
	if _, err := repo.GetClaimedRunByTaskAndAgent(ctx, "t-unknown", "a1"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown task err = %v, want sql.ErrNoRows", err)
	}
}

func TestGetClaimedRunByTaskAndSession_IgnoresExecutionProfileOverride(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	want := seedTaskRun(t, repo, "office-run", "office-agent", "task-1", "queued")
	setStatus(t, repo, want.ID, "claimed", timePtr(base), nil)
	if wrote, err := repo.SetRunSessionID(ctx, want.ID, "session-bound"); err != nil || !wrote {
		t.Fatalf("bind Office run session: wrote=%v err=%v", wrote, err)
	}
	other := seedTaskRun(t, repo, "other-run", "execution-profile", "task-1", "queued")
	setStatus(t, repo, other.ID, "claimed", timePtr(base.Add(time.Minute)), nil)
	if wrote, err := repo.SetRunSessionID(ctx, other.ID, "another-session"); err != nil || !wrote {
		t.Fatalf("bind other session: wrote=%v err=%v", wrote, err)
	}

	got, err := repo.GetClaimedRunByTaskAndSession(ctx, "task-1", "session-bound")
	if err != nil {
		t.Fatalf("get claimed run: %v", err)
	}
	if got.ID != want.ID {
		t.Fatalf("claimed run = %q, want %q", got.ID, want.ID)
	}
	if _, err := repo.GetClaimedRunByTaskAndSession(ctx, "task-1", "missing-session"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing session error = %v, want sql.ErrNoRows", err)
	}
}

// TestGetClaimedRunForAgent_ReturnsTheAgentsSoleClaimAcrossTasks pins the
// fully agent-scoped lookup used to resolve a reactivity wake's live
// causing run: unlike GetClaimedRunByTaskID/GetClaimedRunByTaskAndAgent,
// this ignores task boundaries entirely and reports the run the agent
// itself currently holds claimed, whatever task (or none) it names —
// as long as the agent holds exactly one claim (see the sibling
// ambiguous-multiple-claims test below).
func TestGetClaimedRunForAgent_ReturnsTheAgentsSoleClaimAcrossTasks(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	// a1's only claim is on a different task than a2's.
	mine := seedTaskRun(t, repo, "mine-claim-other-task", "a1", "t2", "queued")
	setStatus(t, repo, mine.ID, "claimed", timePtr(base), nil)
	otherAgent := seedTaskRun(t, repo, "other-agent-claim", "a2", "t1", "queued")
	setStatus(t, repo, otherAgent.ID, "claimed", timePtr(base.Add(time.Hour)), nil)

	got, err := repo.GetClaimedRunForAgent(ctx, "a1")
	if err != nil {
		t.Fatalf("get claimed run for agent: %v", err)
	}
	if got.ID != mine.ID {
		t.Errorf("claimed run = %q, want %q (a1's sole claim, any task)", got.ID, mine.ID)
	}

	if _, err := repo.GetClaimedRunForAgent(ctx, "a-unknown"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown agent err = %v, want sql.ErrNoRows", err)
	}
}

// TestGetClaimedRunForAgent_MultipleClaimsResolveAsAmbiguous pins that an
// agent holding more than one claimed run at once (max_concurrent_sessions
// above 1) fails closed exactly like "no claimed run" rather than
// guessing the causing run by claimed_at recency: with no signal for
// which claim actually caused the wake being resolved, picking the
// newest could misattribute causation depth and parentage to the wrong
// run.
func TestGetClaimedRunForAgent_MultipleClaimsResolveAsAmbiguous(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	older := seedTaskRun(t, repo, "older-claim", "a1", "t1", "queued")
	setStatus(t, repo, older.ID, "claimed", timePtr(base), nil)
	newer := seedTaskRun(t, repo, "newer-claim-other-task", "a1", "t2", "queued")
	setStatus(t, repo, newer.ID, "claimed", timePtr(base.Add(time.Hour)), nil)

	if _, err := repo.GetClaimedRunForAgent(ctx, "a1"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("multi-claim err = %v, want sql.ErrNoRows (ambiguous, fails closed)", err)
	}
}

// TestGetClaimedRunForCausationAttribution_ReturnsTheAgentsSoleClaimAcrossTasks
// pins the sole-claim case, identical to GetClaimedRunForAgent's.
func TestGetClaimedRunForCausationAttribution_ReturnsTheAgentsSoleClaimAcrossTasks(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	mine := seedTaskRun(t, repo, "mine-claim-other-task", "a1", "t2", "queued")
	setStatus(t, repo, mine.ID, "claimed", timePtr(base), nil)
	otherAgent := seedTaskRun(t, repo, "other-agent-claim", "a2", "t1", "queued")
	setStatus(t, repo, otherAgent.ID, "claimed", timePtr(base.Add(time.Hour)), nil)

	got, err := repo.GetClaimedRunForCausationAttribution(ctx, "a1")
	if err != nil {
		t.Fatalf("get claimed run for causation attribution: %v", err)
	}
	if got.ID != mine.ID {
		t.Errorf("claimed run = %q, want %q (a1's sole claim, any task)", got.ID, mine.ID)
	}

	if _, err := repo.GetClaimedRunForCausationAttribution(ctx, "a-unknown"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("unknown agent err = %v, want sql.ErrNoRows", err)
	}
}

// TestGetClaimedRunForCausationAttribution_MultipleClaimsResolveToDeepestCausationDepth
// pins the fix for the ambiguous-multi-claim causation-attribution gap: an
// agent whose max_concurrent_sessions ceiling is above 1 can hold several
// claims at once, and GetClaimedRunForAgent's claim-execution fail-closed
// behavior (resolve to sql.ErrNoRows, same as no claim at all) is wrong
// reused here, because resolveCausingRunID's caller then treats the wake as
// a fresh root — silently discarding whatever causation depth every
// candidate claim actually carried and bypassing the depth ceiling. With no
// signal for which claim caused this wake, this resolves to the candidate
// carrying the greatest CausationDepth: whichever claim actually caused it,
// the computed child depth is never lower than it should be.
func TestGetClaimedRunForCausationAttribution_MultipleClaimsResolveToDeepestCausationDepth(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	shallow := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "shallow-claim", AgentProfileID: "a1", Reason: "task_assigned",
		Payload: `{"task_id":"t1"}`, CausationDepth: 1,
	})
	setStatus(t, repo, shallow.ID, "claimed", timePtr(base), nil)
	deep := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "deep-claim", AgentProfileID: "a1", Reason: "task_assigned",
		Payload: `{"task_id":"t2"}`, CausationDepth: 4,
	})
	// Older claimed_at than shallow: recency must not win over depth.
	setStatus(t, repo, deep.ID, "claimed", timePtr(base.Add(-time.Hour)), nil)

	got, err := repo.GetClaimedRunForCausationAttribution(ctx, "a1")
	if err != nil {
		t.Fatalf("get claimed run for causation attribution: %v", err)
	}
	if got.ID != deep.ID {
		t.Errorf("claimed run = %q, want %q (deepest CausationDepth among ambiguous claims)", got.ID, deep.ID)
	}
}

// TestGetClaimedTasklessRunForAgent_OnlyMatchesRunsWithoutATask pins the
// heartbeat attribution rule: a missing or empty payload task_id counts
// as taskless, a populated one never does.
func TestGetClaimedTasklessRunForAgent_OnlyMatchesRunsWithoutATask(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	base := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)

	missing := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "missing-task-id", AgentProfileID: "a1", Reason: "heartbeat",
		Payload: `{"note":"no task"}`,
	})
	setStatus(t, repo, missing.ID, "claimed", timePtr(base), nil)
	empty := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "empty-task-id", AgentProfileID: "a1", Reason: "heartbeat",
		Payload: `{"task_id":""}`,
	})
	setStatus(t, repo, empty.ID, "claimed", timePtr(base.Add(time.Hour)), nil)
	// Newest claim, but it carries a task id.
	withTask := seedTaskRun(t, repo, "with-task", "a1", "t1", "queued")
	setStatus(t, repo, withTask.ID, "claimed", timePtr(base.Add(2*time.Hour)), nil)

	got, err := repo.GetClaimedTasklessRunForAgent(ctx, "a1")
	if err != nil {
		t.Fatalf("get taskless run: %v", err)
	}
	if got.ID != empty.ID {
		t.Errorf("taskless run = %q, want %q (most recent taskless claim)", got.ID, empty.ID)
	}
}

// TestGetClaimedTasklessRunForAgent_ScopedToTheAgentAndToClaimedRuns
// covers the two remaining predicates.
func TestGetClaimedTasklessRunForAgent_ScopedToTheAgentAndToClaimedRuns(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	now := time.Now().UTC()

	queued := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "queued", AgentProfileID: "a1", Reason: "heartbeat",
	})
	otherAgent := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "other-agent", AgentProfileID: "a2", Reason: "heartbeat",
	})
	setStatus(t, repo, otherAgent.ID, "claimed", timePtr(now), nil)

	if _, err := repo.GetClaimedTasklessRunForAgent(ctx, "a1"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows (a1's only run is queued)", err)
	}

	setStatus(t, repo, queued.ID, "claimed", timePtr(now), nil)
	got, err := repo.GetClaimedTasklessRunForAgent(ctx, "a1")
	if err != nil {
		t.Fatalf("get taskless run: %v", err)
	}
	if got.ID != queued.ID {
		t.Errorf("taskless run = %q, want %q", got.ID, queued.ID)
	}
}

// TestGetRunWithCosts_SumsOnlyTheRunsOwnTaskEvents pins the rollup
// join: cost events are matched on the task id inside the run payload.
func TestGetRunWithCosts_SumsOnlyTheRunsOwnTaskEvents(t *testing.T) {
	repo, writer := newTestRepoWithDB(t)
	ctx := context.Background()

	run := seedTaskRun(t, repo, "costed", "a1", "t1", "claimed")
	seedCostEvent(t, writer, "c1", "t1", 100, 10, 20, 5)
	seedCostEvent(t, writer, "c2", "t1", 200, 20, 30, 7)
	seedCostEvent(t, writer, "c3", "t2", 999, 999, 999, 999)

	got, rollup, err := repo.GetRunWithCosts(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run with costs: %v", err)
	}
	if got.ID != run.ID {
		t.Errorf("run = %q, want %q", got.ID, run.ID)
	}
	checkInt64(t, "input_tokens", rollup.InputTokens, 300)
	checkInt64(t, "cached_tokens", rollup.CachedTokens, 30)
	checkInt64(t, "output_tokens", rollup.OutputTokens, 50)
	checkInt64(t, "cost_subcents", rollup.CostSubcents, 12)
}

// TestGetRunWithCosts_TasklessRunRollsUpToZero pins the non-empty
// task_id guard: a run without a task must not absorb the cost events
// that carry no task id either.
func TestGetRunWithCosts_TasklessRunRollsUpToZero(t *testing.T) {
	repo, writer := newTestRepoWithDB(t)
	ctx := context.Background()

	run := mustCreateRun(t, repo, &runsmodels.Run{
		ID: "taskless", AgentProfileID: "a1", Reason: "heartbeat",
	})
	seedCostEvent(t, writer, "orphan", "", 500, 50, 60, 70)

	got, rollup, err := repo.GetRunWithCosts(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run with costs: %v", err)
	}
	if got.ID != run.ID {
		t.Errorf("run = %q, want %q", got.ID, run.ID)
	}
	checkInt64(t, "input_tokens", rollup.InputTokens, 0)
	checkInt64(t, "cached_tokens", rollup.CachedTokens, 0)
	checkInt64(t, "output_tokens", rollup.OutputTokens, 0)
	checkInt64(t, "cost_subcents", rollup.CostSubcents, 0)
}

// TestGetRunWithCosts_NoCostEventsYieldsAZeroRollup pins the documented
// "run exists, costs not produced yet" shape.
func TestGetRunWithCosts_NoCostEventsYieldsAZeroRollup(t *testing.T) {
	repo := newTestRepo(t)
	run := seedTaskRun(t, repo, "no-costs", "a1", "t1", "queued")

	got, rollup, err := repo.GetRunWithCosts(context.Background(), run.ID)
	if err != nil {
		t.Fatalf("get run with costs: %v", err)
	}
	if got == nil || rollup == nil {
		t.Fatalf("run = %v, rollup = %v, want both non-nil", got, rollup)
	}
	checkInt64(t, "input_tokens", rollup.InputTokens, 0)
	checkInt64(t, "cost_subcents", rollup.CostSubcents, 0)
}

// TestGetRunWithCosts_UnknownRunReturnsNoRows pins the sentinel.
func TestGetRunWithCosts_UnknownRunReturnsNoRows(t *testing.T) {
	repo := newTestRepo(t)
	run, rollup, err := repo.GetRunWithCosts(context.Background(), "nope")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows", err)
	}
	if run != nil || rollup != nil {
		t.Errorf("run = %v, rollup = %v, want both nil on error", run, rollup)
	}
}

func checkInt64(t *testing.T, field string, got, want int64) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %d, want %d", field, got, want)
	}
}

// TestGetRunWorkspaceID_ResolvesViaAgentProfileJoin pins the WS gateway's
// run.subscribe authorization lookup (WO-02): the run's owning workspace
// comes from its agent profile, the same join idiom ListRuns uses.
func TestGetRunWorkspaceID_ResolvesViaAgentProfileJoin(t *testing.T) {
	repo, writer := newTestRepoWithDB(t)
	ctx := context.Background()

	seedAgentProfile(t, writer, "a1", "ws-1")
	run := seedTaskRun(t, repo, "run-1", "a1", "t1", "queued")

	got, err := repo.GetRunWorkspaceID(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run workspace id: %v", err)
	}
	checkString(t, "workspace_id", got, "ws-1")
}

// TestGetRunWorkspaceID_StillResolvesWhenAgentProfileSoftDeleted pins the
// deliberate choice of a raw join over GetAgentInstance: GetAgentInstance
// filters deleted_at IS NULL, which would make a run under a soft-deleted
// agent profile permanently unresolvable (and so permanently deniable) to
// its own owner.
func TestGetRunWorkspaceID_StillResolvesWhenAgentProfileSoftDeleted(t *testing.T) {
	repo, writer := newTestRepoWithDB(t)
	ctx := context.Background()

	seedAgentProfile(t, writer, "a1", "ws-1")
	run := seedTaskRun(t, repo, "run-1", "a1", "t1", "queued")

	if _, err := writer.Exec(`UPDATE agent_profiles SET deleted_at = ? WHERE id = 'a1'`, time.Now().UTC()); err != nil {
		t.Fatalf("soft-delete agent profile: %v", err)
	}

	got, err := repo.GetRunWorkspaceID(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run workspace id after soft delete: %v", err)
	}
	checkString(t, "workspace_id", got, "ws-1")
}

// TestGetRunWorkspaceID_UnknownRunReturnsNoRows pins the sentinel the
// gateway's subscribe hook denies on.
func TestGetRunWorkspaceID_UnknownRunReturnsNoRows(t *testing.T) {
	repo := newTestRepo(t)
	if _, err := repo.GetRunWorkspaceID(context.Background(), "nope"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("err = %v, want sql.ErrNoRows", err)
	}
}

// TestGetRunWorkspaceID_ResolvesToEmptyStringForUnscopedAgentProfile pins the
// WO-02 round-2 fix: an ordinary (non-Office) agent profile has
// workspace_id=” (schema default, no backfill), and the join returns that
// empty string as-is rather than an error. The gateway's subscribe hook (not
// this repository) is responsible for denying on an empty result.
func TestGetRunWorkspaceID_ResolvesToEmptyStringForUnscopedAgentProfile(t *testing.T) {
	repo, writer := newTestRepoWithDB(t)
	ctx := context.Background()

	seedAgentProfile(t, writer, "a1", "")
	run := seedTaskRun(t, repo, "run-1", "a1", "t1", "queued")

	got, err := repo.GetRunWorkspaceID(ctx, run.ID)
	if err != nil {
		t.Fatalf("get run workspace id: %v", err)
	}
	checkString(t, "workspace_id", got, "")
}
