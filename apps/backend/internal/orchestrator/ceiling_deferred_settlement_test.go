package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	settingsstore "github.com/kdlbs/kandev/apps/backend/internal/agent/settings/store"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	"github.com/kdlbs/kandev/apps/backend/internal/office/repository/sqlite"
	officeservice "github.com/kdlbs/kandev/apps/backend/internal/office/service"
	"github.com/kdlbs/kandev/apps/backend/internal/orchestrator/executor"
	runsmodels "github.com/kdlbs/kandev/apps/backend/internal/runs/models"
	"github.com/kdlbs/kandev/apps/backend/internal/task/models"
	"github.com/kdlbs/kandev/apps/backend/internal/worktree"
)

type recordedCeilingReplay struct {
	taskID, causingRunID, sessionID, turnID string
}

type recordedCeilingDrop struct {
	taskID, causingRunID, sessionID, reasonCode, detail string
	claimedAt                                           time.Time
}

type recordingCeilingSettler struct {
	mu       sync.Mutex
	prepared []recordedCeilingReplay
	replayed []recordedCeilingReplay
	dropped  []recordedCeilingDrop
	events   []string
	dropErr  error
}

func (r *recordingCeilingSettler) CeilingDeferredLaunchSessionPrepared(
	_ context.Context, taskID, causingRunID, sessionID string,
) (time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.prepared = append(r.prepared, recordedCeilingReplay{taskID: taskID, causingRunID: causingRunID, sessionID: sessionID})
	r.events = append(r.events, "prepared")
	return time.Unix(1, 0).UTC(), nil
}

func (r *recordingCeilingSettler) CeilingDeferredLaunchReplayed(
	_ context.Context, taskID, causingRunID, sessionID, turnID string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.replayed = append(r.replayed, recordedCeilingReplay{taskID, causingRunID, sessionID, turnID})
	r.events = append(r.events, "replayed")
	return nil
}

func (r *recordingCeilingSettler) CeilingDeferredLaunchDropped(
	_ context.Context, taskID, causingRunID, sessionID string, claimedAt time.Time, reasonCode, detail string,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dropped = append(r.dropped, recordedCeilingDrop{taskID, causingRunID, sessionID, reasonCode, detail, claimedAt})
	return r.dropErr
}

func (r *recordingCeilingSettler) recordEvent(event string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func TestSeam1StartPayloadCarriesCausingRunID(t *testing.T) {
	payload := seam1StartPayload(
		"profile-1", "exec-1", "exec-profile-1", "high", "prompt", "step-1",
		false, false, nil, startTaskOptions{CausingRunID: "office-run-1"},
	)
	require.Equal(t, "office-run-1", payload[ceilingPayloadCausingRunIDKey])

	empty := seam1StartPayload(
		"profile-1", "exec-1", "exec-profile-1", "high", "prompt", "step-1",
		false, false, nil, startTaskOptions{},
	)
	require.NotContains(t, empty, ceilingPayloadCausingRunIDKey)
}

func TestCeilingReplayRestoresCausingRunIDAndSettlesIt(t *testing.T) {
	ctx := context.Background()
	f := newLaunchFailureReplayFixture(t, "replay-causing-run", errors.New("unused"))
	f.svc.SetTurnService(&repoBackedTurnService{repo: f.repo})

	// The fixture's stored deferral predates causing-run persistence; add the
	// identity a real Office start would have recorded.
	stored, err := models.ReadCeilingDeferral(deferredLaunchOf(t, f.svc, f.taskID))
	require.NoError(t, err)
	stored.Payload[ceilingPayloadCausingRunIDKey] = "office-run-1"
	_, prior, err := f.repo.GetTaskDeferredLaunch(ctx, f.taskID)
	require.NoError(t, err)
	wrote, lostCompare, err := f.repo.SetTaskDeferredLaunchIfUnchanged(
		ctx, f.taskID, prior, models.CeilingRecordKeys(stored),
	)
	require.NoError(t, err)
	require.True(t, wrote)
	require.False(t, lostCompare)

	settler := &recordingCeilingSettler{}
	f.svc.SetCeilingDeferredLaunchSettler(settler)

	var captured string
	manager := f.svc.agentManager.(*mockAgentManager)
	manager.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		settler.recordEvent("launch")
		captured = req.CausingRunID
		return &executor.LaunchAgentResponse{AgentExecutionID: "exec-" + req.SessionID}, nil
	}

	f.svc.drainDeferredCeilingLaunches(ctx)

	require.Equal(t, "office-run-1", captured)
	require.False(t, f.ceilingDeferred(t))
	require.Len(t, settler.prepared, 1)
	require.Equal(t, "office-run-1", settler.prepared[0].causingRunID)
	require.NotEmpty(t, settler.prepared[0].sessionID)
	require.Equal(t, []string{"prepared", "launch", "replayed"}, settler.events)
	require.Len(t, settler.replayed, 1)
	require.Equal(t, "office-run-1", settler.replayed[0].causingRunID)
	require.NotEmpty(t, settler.replayed[0].sessionID)
	require.Empty(t, settler.dropped)
}

