package acp

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"

	sdk "github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agent/runtime/routingerr"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const nativeRetryWaitEnv = "KANDEV_AGENT_NATIVE_RETRY_WAIT"
const defaultNativeRetryWait = 20 * time.Minute

var errNativeRetrySessionFenced = errors.New("ACP session needs reconnection after unconfirmed native retry cancellation")

// Native retry notices never dispatch another prompt. One foreground RPC owns
// the wait and may ask that exact, still-current RPC to stop at the deadline.
type nativeRetryNotice struct {
	status         int
	message        string
	confirmedQuota bool
	at, notBefore  time.Time
}
type nativeRetryState struct {
	first, deadline time.Time
	latest          nativeRetryNotice
}

func nativeRetryWait(value string) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 || d > 24*time.Hour {
		return defaultNativeRetryWait
	}
	return d
}

func (s *nativeRetryState) observe(n nativeRetryNotice, budget time.Duration) {
	if s.first.IsZero() {
		s.first = n.at
		s.deadline = n.at.Add(budget)
	}
	if n.confirmedQuota || n.notBefore.After(s.deadline) {
		if n.at.Before(s.deadline) {
			s.deadline = n.at
		}
	}
	if s.latest.confirmedQuota {
		if n.status != 429 {
			return
		}
		n.confirmedQuota = true
	}
	// Keep a provider cooldown across repeated notices of the same kind of failure.
	if s.latest.status == n.status && s.latest.notBefore.After(n.notBefore) {
		n.notBefore = s.latest.notBefore
	}
	if s.latest.status != n.status && s.latest.notBefore.After(s.first.Add(budget)) && !n.confirmedQuota {
		return
	}
	s.latest = n
}

func openCodeNativeRetry(e AgentEvent, now time.Time) (nativeRetryNotice, bool) {
	if e.Type != streams.EventTypeSessionInfo {
		return nativeRetryNotice{}, false
	}
	v, _ := e.SessionMeta["opencode/retry"].(map[string]any)
	raw, _ := v["error"].(map[string]any)
	status := nativeRetryNumber(raw["status"])
	kind, _ := raw["type"].(string)
	if !openCodeRetryKindSupported(status, kind) {
		return nativeRetryNotice{}, false
	}
	message, _ := raw["message"].(string)
	n := nativeRetryNotice{status: int(status), message: nativeRetryMessage(message), at: now.UTC()}
	if ms := nativeRetryNumber(raw["retryAfterMs"]); ms > 0 && ms <= float64((365*24*time.Hour)/time.Millisecond) {
		n.notBefore = n.at.Add(time.Duration(ms) * time.Millisecond)
	}
	if status == 429 {
		n.applyOpenCodeQuotaEvidence(kind)
	}
	return n, true
}

func openCodeRetryKindSupported(status float64, kind string) bool {
	switch status {
	case 429:
		switch kind {
		case "provider.rate-limit", "provider.go-limit", "provider.free-limit", "provider.quota":
			return true
		}
	case 503:
		return kind == "provider.internal"
	}
	return false
}

func nativeRetryMessage(message string) string {
	if len(message) <= 8192 {
		if safe := streams.SanitizeProviderMessage(message); safe != "" {
			return safe
		}
	}
	return "Provider retry wait expired"
}

func (n *nativeRetryNotice) applyOpenCodeQuotaEvidence(kind string) {
	n.confirmedQuota = kind != "provider.rate-limit"
	evidence := routingerr.Classify(routingerr.Input{
		Phase: routingerr.PhasePromptSend, ProviderID: opencodeAgentID, Stderr: n.message, OccurredAt: n.at,
	})
	if evidence.Confidence != routingerr.ConfHigh {
		return
	}
	n.confirmedQuota = n.confirmedQuota || evidence.Code == routingerr.CodeQuotaLimited
	if evidence.ResetHint != nil && evidence.ResetHint.After(n.notBefore) {
		n.notBefore = *evidence.ResetHint
	}
}

func nativeRetryNumber(value any) float64 {
	switch n := value.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case json.Number:
		v, _ := n.Float64()
		return v
	default:
		return 0
	}
}

func nativeRetryProgress(e AgentEvent) bool {
	switch e.Type {
	case streams.EventTypeMessageChunk:
		return (e.Role == "" || e.Role == acpAssistantRole) && e.Text != "" && !e.ProviderDiagnosticCandidate
	case streams.EventTypeReasoning:
		return e.ReasoningText != ""
	case streams.EventTypeToolCall:
		return e.ToolCallID != ""
	default:
		return false
	}
}

