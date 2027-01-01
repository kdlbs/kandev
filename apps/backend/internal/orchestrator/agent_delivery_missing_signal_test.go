package orchestrator

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	wfmodels "github.com/kandev/kandev/internal/workflow/models"
)

const (
	missingSignalStep = "signal-step"
	missingSignalNext = "signal-next"
)

type missingSignalFixture struct {
	*deliveryWorkflowOutcomeFixture
	ownerEpoch uint64
}

// newMissingSignalFixture binds a durable terminal to a closed turn on a step
// that advances only with a completion signal.
func newMissingSignalFixture(t *testing.T, suffix string) *missingSignalFixture {
	t.Helper()
	f := &missingSignalFixture{deliveryWorkflowOutcomeFixture: newDeliveryWorkflowOutcomeFixture(t, suffix, missingSignalStep)}
	policy := time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)
	f.installStep(t, &wfmodels.WorkflowStep{
		ID: missingSignalStep, WorkflowID: "wf1", Position: 0, UpdatedAt: policy,
		AutoAdvanceRequiresSignal: true,
		Events: wfmodels.StepEvents{OnTurnComplete: []wfmodels.OnTurnCompleteAction{{
			Type: wfmodels.OnTurnCompleteMoveToStep, Config: map[string]interface{}{"step_id": missingSignalNext},
		}}},
	})
	f.installStep(t, &wfmodels.WorkflowStep{ID: missingSignalNext, WorkflowID: "wf1", Position: 1, UpdatedAt: policy})
	f.service.turnService = &repoTurnService{repo: f.repo}
	f.startTurn(t, f.effect.TurnID)
	require.NoError(t, f.repo.CompleteTurn(f.ctx, f.effect.TurnID))
	return f
}

// commitOwner routes the current step entry to sessionID.
func (f *missingSignalFixture) commitOwner(t *testing.T, sessionID string) {
	t.Helper()
	f.ownerEpoch = 1
	require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, f.taskID, models.MetaKeyWorkflowSessionRoute, models.WorkflowSessionRoute{
		OperationID: "route", DestinationStepID: missingSignalStep, TargetKind: "new_session",
		DestinationID: sessionID, OwnerEpoch: f.ownerEpoch, OwnerEntryIDSet: true,
		OwnerEntryID: f.requireStep(t, missingSignalStep), Phase: workflowSessionRouteCommitted,
	}))
}

func (f *missingSignalFixture) endTurn(t *testing.T) bool {
	t.Helper()
	session, err := f.repo.GetTaskSession(f.ctx, f.session.ID)
	require.NoError(t, err)
	return f.service.processOnTurnCompleteViaEngine(withWorkflowEffect(f.ctx, f.effect), f.taskID, session)
}

// signal stores a completion signal. A step owner must name an open source turn,
// so its signal comes from a turn that starts after the settled one.
func (f *missingSignalFixture) signal(t *testing.T) {
	t.Helper()
	sourceTurnID := ""
	if f.ownerEpoch > 0 {
		sourceTurnID = "late-turn"
		f.startTurn(t, sourceTurnID)
	}
	_, claimed, err := f.repo.ClaimStepCompletionSignal(f.ctx, f.taskID, f.session.ID, models.PendingStepCompletionSignal{
		StepID: missingSignalStep, WorkflowStepTransitionID: signalEntryForSession(t, f.repo, f.session.ID),
		SourceTurnID: sourceTurnID, WorkflowSessionOwnerEpoch: f.ownerEpoch,
		Source: models.StepCompletionSourceAgent, Summary: "done", SignaledAt: time.Now().UTC(),
	})
	require.NoError(t, err)
	require.True(t, claimed)
	if sourceTurnID != "" {
		require.NoError(t, f.repo.CompleteTurn(f.ctx, sourceTurnID))
	}
}

func (f *missingSignalFixture) startTurn(t *testing.T, turnID string) {
	t.Helper()
	started := time.Now().UTC()
	stamped, err := f.repo.CreateTurnWithStepStamp(f.ctx, &models.Turn{
		ID: turnID, TaskID: f.taskID, TaskSessionID: f.session.ID,
		StartedAt: started, CreatedAt: started, UpdatedAt: started,
	})
	require.NoError(t, err)
	require.True(t, stamped)
}

