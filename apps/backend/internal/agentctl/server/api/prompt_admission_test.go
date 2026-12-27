package api

import (
	"context"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	ws "github.com/kandev/kandev/pkg/websocket"
)

type deferredPromptAdapter struct {
	promptErrorAdapter
}

func (a *deferredPromptAdapter) AdmitPrompt(
	context.Context, string, []v1.MessageAttachment, uint64,
) (func(context.Context) error, func(), error) {
	return nil, nil, streams.ErrPromptAdmissionDeferred
}

type preAdmittedPromptAdapter struct {
	promptErrorAdapter
	admitCalls int
	abortCalls int
	runCalls   int
	runDone    chan struct{}
}

func (a *preAdmittedPromptAdapter) AdmitPrompt(
	context.Context, string, []v1.MessageAttachment, uint64,
) (func(context.Context) error, func(), error) {
	a.admitCalls++
	return func(context.Context) error {
			a.runCalls++
			close(a.runDone)
			return nil
		}, func() {
			a.abortCalls++
		}, nil
}

func TestHandleWSPrompt_ReturnsDeferredAdmissionConflict(t *testing.T) {
	s := newTestServer(t)
	prompted := make(chan uint64, 1)
	s.procMgr.SetAdapterForTest(&deferredPromptAdapter{promptErrorAdapter: promptErrorAdapter{
		sessionID: "session-123", prompted: prompted,
	}})

	msg, _ := ws.NewRequest("req-1", "agent.prompt", PromptRequest{
		Text: "queued follow-up", PromptGeneration: 42,
	})
	resp := s.handleWSPrompt(context.Background(), msg)
	if resp.Type != ws.MessageTypeError {
		t.Fatalf("response type = %q, want error", resp.Type)
	}
	var payload ws.ErrorPayload
	if err := resp.ParsePayload(&payload); err != nil {
		t.Fatalf("parse error payload: %v", err)
	}
	if payload.Code != ws.ErrorCodeConflict || payload.Details["kind"] != streams.PromptRefusalAdmissionDeferred {
		t.Fatalf("deferred conflict payload = %+v", payload)
	}
	select {
	case event := <-s.procMgr.GetUpdates():
		t.Fatalf("deferred admission must not emit an error event, got %+v", event)
	case <-time.After(50 * time.Millisecond):
	}
	select {
	case generation := <-prompted:
		t.Fatalf("deferred admission invoked Prompt for generation %d", generation)
	default:
	}
}

func TestHandleWSPrompt_RunsPreAdmittedPrompt(t *testing.T) {
	s := newTestServer(t)
	prompted := make(chan uint64, 1)
	adpt := &preAdmittedPromptAdapter{
		promptErrorAdapter: promptErrorAdapter{sessionID: "session-123", prompted: prompted},
		runDone:            make(chan struct{}),
	}
	s.procMgr.SetAdapterForTest(adpt)

	msg, _ := ws.NewRequest("req-1", "agent.prompt", PromptRequest{
		Text: "accepted prompt", PromptGeneration: 42,
	})
	resp := s.handleWSPrompt(context.Background(), msg)
	if resp.Type != ws.MessageTypeResponse {
		t.Fatalf("response type = %q, want response", resp.Type)
	}
	select {
	case <-adpt.runDone:
	case <-time.After(time.Second):
		t.Fatal("pre-admitted prompt run did not execute")
	}
	if adpt.admitCalls != 1 || adpt.runCalls != 1 || adpt.abortCalls != 0 {
		t.Fatalf("admission calls: admit=%d run=%d abort=%d", adpt.admitCalls, adpt.runCalls, adpt.abortCalls)
	}
	select {
	case generation := <-prompted:
		t.Fatalf("pre-admitted prompt fell through to Prompt for generation %d", generation)
	default:
	}
}
