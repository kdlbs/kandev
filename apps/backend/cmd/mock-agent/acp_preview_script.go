package main

import (
	"context"
	"strconv"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	"github.com/google/uuid"
)

// previewScriptLines recognizes the inline e2e script subset used by ordered
// browser fixtures. The ACP v2 preview fixture must support the same prompt
// scripts as the v1 mock agent when automatic negotiation selects v2.
func previewScriptLines(prompt string) []string {
	text := strings.TrimSpace(stripKandevSystem(prompt))
	if !strings.HasPrefix(text, "e2e:") && !strings.Contains(text, "\ne2e:") {
		return nil
	}
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "e2e:") {
			lines = append(lines, line)
		}
	}
	return lines
}

func (p *previewFixture) startPreviewScript(
	ctx context.Context, session wire.SessionID, lines []string,
) (wire.PromptResponse, *acp.RequestError) {
	entry := previewHistoryEntry{ID: uuid.NewString(), Text: ""}
	p.history = append(p.history, entry)
	if err := p.saveHistory(); err != nil {
		return wire.PromptResponse{}, err
	}
	p.busy = true
	if err := p.state(ctx, wire.StateRunning, ""); err != nil {
		return wire.PromptResponse{}, err
	}
	go p.runPreviewScript(session, lines, entry.ID)
	return wire.PromptResponse{MessageID: wire.MessageID(entry.ID + "-prompt")}, nil
}

func (p *previewFixture) runPreviewScript(
	session wire.SessionID, lines []string, entryID string,
) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	var finalText string
	for _, line := range lines {
		if ctx.Err() != nil {
			return
		}
		switch {
		case strings.HasPrefix(line, "e2e:await_file("):
			path := extractStringArg(line, "e2e:await_file(")
			if err := waitForScriptFile(ctx, path); err != nil {
				_ = p.sendUpdate(ctx, session, wire.StateUpdate{
					State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonError),
				})
				return
			}
		case strings.HasPrefix(line, "e2e:context_window("):
			used, size, ok := parseContextWindowArgs(line)
			if !ok {
				continue
			}
			_ = p.sendUpdate(ctx, session, wire.UsageUpdate{
				Used: uint64(used), Size: uint64(size),
			})
			traceACP("context_window", string(session), map[string]string{
				"used": strconv.Itoa(used), "size": strconv.Itoa(size),
				"at": time.Now().UTC().Format(time.RFC3339Nano),
			})
		case strings.HasPrefix(line, "e2e:message("):
			text := extractStringArg(line, "e2e:message(")
			finalText = text
			_ = p.sendUpdate(ctx, session, wire.MessageChunk{
				Kind: wire.UpdateAgentMessageChunk, MessageID: wire.MessageID(entryID),
				Content: wire.TextBlock(text),
			})
		}
	}
	if ctx.Err() != nil {
		return
	}
	p.mu.Lock()
	for index := range p.history {
		if p.history[index].ID == entryID {
			p.history[index].Text = finalText
			break
		}
	}
	p.busy = false
	_ = p.saveHistory()
	p.mu.Unlock()
	_ = p.sendUpdate(ctx, session, wire.StateUpdate{
		State: wire.StateIdle, StopReason: acp.OptionalValue(wire.StopReasonEndTurn),
	})
}
