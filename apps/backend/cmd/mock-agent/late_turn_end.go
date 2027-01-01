package main

import (
	"context"
	"os"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
)

const (
	lateTurnEndCommand     = "/e2e:acp-v2-late-turn-end"
	lateTurnEndFileEnv     = "E2E_MOCK_AGENT_LATE_TURN_END_FILE"
	lateTurnEndOutputStage = "output"
	lateTurnEndEndStage    = "end"
	lateTurnEndStarted     = "Late turn end fixture is working."
	lateTurnEndToolTitle   = "Work after Stop"
)

// promptLateTurnEnd holds a turn that ignores session/cancel. The test writes
// the stage file to stream one more tool call and then to end the turn.
func (p *previewFixture) promptLateTurnEnd(ctx context.Context) (wire.PromptResponse, *acp.RequestError) {
	stageFile := strings.TrimSpace(os.Getenv(lateTurnEndFileEnv))
	if stageFile == "" {
		return wire.PromptResponse{}, acp.NewInvalidParams(lateTurnEndFileEnv + " is required")
	}
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: lateTurnEndStarted}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	p.busy, p.ignoreCancel = true, true
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	go p.finishLateTurnEnd(p.session, stageFile)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) finishLateTurnEnd(session wire.SessionID, stageFile string) {
	ctx, cancel := context.WithTimeout(p.lifecycleCtx, 2*time.Minute)
	defer cancel()
	if !waitIdleCompactionSignal(ctx, stageFile, lateTurnEndOutputStage) {
		return
	}
	tool := wire.ToolCallUpdate{
		ToolCallID: "late-turn-end-tool", Name: acp.OptionalValue("Bash"),
		Title: acp.OptionalValue(lateTurnEndToolTitle), Kind: acp.OptionalValue("execute"),
		Status: acp.OptionalValue("in_progress"),
	}
	if p.sendUpdate(ctx, session, tool) != nil {
		return
	}
	if !waitIdleCompactionSignal(ctx, stageFile, lateTurnEndEndStage) {
		return
	}
	tool.Status = acp.OptionalValue("completed")
	if p.sendUpdate(ctx, session, tool) != nil {
		return
	}
	p.mu.Lock()
	p.busy, p.ignoreCancel = false, false
	p.mu.Unlock()
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}
