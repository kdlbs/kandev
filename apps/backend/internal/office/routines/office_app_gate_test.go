package routines

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/office/repository/sqlite"
	"github.com/kandev/kandev/internal/office/shared"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

// fakeOfficeGate answers per workspace. A non-empty sequence is consumed
// first, so a test can change the switch between two reads.
type fakeOfficeGate struct {
	apps     map[string]taskmodels.OfficeApp
	sequence []taskmodels.OfficeApp
	err      error
	calls    []string
}

func (f *fakeOfficeGate) OfficeApp(_ context.Context, workspaceID string) (taskmodels.OfficeApp, error) {
	f.calls = append(f.calls, workspaceID)
	if len(f.sequence) > 0 {
		next := f.sequence[0]
		f.sequence = f.sequence[1:]
		return next, f.err
	}
	return f.apps[workspaceID], f.err
}

func (f *fakeOfficeGate) OfficeOffWorkspaceIDs(context.Context) ([]string, error) { return nil, f.err }

// dueRoutine creates a routine whose every-minute trigger came due at dueAt.
func dueRoutine(
	t *testing.T, svc *RoutineService, repo *sqlite.Repository, workspaceID string, dueAt time.Time,
) (*Routine, *RoutineTrigger) {
	t.Helper()
	ctx := context.Background()
	routine := createGatedTestRoutine(t, repo, "always_create")
	if _, err := repo.ExecRaw(ctx, `UPDATE office_routines SET workspace_id = ? WHERE id = ?`,
		workspaceID, routine.ID); err != nil {
		t.Fatalf("set workspace: %v", err)
	}
	trigger := &RoutineTrigger{
		RoutineID: routine.ID, Kind: "cron", CronExpression: "* * * * *", Timezone: "UTC", Enabled: true,
	}
	if err := svc.CreateRoutineTrigger(ctx, trigger); err != nil {
		t.Fatalf("create trigger: %v", err)
	}
	if err := repo.UpdateTriggerNextRun(ctx, trigger.ID, &dueAt); err != nil {
		t.Fatalf("set due time: %v", err)
	}
	return routine, trigger
}

func assertFires(t *testing.T, repo *sqlite.Repository, workspaceID string, want int) {
	t.Helper()
	runs, err := repo.ListAllRuns(context.Background(), workspaceID, 10)
	if err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs) != want {
		t.Fatalf("runs in %s = %d, want %d", workspaceID, len(runs), want)
	}
}

func assertArmedAfter(t *testing.T, svc *RoutineService, routineID string, now time.Time) {
	t.Helper()
	triggers, err := svc.ListRoutineTriggers(context.Background(), routineID)
	if err != nil || len(triggers) != 1 {
		t.Fatalf("list triggers: %v (%d)", err, len(triggers))
	}
	if !triggers[0].Enabled || triggers[0].NextRunAt == nil || !triggers[0].NextRunAt.After(now) {
		t.Fatalf("trigger = enabled %v next %v, want armed after %v",
			triggers[0].Enabled, triggers[0].NextRunAt, now)
	}
}

func TestOfficeOff_TickSkipsAndRearms(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	gate := &fakeOfficeGate{apps: map[string]taskmodels.OfficeApp{"ws-off": {Off: true}}}
	svc.SetOfficeAppGate(gate)
	now := time.Now().UTC()
	routine, _ := dueRoutine(t, svc, repo, "ws-off", now.Add(-3*time.Hour))

	if err := svc.TickScheduledTriggers(context.Background(), now); err != nil {
		t.Fatalf("tick: %v", err)
	}

	assertFires(t, repo, "ws-off", 0)
	assertArmedAfter(t, svc, routine.ID, now)
}

func TestOfficeOff_BetweenClaimAndDispatch(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	gate := &fakeOfficeGate{sequence: []taskmodels.OfficeApp{{}, {Off: true}}}
	svc.SetOfficeAppGate(gate)
	now := time.Now().UTC()
	routine, _ := dueRoutine(t, svc, repo, "ws-off", now.Add(-time.Minute))

	if err := svc.TickScheduledTriggers(context.Background(), now); err != nil {
		t.Fatalf("tick: %v", err)
	}

	if len(gate.calls) != 2 {
		t.Fatalf("gate reads = %d, want one before the claim and one at dispatch", len(gate.calls))
	}
	assertFires(t, repo, "ws-off", 0)
	assertArmedAfter(t, svc, routine.ID, now)
}

