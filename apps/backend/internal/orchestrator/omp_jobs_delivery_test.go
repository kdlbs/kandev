package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agent/runtime/lifecycle"
	acpadapter "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	taskservice "github.com/kandev/kandev/internal/task/service"
)

// These tests connect a scripted OMP agent to the real ACP adapter and check
// what the task store keeps. The frames are synthetic.

const (
	ompAgentType = "omp-acp"
	ompCallID    = "call-launch"
)

// ompWireAgent runs one script for each prompt.
type ompWireAgent struct {
	acp.Agent
	conn      *acp.AgentSideConnection
	scripts   chan func(send func(acp.SessionUpdate)) acp.StopReason
	cancelled chan struct{}
	cancel    sync.Once
}

// Cancel can arrive twice, because the SDK sends one of its own when the client
// gives up on a prompt.
func (a *ompWireAgent) Cancel(context.Context, acp.CancelNotification) error {
	a.cancel.Do(func() { close(a.cancelled) })
	return nil
}

func (*ompWireAgent) Initialize(context.Context, acp.InitializeRequest) (acp.InitializeResponse, error) {
	return acp.InitializeResponse{ProtocolVersion: acp.ProtocolVersionNumber}, nil
}

func (*ompWireAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: "omp-native"}, nil
}

func (a *ompWireAgent) Prompt(ctx context.Context, _ acp.PromptRequest) (acp.PromptResponse, error) {
	var sendErr error
	// A cancel ends ctx, and a script can still report after it.
	ctx = context.WithoutCancel(ctx)
	reason := (<-a.scripts)(func(update acp.SessionUpdate) {
		sendErr = errors.Join(sendErr, a.conn.SessionUpdate(ctx, acp.SessionNotification{
			SessionId: "omp-native", Update: update,
		}))
	})
	return acp.PromptResponse{StopReason: reason}, sendErr
}

// storedToolMessages keeps tool cards in the real message store.
type storedToolMessages struct {
	*mockMessageCreator
	tasks *taskservice.Service
}

func (m *storedToolMessages) CreateToolCallMessage(
	ctx context.Context, taskID, toolCallID, _, title, status, sessionID, turnID string, normalized *streams.NormalizedPayload,
) error {
	_, err := m.tasks.CreateMessage(ctx, &taskservice.CreateMessageRequest{
		TaskSessionID: sessionID, TaskID: taskID, TurnID: turnID, Content: title, AuthorType: "agent",
		Type:     normalized.Kind().ToMessageType(),
		Metadata: map[string]any{"tool_call_id": toolCallID, "title": title, "status": status, "normalized": normalized},
	})
	return err
}

func (m *storedToolMessages) UpdateToolCallMessage(
	ctx context.Context, taskID, toolCallID, parentID, status, result, sessionID, title, turnID, msgType string,
	normalized *streams.NormalizedPayload,
) error {
	return m.tasks.UpdateToolCallMessageWithCreate(
		ctx, sessionID, toolCallID, parentID, status, result, title, normalized, taskID, turnID, msgType,
	)
}

type ompWire struct {
	t       *testing.T
	svc     *Service
	repo    *sqliterepo.Repository
	manager *mockAgentManager
	adapter *acpadapter.Adapter
	agent   *ompWireAgent
	// closed lets a script wait until a cancel has closed the cards.
	closed chan struct{}
}

