package orchestrator

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

func feedBackgroundWorkObservation(
	svc *Service,
	taskID, sessionID string,
	observation *streams.WorkloadRunObservation,
) {
	svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID:    taskID,
		SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			Type:           streams.EventTypeBackgroundWorkUpdated,
			BackgroundWork: observation,
		},
	})
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeBackgroundTerminalProjection(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-claude-terminal", "session-claude-terminal"
	seedSession(t, repo, taskID, sessionID, "step1")

	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo},
		nil,
		testLogger(),
		taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService
	recorded := &recordingEventBus{}
	svc.eventBus = recorded

	startedAt := time.Now().UTC().Add(-time.Minute)
	firstLaunch := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "toolu_first",
		Kind:         streams.WorkloadKindShell,
		Title:        "Run the test suite",
		State:        streams.RunStateRunning,
		OriginTurnID: "turn-1",
		SourceCallID: "toolu_first",
		StartedAt:    &startedAt,
		Revision:     1,
	}
	siblingLaunch := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "toolu_second",
		Kind:         streams.WorkloadKindShell,
		Title:        "Watch checks",
		State:        streams.RunStateRunning,
		OriginTurnID: "turn-1",
		SourceCallID: "toolu_second",
		StartedAt:    &startedAt,
		Revision:     1,
	}
	feedBackgroundWorkObservation(svc, taskID, sessionID, &firstLaunch)
	feedBackgroundWorkObservation(svc, taskID, sessionID, &siblingLaunch)

	finishedAt := time.Now().UTC()
	terminal := streams.WorkloadRunObservation{
		SessionID:    sessionID,
		WorkID:       "toolu_first",
		Kind:         streams.WorkloadKindShell,
		Title:        "Run the test suite",
		State:        streams.RunStateEnded,
		OriginTurnID: "late-turn-must-not-replace-the-launch-turn",
		SourceCallID: "toolu_first",
		FinishedAt:   &finishedAt,
		Revision:     2,
	}
	feedBackgroundWorkObservation(svc, taskID, sessionID, &terminal)

	first, err := repo.GetBackgroundWorkload(ctx, sessionID, "toolu_first")
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, string(streams.RunStateEnded), first.State)
	require.Nil(t, first.ExitCode, "an unavailable outcome must stay unavailable")
	require.Equal(t, "turn-1", first.OriginTurnID, "the launch turn association is immutable")
	require.Equal(t, "toolu_first", first.SourceCallID)
	require.Equal(t, "Run the test suite", first.Title)
	require.NotNil(t, first.FinishedAt)

	sibling, err := repo.GetBackgroundWorkload(ctx, sessionID, "toolu_second")
	require.NoError(t, err)
	require.NotNil(t, sibling)
	require.Equal(t, string(streams.RunStateRunning), sibling.State,
		"one job's exit must not settle its live sibling")

	published := backgroundWorkUpdates(recorded)
	require.Len(t, published, 3)
	terminalPublication := published[2]
	require.Equal(t, "toolu_first", terminalPublication.WorkID)
	require.Equal(t, streams.RunStateEnded, terminalPublication.State)
	require.Nil(t, terminalPublication.ExitCode)
	require.Equal(t, "turn-1", terminalPublication.OriginTurnID)
	require.Equal(t, "toolu_first", terminalPublication.SourceCallID)
	require.Equal(t, int64(2), terminalPublication.Revision)

	// A delayed non-terminal observation and a duplicate terminal frame are
	// both rejected by the committed terminal state.
	replay := firstLaunch
	replay.Revision = 1
	feedBackgroundWorkObservation(svc, taskID, sessionID, &replay)
	feedBackgroundWorkObservation(svc, taskID, sessionID, &terminal)

	first, err = repo.GetBackgroundWorkload(ctx, sessionID, "toolu_first")
	require.NoError(t, err)
	require.NotNil(t, first)
	require.Equal(t, string(streams.RunStateEnded), first.State)
	require.Nil(t, first.ExitCode)
	require.Equal(t, int64(2), first.Revision)
}

// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestCancelledPendingShellProjectsEndedState(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-cancelled-shell", "session-cancelled-shell"
	seedSession(t, repo, taskID, sessionID, "step1")
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService

	startedAt := time.Now().UTC().Add(-time.Minute)
	launch := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: "toolu_pending", Kind: streams.WorkloadKindShell,
		Title: "Pending shell", State: streams.RunStateRunning, SourceCallID: "toolu_pending",
		StartedAt: &startedAt,
	}
	feedBackgroundWorkObservation(svc, taskID, sessionID, &launch)

	normalized := streams.NewShellExec("sleep 30", "", "Pending shell", 0, true)
	normalized.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "", true, true)
	finishedAt := time.Now().UTC()
	ended := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: "toolu_pending", Kind: streams.WorkloadKindShell,
		Title: "Pending shell", State: streams.RunStateEnded, SourceCallID: "toolu_pending",
		FinishedAt: &finishedAt,
	}
	svc.recordBackgroundWorkObservationFromToolPayload(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID,
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeToolUpdate, ToolCallID: "toolu_pending", ToolStatus: "cancelled",
			Normalized: normalized, BackgroundWork: &ended,
		},
	})

	projected, err := repo.GetBackgroundWorkload(ctx, sessionID, "toolu_pending")
	require.NoError(t, err)
	require.NotNil(t, projected)
	require.Equal(t, string(streams.RunStateEnded), projected.State)
	require.Nil(t, projected.ExitCode)
	require.NotNil(t, projected.FinishedAt)
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeExitBeforeLaunchCompletes(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-early-exit", "session-early-exit"
	seedSession(t, repo, taskID, sessionID, "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc.backgroundWorkObserver = taskService

	const nativeSession = "native-early-exit"
	callID := strconv.Quote(nativeSession) + ":call"
	launch := streams.NewShellExec("(make test) & echo started", "", "", 0, true)
	launch.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "", true, false)
	launch.SetBackgroundWorkCapabilities(streams.InspectionOnlyWorkloadCapabilities())
	send := func(data *lifecycle.AgentStreamEventData) {
		data.ACPSessionID = nativeSession
		svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: taskID, SessionID: sessionID, AgentType: "claude-acp", Data: data,
		})
	}
	tool := func(status string) *lifecycle.AgentStreamEventData {
		return &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeToolUpdate, ToolCallID: callID, ToolName: "Bash",
			ToolStatus: status, Normalized: launch,
		}
	}

	send(tool("in_progress"))
	running, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
	require.NoError(t, err)
	require.NotNil(t, running)
	require.Equal(t, string(streams.RunStateRunning), running.State)

	finishedAt := time.Now().UTC()
	send(&lifecycle.AgentStreamEventData{
		Type: streams.EventTypeBackgroundWorkUpdated,
		BackgroundWork: &streams.WorkloadRunObservation{
			SessionID: sessionID, WorkID: strconv.Quote(nativeSession) + ":shell:call",
			Kind: streams.WorkloadKindShell, State: streams.RunStateEnded, SourceCallID: callID,
			FinishedAt:   &finishedAt,
			Capabilities: streams.WorkloadCapabilities{Discovery: "snapshot", Output: "snapshot", Transcript: true},
		},
	})
	send(tool("completed"))

	rows, err := taskService.ListBackgroundWorkloads(ctx, sessionID)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, callID, rows[0].ID)
	require.Equal(t, string(streams.RunStateEnded), rows[0].State)
	require.Equal(t, running.OriginTurnID, rows[0].OriginTurnID)
	require.NotNil(t, rows[0].FinishedAt)
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeBackgroundTerminalProjectionACPV2Alias(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-claude-alias", "session-claude-alias"
	seedSession(t, repo, taskID, sessionID, "step1")
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService
	recorded := &recordingEventBus{}
	svc.eventBus = recorded

	const nativeSession = "native-claude-alias"
	callID := strconv.Quote(nativeSession) + ":shell-launch"
	shellID := strconv.Quote(nativeSession) + ":shell:terminal-1"
	origin := "turn-alias"
	startedAt := time.Now().UTC().Add(-time.Minute)
	launch := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: callID, Kind: streams.WorkloadKindShell,
		Title: "Run tests", State: streams.RunStateRunning, SourceCallID: callID,
		OriginTurnID: origin, Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
		StartedAt: &startedAt,
	}
	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated, ACPSessionID: nativeSession,
			BackgroundWork: &launch,
		},
	})
	finishedAt := time.Now().UTC()
	terminal := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: shellID, Kind: streams.WorkloadKindShell,
		Title: "Run tests", State: streams.RunStateEnded, SourceCallID: callID,
		OriginTurnID: origin, Output: "job output", FinishedAt: &finishedAt,
		Capabilities: streams.WorkloadCapabilities{
			Discovery: "snapshot", Output: "snapshot", Transcript: true,
			Actions: map[streams.WorkloadActionKind]streams.ActionCapability{
				streams.WorkloadActionStop: {Supported: true, Available: true},
			},
		},
	}
	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated, ACPSessionID: nativeSession,
			BackgroundWork: &terminal,
		},
	})

	stored, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
	require.NoError(t, err)
	require.NotNil(t, stored)
	require.Equal(t, string(streams.RunStateEnded), stored.State)
	require.Nil(t, stored.ExitCode)
	require.Equal(t, "job output", stored.Output)
	require.Equal(t, origin, stored.OriginTurnID)
	require.Equal(t, callID, stored.SourceCallID)
	provider, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
	require.NoError(t, err)
	require.Nil(t, provider, "the typed provider identity must resolve before persistence")

	published := backgroundWorkUpdates(recorded)
	require.NotEmpty(t, published)
	last := published[len(published)-1]
	require.Equal(t, callID, last.WorkID)
	require.Equal(t, streams.RunStateEnded, last.State)
	require.Nil(t, last.ExitCode)
	require.Equal(t, "snapshot", last.Capabilities.Output)
	require.True(t, last.Capabilities.Actions[streams.WorkloadActionStop].Supported)
}

