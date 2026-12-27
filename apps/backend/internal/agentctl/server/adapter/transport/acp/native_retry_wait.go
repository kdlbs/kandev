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
type nativeRetryObservation struct {
	notice  *nativeRetryNotice
	resumed bool
}
type nativeRetryState struct {
	first, deadline time.Time
	latest          nativeRetryNotice
	waiting         bool
}

func nativeRetryWait(value string) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil || d < 0 || d > 24*time.Hour {
		return defaultNativeRetryWait
	}
	return d
}

func (s *nativeRetryState) observe(n nativeRetryNotice, budget time.Duration) {
	s.waiting = true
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

func (s *nativeRetryState) resume() { s.waiting = false }

func (s nativeRetryState) activeDeadline() time.Time {
	if !s.waiting {
		return time.Time{}
	}
	return s.deadline
}

func openCodeNativeRetry(e AgentEvent, now time.Time) nativeRetryObservation {
	if e.Type != streams.EventTypeSessionInfo {
		return nativeRetryObservation{}
	}
	value, exists := e.SessionMeta["opencode/retry"]
	if !exists {
		return nativeRetryObservation{}
	}
	if value == nil {
		return nativeRetryObservation{resumed: true}
	}
	v, _ := value.(map[string]any)
	raw, _ := v["error"].(map[string]any)
	status := nativeRetryNumber(raw["status"])
	kind, _ := raw["type"].(string)
	if !openCodeRetryKindSupported(status, kind) {
		return nativeRetryObservation{}
	}
	message, _ := raw["message"].(string)
	n := nativeRetryNotice{status: int(status), message: nativeRetryMessage(message), at: now.UTC()}
	if ms := nativeRetryNumber(raw["retryAfterMs"]); ms > 0 && ms <= float64((365*24*time.Hour)/time.Millisecond) {
		n.notBefore = n.at.Add(time.Duration(ms) * time.Millisecond)
	}
	if status == 429 {
		n.applyOpenCodeQuotaEvidence(kind)
	}
	return nativeRetryObservation{notice: &n}
}

func openCodeSessionInfoMeta(meta map[string]any) map[string]any {
	retryValue, exists := meta["opencode/retry"]
	if !exists {
		return meta
	}
	projected := make(map[string]any, len(meta))
	for key, value := range meta {
		if key != "opencode/retry" {
			projected[key] = value
		}
	}
	if safeRetry, ok := openCodeRetryMeta(retryValue); ok {
		projected["opencode/retry"] = safeRetry
	}
	return projected
}

func openCodeRetryMeta(value any) (any, bool) {
	if value == nil {
		return nil, true
	}
	retry, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	safeRetry := make(map[string]any, 3)
	if attempt := nativeRetryNumber(retry["attempt"]); attempt > 0 {
		safeRetry["attempt"] = attempt
	}
	if nextRetryAt, ok := retry["nextRetryAt"].(string); ok {
		safeRetry["nextRetryAt"] = nextRetryAt
	}
	if raw, ok := retry["error"].(map[string]any); ok {
		safeError := openCodeRetryErrorMeta(raw)
		if len(safeError) > 0 {
			safeRetry["error"] = safeError
		}
	}
	return safeRetry, len(safeRetry) > 0
}

func openCodeRetryErrorMeta(raw map[string]any) map[string]any {
	safeError := make(map[string]any, 4)
	if status := nativeRetryNumber(raw["status"]); status == 429 || status == 503 {
		safeError["status"] = status
	}
	if kind, ok := raw["type"].(string); ok {
		safeError["type"] = kind
	}
	if message, ok := raw["message"].(string); ok {
		safeError["message"] = nativeRetryMessage(message)
	}
	if retryAfter := nativeRetryNumber(raw["retryAfterMs"]); retryAfter > 0 && retryAfter <= float64((365*24*time.Hour)/time.Millisecond) {
		safeError["retryAfterMs"] = retryAfter
	}
	return safeError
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
	observation := a.dialect.nativeRetry(*e, now)
	progress := nativeRetryProgress(*e)
	if observation.notice == nil && !observation.resumed && !progress {
		return
	}
	t.evidenceMu.Lock()
	if observation.notice != nil {
		t.nativeRetry.observe(*observation.notice, t.nativeRetryWait)
	} else {
		t.nativeRetry.resume()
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
	if done, err := a.nativeRetrySettlementState(ctx, conn, sessionID, turn); done {
		return nil, err
	}
	cancelCtx, stop := context.WithTimeout(ctx, a.promptCancelTimeout())
	defer stop()
	if !a.syncNotifQueueThenBounded(cancelCtx, a.promptCancelTimeout(), nil) {
		return nil, ErrTurnCancelNotAcknowledged
	}
	if done, err := a.nativeRetrySettlementState(cancelCtx, conn, sessionID, turn); done {
		if cancelCtx.Err() != nil {
			return nil, ErrTurnCancelNotAcknowledged
		}
		return nil, err
	}
	retry := turn.retrySnapshot()
	if retry.activeDeadline().IsZero() || time.Now().Before(retry.deadline) {
		return nil, nil
	}
	notice = retry.latest

	if err := a.dispatchNativeRetryCancel(cancelCtx, conn, sessionID); err != nil {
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
	case <-conn.Done():
		return nil, ErrTurnCancelNotAcknowledged
	case <-cancelCtx.Done():
		return nil, ErrTurnCancelNotAcknowledged
	}
}

func (a *Adapter) dispatchNativeRetryCancel(
	ctx context.Context,
	conn *sdk.ClientSideConnection,
	sessionID string,
) error {
	cancelSent := make(chan error, 1)
	go func() {
		cancelSent <- conn.Cancel(ctx, sdk.CancelNotification{SessionId: sdk.SessionId(sessionID)})
	}()
	select {
	case err := <-cancelSent:
		return err
	case <-conn.Done():
		return ErrTurnCancelNotAcknowledged
	case <-ctx.Done():
		return ErrTurnCancelNotAcknowledged
	}
}

func (a *Adapter) nativeRetrySettlementState(
	ctx context.Context,
	conn *sdk.ClientSideConnection,
	sessionID string,
	turn *promptTurnState,
) (bool, error) {
	if turn.nativeRetryUserCancelled() {
		return true, a.waitForPromptRPCAfterCancel(turn)
	}
	select {
	case <-turn.rpcDone:
		return true, nil
	case <-ctx.Done():
		return true, context.Cause(ctx)
	default:
	}
	if !a.promptFailureTurnMatches(sessionID, turn, turn.promptGeneration) || !a.promptFailureConnectionUsable(conn, sessionID) {
		return true, context.Canceled
	}
	return false, nil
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

func (a *Adapter) emitNativeRetryFailure(
	conn *sdk.ClientSideConnection,
	sessionID string,
	turn *promptTurnState,
	n nativeRetryNotice,
) {
	drained := a.syncNotifQueue()
	a.flushPromptQuotaNotice(turn, false)
	usage := a.promptUsageForTerminal(sessionID, nil, true)
	snapshot := a.continuationSafetySnapshot(turn)
	a.cancelAsyncTurnComplete(sessionID)
	a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
	a.cancelPromptEndToolCalls(sessionID)
	providerError := a.newNativeRetryFailure(n)
	event := AgentEvent{
		Type: streams.EventTypeError, SessionID: sessionID, PromptGeneration: turn.promptGeneration,
		Error: providerError.Message, ProviderError: providerError, ContinuationSafety: snapshot,
		Usage: usage,
		PromptFailureDisposition: a.promptFailureDisposition(
			conn, sessionID, turn, turn.promptGeneration, drained,
		),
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
