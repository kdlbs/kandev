package acp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kdlbs/kandev/apps/backend/internal/agent/runtime/routingerr"
	"github.com/kdlbs/kandev/apps/backend/internal/agentctl/types/streams"
)

const relativeQuotaTestNotice = "You have reached your current quota for this period. Your limit will reset in 2 hours."

type quotaNoticeThenEndTurnAgent struct {
	burstAgent
	conn    *acp.AgentSideConnection
	updates []acp.SessionUpdate
	stop    acp.StopReason
	err     error
}

func (a *quotaNoticeThenEndTurnAgent) NewSession(context.Context, acp.NewSessionRequest) (acp.NewSessionResponse, error) {
	return acp.NewSessionResponse{SessionId: "quota-notice-session"}, nil
}

func (a *quotaNoticeThenEndTurnAgent) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	for _, update := range a.updates {
		if err := a.conn.SessionUpdate(ctx, acp.SessionNotification{SessionId: req.SessionId, Update: update}); err != nil {
			return acp.PromptResponse{}, err
		}
	}
	return acp.PromptResponse{StopReason: a.stop}, a.err
}

func quotaNoticeChunk(text string) acp.SessionUpdate {
	return acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{Content: acp.TextBlock(text)}}
}

func TestRelativeQuotaNoticeSettlesNormalPromptReturn(t *testing.T) {
	toolCompleted := acp.ToolCallStatus("completed")
	const splitText = "Error: You have reached your current quota for this period. Your limit will reset in 1 hour, 30 minutes"
	for _, tc := range []struct {
		name     string
		updates  []acp.SessionUpdate
		tokens   []string
		text     string
		duration time.Duration
	}{
		{"notice only", []acp.SessionUpdate{quotaNoticeChunk(relativeQuotaTestNotice)}, []string{"message_chunk:diagnostic", "error"}, relativeQuotaTestNotice, 2 * time.Hour},
		{
			name: "split notice",
			updates: []acp.SessionUpdate{
				quotaNoticeChunk("Error: You have reached your current quota for this period. "),
				quotaNoticeChunk("Your limit will reset in 1 ho"), quotaNoticeChunk("ur, 30 mi"), quotaNoticeChunk("nutes"),
			},
			tokens: []string{"message_chunk:diagnostic", "error"}, text: splitText, duration: 90 * time.Minute,
		},
		{
			name:    "usage limit label",
			updates: []acp.SessionUpdate{quotaNoticeChunk("Usage limit reached " + relativeQuotaTestNotice)},
			tokens:  []string{"message_chunk:diagnostic", "error"}, text: "Usage limit reached " + relativeQuotaTestNotice, duration: 2 * time.Hour,
		},
		{
			name: "earlier tool activity",
			updates: []acp.SessionUpdate{
				{ToolCall: &acp.SessionUpdateToolCall{ToolCallId: "tool-1", Title: "Read file", Status: "in_progress"}},
				{ToolCallUpdate: &acp.SessionToolCallUpdate{ToolCallId: "tool-1", Status: &toolCompleted}},
				quotaNoticeChunk(relativeQuotaTestNotice),
			},
			tokens: []string{"tool_call", "tool_update", "message_chunk:diagnostic", "error"},
			text:   relativeQuotaTestNotice, duration: 2 * time.Hour,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &quotaNoticeThenEndTurnAgent{updates: tc.updates, stop: acp.StopReasonEndTurn}
			a := newSingleAgentFixture(t, codexAgentID, fake, func(conn *acp.AgentSideConnection) { fake.conn = conn })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var reported *streams.ReportedPromptFailure
			if err := a.Prompt(streams.WithPromptSubmissionID(ctx, "prompt-1"), "continue", nil, 1); !errors.As(err, &reported) {
				t.Fatalf("Prompt error = %v, want an already reported failure", err)
			}
			events := drainEvents(a)
			if got := tokenizeEvents(events); !slices.Equal(got, tc.tokens) {
				t.Fatalf("adapter event order = %v, want %v", got, tc.tokens)
			}
			for _, event := range events {
				if event.Type == streams.EventTypeMessageChunk && event.Text != tc.text {
					t.Fatalf("notice text = %q, want %q", event.Text, tc.text)
				}
			}
			terminal := lastErrorEvent(t, events)
			if terminal.PromptGeneration != 1 || terminal.DeliverySubmissionID != "prompt-1" ||
				terminal.ProviderError == nil || terminal.ProviderError.Source != streams.ProviderErrorSourceAgentMessage {
				t.Fatalf("terminal quota event = %+v", terminal)
			}
			classified := routingerr.Classify(terminal.ProviderError.RoutingInput(routingerr.PhasePromptSend, codexAgentID, terminal.Error))
			if classified.Code != routingerr.CodeQuotaLimited || classified.ResetHint == nil || !classified.ResetHintInferred ||
				classified.ResetHint.Sub(terminal.ProviderError.OccurredAt) != tc.duration {
				t.Fatalf("classified notice = %+v, want an inferred reset in %s", classified, tc.duration)
			}
		})
	}
}