// @covers AC-AGENTS-BACKGROUND-WORK-002.2
// @covers AC-AGENTS-BACKGROUND-WORK-010.6
func TestClaudeBackgroundTerminalProjectionKeepsUnverifiedIdentity(t *testing.T) {
	ctx := context.Background()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-claude-unverified", "session-claude-unverified"
	seedSession(t, repo, taskID, sessionID, "step1")
	taskService := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.backgroundWorkObserver = taskService

	const nativeSession = "native-claude-unverified"
	callID := strconv.Quote(nativeSession) + ":shell-launch"
	shellID := strconv.Quote(nativeSession) + ":shell:terminal-1"
	origin := "turn-unverified"
	launch := streams.WorkloadRunObservation{
		SessionID: sessionID, WorkID: callID, Kind: streams.WorkloadKindShell,
		Title: "Run tests", State: streams.RunStateRunning, SourceCallID: callID,
		OriginTurnID: origin, Capabilities: streams.InspectionOnlyWorkloadCapabilities(),
	}
	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated, ACPSessionID: nativeSession,
			BackgroundWork: &launch,
		},
	})
	// Omitting the declaration rejects the bridge proof; the event must retain
	// its own provider identity instead of resolving to the launch row.
	terminal := launch
	terminal.WorkID = shellID
	terminal.State = streams.RunStateEnded
	terminal.Capabilities = streams.WorkloadCapabilities{}
	finishedAt := time.Now().UTC()
	terminal.FinishedAt = &finishedAt
	svc.handleAgentStreamEvent(ctx, &lifecycle.AgentStreamEventPayload{
		TaskID: taskID, SessionID: sessionID, AgentType: "claude-acp",
		Data: &lifecycle.AgentStreamEventData{
			Type: streams.EventTypeBackgroundWorkUpdated, ACPSessionID: nativeSession,
			BackgroundWork: &terminal,
		},
	})
	launchRow, err := repo.GetBackgroundWorkload(ctx, sessionID, callID)
	require.NoError(t, err)
	require.Equal(t, string(streams.RunStateRunning), launchRow.State)
	providerRow, err := repo.GetBackgroundWorkload(ctx, sessionID, shellID)
	require.NoError(t, err)
	require.NotNil(t, providerRow)
	require.Equal(t, string(streams.RunStateEnded), providerRow.State)
}

// @covers AC-AGENTS-CLAUDE-BACKGROUND-JOBS-001.4
func TestFailedBackgroundLaunchProjection(t *testing.T) {
	ctx := t.Context()
	repo := setupTestRepo(t)
	const taskID, sessionID = "task-launch", "session-launch"
	seedSession(t, repo, taskID, sessionID, "step1")
	svc := createTestService(repo, newMockStepGetter(), newMockTaskRepo())
	svc.SetBackgroundWorkObserver(taskservice.NewService(taskservice.Repos{BackgroundWork: repo}, nil, testLogger(), taskservice.RepositoryDiscoveryConfig{}))
	recorded := &recordingEventBus{}
	svc.eventBus = recorded
	send := func(id, status string, ended bool) {
		payload := streams.NewShellExec("make test", "", "", 0, true)
		payload.SetBackgroundWorkIdentity(streams.BackgroundWorkKindShell, "", true, ended)
		svc.recordBackgroundWorkObservationFromToolPayload(ctx, &lifecycle.AgentStreamEventPayload{
			TaskID: taskID, SessionID: sessionID,
			Data: &lifecycle.AgentStreamEventData{ToolCallID: id, ToolStatus: status, Normalized: payload},
		})
	}
	send("denied", "started", false)
	send("accepted", "completed", false)
	send("denied", "error", true)
	updates := backgroundWorkUpdates(recorded)
	require.Len(t, updates, 3)
	require.Equal(t, streams.RunStateFailed, updates[2].State)
	require.Equal(t, "denied", updates[2].SourceCallID)
	send("denied", "error", true)
	send("denied", "started", false)
	failed, err := repo.GetBackgroundWorkload(ctx, sessionID, "denied")
	require.NoError(t, err)
	require.Equal(t, "failed", failed.State)
	require.NotNil(t, failed.FinishedAt)
	require.Nil(t, failed.ExitCode)
	sibling, err := repo.GetBackgroundWorkload(ctx, sessionID, "accepted")
	require.NoError(t, err)
	require.Equal(t, "running", sibling.State)
}
