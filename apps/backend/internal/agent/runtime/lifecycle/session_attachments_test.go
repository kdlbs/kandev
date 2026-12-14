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

	agentctl "github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/agentctl"
	"github.com/kdlbs/kandev/apps/backend/internal/common/logger"
	v1 "github.com/kdlbs/kandev/apps/backend/pkg/api/v1"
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
		TaskID:       "task-1",
		SessionID:    "session-1",
		ACPSessionID: "acp-session",
		agentctl:     agentctl.NewClient(parsed.Hostname(), port, logger.Default()),
	}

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
		TaskID: "task-1", SessionID: "session-1", ACPSessionID: "acp-session",
		agentctl: agentctl.NewClient(parsed.Hostname(), port, logger.Default()),
	}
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
