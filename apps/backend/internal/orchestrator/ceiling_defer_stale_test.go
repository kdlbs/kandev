package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

const (
	staleDeferTask       = "stale-defer-task"
	staleDeferGateSess   = "gate-session"
	staleDeferImplSess   = "impl-session"
	staleDeferGateStep   = "gate-step"
	staleDeferImplStep   = "impl-step"
	staleDeferBlocker    = "capacity-owner"
	staleDeferImplPrompt = "Implement the approved plan."
	staleDeferRunID      = "office-run-1"
)

// staleDeferFixture holds a task whose gate session has a deferred resume while
// another task owns the only capacity slot.
type staleDeferFixture struct {
	svc      *Service
	repo     *sqliterepo.Repository
	steps    *mockStepGetter
	launches int
	prompts  []string
}

func newStaleDeferFixture(t *testing.T) *staleDeferFixture {
	t.Helper()
	ctx := context.Background()
	f := &staleDeferFixture{repo: setupTestRepo(t), steps: newQueueTestStepGetter(staleDeferGateStep, staleDeferImplStep)}
	seedTaskAndSessionWithStep(t, f.repo, staleDeferTask, staleDeferGateSess, staleDeferGateStep)
	gate, err := f.repo.GetTaskSession(ctx, staleDeferGateSess)
	require.NoError(t, err)
	gate.AgentProfileID = "profile-a"
	gate.State = models.TaskSessionStateCancelled
	require.NoError(t, f.repo.UpdateTaskSession(ctx, gate))

	tasks := newMockTaskRepo()
	seedMockTaskState(tasks, staleDeferTask, v1.TaskStateReview)
	agentMgr := &mockAgentManager{repoForExecutionLookup: f.repo}
	agentMgr.launchAgentFunc = func(_ context.Context, req *executor.LaunchAgentRequest) (*executor.LaunchAgentResponse, error) {
		f.launches++
		f.prompts = append(f.prompts, req.TaskDescription)
		return &executor.LaunchAgentResponse{AgentExecutionID: "agent"}, nil
	}
	f.svc = createTestServiceWithScheduler(f.repo, f.steps, tasks, agentMgr)
	f.svc.sessionCeiling = newSessionCeilingController(1, nil, nil)
	f.commitRoute(t, "gate-route", staleDeferGateStep, staleDeferGateSess)
	require.True(t, f.svc.sessionCeiling.admit(ctx, admissionRequest{
		taskID: "other-task", sessionID: staleDeferBlocker, origin: launchOriginAutomatic, seam: "test-setup",
	}).admitted)

	execution, err := f.svc.ResumeTaskSessionWithOptions(
		withSessionOpenRecoveryContext(ctx), staleDeferTask, staleDeferGateSess, executor.ResumeOptions{Origin: "automatic"})
	require.NoError(t, err)
	require.Nil(t, execution)
	require.Equal(t, models.CeilingLaunchResume, f.stored(t).Kind)
	// The cancelled state only makes the session resumable without an executor
	// record. A live session keeps the deferral valid until the route moves on.
	gate.State = models.TaskSessionStateWaitingForInput
	require.NoError(t, f.repo.UpdateTaskSession(ctx, gate))

	now := time.Now().UTC()
	require.NoError(t, f.repo.CreateTaskSession(ctx, &models.TaskSession{
		ID: staleDeferImplSess, TaskID: staleDeferTask, AgentProfileID: "profile-b",
		State: models.TaskSessionStateCreated, StartedAt: now, UpdatedAt: now,
	}))
	return f
}

func (f *staleDeferFixture) commitRoute(t *testing.T, operationID, stepID, sessionID string) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, f.repo.SetTaskMetadataKey(ctx, staleDeferTask, models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID: operationID, DestinationStepID: stepID,
		EntryIdentity: f.svc.workflowEntryIdentity(ctx, staleDeferTask),
		DestinationID: sessionID, TargetKind: "new_session", Phase: "committed",
	}))
}