func TestRelativeQuotaNoticeKeepsOrdinaryOutput(t *testing.T) {
	const answer = "Here is the requested answer."
	for _, tc := range []struct {
		name   string
		chunks []string
		stop   acp.StopReason
		image  bool
	}{
		{"ordinary answer", []string{answer}, acp.StopReasonEndTurn, false},
		{"quoted notice", []string{"The other session said: " + relativeQuotaTestNotice}, acp.StopReasonEndTurn, false},
		{"later answer", []string{relativeQuotaTestNotice, " " + answer}, acp.StopReasonEndTurn, false},
		{"same chunk", []string{relativeQuotaTestNotice + "\n" + answer}, acp.StopReasonEndTurn, false},
		{"no punctuation before answer", []string{strings.TrimSuffix(relativeQuotaTestNotice, ".") + "\n" + answer}, acp.StopReasonEndTurn, false},
		{"output beyond notice buffer", []string{relativeQuotaTestNotice + strings.Repeat(" ", streams.MaxCompleteProviderDiagnosticBytes) + answer}, acp.StopReasonEndTurn, false},
		{"image after notice", []string{relativeQuotaTestNotice}, acp.StopReasonEndTurn, true},
		{"cancelled", []string{relativeQuotaTestNotice}, acp.StopReasonCancelled, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &quotaNoticeThenEndTurnAgent{stop: tc.stop}
			for _, chunk := range tc.chunks {
				fake.updates = append(fake.updates, quotaNoticeChunk(chunk))
			}
			if tc.image {
				fake.updates = append(fake.updates, acp.SessionUpdate{AgentMessageChunk: &acp.SessionUpdateAgentMessageChunk{
					Content: acp.ImageBlock("aW1hZ2U=", "image/png"),
				}})
			}
			a := newSingleAgentFixture(t, codexAgentID, fake, func(conn *acp.AgentSideConnection) { fake.conn = conn })
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := a.Prompt(ctx, "continue", nil, 1); err != nil {
				t.Fatalf("Prompt error = %v, want completion", err)
			}
			var output strings.Builder
			var completed, imageSeen bool
			for _, event := range drainEvents(a) {
				if event.ProviderDiagnosticCandidate || event.Type == streams.EventTypeError {
					t.Fatalf("ordinary turn produced quota evidence: %+v", event)
				}
				if event.Type == streams.EventTypeMessageChunk {
					output.WriteString(event.Text)
					imageSeen = imageSeen || len(event.ContentBlocks) != 0
				}
				completed = completed || event.Type == streams.EventTypeComplete
			}
			if want := strings.Join(tc.chunks, ""); output.String() != want || imageSeen != tc.image || !completed {
				t.Fatalf("output = %q, image = %t, complete = %t, want %q, image = %t and completion", output.String(), imageSeen, completed, want, tc.image)
			}
		})
	}
}

type quotaNoticeUntilCancelAgent struct {
	quotaNoticeThenEndTurnAgent
	sent chan struct{}
}

func (a *quotaNoticeUntilCancelAgent) Prompt(ctx context.Context, req acp.PromptRequest) (acp.PromptResponse, error) {
	response, err := a.quotaNoticeThenEndTurnAgent.Prompt(ctx, req)
	close(a.sent)
	if err != nil {
		return response, err
	}
	<-ctx.Done()
	return response, nil
}

func TestRelativeQuotaNoticeWaitsForResultAndHonorsUserCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fake := &quotaNoticeUntilCancelAgent{
			quotaNoticeThenEndTurnAgent: quotaNoticeThenEndTurnAgent{
				updates: []acp.SessionUpdate{quotaNoticeChunk(relativeQuotaTestNotice)}, stop: acp.StopReasonEndTurn,
			},
			sent: make(chan struct{}),
		}
		a := newSingleAgentFixture(t, codexAgentID, fake, func(conn *acp.AgentSideConnection) { fake.conn = conn })
		done := make(chan error, 1)
		go func() { done <- a.Prompt(t.Context(), "continue", nil, 1) }()
		<-fake.sent
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("notice ended the active prompt: %v", err)
		default:
		}
		if err := a.Cancel(t.Context()); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatalf("prompt error after user cancellation = %v", err)
		}
		if got := tokenizeEvents(drainEvents(a)); !slices.Equal(got, []string{"message_chunk"}) {
			t.Fatalf("events = %v, want the ordinary notice text", got)
		}
	})
}

func TestRelativeQuotaQuoteDoesNotReplaceCodexPromptError(t *testing.T) {
	fake := &quotaNoticeThenEndTurnAgent{
		updates: []acp.SessionUpdate{quotaNoticeChunk("The other session said: "), quotaNoticeChunk(relativeQuotaTestNotice)},
		err:     acp.NewInternalError(nil),
	}
	a := newSingleAgentFixture(t, codexAgentID, fake, func(conn *acp.AgentSideConnection) { fake.conn = conn })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Prompt(ctx, "continue", nil, 1); err != nil {
		t.Fatalf("Prompt error = %v, want the retained ACP error event", err)
	}
	events := drainEvents(a)
	if got := tokenizeEvents(events); !slices.Equal(got, []string{"message_chunk", "message_chunk", "error"}) {
		t.Fatalf("adapter events = %v, want ordinary text followed by an error", got)
	}
	terminal := lastErrorEvent(t, events)
	if terminal.ProviderError == nil || terminal.ProviderError.Source != streams.ProviderErrorSourceACPPrompt || terminal.Error != "Internal error" {
		t.Fatalf("terminal error = %+v, want the original ACP error", terminal)
	}
}