func newOMPWire(t *testing.T) *ompWire {
	t.Helper()
	ctx := t.Context()
	repo := setupTestRepo(t)
	seedTaskAndSession(t, repo, ompTaskID, ompSessionID, models.TaskSessionStateRunning)
	manager := &mockAgentManager{
		isAgentRunning: true, currentPromptExecutionID: ompExecutionID,
		getExecutionIDForSessionFunc: func(context.Context, string) (string, error) { return ompExecutionID, nil },
	}
	svc := newCoordinatorStopTestService(repo, newMockTaskRepo(), manager)
	svc.turnService = &repoTurnService{repo: repo}
	tasks := taskservice.NewService(
		taskservice.Repos{BackgroundWork: repo, Messages: repo, Sessions: repo, Turns: repo, Tasks: repo},
		nil, testLogger(), taskservice.RepositoryDiscoveryConfig{},
	)
	svc.SetBackgroundWorkObserver(tasks)
	svc.messageCreator = &storedToolMessages{mockMessageCreator: &mockMessageCreator{}, tasks: tasks}

	adapter := acpadapter.NewAdapter(&shared.Config{
		AgentID: ompAgentType, WorkDir: t.TempDir(), AgentBackgroundWorkEnabled: true,
	}, testLogger())
	toAgent, fromClient := io.Pipe()
	toClient, fromAgent := io.Pipe()
	t.Cleanup(func() {
		_ = adapter.Close()
		for _, pipe := range []io.Closer{toAgent, fromClient, toClient, fromAgent} {
			_ = pipe.Close()
		}
	})
	require.NoError(t, adapter.Connect(fromClient, toClient))
	agent := &ompWireAgent{
		scripts:   make(chan func(func(acp.SessionUpdate)) acp.StopReason, 1),
		cancelled: make(chan struct{}),
	}
	agent.conn = acp.NewAgentSideConnection(agent, fromAgent, toAgent)
	require.NoError(t, adapter.Initialize(ctx))
	_, err := adapter.NewSession(ctx, nil)
	require.NoError(t, err)
	return &ompWire{
		t: t, svc: svc, repo: repo, manager: manager, adapter: adapter, agent: agent, closed: make(chan struct{}),
	}
}

// prompt opens a turn and starts its script. The returned channel closes when
// the prompt has ended.
func (w *ompWire) prompt(generation uint64, script func(send func(acp.SessionUpdate)) acp.StopReason) <-chan struct{} {
	w.t.Helper()
	w.manager.currentPromptGeneration.Store(generation)
	now := time.Now().UTC()
	require.NoError(w.t, w.repo.CreateTurn(w.t.Context(), &models.Turn{
		ID: ompTurnID(generation), TaskSessionID: ompSessionID, TaskID: ompTaskID, StartedAt: now, CreatedAt: now, UpdatedAt: now,
	}))
	w.agent.scripts <- script
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = w.adapter.Prompt(context.Background(), "go", nil, generation)
	}()
	return done
}

func ompTurnID(generation uint64) string {
	return map[uint64]string{1: "turn-a", 2: "turn-b"}[generation]
}

// deliver hands tool and job events to the orchestrator until stop accepts one.
func (w *ompWire) deliver(executionID string, stop func(acpadapter.AgentEvent) bool) {
	w.t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-w.adapter.Updates():
			w.handle(executionID, event)
			if stop(event) {
				return
			}
		case <-timeout:
			w.t.Fatal("the expected OMP event did not arrive")
		}
	}
}

func (w *ompWire) handle(executionID string, event acpadapter.AgentEvent) {
	switch event.Type {
	case streams.EventTypeToolCall, streams.EventTypeToolUpdate, streams.EventTypeBackgroundWorkUpdated:
	default:
		return
	}
	data := &lifecycle.AgentStreamEventData{
		Type: event.Type, ACPSessionID: event.SessionID, PromptGeneration: event.PromptGeneration,
		ToolCallID: event.ToolCallID, ToolTitle: event.ToolTitle, ToolStatus: event.ToolStatus,
		Normalized: event.NormalizedPayload, ToolCallContents: event.ToolCallContents,
		SettledToolUpdate: event.SettledToolUpdate,
	}
	if event.BackgroundWork != nil {
		job := *event.BackgroundWork
		job.OriginTurnID = ompTurnID(event.PromptGeneration)
		data.BackgroundWork = &job
	}
	w.svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
		TaskID: ompTaskID, SessionID: ompSessionID, ExecutionID: executionID, AgentType: ompAgentType, Data: data,
	})
}