// moveToImplStep makes the deferred resume of the gate session stale.
func (f *staleDeferFixture) moveToImplStep(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	task, err := f.repo.GetTask(ctx, staleDeferTask)
	require.NoError(t, err)
	task.WorkflowStepID = staleDeferImplStep
	require.NoError(t, f.repo.UpdateTask(ctx, task))
	f.commitRoute(t, "impl-route", staleDeferImplStep, staleDeferImplSess)
}

func (f *staleDeferFixture) stored(t *testing.T) models.CeilingDeferral {
	t.Helper()
	stored, err := models.ReadCeilingDeferral(deferredLaunchOf(t, f.svc, staleDeferTask))
	require.NoError(t, err)
	return stored
}

// serveOfficeRun makes the stored resume settle through an Office run.
func (f *staleDeferFixture) serveOfficeRun(t *testing.T, settler *recordingCeilingSettler) {
	t.Helper()
	stored := f.stored(t)
	stored.Payload[ceilingPayloadCausingRunIDKey] = staleDeferRunID
	f.store(t, stored)
	f.svc.SetCeilingDeferredLaunchSettler(settler)
}

func (f *staleDeferFixture) store(t *testing.T, stored models.CeilingDeferral) {
	t.Helper()
	ctx := context.Background()
	_, prior, err := f.repo.GetTaskDeferredLaunch(ctx, staleDeferTask)
	require.NoError(t, err)
	wrote, _, err := f.repo.SetTaskDeferredLaunchIfUnchanged(ctx, staleDeferTask, prior, models.CeilingRecordKeys(stored))
	require.NoError(t, err)
	require.True(t, wrote)
}

func (f *staleDeferFixture) startImpl(ctx context.Context) error {
	_, err := f.svc.StartCreatedSession(
		withWorkflowRequiredSessionState(ctx, models.TaskSessionStateCreated),
		staleDeferTask, staleDeferImplSess, "profile-b", staleDeferImplPrompt, false, false, true, nil, nil)
	return err
}

// @covers AC-AGENTS-SESSION-CEILING-001.16
func TestCeilingRefusalReplacesStaleDeferralAndLaunchesOnce(t *testing.T) {
	ctx := context.Background()
	f := newStaleDeferFixture(t)
	settler := &recordingCeilingSettler{}
	f.serveOfficeRun(t, settler)
	f.moveToImplStep(t)

	require.NoError(t, f.startImpl(ctx))

	stored := f.stored(t)
	require.Equal(t, models.CeilingLaunchStartCreated, stored.Kind)
	require.Equal(t, staleDeferImplSess, sessionIDFromCeilingPayload(stored))
	require.Equal(t, staleDeferImplPrompt, stored.Payload["prompt"])
	require.Len(t, settler.dropped, 1, "the replaced launch must settle its caller once")
	require.Equal(t, staleDeferRunID, settler.dropped[0].causingRunID)

	f.svc.drainDeferredCeilingLaunches(ctx)
	require.Zero(t, f.launches)
	require.Equal(t, models.CeilingLaunchStartCreated, f.stored(t).Kind)

	f.svc.sessionCeiling.release(staleDeferBlocker)
	f.svc.drainDeferredCeilingLaunches(ctx)
	f.svc.drainDeferredCeilingLaunches(ctx)
	require.Equal(t, 1, f.launches)
	require.Contains(t, f.prompts[0], staleDeferImplPrompt)
	require.Empty(t, deferredLaunchOf(t, f.svc, staleDeferTask))
}