func TestCeilingDeferredNotificationsRequireCausingRunID(t *testing.T) {
	settler := &recordingCeilingSettler{}
	svc := &Service{ceilingDeferredLaunchSettler: settler}
	deferral := models.CeilingDeferral{Payload: map[string]interface{}{}}

	svc.notifyCeilingDeferredLaunchReplayed(context.Background(), "task", deferral, ceilingReplayResult{})
	require.NoError(t, svc.notifyCeilingDeferredLaunchDropped(context.Background(), "task", deferral, "superseded", "detail"))
	require.Empty(t, settler.replayed)
	require.Empty(t, settler.dropped)

	deferral.Payload[ceilingPayloadCausingRunIDKey] = "office-run-1"
	svc.notifyCeilingDeferredLaunchReplayed(context.Background(), "task", deferral,
		ceilingReplayResult{sessionID: "session-1", turnID: "turn-1"})
	require.NoError(t, svc.notifyCeilingDeferredLaunchDropped(context.Background(), "task", deferral, "superseded", "detail"))

	require.Len(t, settler.replayed, 1)
	require.Equal(t, "office-run-1", settler.replayed[0].causingRunID)
	require.Equal(t, "session-1", settler.replayed[0].sessionID)
	require.Equal(t, "turn-1", settler.replayed[0].turnID)
	require.Len(t, settler.dropped, 1)
	require.Equal(t, "office-run-1", settler.dropped[0].causingRunID)
	require.Equal(t, "superseded", settler.dropped[0].reasonCode)
}

func TestCeilingDropPassesExactBoundOfficeClaim(t *testing.T) {
	settler := &recordingCeilingSettler{}
	svc := &Service{ceilingDeferredLaunchSettler: settler}
	deferral := models.CeilingDeferral{Payload: map[string]interface{}{ceilingPayloadCausingRunIDKey: "office-run-1"}}
	claim := &ceilingDeferredLaunchClaim{svc: svc, taskID: "task", deferral: deferral, held: true}
	ctx := withCeilingDispatchClaim(context.Background(), claim)

	require.NoError(t, svc.bindCeilingDeferredLaunchSession(ctx, "task", "office-run-1", "session-bound"))
	require.NoError(t, svc.notifyCeilingDeferredLaunchDropped(ctx, "task", deferral, "workspace_refused", "workspace is unavailable"))

	require.Len(t, settler.dropped, 1)
	require.Equal(t, "session-bound", settler.dropped[0].sessionID)
	require.Equal(t, time.Unix(1, 0).UTC(), settler.dropped[0].claimedAt)
}