func (f *missingSignalFixture) deliverSignal() {
	f.service.onStepCompletionSignaled(f.ctx, bus.NewEvent("workflow.step_completion_signaled", "test", map[string]interface{}{
		"task_id": f.taskID, "session_id": f.session.ID, "step_id": missingSignalStep,
	}))
}

func (f *missingSignalFixture) requireStep(t *testing.T, want string) int64 {
	t.Helper()
	_, step, entry, err := f.repo.GetTaskWorkflowStepEntry(f.ctx, f.taskID)
	require.NoError(t, err)
	require.Equal(t, want, step)
	return entry
}

func (f *missingSignalFixture) requireReceipt(t *testing.T, want string) {
	t.Helper()
	stored, err := f.repo.GetAgentDeliveryEffect(f.ctx, f.effect.EffectKey)
	if want == "" {
		require.ErrorIs(t, err, repoerrors.ErrAgentDeliveryEffectNotFound)
		return
	}
	require.NoError(t, err)
	require.Equal(t, want, stored.Outcome)
	require.Equal(t, f.effect.SubmissionID, stored.SubmissionID)
}

func (f *missingSignalFixture) requireSettled(t *testing.T) {
	t.Helper()
	require.NoError(t, f.service.reconcileAgentDeliverySettlements(f.ctx, f.session.ID))
	submission, err := f.repo.GetAgentDeliverySubmissionMetadata(f.ctx, f.effect.SubmissionID)
	require.NoError(t, err)
	require.NotNil(t, submission.FullySettledAt)
	pending, err := f.repo.ListPendingAgentDeliverySettlements(f.ctx, f.session.ID)
	require.NoError(t, err)
	require.Empty(t, pending)
}

func TestMissingSignalSettlesTurn(t *testing.T) {
	t.Run("unrouted step", func(t *testing.T) {
		requireMissingSignalSettles(t, newMissingSignalFixture(t, "missing"))
	})
	t.Run("step owner", func(t *testing.T) {
		f := newMissingSignalFixture(t, "missing-owner")
		f.commitOwner(t, f.session.ID)
		requireMissingSignalSettles(t, f)
	})
}

func requireMissingSignalSettles(t *testing.T, f *missingSignalFixture) {
	t.Helper()
	entry := f.requireStep(t, missingSignalStep)

	require.False(t, f.endTurn(t))
	f.requireReceipt(t, models.DeliveryWorkflowOutcomeNoAutomaticTransition)
	f.requireSettled(t)

	restarted := createEngineService(t, f.repo, f.step, &mockAgentManager{})
	restarted.turnService = f.service.turnService
	f.service = restarted
	require.False(t, f.endTurn(t))
	f.requireSettled(t)
	require.Equal(t, entry, f.requireStep(t, missingSignalStep))
	session, err := f.repo.GetTaskSession(f.ctx, f.session.ID)
	require.NoError(t, err)
	require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)
}

// signalDuringReceiptRepo stores a completion signal after the gate decision
// and before the receipt commits.
type signalDuringReceiptRepo struct {
	Repository *sqliterepo.Repository
	before     func()
}

func (r *signalDuringReceiptRepo) RecordAgentDeliveryWorkflowOutcome(ctx context.Context, taskID string, effect *models.AgentDeliveryEffect) (bool, error) {
	r.before()
	return r.Repository.RecordAgentDeliveryWorkflowOutcome(ctx, taskID, effect)
}

func TestLateSignalAdvancesOnceAfterReceipt(t *testing.T) {
	for _, tc := range []struct {
		name          string
		racing, owner bool
	}{
		{name: "after receipt"},
		{name: "before commit", racing: true},
		{name: "step owner after receipt", owner: true},
		{name: "step owner before commit", racing: true, owner: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMissingSignalFixture(t, "late")
			if tc.owner {
				f.commitOwner(t, f.session.ID)
			}
			if tc.racing {
				f.service.repo = newRepoDouble(&signalDuringReceiptRepo{Repository: f.repo, before: func() { f.signal(t) }})
			}
			require.False(t, f.endTurn(t))
			f.requireReceipt(t, models.DeliveryWorkflowOutcomeNoAutomaticTransition)
			f.requireSettled(t)
			before := f.requireStep(t, missingSignalStep)
			if !tc.racing {
				f.signal(t)
			}

			f.deliverSignal()
			after := f.requireStep(t, missingSignalNext)
			require.NotEqual(t, before, after)

			require.False(t, f.endTurn(t), "a replayed terminal must not transition")
			f.deliverSignal()
			require.Equal(t, after, f.requireStep(t, missingSignalNext))
		})
	}
}

