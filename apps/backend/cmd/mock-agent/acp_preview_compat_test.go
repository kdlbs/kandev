package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
)

type previewTestClient struct {
	t       *testing.T
	conn    *acp.Connection
	updates chan wire.UpdateSessionNotification
}

func startPreviewTestClient(t *testing.T) *previewTestClient {
	t.Helper()
	t.Setenv(mockACPV2OptInEnv, "true")
	agentInR, agentInW := io.Pipe()
	agentOutR, agentOutW := io.Pipe()
	go runACPPreviewFixture(agentInR, agentOutW, "mock-fast")
	updates := make(chan wire.UpdateSessionNotification, 128)
	conn := acp.NewConnection(func(_ context.Context, method string, raw json.RawMessage) (any, *acp.RequestError) {
		if method != "session/update" {
			return nil, acp.NewMethodNotFound(method)
		}
		var note wire.UpdateSessionNotification
		if err := json.Unmarshal(raw, &note); err != nil {
			return nil, acp.NewInvalidParams(err.Error())
		}
		updates <- note
		return nil, nil
	}, agentInW, agentOutR)
	t.Cleanup(func() {
		_ = agentInW.Close()
		_ = agentOutR.Close()
		_ = agentInR.Close()
		_ = agentOutW.Close()
		<-conn.Done()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := acp.SendRequest[wire.InitializeResponse](conn, ctx, "initialize",
		wire.InitializeRequest{ProtocolVersion: 2, Info: wire.Implementation{Name: "test", Version: "1"}})
	if err != nil || response.ProtocolVersion != 2 {
		t.Fatalf("initialize response=%#v err=%v", response, err)
	}
	return &previewTestClient{t: t, conn: conn, updates: updates}
}

func (c *previewTestClient) newSession() wire.SessionID {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	response, err := acp.SendRequest[wire.NewSessionResponse](c.conn, ctx, "session/new",
		wire.NewSessionRequest{Cwd: c.t.TempDir()})
	if err != nil || response.SessionID == "" {
		c.t.Fatalf("new session response=%#v err=%v", response, err)
	}
	return response.SessionID
}

func (c *previewTestClient) prompt(sessionID wire.SessionID, prompt string) (wire.PromptResponse, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return acp.SendRequest[wire.PromptResponse](c.conn, ctx, "session/prompt", wire.PromptRequest{
		SessionID: sessionID, Prompt: []wire.ContentBlock{wire.TextBlock(prompt)},
	})
}

func (c *previewTestClient) nextUpdate(timeout time.Duration) (wire.SessionUpdateValue, bool) {
	select {
	case note := <-c.updates:
		return note.Update.Value, true
	case <-time.After(timeout):
		return nil, false
	}
}

func TestPreviewPromptDelegatesScriptDirectivesWithPlanAndMessage(t *testing.T) {
	client := startPreviewTestClient(t)
	sessionID := client.newSession()
	if _, err := client.prompt(sessionID, "e2e:delay(15)\n"+
		`e2e:plan([{"content":"Write tests","status":"completed"},{"content":"Implement feature","status":"in_progress"}])`+
		"\ne2e:message(\"script complete\")"); err != nil {
		t.Fatalf("prompt error: %v", err)
	}
	var sawPlan, sawMessage, sawIdle bool
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !sawIdle {
		value, ok := client.nextUpdate(500 * time.Millisecond)
		if !ok {
			break
		}
		switch update := value.(type) {
		case *wire.PlanUpdate:
			if update.Plan.Type == "items" && update.Plan.Entries != nil && len(*update.Plan.Entries) == 2 {
				sawPlan = true
			}
		case *wire.MessageChunk:
			if update.Kind == wire.UpdateAgentMessageChunk &&
				strings.Contains(*update.Content.Text, "script complete") {
				sawMessage = true
			}
		case *wire.StateUpdate:
			if update.State == wire.StateIdle {
				if reason, _ := update.StopReason.Get(); reason == wire.StopReasonEndTurn {
					sawIdle = true
				}
			}
		}
	}
	if !sawPlan || !sawMessage || !sawIdle {
		t.Fatalf("script updates plan=%t message=%t idle=%t", sawPlan, sawMessage, sawIdle)
	}
}

func TestPreviewCancelStopsDelegatedScript(t *testing.T) {
	client := startPreviewTestClient(t)
	sessionID := client.newSession()
	release := filepath.Join(t.TempDir(), "release")
	script := fmt.Sprintf("e2e:message(\"started\")\ne2e:await_file(%q)\ne2e:message(\"unexpected after cancel\")", release)
	if _, err := client.prompt(sessionID, script); err != nil {
		t.Fatalf("prompt error: %v", err)
	}
	var started bool
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !started {
		value, ok := client.nextUpdate(500 * time.Millisecond)
		if !ok {
			break
		}
		if chunk, ok := value.(*wire.MessageChunk); ok && chunk.Content.Text != nil &&
			strings.Contains(*chunk.Content.Text, "started") {
			started = true
		}
	}
	if !started {
		t.Fatal("script did not emit its started message")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.conn.SendNotification(ctx, "session/cancel",
		wire.CancelSessionNotification{SessionID: sessionID}); err != nil {
		t.Fatalf("cancel notification: %v", err)
	}
	var cancelled bool
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !cancelled {
		value, ok := client.nextUpdate(500 * time.Millisecond)
		if !ok {
			break
		}
		if state, ok := value.(*wire.StateUpdate); ok && state.State == wire.StateIdle {
			reason, _ := state.StopReason.Get()
			cancelled = reason == wire.StopReasonCancelled
		}
		if chunk, ok := value.(*wire.MessageChunk); ok && chunk.Content.Text != nil &&
			strings.Contains(*chunk.Content.Text, "unexpected") {
			t.Fatal("cancelled script emitted a late message")
		}
	}
	if !cancelled {
		t.Fatal("cancelled script did not settle with cancelled state")
	}
	if err := os.WriteFile(release, []byte("release"), 0o600); err != nil {
		t.Fatal(err)
	}
	if value, ok := client.nextUpdate(150 * time.Millisecond); ok {
		if chunk, isChunk := value.(*wire.MessageChunk); isChunk && chunk.Content.Text != nil &&
			strings.Contains(*chunk.Content.Text, "unexpected") {
			t.Fatal("released file let a cancelled script emit a late message")
		}
	}
}

func TestPreviewPromptImmediateErrorReturnsRPCError(t *testing.T) {
	client := startPreviewTestClient(t)
	sessionID := client.newSession()
	_, err := client.prompt(sessionID, "/prompt-error:1")
	var requestErr *acp.RequestError
	if !errors.As(err, &requestErr) {
		t.Fatalf("prompt error = %v, want request error", err)
	}
	if requestErr.Message != "Internal error: Failed to execute statement" {
		t.Fatalf("prompt error message = %q", requestErr.Message)
	}
}

func TestPreviewConfigOptionsPreserveModelChoices(t *testing.T) {
	options := mockSessionConfigOptions()
	converted, err := convertPreviewConfigOptions(options)
	if err != nil {
		t.Fatal(err)
	}
	if len(converted) == 0 || converted[0].Select == nil || len(converted[0].Select.Options.Choices) < 3 {
		t.Fatalf("converted config options = %#v", converted)
	}
	var sawModelChoice bool
	for _, choice := range converted[0].Select.Options.Choices {
		if choice.Value == modelSmart {
			sawModelChoice = true
		}
	}
	if !sawModelChoice {
		t.Fatal("converted model choices lost the smart mock model")
	}
}

func TestPreviewSessionUpdateConversionPreservesToolAndPlanShapes(t *testing.T) {
	toolUpdate := acp.UpdateToolCall("tool-1",
		acp.WithUpdateStatus(acp.ToolCallStatusCompleted),
		acp.WithUpdateRawOutput(map[string]any{"result": "ok"}))
	converted, err := convertPreviewSessionUpdate(toolUpdate, "msg-1")
	if err != nil {
		t.Fatal(err)
	}
	tool, ok := converted.(*wire.ToolCallUpdate)
	if !ok || tool.ToolCallID != "tool-1" {
		t.Fatalf("converted tool update = %#v", converted)
	}
	if status, ok := tool.Status.Get(); !ok || status != string(acp.ToolCallStatusCompleted) {
		t.Fatalf("converted tool status = %q/%t", status, ok)
	}
	planUpdate := acp.UpdatePlan(
		acp.PlanEntry{Content: "Write tests", Status: acp.PlanEntryStatusCompleted},
		acp.PlanEntry{Content: "Ship", Status: acp.PlanEntryStatusPending},
	)
	converted, err = convertPreviewSessionUpdate(planUpdate, "msg-1")
	if err != nil {
		t.Fatal(err)
	}
	plan, ok := converted.(*wire.PlanUpdate)
	if !ok || plan.Plan.Type != "items" || plan.Plan.Entries == nil || len(*plan.Plan.Entries) != 2 {
		t.Fatalf("converted plan update = %#v", converted)
	}
}