func TestOfficeOnAgain_NeverCatchesUpMissedSlots(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	now := time.Now().UTC()
	// The cursor is five hours stale, as after a restart while Office was off,
	// and Office was switched on again before the first tick.
	gate := &fakeOfficeGate{apps: map[string]taskmodels.OfficeApp{"ws-on": {ResumedAt: now.Add(-time.Second)}}}
	svc.SetOfficeAppGate(gate)
	routine, _ := dueRoutine(t, svc, repo, "ws-on", now.Add(-5*time.Hour))
	ctx := context.Background()

	if err := svc.TickScheduledTriggers(ctx, now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	assertFires(t, repo, "ws-on", 0)
	assertArmedAfter(t, svc, routine.ID, now)

	// The next future slot fires normally, with no gap recorded.
	if err := svc.TickScheduledTriggers(ctx, now.Add(time.Minute)); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	runs, err := repo.ListAllRuns(ctx, "ws-on", 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d (%v), want 1", len(runs), err)
	}
	if runs[0].CatchUpMissedTicks != nil && *runs[0].CatchUpMissedTicks != 0 {
		t.Fatalf("missed ticks = %d, want none", *runs[0].CatchUpMissedTicks)
	}
}

func TestOfficeOff_OtherWorkspaceKeepsFiringWithOneReadEach(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	gate := &fakeOfficeGate{apps: map[string]taskmodels.OfficeApp{"ws-off": {Off: true}}}
	svc.SetOfficeAppGate(gate)
	now := time.Now().UTC()
	due := now.Add(-time.Minute)
	dueRoutine(t, svc, repo, "ws-off", due)
	dueRoutine(t, svc, repo, "ws-off", due)
	dueRoutine(t, svc, repo, "ws-on", due)

	if err := svc.TickScheduledTriggers(context.Background(), now); err != nil {
		t.Fatalf("tick: %v", err)
	}

	assertFires(t, repo, "ws-off", 0)
	assertFires(t, repo, "ws-on", 1)
	// Two off routines share one read; the firing one is re-read at dispatch.
	if len(gate.calls) != 3 {
		t.Fatalf("gate reads = %v, want 3", gate.calls)
	}
}

func TestOfficeSwitchUnreadable_LeavesSlotDue(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	svc.SetOfficeAppGate(&fakeOfficeGate{err: errors.New("database is locked")})
	now := time.Now().UTC()
	due := now.Add(-time.Minute)
	routine, _ := dueRoutine(t, svc, repo, "ws-1", due)

	if err := svc.TickScheduledTriggers(context.Background(), now); err != nil {
		t.Fatalf("tick: %v", err)
	}

	assertFires(t, repo, "ws-1", 0)
	triggers, err := svc.ListRoutineTriggers(context.Background(), routine.ID)
	if err != nil || triggers[0].NextRunAt == nil || !triggers[0].NextRunAt.Equal(due) {
		t.Fatalf("next run = %v (%v), want the untouched due slot %v", triggers[0].NextRunAt, err, due)
	}
}

func TestOfficeOff_RefusesManualAndDirectDispatch(t *testing.T) {
	svc, repo := newGatedTestRoutineService(t)
	routine := createGatedTestRoutine(t, repo, "always_create")
	gate := &fakeOfficeGate{apps: map[string]taskmodels.OfficeApp{"ws-1": {Off: true}}}
	svc.SetOfficeAppGate(gate)
	ctx := context.Background()

	if _, err := svc.FireManual(ctx, routine.ID, nil); !errors.Is(err, shared.ErrOfficeOff) {
		t.Fatalf("manual fire err = %v, want ErrOfficeOff", err)
	}
	// The webhook route dispatches through this entry point.
	if _, err := svc.DispatchRoutineRunWithIdempotencyKey(ctx, routine, nil, "webhook", nil, "k"); !errors.Is(err, shared.ErrOfficeOff) {
		t.Fatalf("webhook fire err = %v, want ErrOfficeOff", err)
	}
	gate.err = errors.New("read failed")
	if _, err := svc.FireManual(ctx, routine.ID, nil); !errors.Is(err, shared.ErrOfficeStateUnavailable) {
		t.Fatalf("manual fire err = %v, want ErrOfficeStateUnavailable", err)
	}
	assertFires(t, repo, "ws-1", 0)
}