func (w *ompWire) job() *models.BackgroundWorkload {
	w.t.Helper()
	rows, err := w.repo.ListBackgroundWorkloadsBySession(context.Background(), ompSessionID)
	require.NoError(w.t, err)
	require.Len(w.t, rows, 1)
	return rows[0]
}

// card returns the stored status and normalized payload of the launch card.
func (w *ompWire) card() (string, string) {
	w.t.Helper()
	message, err := w.repo.GetMessageByToolCallID(context.Background(), ompSessionID, ompCallID)
	require.NoError(w.t, err)
	payload, err := json.Marshal(message.Metadata["normalized"])
	require.NoError(w.t, err)
	status, _ := message.Metadata["status"].(string)
	return status, string(payload)
}

func jobIs(state streams.RunState) func(acpadapter.AgentEvent) bool {
	return func(event acpadapter.AgentEvent) bool {
		return event.BackgroundWork != nil && event.BackgroundWork.State == state
	}
}

func ompWireUpdate(status acp.ToolCallStatus, text string, rawOutput map[string]any) acp.SessionUpdate {
	if rawOutput != nil {
		rawOutput["content"] = []any{map[string]any{"type": "text", "text": text}}
	}
	update := &acp.SessionToolCallUpdate{ToolCallId: ompCallID, Status: &status}
	if rawOutput != nil {
		update.RawOutput = rawOutput
	}
	return acp.SessionUpdate{ToolCallUpdate: update}
}

func ompAsync(kind, state string) map[string]any {
	return map[string]any{"details": map[string]any{
		"async":   map[string]any{"type": kind, "jobId": "job-name", "state": state},
		"results": []any{},
	}}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.4
// @covers AC-AGENTS-BACKGROUND-WORK-012.5
func TestOMPJobOutcomeIsStoredWhileALaterPromptIsCancelled(t *testing.T) {
	w := newOMPWire(t)
	first := w.prompt(1, func(send func(acp.SessionUpdate)) acp.StopReason {
		send(acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
			ToolCallId: ompCallID, Title: "make e2e", Kind: acp.ToolKindExecute,
			Status: acp.ToolCallStatusPending, RawInput: map[string]any{"command": "make e2e"},
		}})
		send(ompWireUpdate(acp.ToolCallStatusCompleted, "Backgrounded", ompAsync("bash", "running")))
		return acp.StopReasonCancelled
	})
	w.deliver(ompExecutionID, jobIs(streams.RunStateRunning))
	<-first
	require.NoError(t, w.repo.CompleteTurn(t.Context(), ompTurnID(1)))

	release := make(chan struct{})
	second := w.prompt(2, func(send func(acp.SessionUpdate)) acp.StopReason {
		send(ompWireUpdate(acp.ToolCallStatusCompleted, "e2e passed", ompAsync("bash", "completed")))
		<-release
		return acp.StopReasonCancelled
	})
	w.manager.cancelAgentFunc = func(context.Context, string) error {
		defer close(release)
		// The previous process also reports an outcome for this row.
		stale := *w.jobObservation()
		stale.State, stale.Output = streams.RunStateFailed, "from the previous process"
		w.handle("execution-previous", acpadapter.AgentEvent{
			Type: streams.EventTypeBackgroundWorkUpdated, PromptGeneration: 2, BackgroundWork: &stale,
		})
		require.Equal(t, string(streams.RunStateRunning), w.job().State)
		w.deliver(ompExecutionID, jobIs(streams.RunStateCompleted))
		return nil
	}
	require.NoError(t, w.svc.CancelAgent(t.Context(), ompSessionID))
	<-second

	row := w.job()
	require.Equal(t, string(streams.RunStateCompleted), row.State)
	require.Equal(t, "e2e passed", row.Output)
	require.Equal(t, ompTurnID(1), row.OriginTurnID)
}

func (w *ompWire) jobObservation() *streams.WorkloadRunObservation {
	row := w.job()
	return &streams.WorkloadRunObservation{
		WorkID: row.ID, RunID: row.ID, Kind: streams.WorkloadKind(row.Kind), SourceCallID: row.SourceCallID,
	}
}

