package acp

import (
	"context"
	"strings"
	"time"

	acp "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/acpcompat"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

type quotaNotice struct {
	turn       *promptTurnState
	event      AgentEvent
	observedAt time.Time
}

func (a *Adapter) quotaNoticePrompt(event AgentEvent, liveSessionOwned bool) *promptTurnState {
	if !liveSessionOwned || event.Type != streams.EventTypeMessageChunk || event.Role == acpUserRole ||
		event.PromptGeneration == 0 || !a.quotaNoticeSessionCurrent(event.SessionID) {
		return nil
	}
	turn := a.currentPromptTurn()
	if turn == nil || turn.promptGeneration != event.PromptGeneration {
		return nil
	}
	return turn
}

func (a *Adapter) quotaNoticeSessionCurrent(sessionID string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return sessionID != "" && a.sessionID == sessionID && a.quotaNoticeAmbiguousSessionID != sessionID &&
		!a.closed && !a.isLoadingSession
}

// holdQuotaNoticeLocked buffers a possible notice until the RPC result proves
// whether it was the whole reply. Only text from the same message can join.
func (a *Adapter) holdQuotaNoticeLocked(turn *promptTurnState, event AgentEvent) bool {
	if turn.quotaNoticeClosed {
		return false
	}
	notice := a.pendingQuotaNotice
	if notice != nil && notice.turn != turn {
		a.flushQuotaNoticeLocked(false)
		notice = nil
	}

	text := event.Text
	if len(event.ContentBlocks) != 0 || len(event.Data) != 0 || len(text) > streams.MaxCompleteProviderDiagnosticBytes {
		turn.quotaNoticeClosed = true
		return false
	}
	if text == "" {
		return notice != nil
	}
	if notice != nil {
		if notice.event.SessionID != event.SessionID || notice.event.ProtocolMessageID != event.ProtocolMessageID ||
			len(notice.event.Text)+len(text) > streams.MaxCompleteProviderDiagnosticBytes {
			turn.quotaNoticeClosed = true
			return false
		}
		text = notice.event.Text + text
	}
	if !routingerr.IsRelativeQuotaNoticePrefix(text) && !a.antigravityWarningPrefix(text) {
		turn.quotaNoticeClosed = true
		return false
	}

	if notice == nil {
		a.pendingQuotaNotice = &quotaNotice{turn: turn, event: event, observedAt: time.Now().UTC()}
	} else {
		notice.event.Text = text
	}
	return true
}

const antigravityUsageWarning = "⚠ Your usage limit has been reached. Contact your administrator to enable overages."

func (a *Adapter) antigravityWarningPrefix(text string) bool {
	return acpcompat.IsAntigravity(a.agentID) && !a.usesStandaloneAntigravityRuntime() &&
		strings.HasPrefix(antigravityUsageWarning, strings.TrimSpace(text))
}

// Only the same turn's native error can confirm the warning. Emit its
// normalized text so both delivery orders use the same diagnostic evidence.
func (a *Adapter) confirmAntigravityWarning(turn *promptTurnState, failure *antigravityNativeFailure) {
	if failure.code != routingerr.CodeQuotaLimited || a.usesStandaloneAntigravityRuntime() {
		return
	}
	a.updateEmitMu.Lock()
	defer a.updateEmitMu.Unlock()
	notice := a.pendingQuotaNotice
	if notice == nil || notice.turn != turn || turn.quotaNoticeCancelled.Load() ||
		!a.quotaNoticeSessionCurrent(notice.event.SessionID) ||
		strings.TrimSpace(notice.event.Text) != antigravityUsageWarning {
		return
	}
	detail := streams.SanitizeProviderMessage(strings.TrimPrefix(antigravityUsageWarning, "⚠ "))
	if failure.message != routingerr.AntigravityFailureMessage(failure.code, detail) {
		return
	}
	notice.event.Text = failure.message
	notice.event.ProviderDiagnosticCandidate = true
	a.flushQuotaNoticeLocked(false)
}

func quotaNoticeBoundary(eventType string) bool {
	switch eventType {
	case streams.EventTypeMessageChunk, streams.EventTypeReasoning, streams.EventTypeToolCall,
		streams.EventTypeToolUpdate, streams.EventTypePermissionRequest, streams.EventTypePlan,
		streams.EventTypeForegroundIdle, streams.EventTypeTurnStarted, streams.EventTypeResponseAttemptReset,
		streams.EventTypeComplete, streams.EventTypeError:
		return true
	default:
		return false
	}
}

func (a *Adapter) flushPromptQuotaNotice(turn *promptTurnState, accept bool) *streams.ProviderError {
	a.updateEmitMu.Lock()
	defer a.updateEmitMu.Unlock()
	turn.quotaNoticeClosed = true
	if a.pendingQuotaNotice == nil || a.pendingQuotaNotice.turn != turn {
		return nil
	}
	return a.flushQuotaNoticeLocked(accept)
}

func (a *Adapter) flushQuotaNoticeLocked(accept bool) *streams.ProviderError {
	notice := a.pendingQuotaNotice
	a.pendingQuotaNotice = nil
	notice.turn.quotaNoticeClosed = true
	var diagnostic *streams.ProviderError
	if accept && !notice.turn.quotaNoticeCancelled.Load() && a.quotaNoticeSessionCurrent(notice.event.SessionID) {
		diagnostic = notice.providerError(a.agentID)
	}
	if diagnostic != nil {
		notice.event.ProviderDiagnosticCandidate = true
	}
	a.emitUpdateLocked(notice.event)
	return diagnostic
}

func (notice *quotaNotice) providerError(agentID string) *streams.ProviderError {
	raw := notice.event.Text
	classified := routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhasePromptSend, ProviderID: agentID, Stderr: raw, OccurredAt: notice.observedAt,
	})
	if classified.ClassifierRule != routingerr.RuleRelativeQuotaNotice || classified.ResetHint == nil {
		return nil
	}
	// Routing derives the hint from the same notice and observation time so
	// the inferred-reset limit also applies after the diagnostic crosses the wire.
	return &streams.ProviderError{
		Source: streams.ProviderErrorSourceAgentMessage, ProviderID: agentID,
		Message: streams.SanitizeProviderMessage(raw), OccurredAt: notice.observedAt,
	}
}

func (a *Adapter) reportQuotaNotice(
	ctx context.Context,
	sessionID string,
	generation uint64,
	diagnostic *streams.ProviderError,
	response *acp.PromptResponse,
) error {
	_, diagnostic.ModelID = a.ProviderErrorContext()
	usage := a.promptUsageForTerminal(sessionID, response, true)
	a.cancelAsyncTurnComplete(sessionID)
	a.sendUpdate(AgentEvent{
		Type: streams.EventTypeError, SessionID: sessionID, PromptGeneration: generation,
		Error: diagnostic.Message, ProviderError: diagnostic, DeliverySubmissionID: streams.PromptSubmissionID(ctx), Usage: usage,
	})
	return &streams.ReportedPromptFailure{Message: diagnostic.Message}
}

func (a *Adapter) markQuotaNoticeSessionAmbiguous(sessionID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sessionID != "" && a.sessionID == sessionID {
		a.quotaNoticeAmbiguousSessionID = sessionID
	}
}
