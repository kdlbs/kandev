package orchestrator

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/orchestrator/executor"
	"github.com/kandev/kandev/internal/task/models"
)

func TestParkedEvidenceSurvivesForegroundChunk(t *testing.T) {
	session := &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateRunning}
	repo := newParkedTestRepo(session)
	svc, _, probe := newParkedTestService(t, repo)

	svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
		TaskID: session.TaskID, SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated,
			Data: map[string]any{streams.BackgroundActivityMetadata: streams.BackgroundActivityActive},
			BackgroundWork: &streams.WorkloadRunObservation{
				WorkID: "job", State: streams.RunStateRunning, OriginTurnID: "turn",
			},
		},
	})
	svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
		TaskID: session.TaskID, SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{Type: streams.EventTypeMessageChunk, Text: "Finishing the turn"},
	})

	require.NoError(t, repo.UpdateTaskSessionState(t.Context(), session.ID, models.TaskSessionStateWaitingForInput, ""))
	svc.settleParkedProjectionSync(t.Context(), session.TaskID, session.ID)

	parked, _, process := svc.ParkedActivitySnapshot(session.ID)
	require.True(t, parked)
	require.False(t, process)
	require.Zero(t, probe.callCount())
}

func TestParkedEvidencePublishesSourceChangeAtNewRevision(t *testing.T) {
	session := &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	svc, bus, probe := newParkedTestService(t, newParkedTestRepo(session))
	probe.results = []executor.ProbeResult{executor.ProbeResultLive}
	svc.setObservedDetachedLaunch(session.ID)

	svc.settleParkedProjectionSync(t.Context(), session.TaskID, session.ID)
	svc.observeBackgroundActivity(t.Context(), session.TaskID, session.ID, "stream", 1, streams.BackgroundActivityActive, session.State)

	require.Len(t, bus.events, 2)
	first := bus.events[0].event.Data.(map[string]any)
	second := bus.events[1].event.Data.(map[string]any)
	require.Equal(t, true, first["parked_on_background_work"])
	require.Equal(t, true, first["parked_on_process"])
	require.Equal(t, uint64(1), first["revision"])
	require.Equal(t, true, second["parked_on_background_work"])
	require.Equal(t, false, second["parked_on_process"])
	require.Equal(t, uint64(2), second["revision"])
	_, taskRevision := svc.TaskParkedSnapshot(session.TaskID)
	require.Equal(t, uint64(1), taskRevision)
}

func TestParkedEvidenceIdleSnapshotClearsLiveProcessWithoutWorkloadDelta(t *testing.T) {
	session := &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	svc, bus, probe := newParkedTestService(t, newParkedTestRepo(session))
	probe.results = []executor.ProbeResult{executor.ProbeResultLive}
	svc.setObservedDetachedLaunch(session.ID)
	svc.settleParkedProjectionSync(t.Context(), session.TaskID, session.ID)

	svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
		TaskID: session.TaskID, SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated,
			Data: map[string]any{streams.BackgroundActivityMetadata: streams.BackgroundActivityEmpty},
		},
	})

	parked, revision, process := svc.ParkedActivitySnapshot(session.ID)
	require.False(t, parked)
	require.False(t, process)
	require.Equal(t, uint64(2), revision)
	require.Equal(t, 1, probe.callCount())
	require.Len(t, bus.events, 2)

	svc.handleAgentStreamEvent(t.Context(), &lifecycle.AgentStreamEventPayload{
		TaskID: session.TaskID, SessionID: session.ID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated,
			Data: map[string]any{streams.BackgroundActivityMetadata: streams.BackgroundActivityUnknown},
		},
	})
	parked, revision, process = svc.ParkedActivitySnapshot(session.ID)
	require.True(t, parked)
	require.True(t, process)
	require.Equal(t, uint64(3), revision)
	require.Equal(t, 2, probe.callCount())
}

func TestParkedEvidenceStaleLookupFailurePreservesNewerReport(t *testing.T) {
	session := &models.TaskSession{ID: "session", TaskID: "task", State: models.TaskSessionStateWaitingForInput}
	repo := newParkedTestRepo(session)
	svc, _, probe := newParkedTestService(t, repo)
	probe.results = []executor.ProbeResult{executor.ProbeResultLive}
	svc.setObservedDetachedLaunch(session.ID)
	svc.settleParkedProjectionSync(t.Context(), session.TaskID, session.ID)

	probe.onProbe = func() {
		svc.observeBackgroundActivity(t.Context(), session.TaskID, session.ID, "stream", 1, streams.BackgroundActivityActive, session.State)
		repo.deleteSession(session.ID)
	}
	require.False(t, svc.sampleParkedSessionTick(t.Context(), session.TaskID, session.ID))
	parked, revision, process := svc.ParkedActivitySnapshot(session.ID)
	require.True(t, parked)
	require.False(t, process)
	require.Equal(t, uint64(2), revision)
}

func TestParkedEvidence(t *testing.T) {
	const id = "session"
	const task = "task"
	state := models.TaskSessionStateWaitingForInput
	svc, _, probe := newParkedTestService(t, newParkedTestRepo(&models.TaskSession{ID: id, TaskID: task, State: state}))
	svc.setObservedDetachedLaunch(id)
	probe.results = []executor.ProbeResult{executor.ProbeResultLive}
	apply := func(seq uint64, value string) {
		svc.observeBackgroundActivity(t.Context(), task, id, "stream", seq, value, state)
	}
	probe.onProbe = func() { apply(2, "empty") }
	svc.settleParkedProjectionSync(t.Context(), task, id)
	apply(1, "active")
	if parked, _ := svc.ParkedSnapshot(id); parked {
		t.Fatal("late process or stale snapshot resurrected ended job")
	}
	apply(3, "active")
	if parked, _, process := svc.ParkedActivitySnapshot(id); !parked || process {
		t.Fatal("provider activity should not require process evidence")
	}
	apply(4, "empty")
	svc.settleParkedProjectionSync(t.Context(), task, id)
	if parked, _ := svc.TaskParkedSnapshot(task); parked || probe.calls != 1 {
		t.Fatal("empty snapshot must bypass probe and clear task")
	}
}
