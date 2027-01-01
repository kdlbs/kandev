package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/server/adapter"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/server/opencodeplugin"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/stretchr/testify/require"
)

func pluginClaim() opencodeplugin.Claim {
	return opencodeplugin.Claim{
		ShellID:          "shell-1",
		NativeSessionID:  "session",
		NativeGeneration: 1,
		WorkID:           "shell-1",
		RunID:            "shell-1",
		SourceCallID:     "call-1",
		Title:            "run tests",
		PromptGeneration: 1,
		SubmissionID:     "submission-1",
	}
}

func pluginObservation() streams.WorkloadRunObservation {
	exit := 3
	return streams.WorkloadRunObservation{
		WorkID:       "shell-1",
		RunID:        "shell-1",
		Kind:         streams.WorkloadKindShell,
		Title:        "run tests",
		State:        streams.RunStateFailed,
		SourceCallID: "call-1",
		ExitCode:     &exit,
		Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
}

func commitAdmission(t *testing.T, manager *Manager, admission opencodeplugin.Admission) error {
	t.Helper()
	publish, err := manager.CommitOpenCodePluginObservation(context.Background(), admission)
	if err == nil && publish != nil {
		publish()
	}
	return err
}

func pluginAdmission(eventID string, claim opencodeplugin.Claim, observation streams.WorkloadRunObservation) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID:          eventID,
		BehaviorID:       opencodeplugin.BehaviorShellOutcomes,
		NativeSessionID:  claim.NativeSessionID,
		NativeGeneration: claim.NativeGeneration,
		Observation:      observation,
		SubmissionID:     claim.SubmissionID,
		PromptGeneration: claim.PromptGeneration,
		ClaimKey:         claim.ShellID,
	}
}

func TestOpenCodePluginDurableAckCommitsOneJournalEvent(t *testing.T) {
	manager := newIncrementalShellManager(t)
	ctx := context.Background()
	claim := pluginClaim()
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-1", claim, pluginObservation())))
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-1", claim, pluginObservation())))
	events, _, err := manager.deliveryJournal.Replay(ctx, "stream", 0, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, streams.EventTypeBackgroundWorkUpdated, events[0].Type)
	require.Equal(t, "submission-1", events[0].SubmissionID)
	var payload adapter.AgentEvent
	require.NoError(t, json.Unmarshal(events[0].Payload, &payload))
	require.NotNil(t, payload.BackgroundWork)
	require.Equal(t, streams.RunStateFailed, payload.BackgroundWork.State)
	require.Equal(t, 3, *payload.BackgroundWork.ExitCode)
	require.Equal(t, "call-1", payload.BackgroundWork.SourceCallID)
	require.Equal(t, "run tests", payload.BackgroundWork.Title)
	require.Equal(t, "plugin:event-1", payload.DeliveryEventID)
}

func TestOpenCodePluginConflictingDuplicateFailsClosed(t *testing.T) {
	manager := newIncrementalShellManager(t)
	claim := pluginClaim()
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-1", claim, pluginObservation())))
	conflicting := pluginObservation()
	conflicting.State = streams.RunStateCompleted
	conflicting.ExitCode = nil
	err := commitAdmission(t, manager, pluginAdmission("plugin:event-1", claim, conflicting))
	require.Error(t, err)
	require.True(t, errors.Is(err, journal.ErrEventIdentityConflict), "error = %v", err)
}