func (a *Adapter) observeNativeRetry(e *AgentEvent, generation uint64, owned bool) {
	if a.dialect.nativeRetry == nil || !owned || e == nil || generation == 0 {
		return
	}
	t := a.currentPromptTurn()
	if t == nil || t.promptGeneration != generation {
		return
	}
	now := time.Now()
	notice, ok := a.dialect.nativeRetry(*e, now)
	progress := nativeRetryProgress(*e)
	if !ok && !progress {
		return
	}
	t.evidenceMu.Lock()
	if ok {
		t.nativeRetry.observe(notice, t.nativeRetryWait)
	} else {
		t.nativeRetry = nativeRetryState{}
	}
	t.evidenceMu.Unlock()
	select {
	case t.nativeRetryChanged <- struct{}{}:
	default:
	}
}

func (t *promptTurnState) retrySnapshot() nativeRetryState {
	t.evidenceMu.Lock()
	defer t.evidenceMu.Unlock()
	return t.nativeRetry
}

func (a *Adapter) settleNativeRetry(ctx context.Context, conn *sdk.ClientSideConnection, sessionID string, turn *promptTurnState, notice nativeRetryNotice) (*nativeRetryNotice, error) {
	// Do not convert a user cancellation or an already-settled request.
	select {
	case <-turn.abortCh:
		return nil, a.waitForPromptRPCAfterCancel(turn)
	case <-turn.rpcDone:
		return nil, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	default:
	}
	if !a.promptFailureTurnMatches(sessionID, turn, turn.promptGeneration) || !a.promptFailureConnectionUsable(conn, sessionID) {
		return nil, context.Canceled
	}
	cancelCtx, stop := context.WithTimeout(ctx, a.promptCancelTimeout())
	defer stop()
	if err := conn.Cancel(cancelCtx, sdk.CancelNotification{SessionId: sdk.SessionId(sessionID)}); err != nil {
		return nil, ErrTurnCancelNotAcknowledged
	}
	select {
	case <-turn.rpcDone:
		if turn.nativeRetryUserCancelled() {
			return nil, nil
		}
		return &notice, nil
	case <-turn.abortCh:
		return nil, a.waitForPromptRPCAfterCancel(turn)
	case <-cancelCtx.Done():
		return nil, ErrTurnCancelNotAcknowledged
	}
}

func (a *Adapter) newNativeRetryFailure(n nativeRetryNotice) *streams.ProviderError {
	provider, model := a.ProviderErrorContext()
	e := &streams.ProviderError{Source: streams.ProviderErrorSourceNativeRetryExhausted, ProviderID: provider, ModelID: model, Message: n.message, HTTPStatus: n.status, OccurredAt: n.at}
	if n.confirmedQuota && n.status == 429 {
		e.ErrorKind = routingerr.OpenCodeNativeQuotaErrorKind
	}
	if !n.notBefore.IsZero() {
		e.ResetAt = &n.notBefore
	}
	return e
}

func newNativeRetryWait() time.Duration { return nativeRetryWait(os.Getenv(nativeRetryWaitEnv)) }

func (a *Adapter) emitNativeRetryFailure(sessionID string, turn *promptTurnState, n nativeRetryNotice) {
	drained := a.syncNotifQueue()
	a.flushPromptQuotaNotice(turn, false)
	snapshot := a.continuationSafetySnapshot(turn)
	a.cancelAsyncTurnComplete(sessionID)
	a.cancelPromptEndToolCalls(sessionID)
	providerError := a.newNativeRetryFailure(n)
	event := AgentEvent{
		Type: streams.EventTypeError, SessionID: sessionID, PromptGeneration: turn.promptGeneration,
		Error: providerError.Message, ProviderError: providerError, ContinuationSafety: snapshot,
	}
	if !drained {
		// A missing notification boundary must not authorize prompt replay.
		event.ContinuationSafety = nil
	}
	a.sendUpdate(event)
}

func nativeRetryCancellationAcknowledged(err error, stopReason string) bool {
	if err == nil {
		return stopReason == string(sdk.StopReasonCancelled)
	}
	remote, ok := remotePromptRequestError(err)
	return ok && remote.Code == sdk.NewRequestCancelled(nil).Code
}

func (t *promptTurnState) nativeRetryUserCancelled() bool {
	if t.quotaNoticeCancelled.Load() {
		return true
	}
	select {
	case <-t.abortCh:
		return true
	default:
		return false
	}
}

func (a *Adapter) fenceNativeRetrySession(conn *sdk.ClientSideConnection, sessionID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acpConn == conn && a.sessionID == sessionID {
		a.nativeRetryFencedConn = conn
		a.nativeRetryFencedSessionID = sessionID
	}
}