func TestCeilingReplayWorkspaceFailureFailsBoundOfficeRunAndClearsDeferral(t *testing.T) {
	ctx := context.Background()
	launchErr := fmt.Errorf("synchronous workspace preparation failed: %w", errors.Join(
		worktree.ErrReuseWorktreeUnavailable,
		models.PermanentWorkspaceReuseError("the required worktree cannot be reused"),
	))
	f := newLaunchFailureReplayFixture(t, "office-workspace-failure", launchErr)

	officeDB, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	officeDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = officeDB.Close() })
	_, _, err = settingsstore.Provide(officeDB, officeDB, nil)
	require.NoError(t, err)
	officeRepo, err := sqlite.NewWithDB(officeDB, officeDB, nil)
	require.NoError(t, err)
	office := officeservice.NewService(officeservice.ServiceOptions{Repo: officeRepo, Logger: logger.Default()})
	run := &runsmodels.Run{
		AgentProfileID: "office-agent",
		Reason:         "task_assigned",
		Payload:        `{"task_id":"office-workspace-failure"}`,
		Status:         "queued",
		CoalescedCount: 1,
	}
	require.NoError(t, officeRepo.CreateRun(ctx, run))
	require.NoError(t, officeRepo.ParkRunForProviderCapacity(
		ctx, run.ID, string(runsmodels.RoutingBlockedActionRequired), time.Time{},
	))
	office.AppendRunEvent(ctx, run.ID, "adapter.invoke", "info", map[string]interface{}{
		"phase":  "deferred",
		"reason": "session_ceiling",
	})

	deferral, err := models.ReadCeilingDeferral(deferredLaunchOf(t, f.svc, f.taskID))
	require.NoError(t, err)
	deferral.Payload[ceilingPayloadCausingRunIDKey] = run.ID
	_, prior, err := f.repo.GetTaskDeferredLaunch(ctx, f.taskID)
	require.NoError(t, err)
	wrote, lostCompare, err := f.repo.SetTaskDeferredLaunchIfUnchanged(
		ctx, f.taskID, prior, models.CeilingRecordKeys(deferral),
	)
	require.NoError(t, err)
	require.True(t, wrote)
	require.False(t, lostCompare)
	f.svc.SetCeilingDeferredLaunchSettler(office)

	f.svc.drainDeferredCeilingLaunches(ctx)

	failed, err := officeRepo.GetRunByID(ctx, run.ID)
	require.NoError(t, err)
	require.Equal(t, officeservice.RunStatusFailed, string(failed.Status))
	require.NotEmpty(t, failed.SessionID, "the failure must settle the exact session that the replay bound")
	require.NotNil(t, failed.ClaimedAt)
	require.Contains(t, failed.ErrorMessage, "synchronous workspace preparation failed")
	require.False(t, f.ceilingDeferred(t), "the matching deferral is cleared after the Office run fails")
}

func TestCeilingDropRetainsRecordWhenCallerSettlementFails(t *testing.T) {
	f := newLaunchFailureReplayFixture(t, "drop-settlement-task", errors.New("unused"))
	ctx := context.Background()
	deferral, err := models.ReadCeilingDeferral(deferredLaunchOf(t, f.svc, f.taskID))
	require.NoError(t, err)
	deferral.Payload[ceilingPayloadCausingRunIDKey] = "office-run-1"
	_, prior, err := f.repo.GetTaskDeferredLaunch(ctx, f.taskID)
	require.NoError(t, err)
	_, _, err = f.repo.SetTaskDeferredLaunchIfUnchanged(ctx, f.taskID, prior, models.CeilingRecordKeys(deferral))
	require.NoError(t, err)

	settler := &recordingCeilingSettler{dropErr: errors.New("settlement write failed")}
	f.svc.SetCeilingDeferredLaunchSettler(settler)
	task, err := f.repo.GetTask(ctx, f.taskID)
	require.NoError(t, err)
	f.svc.dropCeilingDeferral(ctx, task, "", deferral, "superseded", "destination changed")

	require.True(t, f.ceilingDeferred(t), "a failed settlement must leave the deferral available for retry")
	require.Len(t, settler.dropped, 1)
}