func TestOpenCodePluginOutcomeKeepsOrigin(t *testing.T) {
	manager := newIncrementalShellManager(t)
	manager.TrackDeliverySubmission("submission-origin", 7)
	manager.TrackDeliverySubmission("submission-successor", 8)
	claim := pluginClaim()
	claim.PromptGeneration = 7
	claim.SubmissionID = ""
	ctx := context.Background()
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-origin", claim, pluginObservation())))
	events, _, err := manager.deliveryJournal.Replay(ctx, "stream", 0, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
	require.Equal(t, "submission-origin", events[0].SubmissionID, "a late outcome must keep the launch attribution")
}

func TestOpenCodePluginOutcomeDuringSuccessorPrompt(t *testing.T) {
	manager := newIncrementalShellManager(t)
	manager.TrackDeliverySubmission("submission-origin", 7)
	manager.TrackDeliverySubmission("submission-successor", 8)
	claim := pluginClaim()
	claim.PromptGeneration = 7
	claim.SubmissionID = "submission-origin"
	ctx := context.Background()
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-successor", claim, pluginObservation())))
	events, _, err := manager.deliveryJournal.Replay(ctx, "stream", 0, 10)
	require.NoError(t, err)
	require.Equal(t, "submission-origin", events[0].SubmissionID)
	for _, event := range events {
		require.NotEqual(t, adapter.EventTypeComplete, event.Type, "a job outcome must not complete the successor prompt")
	}
}

type blockingAdmissionValidator struct {
	mu      sync.Mutex
	valid   bool
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (v *blockingAdmissionValidator) ValidateOpenCodePluginAdmission(opencodeplugin.Admission) bool {
	v.once.Do(func() {
		if v.started != nil {
			close(v.started)
		}
	})
	if v.release != nil {
		<-v.release
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.valid
}

func (v *blockingAdmissionValidator) setValid(valid bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.valid = valid
}

func TestOpenCodePluginStaleAdmissionAfterRevocationHasNoEffects(t *testing.T) {
	manager := newIncrementalShellManager(t)
	validator := &blockingAdmissionValidator{valid: true, started: make(chan struct{}), release: make(chan struct{})}
	manager.openCodePluginValidator = validator
	claim := pluginClaim()
	admission := pluginAdmission("plugin:event-stale", claim, pluginObservation())

	done := make(chan error, 1)
	go func() {
		_, err := manager.CommitOpenCodePluginObservation(context.Background(), admission)
		done <- err
	}()
	<-validator.started
	validator.setValid(false)
	close(validator.release)
	require.ErrorIs(t, <-done, errOpenCodePluginStaleAdmission)

	events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
	if !errors.Is(err, journal.ErrStreamNotFound) {
		require.NoError(t, err)
	}
	require.Empty(t, events, "a revoked native generation must not commit")
}

func TestOpenCodePluginCommitBeforeRevocationIsAccepted(t *testing.T) {
	manager := newIncrementalShellManager(t)
	validator := &blockingAdmissionValidator{valid: true, started: make(chan struct{}), release: make(chan struct{})}
	manager.openCodePluginValidator = validator
	claim := pluginClaim()
	done := make(chan error, 1)
	go func() {
		_, err := manager.CommitOpenCodePluginObservation(context.Background(), pluginAdmission("plugin:event-valid", claim, pluginObservation()))
		done <- err
	}()
	<-validator.started
	close(validator.release)
	require.NoError(t, <-done)
	events, _, err := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
	require.NoError(t, err)
	require.Len(t, events, 1)
}

func TestOpenCodePluginCommitRespectsCancellation(t *testing.T) {
	manager := newIncrementalShellManager(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := manager.CommitOpenCodePluginObservation(ctx, pluginAdmission("plugin:event-cancelled", pluginClaim(), pluginObservation()))
	require.Error(t, err)
	events, _, replayErr := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
	if !errors.Is(replayErr, journal.ErrStreamNotFound) {
		require.NoError(t, replayErr)
	}
	require.Empty(t, events)
}

type recordingClaimRetirer struct {
	mu         sync.Mutex
	admissions []opencodeplugin.Admission
}

func (r *recordingClaimRetirer) RetireOpenCodePluginClaim(admission opencodeplugin.Admission) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.admissions = append(r.admissions, admission)
}

func TestOpenCodePluginRetiresAcceptedClaim(t *testing.T) {
	manager := newIncrementalShellManager(t)
	retirer := &recordingClaimRetirer{}
	manager.openCodePluginRetirer = retirer
	claim := pluginClaim()
	require.NoError(t, commitAdmission(t, manager, pluginAdmission("plugin:event-retire", claim, pluginObservation())))
	retirer.mu.Lock()
	defer retirer.mu.Unlock()
	require.Len(t, retirer.admissions, 1)
	require.Equal(t, "shell-1", retirer.admissions[0].ClaimKey)
}

func TestOpenCodePluginAdmissionCheckRevokesBeforeJournalWrite(t *testing.T) {
	manager := newIncrementalShellManager(t)
	admission := pluginAdmission("plugin:event-fenced", pluginClaim(), pluginObservation())
	admission.Check = func() bool { return false }
	_, err := manager.CommitOpenCodePluginObservation(context.Background(), admission)
	require.ErrorIs(t, err, opencodeplugin.ErrAdmissionRevoked)
	events, _, replayErr := manager.deliveryJournal.Replay(context.Background(), "stream", 0, 10)
	if !errors.Is(replayErr, journal.ErrStreamNotFound) {
		require.NoError(t, replayErr)
	}
	require.Empty(t, events)
}

type contextOrderingAdapter struct {
	owner *shared.ContextWindowOwnership
}

func (a *contextOrderingAdapter) OpenCodePluginContextBinding() (opencodeplugin.ContextWindowBinding, bool) {
	return a.owner.Binding()
}

func (a *contextOrderingAdapter) ValidateOpenCodePluginAdmission(admission opencodeplugin.Admission) bool {
	return a.owner.ValidateAdmission(admission)
}

func (a *contextOrderingAdapter) BeginOpenCodePluginAdmission(admission opencodeplugin.Admission) (func(), bool) {
	return a.owner.BeginAdmission(admission)
}

func contextOrderingAdmission(eventID string, turnID string, ordinal uint64, used int64) opencodeplugin.Admission {
	return opencodeplugin.Admission{
		EventID: eventID, BehaviorID: opencodeplugin.BehaviorContextWindow,
		NativeSessionID: "ses-root", NativeGeneration: 1,
		ContextWindow: &opencodeplugin.ContextWindowPayload{
			Kind: opencodeplugin.ContextWindowKind, TurnID: turnID,
			StepID: fmt.Sprintf("msg-%d", ordinal), StepOrdinal: ordinal,
			ProviderID: "openai", ModelID: "gpt", Size: 1000, Used: used,
		},
	}
}

func TestOpenCodeContextOrdering(t *testing.T) {
	for _, protocol := range []string{"acp-v1", "acp-v2"} {
		t.Run(protocol, func(t *testing.T) {
			manager := newIncrementalShellManager(t)
			owner := shared.NewContextWindowOwnership()
			owner.BindSession("ses-root")
			firstToken := owner.BeginTurn("ses-root", "7")
			contextAdapter := &contextOrderingAdapter{owner: owner}
			manager.openCodePluginValidator = contextAdapter
			manager.openCodePluginGuard = contextAdapter
			ctx := context.Background()

			require.NoError(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-2", "7", 2, 200)))
			require.NoError(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-2", "7", 2, 200)),
				"a lost-ack retry keeps one committed result")
			events, _, err := manager.deliveryJournal.Replay(ctx, "stream", 0, 20)
			require.NoError(t, err)
			require.Len(t, events, 1)
			require.Equal(t, streams.EventTypeContextWindow, events[0].Type)
			require.Equal(t, "ctx-2", events[0].Identity)
			var stored adapter.AgentEvent
			require.NoError(t, json.Unmarshal(events[0].Payload, &stored))
			require.True(t, stored.ContextWindowPlugin)
			require.Equal(t, int64(1000), stored.ContextWindowSize)
			require.Equal(t, int64(200), stored.ContextWindowUsed)
			require.Equal(t, int64(800), stored.ContextWindowRemaining)
			require.InDelta(t, 20.0, stored.ContextEfficiency, 0.001)
			require.EqualValues(t, 7, stored.PromptGeneration)

			require.ErrorIs(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-1", "7", 1, 100)),
				opencodeplugin.ErrAdmissionRevoked, "a delayed earlier step cannot publish")
			require.ErrorIs(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-2", "7", 2, 201)),
				journal.ErrEventIdentityConflict, "a conflicting duplicate identity fails closed")
			require.ErrorIs(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-old-turn", "6", 1, 100)),
				opencodeplugin.ErrAdmissionRevoked, "a delayed old turn cannot publish")

			owner.MarkNativeReading("ses-root", "7")
			_, bindingEnabled := owner.Binding()
			require.False(t, bindingEnabled, "native takeover revokes plugin sampling")
			require.ErrorIs(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-after-native", "7", 3, 300)),
				opencodeplugin.ErrAdmissionRevoked, "plugin data cannot override a native report")

			owner.EndTurn(firstToken)
			secondToken := owner.BeginTurn("ses-root", "8")
			require.NoError(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-t8", "8", 1, 300)))
			owner.EndTurnForPrompt("ses-root", "8")
			require.ErrorIs(t, commitAdmission(t, manager, contextOrderingAdmission("ctx-after-terminal", "8", 2, 350)),
				opencodeplugin.ErrAdmissionRevoked, "outstanding samples are fenced before terminal delivery")
			require.NotZero(t, secondToken)

			events, _, err = manager.deliveryJournal.Replay(ctx, "stream", 0, 20)
			require.NoError(t, err)
			require.Len(t, events, 2)
			var turnEvent adapter.AgentEvent
			require.NoError(t, json.Unmarshal(events[1].Payload, &turnEvent))
			require.EqualValues(t, 8, turnEvent.PromptGeneration)
			require.Equal(t, int64(300), turnEvent.ContextWindowUsed)
			require.True(t, turnEvent.ContextWindowPlugin)
		})
	}
}

type commandWaitClaimSource struct {
	adapter.AgentAdapter
	claims  []opencodeplugin.Claim
	retired []string
}

func (s *commandWaitClaimSource) OpenCodePluginClaims() []opencodeplugin.Claim {
	return append([]opencodeplugin.Claim(nil), s.claims...)
}
func (s *commandWaitClaimSource) RetireOpenCodePluginClaim(a opencodeplugin.Admission) {
	s.retired = append(s.retired, a.ClaimKey)
}
func TestOpenCodeCommandWaitReleasesUnsupportedCandidates(t *testing.T) {
	manager := newIncrementalShellManager(t)
	fixture := startScheduledTurnHost(t, manager)
	manager.SetOpenCodePluginHost(fixture.host)
	explicit := pluginClaim()
	candidate := explicit
	candidate.Candidate = true
	candidate.WorkID = "candidate"
	candidate.RunID = "candidate"
	candidate.ShellID = "candidate"
	source := &commandWaitClaimSource{claims: []opencodeplugin.Claim{candidate, explicit}}
	raw, _, ok := manager.composeOpenCodePluginShellConfig(source)
	require.True(t, ok)
	require.Equal(t, []string{"candidate"}, source.retired)
	require.NotContains(t, string(raw), "candidate")
	require.Contains(t, string(raw), "shell-1")
}