// @covers AC-AGENTS-SESSION-CEILING-001.4
// @covers AC-AGENTS-SESSION-CEILING-001.16
func TestCeilingRefusalKeepsStoredDeferral(t *testing.T) {
	for name, arrange := range map[string]func(*testing.T, *staleDeferFixture) context.Context{
		"entry is still valid": func(*testing.T, *staleDeferFixture) context.Context {
			return context.Background()
		},
		"unknown origin on a superseded resume": func(t *testing.T, f *staleDeferFixture) context.Context {
			stored := f.stored(t)
			stored.Origin = "unknown"
			f.store(t, stored)
			f.moveToImplStep(t)
			return context.Background()
		},
		"validation cannot read the step": func(_ *testing.T, f *staleDeferFixture) context.Context {
			f.steps.getStepFunc = func(context.Context, string) (*wfmodels.WorkflowStep, error) {
				return nil, errors.New("step store unavailable")
			}
			return context.Background()
		},
		"stale record is claimed by another dispatcher": func(t *testing.T, f *staleDeferFixture) context.Context {
			f.moveToImplStep(t)
			claim, _, err := f.svc.claimCeilingDeferredLaunch(
				context.Background(), staleDeferTask, staleDeferGateSess, ceilingClaimOwnerReplay)
			require.NoError(t, err)
			require.NotNil(t, claim)
			return context.Background()
		},
		"stale record cannot be settled": func(t *testing.T, f *staleDeferFixture) context.Context {
			f.serveOfficeRun(t, &recordingCeilingSettler{dropErr: errors.New("run store unavailable")})
			f.moveToImplStep(t)
			return context.Background()
		},
		"caller holds the admission lock": func(t *testing.T, f *staleDeferFixture) context.Context {
			f.moveToImplStep(t)
			ctx, release := f.svc.lockCeilingEntryAdmission(context.Background(), staleDeferTask)
			t.Cleanup(release)
			return ctx
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newStaleDeferFixture(t)
			ctx := arrange(t, f)
			before := f.stored(t)

			err := f.svc.deferCeilingRefusal(ctx, staleDeferTask, staleDeferImplSess, models.CeilingLaunchStartCreated,
				map[string]interface{}{metaKeySessionID: staleDeferImplSess, "prompt": staleDeferImplPrompt},
				ceilingReasonRefused, 1, true, 1)

			require.ErrorIs(t, err, ErrCeilingLaunchConflict)
			require.Equal(t, before, f.stored(t))
			require.Zero(t, f.launches)
		})
	}
}

func TestCeilingRefusalKeepsUnboundStart(t *testing.T) {
	ctx := context.Background()
	f := newStaleDeferFixture(t)
	start := f.stored(t)
	start.Kind = models.CeilingLaunchStart
	start.Payload = seam1StartPayload("profile-a", "", "", "", "Plan", staleDeferGateStep,
		false, true, nil, startTaskOptions{AgentRequested: true})
	f.store(t, start)

	// The sweep binds this legacy start to the committed gate route.
	f.svc.drainDeferredCeilingLaunches(ctx)
	bound := f.stored(t)
	require.Equal(t, staleDeferGateSess, sessionIDFromCeilingPayload(bound))

	f.store(t, start)
	require.ErrorIs(t, f.startImpl(ctx), ErrCeilingLaunchConflict)
	require.Equal(t, bound, f.stored(t))
}

type churningCeilingRepo struct {
	sessionExecutorStore
	reads int
}

func (r *churningCeilingRepo) GetTaskDeferredLaunch(
	ctx context.Context, taskID string,
) (map[string]interface{}, interface{}, error) {
	r.reads++
	// Each claim sees a successor. Stop even if the caller retries forever.
	if r.reads > 2*deferredLaunchCASRetryBudget {
		return nil, nil, errors.New("exceeded one read and one claim per attempt")
	}
	record, prior, err := r.sessionExecutorStore.GetTaskDeferredLaunch(ctx, taskID)
	if err == nil {
		record[models.CeilingQueuedAtKey] = time.Unix(int64(r.reads), 0).UTC().Format(time.RFC3339Nano)
	}
	return record, prior, err
}