// The execution alone decides whether a cancellation admits a job update, for
// every agent that reports background work.
func TestBackgroundJobUpdateDuringAnotherPromptsCancellation(t *testing.T) {
	for agent, kind := range map[string]streams.WorkloadKind{
		"claude-acp": streams.WorkloadKindMonitor, "cursor-acp": streams.WorkloadKindMonitor,
		"opencode-acp": streams.WorkloadKindSubagent, ompAgentType: streams.WorkloadKindShell,
	} {
		t.Run(agent, func(t *testing.T) {
			svc, repo := newOMPProjection(t, models.TaskSessionStateRunning, &mockAgentManager{isAgentRunning: true})
			report := func(executionID string, state streams.RunState) {
				job := ompJob(state)
				job.Kind, job.OriginTurnID = kind, "turn-a"
				svc.handleAgentStreamEvent(context.Background(), &lifecycle.AgentStreamEventPayload{
					TaskID: ompTaskID, SessionID: ompSessionID, ExecutionID: executionID, AgentType: agent,
					Data: &lifecycle.AgentStreamEventData{
						Type: streams.EventTypeBackgroundWorkUpdated, PromptGeneration: 1, BackgroundWork: &job,
					},
				})
			}
			report(ompExecutionID, streams.RunStateRunning)
			operation, owner := svc.claimCancellation(ompSessionID, cancellationKindExplicit)
			require.True(t, owner)
			svc.setCancellationIdentity(ompSessionID, operation, cancellationIdentity{
				executionID: ompExecutionID, promptGeneration: 2, turnID: "turn-b",
			})
			t.Cleanup(func() { svc.finishCancellation(ompSessionID, operation, nil) })

			report("execution-previous", streams.RunStateFailed)
			requireOMPRow(t, repo, streams.RunStateRunning)
			report(ompExecutionID, streams.RunStateCompleted)
			row := requireOMPRow(t, repo, streams.RunStateCompleted)
			require.Equal(t, "turn-a", row.OriginTurnID)
			require.Equal(t, string(kind), row.Kind)
		})
	}
}

// A failure can still be on its way when the user cancels.
//
// @covers AC-AGENTS-BACKGROUND-WORK-012.2
func TestOMPTaskFailureAfterACancelReachesTheStoredCard(t *testing.T) {
	const failure = "Task execution failed: isolation setup failed"
	for _, test := range []struct {
		title    string
		reported bool
	}{{"task", true}, {"Check the build", true}, {"task", false}, {"Check the build", false}} {
		t.Run(fmt.Sprintf("%s, job reported %t", test.title, test.reported), func(t *testing.T) {
			w := newOMPWire(t)
			tool := "task"
			done := w.prompt(1, func(send func(acp.SessionUpdate)) acp.StopReason {
				send(acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
					ToolCallId: ompCallID, Name: &tool, Title: test.title, Status: acp.ToolCallStatusPending,
					RawInput: map[string]any{"tasks": []any{
						map[string]any{"agent": "detached", "task": "a"}, map[string]any{"agent": "blocking", "task": "b"},
					}},
				}})
				returned := map[string]any{"details": map[string]any{}}
				if test.reported {
					send(ompWireUpdate(acp.ToolCallStatusInProgress, "Running inline", ompAsync("task", "running")))
					returned = ompAsync("task", "running")
				}
				<-w.agent.cancelled
				<-w.closed
				returned["isError"] = true
				send(ompWireUpdate(acp.ToolCallStatusFailed, failure, returned))
				return acp.StopReasonCancelled
			})
			toolStatus := func(status string) func(acpadapter.AgentEvent) bool {
				return func(event acpadapter.AgentEvent) bool {
					return event.ToolCallID == ompCallID && event.ToolStatus == status
				}
			}
			w.deliver(ompExecutionID, toolStatus("pending"))
			if test.reported {
				w.deliver(ompExecutionID, toolStatus("in_progress"))
			}
			go func() { _ = w.adapter.Cancel(context.Background()) }()
			w.deliver(ompExecutionID, toolStatus("cancelled"))
			close(w.closed)
			<-done
			w.deliver(ompExecutionID, toolStatus("error"))

			status, payload := w.card()
			require.Equal(t, "error", status)
			require.Contains(t, payload, failure)
		})
	}
}

