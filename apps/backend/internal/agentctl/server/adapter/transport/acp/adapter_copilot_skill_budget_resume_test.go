package acp

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	acpsdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
)

func newCopilotRestoreTestAdapter(t *testing.T) (*Adapter, *sessionRequestCaptureAgent) {
	t.Helper()
	log, err := logger.NewLogger(logger.LoggingConfig{Level: "error", Format: "console"})
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	adapter := NewAdapter(&shared.Config{
		AgentID:                    copilotAgentID,
		WorkDir:                    t.TempDir(),
		CopilotNativeSessionEvents: true,
		CopilotSkillBudgetWarnings: true,
	}, log)
	t.Cleanup(func() { _ = adapter.Close() })
	clientToAgentReader, clientToAgentWriter := io.Pipe()
	agentToClientReader, agentToClientWriter := io.Pipe()
	t.Cleanup(func() {
		_ = clientToAgentWriter.Close()
		_ = clientToAgentReader.Close()
		_ = agentToClientWriter.Close()
		_ = agentToClientReader.Close()
	})
	if err := adapter.Connect(clientToAgentWriter, agentToClientReader); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	capture := &sessionRequestCaptureAgent{rawWriter: agentToClientWriter}
	capture.conn = acpsdk.NewAgentSideConnection(capture, agentToClientWriter, clientToAgentReader)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := adapter.Initialize(ctx); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	adapter.mu.Lock()
	adapter.sessionID = "session-1"
	adapter.capabilities.LoadSession = true
	adapter.mu.Unlock()
	adapter.copilotNativeActive.Store(true)
	return adapter, capture
}

func TestCopilotSkillBudgetWarningSurvivesResumeBeforeResponse(t *testing.T) {
	adapter, capture := newCopilotRestoreTestAdapter(t)
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	capture.notifyBeforeResume = func() error {
		return capture.sendWarningPair("session-1", testSkillBudgetMessage)
	}

	if err := adapter.LoadSession(context.Background(), "session-1", nil); err != nil {
		t.Fatalf("LoadSession resume: %v", err)
	}
	events := drainEvents(adapter)
	warnings := warningEvents(events)
	if len(warnings) != 1 {
		t.Fatalf("resume warning events = %+v, want one", events)
	}
	if got := warnings[0].Data[streams.AgentEventDataCopilotSkillBudgetWarningText]; got != testSkillBudgetMessage {
		t.Fatalf("resume warning text = %#v", got)
	}
	if len(messageChunkEvents(events)) != 0 {
		t.Fatalf("resume pair emitted assistant chunks: %+v", events)
	}
}

func TestCopilotSkillBudgetWarningSurvivesResumeFallbackToReplay(t *testing.T) {
	adapter, capture := newCopilotRestoreTestAdapter(t)
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	capture.resumeErr = &acpsdk.RequestError{Code: -32601, Message: "method not found"}
	const replayText = "1 of 4 skills exceeded the 100-character budget."
	capture.notifyBeforeResume = func() error {
		return capture.sendWarningPair("session-1", testSkillBudgetMessage)
	}
	capture.notifyBeforeLoad = func() error {
		return capture.sendWarningPair("session-1", replayText)
	}

	if err := adapter.LoadSession(context.Background(), "session-1", nil); err != nil {
		t.Fatalf("LoadSession fallback: %v", err)
	}
	events := drainEvents(adapter)
	warnings := warningEvents(events)
	if len(warnings) != 1 {
		t.Fatalf("fallback warning events = %+v, want one live warning", events)
	}
	if got := warnings[0].Data[streams.AgentEventDataCopilotSkillBudgetWarningText]; got != testSkillBudgetMessage {
		t.Fatalf("fallback warning text = %#v, want the live value", got)
	}
	if len(messageChunkEvents(events)) != 0 {
		t.Fatalf("fallback pair emitted assistant chunks: %+v", events)
	}
}

func TestCopilotSkillBudgetWarningResumeFailureClearsPair(t *testing.T) {
	adapter, capture := newCopilotRestoreTestAdapter(t)
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	capture.resumeErr = errors.New("resume failed")
	capture.notifyBeforeResume = func() error {
		return capture.sendNativeWarning("session-1", testSkillBudgetMessage)
	}

	if err := adapter.ResumeSession(context.Background(), "session-1", nil); err == nil {
		t.Fatal("ResumeSession unexpectedly succeeded")
	}
	adapter.mu.Lock()
	pending := len(adapter.pendingCopilotNative)
	candidate := adapter.pendingCopilotWarningEcho
	binding := adapter.bindingCopilotNative
	adapter.mu.Unlock()
	if pending != 0 || candidate != nil || binding {
		t.Fatalf("failed resume retained warning state: pending=%d candidate=%+v binding=%t",
			pending, candidate, binding)
	}

	adapter.handleACPUpdate(makeNotification("session-1",
		warningChunkText("Warning: "+testSkillBudgetMessage)), 0)
	events := drainEvents(adapter)
	if len(messageChunkEvents(events)) != 1 {
		t.Fatalf("post-failure chunk events = %+v, want one ordinary chunk", events)
	}
}

func TestCopilotSkillBudgetWarningDrainsResumeBeforeReplaySuppression(t *testing.T) {
	adapter, capture := newCopilotRestoreTestAdapter(t)
	adapter.capabilities.SessionCapabilities.Resume = &acpsdk.SessionResumeCapabilities{}
	capture.resumeErr = &acpsdk.RequestError{Code: -32601, Message: "method not found"}
	capture.resumeStarted = make(chan struct{})
	capture.loadStarted = make(chan struct{})
	const replayText = "1 of 4 skills exceeded the 100-character budget."
	capture.notifyBeforeLoad = func() error {
		return capture.sendWarningPair("session-1", replayText)
	}

	// Hold the worker in front of the live pair. The resume response then
	// returns while the warning is still queued, which is the race the drain
	// must close before replay suppression turns on.
	blocked := make(chan struct{})
	release := make(chan struct{})
	capture.notifyBeforeResume = func() error {
		adapter.notifQueue <- notifWork{
			sync: make(chan struct{}),
			afterBarrier: func() {
				close(blocked)
				<-release
			},
		}
		return capture.sendWarningPair("session-1", testSkillBudgetMessage)
	}

	loadDone := make(chan error, 1)
	go func() {
		loadDone <- adapter.LoadSession(context.Background(), "session-1", nil)
	}()
	<-capture.resumeStarted
	<-blocked
	time.Sleep(100 * time.Millisecond)
	adapter.mu.Lock()
	loading := adapter.isLoadingSession
	adapter.mu.Unlock()
	if loading {
		t.Fatal("replay suppression started before queued resume notifications drained")
	}
	select {
	case <-capture.loadStarted:
		t.Fatal("replay load started before queued resume notifications drained")
	default:
	}
	close(release)
	if err := <-loadDone; err != nil {
		t.Fatalf("LoadSession fallback: %v", err)
	}

	events := drainEvents(adapter)
	warnings := warningEvents(events)
	if len(warnings) != 1 {
		t.Fatalf("drained fallback warnings = %+v, want one live warning", events)
	}
	if got := warnings[0].Data[streams.AgentEventDataCopilotSkillBudgetWarningText]; got != testSkillBudgetMessage {
		t.Fatalf("drained fallback text = %#v, want the live value", got)
	}
	if len(messageChunkEvents(events)) != 0 {
		t.Fatalf("drained fallback emitted assistant chunks: %+v", events)
	}
}