func TestCeilingRefusalBoundsQueueChurn(t *testing.T) {
	f := newStaleDeferFixture(t)
	f.moveToImplStep(t)
	repo := &churningCeilingRepo{sessionExecutorStore: f.repo}
	f.svc.repo = repo

	err := f.startImpl(context.Background())
	require.Greater(t, repo.reads, 1)
	require.LessOrEqual(t, repo.reads, 2*deferredLaunchCASRetryBudget)
	require.ErrorIs(t, err, ErrCeilingLaunchConflict)
	require.Equal(t, models.CeilingLaunchResume, f.stored(t).Kind)
}

// The sweep drops this record although its route is unchanged, so a refused
// launch must be able to take the slot too.
// @covers AC-AGENTS-SESSION-CEILING-001.16
func TestCeilingRefusalReplacesDeferralTheSweepWouldDrop(t *testing.T) {
	ctx := context.Background()
	f := newStaleDeferFixture(t)
	gate, err := f.repo.GetTaskSession(ctx, staleDeferGateSess)
	require.NoError(t, err)
	require.NoError(t, f.repo.DeleteTaskSession(ctx, gate))

	require.NoError(t, f.svc.deferCeilingRefusal(ctx, staleDeferTask, staleDeferImplSess, models.CeilingLaunchStartCreated,
		map[string]interface{}{metaKeySessionID: staleDeferImplSess, "prompt": staleDeferImplPrompt},
		ceilingReasonRefused, 1, true, 1))

	require.Equal(t, models.CeilingLaunchStartCreated, f.stored(t).Kind)
}

type losingCeilingRepo struct{ sessionExecutorStore }

func (losingCeilingRepo) SetTaskDeferredLaunchIfUnchanged(
	context.Context, string, interface{}, map[string]interface{},
) (bool, bool, error) {
	return false, true, nil
}

// A conflict tells the caller that another launch is queued. Lost writes on an
// empty slot queue nothing.
func TestCeilingRefusalLostWritesAreNotAConflict(t *testing.T) {
	ctx := context.Background()
	f := newStaleDeferFixture(t)
	require.True(t, f.svc.clearCeilingDeferredRecord(ctx, staleDeferTask))
	f.svc.repo = losingCeilingRepo{sessionExecutorStore: f.repo}

	err := f.svc.deferCeilingRefusal(ctx, staleDeferTask, staleDeferImplSess, models.CeilingLaunchStartCreated,
		map[string]interface{}{metaKeySessionID: staleDeferImplSess}, ceilingReasonRefused, 1, true, 1)

	require.ErrorContains(t, err, ceilingReasonDeferWriteFailed)
	require.NotErrorIs(t, err, ErrCeilingLaunchConflict)
}

// A dispatcher settles by the exact record it claimed, so only that claim owner
// may add the workflow binding.
func TestCeilingBindingLeavesAnotherDispatchersClaimIntact(t *testing.T) {
	ctx := context.Background()
	f := newStaleDeferFixture(t)
	legacy := f.stored(t)
	delete(legacy.Payload, models.CeilingLaunchEntryBindingKey)
	legacy.Payload[metaKeyWorkflowStepID] = staleDeferGateStep
	f.store(t, legacy)
	task, err := f.repo.GetTask(ctx, staleDeferTask)
	require.NoError(t, err)
	claim, _, err := f.svc.claimCeilingDeferredLaunch(ctx, staleDeferTask, staleDeferGateSess, ceilingClaimOwnerReplay)
	require.NoError(t, err)
	require.NotNil(t, claim)
	before := f.stored(t)

	_, err = f.svc.enrichCeilingDeferralBinding(ctx, task, before)
	require.ErrorIs(t, err, ErrCeilingLaunchClaimed)
	require.Equal(t, before, f.stored(t))

	bound, err := f.svc.enrichCeilingDeferralBinding(withCeilingDispatchClaim(ctx, claim), task, before)
	require.NoError(t, err)
	require.Contains(t, bound.Payload, models.CeilingLaunchEntryBindingKey)
	require.Equal(t, bound, f.stored(t))
}