// @covers AC-AGENTS-BACKGROUND-WORK-012.2
// @covers AC-AGENTS-BACKGROUND-WORK-012.3
// @covers AC-AGENTS-BACKGROUND-WORK-012.4
func TestOMPFailedTaskCallKeepsItsErrorOnTheStoredCard(t *testing.T) {
	const failure = "Task execution failed: isolation setup failed"
	withError := func(output map[string]any) map[string]any {
		output["isError"] = true
		return output
	}
	// OMP lists each inline result in the text and again in the details.
	inline := strings.Repeat("inline result ", 2500)
	withResults := ompAsync("task", "completed")
	withResults["details"].(map[string]any)["results"] = []any{map[string]any{"output": inline}}
	for name, test := range map[string]struct {
		title     string
		jobState  string
		jobStatus acp.ToolCallStatus
		returned  map[string]any
		want      streams.RunState
		text      string
	}{
		"error after long results under an intent title": {
			title: "Check the build", jobState: "completed", jobStatus: acp.ToolCallStatusCompleted,
			returned: withError(withResults), want: streams.RunStateCompleted, text: inline + failure,
		},
		"error before long results": {
			title: "task", jobState: "completed", jobStatus: acp.ToolCallStatusCompleted,
			returned: withError(ompAsync("task", "completed")), want: streams.RunStateCompleted,
			text: failure + strings.Repeat(inline, 3),
		},
		"inline child failed": {
			"task", "completed", acp.ToolCallStatusCompleted,
			withError(ompAsync("task", "completed")), streams.RunStateCompleted, failure,
		},
		"inline child failed under an intent title": {
			"Check the build", "completed", acp.ToolCallStatusCompleted,
			withError(ompAsync("task", "completed")), streams.RunStateCompleted, failure,
		},
		"both children failed": {
			"task", "failed", acp.ToolCallStatusFailed,
			withError(ompAsync("task", "failed")), streams.RunStateFailed, failure,
		},
		"the call itself threw": {
			"task", "completed", acp.ToolCallStatusCompleted,
			map[string]any{"details": map[string]any{}, "isError": true}, streams.RunStateCompleted, failure,
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newOMPWire(t)
			done := w.prompt(1, func(send func(acp.SessionUpdate)) acp.StopReason {
				send(acp.SessionUpdate{ToolCall: &acp.SessionUpdateToolCall{
					ToolCallId: ompCallID, Title: test.title, Status: acp.ToolCallStatusPending,
					RawInput: map[string]any{"tasks": []any{
						map[string]any{"agent": "detached", "task": "a"}, map[string]any{"agent": "blocking", "task": "b"},
					}},
				}})
				send(ompWireUpdate(acp.ToolCallStatusInProgress, "Running inline", ompAsync("task", "running")))
				send(ompWireUpdate(test.jobStatus, "Background task done", ompAsync("task", test.jobState)))
				send(ompWireUpdate(acp.ToolCallStatusFailed, test.text, test.returned))
				// A child that wakes later reports on the same call.
				send(ompWireUpdate(acp.ToolCallStatusInProgress, "Resumed", ompAsync("task", "running")))
				send(ompWireUpdate(acp.ToolCallStatusCompleted, "Resumed task done", ompAsync("task", "completed")))
				return acp.StopReasonEndTurn
			})
			w.deliver(ompExecutionID, func(event acpadapter.AgentEvent) bool {
				return event.Type == streams.EventTypeComplete
			})
			<-done

			status, payload := w.card()
			require.Equal(t, "error", status)
			require.Contains(t, payload, failure)
			require.Equal(t, string(test.want), w.job().State)
		})
	}
}