type failingReceiptRepo struct {
	Repository *sqliterepo.Repository
}

func (r *failingReceiptRepo) RecordAgentDeliveryWorkflowOutcome(context.Context, string, *models.AgentDeliveryEffect) (bool, error) {
	return false, errors.New("receipt storage unavailable")
}

func TestMissingSignalKeepsOtherDeferrals(t *testing.T) {
	exec := func(t *testing.T, f *missingSignalFixture, query string, args ...any) {
		t.Helper()
		_, err := f.repo.DB().ExecContext(f.ctx, query, args...)
		require.NoError(t, err)
	}
	// Each case returns the action that resolves the deferral.
	cases := map[string]func(*testing.T, *missingSignalFixture) func(){
		"open turn": func(t *testing.T, f *missingSignalFixture) func() {
			exec(t, f, `UPDATE task_session_turns SET completed_at = NULL WHERE id = ?`, f.effect.TurnID)
			return func() { require.NoError(t, f.repo.CompleteTurn(f.ctx, f.effect.TurnID)) }
		},
		"changed policy": func(t *testing.T, f *missingSignalFixture) func() {
			loaded := f.step.steps[missingSignalStep].UpdatedAt
			exec(t, f, `UPDATE workflow_steps SET updated_at = ? WHERE id = ?`, loaded.Add(time.Minute), missingSignalStep)
			return func() { f.step.steps[missingSignalStep].UpdatedAt = loaded.Add(time.Minute) }
		},
		"receipt write failure": func(_ *testing.T, f *missingSignalFixture) func() {
			f.service.repo = newRepoDouble(&failingReceiptRepo{Repository: f.repo})
			return func() { f.service.repo = f.repo }
		},
		"undelivered entry prompt": func(t *testing.T, f *missingSignalFixture) func() {
			identity := f.service.workflowEntryIdentity(f.ctx, f.taskID)
			deferral := models.CeilingDeferral{Kind: models.CeilingLaunchPromptEnsure, Payload: map[string]interface{}{
				metaKeySessionID: f.session.ID, metaKeyPrompt: "entry prompt",
				models.CeilingLaunchEntryBindingKey: ceilingEntryBindingValue(models.CeilingWorkflowEntryBinding{
					WorkflowID: "wf1", DestinationStepID: missingSignalStep, EntryIdentity: identity,
					RouteOperationID:     workflowSessionRouteID(f.taskID, missingSignalStep, identity, nil, models.WorkflowProfileSessionStartPolicyReuse),
					DestinationSessionID: f.session.ID,
				}),
			}}
			require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, f.taskID, models.MetaKeyDeferredLaunch, models.CeilingRecordKeys(deferral)))
			return func() {
				require.NoError(t, f.repo.SetTaskMetadataKey(f.ctx, f.taskID, models.MetaKeyDeferredLaunch, map[string]interface{}{}))
			}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			f := newMissingSignalFixture(t, "deferred")
			resolve := prepare(t, f)
			require.False(t, f.endTurn(t))
			f.requireReceipt(t, "")
			session, err := f.repo.GetTaskSession(f.ctx, f.session.ID)
			require.NoError(t, err)
			require.Equal(t, models.TaskSessionStateWaitingForInput, session.State)

			resolve()
			f.signal(t)
			require.True(t, f.endTurn(t), "the later completion of the same turn must still advance")
			f.requireStep(t, missingSignalNext)
			f.requireReceipt(t, "applied")
		})
	}

	t.Run("clarification", func(t *testing.T) {
		for _, owner := range []bool{false, true} {
			f := newMissingSignalFixture(t, "clarification")
			if owner {
				f.commitOwner(t, f.session.ID)
			}
			seedPendingClarificationMessage(t, f.repo, f.taskID, f.session.ID)
			require.False(t, f.endTurn(t))
			f.requireReceipt(t, "")
		}
	})

	t.Run("session that does not own the step", func(t *testing.T) {
		f := newMissingSignalFixture(t, "not-owner")
		f.commitOwner(t, "another-session")
		require.False(t, f.endTurn(t))
		f.requireReceipt(t, "")
	})

	t.Run("user cancellation", func(t *testing.T) {
		f := newMissingSignalFixture(t, "cancelled")
		f.run(t, "not_required", turnCompletionCauseUserCancellation)
	})
}
