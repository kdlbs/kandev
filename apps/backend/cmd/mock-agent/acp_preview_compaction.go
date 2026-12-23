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
	idleCompactionStartValue   = "start-compaction"
	idleCompactionStartedValue = "compaction-started"
	idleCompactionReleaseValue = "release-compaction"
	idleCompactionStartSuffix  = ".start"
	idleCompactionReadySuffix  = ".started"
)

func (p *previewFixture) promptIdleCompaction(ctx context.Context) (wire.PromptResponse, *acp.RequestError) {
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: "Idle compaction fixture ready."}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.answer(ctx, entry); err != nil {
		return wire.PromptResponse{}, err
	}
	if err := p.state(ctx, wire.StateIdle, wire.StopReasonEndTurn); err != nil {
		return wire.PromptResponse{}, err
	}
	session := p.session
	releasePath := strings.TrimSpace(os.Getenv("E2E_MOCK_AGENT_CLAUDE_NOTIFICATION_RELEASE_FILE"))
	go p.runIdleCompactionCycle(session, releasePath)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) runIdleCompactionCycle(session wire.SessionID, releasePath string) {
	ctx, cancel := context.WithTimeout(p.lifecycleCtx, 2*time.Minute)
	defer cancel()
	if releasePath != "" {
		_ = os.Remove(releasePath + idleCompactionReadySuffix)
		if !waitIdleCompactionSignal(
			ctx, releasePath+idleCompactionStartSuffix, idleCompactionStartValue,
		) {
			return
		}
	} else if !waitClaudeTerminalFixture(ctx, 150*time.Millisecond) {
		return
	}
	if p.sendUpdate(ctx, session, wire.StateUpdate{State: wire.StateRunning}) != nil {
		return
	}
	compactionID := wire.CompactionID("idle-compaction")
	if p.sendUpdate(ctx, session, wire.CompactionUpdate{
		CompactionID: compactionID, Status: acp.OptionalValue("in_progress"),
	}) != nil {
		return
	}
	if releasePath != "" {
		if os.WriteFile(
			releasePath+idleCompactionReadySuffix,
			[]byte(idleCompactionStartedValue),
			0o600,
		) != nil {
			return
		}
		if !waitIdleCompactionSignal(ctx, releasePath, idleCompactionReleaseValue) {
			return
		}
	} else if !waitClaudeTerminalFixture(ctx, 150*time.Millisecond) {
		return
	}
	if p.sendUpdate(ctx, session, wire.CompactionUpdate{
		CompactionID: compactionID, Status: acp.OptionalValue("completed"),
	}) != nil {
		return
	}
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}

func waitIdleCompactionSignal(ctx context.Context, path, want string) bool {
	for {
		if raw, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(raw)) == want {
			return true
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return false
		}
	}
}
