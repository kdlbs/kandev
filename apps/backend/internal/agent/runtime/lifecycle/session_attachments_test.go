package lifecycle

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/task/models"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

func TestDispatchInitialPromptReportsDeliveryFailure(t *testing.T) {
	agentConfig, ok := newTestRegistry().Get("claude-acp")
	if !ok {
		t.Fatal("claude-acp test agent is not registered")
	}
	sm := NewSessionManager(logger.Default(), nil)
	wantErr := "has no agentctl client"
	failures := make(chan InitialPromptFailure, 1)
	sm.SetInitialPromptFailureHandler(func(failure InitialPromptFailure) {
		if failure.ExecutionID != "execution-initial-prompt" {
			t.Errorf("execution ID = %q", failure.ExecutionID)
		}
		failures <- failure
	})
	execution := &AgentExecution{
		ID:        "execution-initial-prompt",
		TaskID:    "task-initial-prompt",
		SessionID: "session-initial-prompt",
	}

	req := &LaunchRequest{CausingRunID: "wake", PreviousExecutionID: "previous", TaskDescription: "deliver this prompt"}
	execution.officeWakePrompt.Store(req.resumedOfficeWakePrompt())
	sm.dispatchInitialPrompt(
		context.Background(),
		execution,
		agentConfig,
		"deliver this prompt",
		nil,
		func(string) error { return errors.New("mark ready must not run") },
		0,
	)

	select {
	case failure := <-failures:
		if execution.officeWakePrompt.Load() == nil {
			t.Fatal("failed dispatch lost the scheduled Office prompt")
		}

		if failure.Err == nil || !strings.Contains(failure.Err.Error(), wantErr) {
			t.Fatalf("initial prompt error = %v, want %q", failure.Err, wantErr)
		}
		if failure.InitialPromptReservation == 0 {
			t.Fatal("initial prompt failure did not retain its reservation identity")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial prompt failure callback")
	}
}

func TestDispatchInitialPromptAdmissionRejectionDoesNotFailExecutionOrPersistPrompt(t *testing.T) {
	mock := newMockAgentServer(t)
	t.Cleanup(mock.Close)

	history, err := NewSessionHistoryManager(t.TempDir(), "", logger.Default())
	if err != nil {
		t.Fatalf("create history manager: %v", err)
	}
	sm := NewSessionManager(logger.Default(), make(chan struct{}))
	sm.SetDependencies(nil, nil, nil, history)
	agentConfig, ok := newTestRegistry().Get("claude-acp")
	if !ok {
		t.Fatal("claude-acp test agent is not registered")
	}
	execution := &AgentExecution{
		ID:             "execution-admission-rejected",
		TaskID:         "task-admission-rejected",
		SessionID:      "session-admission-rejected",
		Status:         v1.AgentStatusReady,
		agentctl:       createTestClient(t, mock.server.URL),
		promptDoneCh:   make(chan PromptCompletionSignal, 1),
		historyEnabled: true,
	}
	t.Cleanup(execution.agentctl.Close)
	execution.assistantHistoryBuffer.WriteString("previous partial response")

	rejection := errors.New("pause superseded initial prompt")
	admissionCleanup := make(chan struct{}, 1)
	deliveryFailure := make(chan InitialPromptFailure, 1)
	sm.SetInitialPromptFailureHandler(func(failure InitialPromptFailure) {
		deliveryFailure <- failure
	})
	execution.setInitialPromptDispatchCallbacks(
		func(context.Context, string, []v1.MessageAttachment) error { return rejection },
		nil,
		func() { admissionCleanup <- struct{}{} },
	)
	markReadyCalled := false
	sm.dispatchInitialPrompt(
		context.Background(),
		execution,
		agentConfig,
		"unsent replacement prompt",
		nil,
		func(string) error { markReadyCalled = true; return nil },
		0,
	)
	select {
	case <-admissionCleanup:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for initial-prompt admission cleanup")
	}
	select {
	case failure := <-deliveryFailure:
		t.Fatalf("admission rejection was reported as provider delivery failure: %v", failure.Err)
	default:
	}
	if markReadyCalled {
		t.Fatal("admission rejection marked the execution ready")
	}
	if execution.Status != v1.AgentStatusReady {
		t.Fatalf("execution status after admission rejection = %q, want READY", execution.Status)
	}
	if got := sm.activePromptGeneration(execution); got != 0 {
		t.Fatalf("prompt generation = %d, want no generation admitted", got)
	}

	entries, err := history.ReadHistory(execution.SessionID)
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	if len(entries) != 1 || entries[0].Type != "agent_message" || entries[0].Content != "previous partial response" {
		t.Fatalf("history after rejected prompt = %+v, want only the preceding assistant response", entries)
	}
}

type testAttachmentReader struct{}

func (testAttachmentReader) OpenClaimed(context.Context, string, string, string) (io.ReadCloser, string, string, int64, error) {
	return io.NopCloser(strings.NewReader("attachment bytes")), "bundle.zip", "application/zip", 16, nil
}

func TestMaterializeAttachmentsStreamsClaimedDescriptor(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/attachments/materialize" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart form: %v", err)
		}
		if got := r.FormValue("session_id"); got != "acp-session" {
			t.Errorf("session_id = %q", got)
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("form file: %v", err)
		}
		defer func() { _ = file.Close() }()
		body, err := io.ReadAll(file)
		if err != nil {
			t.Fatalf("read file: %v", err)
		}
		if string(body) != "attachment bytes" {
			t.Errorf("body = %q", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"bundle.zip","size_bytes":16}`))
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	sm := NewSessionManager(logger.Default(), nil)
	sm.SetAttachmentReader(testAttachmentReader{})
	execution := &AgentExecution{
		TaskID:    "task-1",
		SessionID: "session-1",
		agentctl:  agentctl.NewClient(parsed.Hostname(), port, logger.Default()),
	}
	execution.setACPSessionID("acp-session")

	attachments, err := sm.materializeAttachments(context.Background(), execution, []v1.MessageAttachment{
		{AttachmentID: "attachment-1", Type: "resource", Name: "bundle.zip", SizeBytes: 16},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 {
		t.Fatalf("attachments = %+v", attachments)
	}
	if attachments[0].DeliveryMode != "prompt" || attachments[0].Data != "" || attachments[0].Name != "bundle.zip" {
		t.Fatalf("materialized attachment = %+v", attachments[0])
	}
}

func TestMaterializeAttachmentsPreservesPromptDeliveryMode(t *testing.T) {
	sm := NewSessionManager(logger.Default(), nil)
	sm.SetAttachmentReader(testAttachmentReader{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart form: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"photo.png","size_bytes":16}`))
	}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil {
		t.Fatal(err)
	}
	execution := &AgentExecution{
		TaskID: "task-1", SessionID: "session-1",
		agentctl: agentctl.NewClient(parsed.Hostname(), port, logger.Default()),
	}
	execution.setACPSessionID("acp-session")
	attachments, err := sm.materializeAttachments(context.Background(), execution, []v1.MessageAttachment{
		{AttachmentID: "attachment-1", Type: "image", Name: "photo.png", DeliveryMode: "prompt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(attachments) != 1 || attachments[0].DeliveryMode != "prompt" {
		t.Fatalf("materialized attachment = %+v, want prompt delivery", attachments)
	}
}

func TestOfficeWakeRetainedExecutionDelivery(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	fixture := setupDispatchCompletionFixture(t, nil, nil)
	e := fixture.execution
	e.DeliveryMode = DurableDeliveryV1
	e.DeliveryIncarnationID = "inc"
	e.DeliveryHarnessGeneration = 1
	e.isResumedSession = true
	repo, _ := runOwnerTestRepository(t)
	require.NoError(t, repo.CreateWorkspace(ctx, &models.Workspace{ID: "ws", Name: "Office"}))
	require.NoError(t, repo.CreateTask(ctx, &models.Task{ID: e.TaskID, WorkspaceID: "ws", Title: "Office"}))
	require.NoError(t, repo.CreateTaskSession(ctx, &models.TaskSession{ID: e.SessionID, TaskID: e.TaskID, QueueIncarnationID: "inc", State: models.TaskSessionStateRunning}))
	sm := NewSessionManager(logger.Default(), nil)
	sm.streamManager = &StreamManager{delivery: repo}
	var ids []string
	for _, wake := range []string{"first", "second"} {
		require.NoError(t, fixture.manager.BindOfficeWake(ctx, e.ID, wake, "turn-"+wake, wake))
		require.Equal(t, wake, e.acpStartupPrompt())
		id := initialPromptDeliverySubmissionID(e)
		ids = append(ids, id)
		callbacks := sendPromptCallbacks{deliverySubmissionID: id, onDispatched: func() {
			require.True(t, fixture.manager.handleCompleteEvent(e, &agentctl.AgentEvent{
				Type: "complete", SessionID: e.SessionID, PromptGeneration: e.promptGenerationSnapshot(), DeliverySubmissionID: id,
			}))
		}}
		_, err := sm.sendPrompt(
			ctx, e, wake, false, nil, false, callbacks,
		)
		require.NoError(t, err)
		require.NoError(t, fixture.manager.BindOfficeWake(ctx, e.ID, wake, "turn-"+wake, wake))
		require.Equal(t, id, initialPromptDeliverySubmissionID(e))
		_, err = sm.sendPrompt(
			ctx, e, wake, false, nil, false, callbacks,
		)
		require.ErrorContains(t, err, "admission identity changed")
	}
	require.NotEqual(t, ids[0], ids[1])
	require.False(t, deliverySubmissionIdentityMismatch(e, ids[1]))
	require.True(t, deliverySubmissionIdentityMismatch(e, ids[0]))
	oldReservation := e.reserveInitialPrompt()
	releaseDispatch, err := e.acquireInitialPromptDispatch(oldReservation)
	require.NoError(t, err)
	require.ErrorContains(t, fixture.manager.BindOfficeWake(ctx, e.ID, "third", "turn-third", "conflict"), "dispatch is in progress")
	releaseDispatch()
	require.NoError(t, fixture.manager.BindOfficeWake(ctx, e.ID, "third", "turn-third", "conflict"))
	_, staleErr := sm.sendPrompt(
		ctx, e, "second", false, nil, true, sendPromptCallbacks{
			deliverySubmissionID: ids[1], initialPromptReservation: oldReservation,
		},
	)
	require.ErrorContains(t, staleErr, "initial prompt was superseded")
	e.releaseInitialPrompt(oldReservation)
	conflictID := initialPromptDeliverySubmissionID(e)
	_, err = sm.persistInitialDeliveryBeforeDispatch(ctx, e, "original", nil, conflictID)
	require.NoError(t, err)
	reservation := e.reserveInitialPrompt()
	defer e.releaseInitialPrompt(reservation)
	_, err = sm.sendPrompt(
		ctx, e, "conflict", false, nil, false, sendPromptCallbacks{
			deliverySubmissionID: conflictID, initialPromptReservation: reservation, onFailure: fixture.manager.handleInitialPromptFailure,
		},
	)
	require.ErrorContains(t, err, "persist initial durable submission: agent delivery submission conflict")
	require.Equal(t, 2, strings.Count(strings.Join(fixture.mock.getActionLog(), ","), "agent.prompt"))
	for i, wake := range []string{"first", "second"} {
		row, err := repo.GetAgentDeliverySubmission(ctx, ids[i])
		require.NoError(t, err)
		require.JSONEq(t, `{"text":"`+wake+`"}`, string(row.Payload))
	}
	for _, event := range fixture.manager.eventBus.(*MockEventBus).PublishedEvents {
		if event.Type == events.AgentFailed {
			payload := event.Data.(AgentEventPayload)
			require.Equal(t, "third", payload.TerminalCausingRunID)
			require.Equal(t, "turn-third", payload.TurnID)
			return
		}
	}
	t.Fatal("missing failure for the current wake")
}
