package acp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/coder/acp-go-sdk"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
	"go.opentelemetry.io/otel/attribute"
	"go.uber.org/zap"
)

const maxNativeAttachmentBytes int64 = 8 << 20

const cancelQueueDrainTimeout = 250 * time.Millisecond

// Prompt sends a prompt to the agent.
// If pending context is set (from SetPendingContext), it will be prepended to the message.
// Attachments (images) are converted to ACP ImageBlocks and included in the prompt.
// When the prompt completes, a complete event is emitted via the updates channel.
func (a *Adapter) Prompt(
	ctx context.Context,
	message string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	// A user prompt always targets the current session, so it is not pinned.
	return a.sendPrompt(ctx, message, attachments, "", promptGeneration, false, "")
}

// SupportsSteering reports whether this adapter can deliver a prompt into a turn
// that is still generating. It is the same negotiated advertisement that gates
// prompt handoff — the agent must accept a concurrent session/prompt.
func (a *Adapter) SupportsSteering() bool {
	return a.supportsPromptHandoff()
}

// PromptSteer delivers a prompt without waiting for the in-flight turn to end.
//
// It differs from Prompt in exactly one way: instead of blocking on the prompt
// gate until the current turn releases it (or a provider foreground-idle event
// attests a handoff), the operator's send is itself the handoff trigger. The
// predecessor's `session/prompt` stays open and the token transfers to this
// call, so two prompts briefly overlap on one ACP session with one logical
// owner — the arrangement ADR 0049 already built for the foreground-idle case.
//
// Delivery is opportunistic. Whether the agent folds this prompt into the
// running turn or runs it as the next turn is the agent's decision and is not
// advertised over the protocol, so both outcomes must be correct. See
// docs/specs/platform/requirements/mid-turn-steering.md.
func (a *Adapter) PromptSteer(
	ctx context.Context,
	message string,
	attachments []v1.MessageAttachment,
	promptGeneration uint64,
) error {
	return a.sendPrompt(ctx, message, attachments, "", promptGeneration, true, "")
}

// sendPrompt serializes session/prompt calls through promptGate and sends one
// prompt to the agent. When expectSession is non-empty the prompt is pinned to
// that session: if the adapter's active session changed (or the adapter closed)
// while this call waited on the gate, the prompt is dropped instead of being
// sent to whatever session is now current. This is the ScheduleWakeup path —
// a wakeup must reach the session it was scheduled for or not at all.
//
//nolint:cyclop,funlen // pre-existing complexity preserved from adapter.go file split
func (a *Adapter) sendPrompt(
	ctx context.Context,
	message string,
	attachments []v1.MessageAttachment,
	expectSession string,
	promptGeneration uint64,
	steer bool,
	syntheticReason string,
) error {
	// Validate attachments before a steer can transfer the generating turn.
	contentBlocks, contentErr := a.buildPromptContentBlocks(message, attachments)
	if contentErr != nil {
		return contentErr
	}
	humanPrompt := expectSession == ""
	promptCtx, turn := newPromptTurnState(
		ctx,
		promptGeneration,
		humanPrompt && a.supportsPromptHandoff() && promptGeneration != 0,
	)
	// A steer initiates the handoff itself rather than waiting for a provider
	// foreground-idle event. Best-effort by design: if there is no handoff-eligible
	// turn in flight (idle session, or a synthetic wakeup holding the gate), this
	// is a no-op and the call falls through to ordinary gate acquisition, which is
	// exactly the specified behavior for those cases.
	//
	// Guarded on a live context: beginSteerHandoff protects the predecessor's
	// background work and closes its handoff channel, which only pays off once a
	// successor actually acquires the gate. If ctx is already cancelled the
	// acquisition below will fail immediately, so triggering the handoff first
	// would strand that protection with no successor to clear it.
	if steer && humanPrompt && promptGeneration != 0 && a.supportsPromptHandoff() && ctx.Err() == nil {
		a.beginSteerHandoff()
	}
	if err := a.acquirePromptTurn(ctx, turn, humanPrompt); err != nil {
		return err
	}
	defer a.finishPromptTurn(turn)
	if b, ok := a.OpenCodePluginScheduledBinding(); ok && humanPrompt {
		if err := a.BeforeUserPrompt(ctx, b); err != nil {
			return err
		}
	}

	a.mu.Lock()
	conn := a.acpConn
	promptFrames := a.promptFrames
	sessionID := a.sessionID
	closed := a.closed
	// A pinned prompt that no longer matches the active session (or a closed
	// adapter) is dropped. Wakeup-pinned prompts are synthetic turns — they
	// must not consume pendingContext reserved for the next user prompt (e.g.
	// fork_session resume context).
	drop := expectSession != "" && (closed || sessionID != expectSession)
	fenced := conn != nil && a.nativeRetryFencedConn == conn && a.nativeRetryFencedSessionID == sessionID
	var pendingContext string
	if !drop && !fenced && expectSession == "" {
		pendingContext = a.pendingContext
		a.pendingContext = "" // Clear after use
	}
	a.mu.Unlock()

	if drop {
		a.logger.Info("dropping queued wakeup prompt: session changed or adapter closed before it ran",
			zap.String("scheduled_for", expectSession),
			zap.String("current_session", sessionID),
			zap.Bool("closed", closed))
		return nil
	}

	if fenced {
		return errNativeRetrySessionFenced
	}

	if conn == nil {
		return fmt.Errorf("adapter not initialized")
	}

	// Inject pending context if available (fork_session pattern)
	finalMessage := message
	if pendingContext != "" {
		finalMessage = pendingContext
		a.logger.Info("injecting resume context into prompt",
			zap.String("session_id", sessionID),
			zap.Int("context_length", len(pendingContext)))
	}
	if humanPrompt && pendingContext == "" && len(attachments) == 0 {
		tracker := a.configurationCommandForPrompt(sessionID, message, promptGeneration)
		turn.evidenceMu.Lock()
		turn.configurationCommand = tracker
		turn.evidenceMu.Unlock()
	}
	contextTurnToken := a.beginContextWindowTurn(sessionID, promptGeneration)
	if contextTurnToken != 0 {
		defer a.endContextWindowTurn(contextTurnToken)
	}
	a.beginPromptTurn(sessionID)
	// Every prompt-ending path must close the honest inspection window for a
	// launch whose provider ends delivery with this prompt. Success settles
	// before the complete event below; this covers error and cancel returns.
	defer func() {
		if !turn.outputCleanupQueued {
			a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
		}
	}()
	a.markPromptSentForSuggestion(turn)

	contentBlocks[0] = acp.TextBlock(finalMessage)

	// Start prompt span — notification spans become children via getPromptTraceCtx()
	traceCtx, promptSpan := shared.TraceProtocolRequest(
		promptCtx,
		shared.ProtocolACP,
		a.agentID,
		"prompt",
	)
	promptSpan.SetAttributes(
		attribute.String("session_id", sessionID),
		attribute.Int("prompt_length", len(finalMessage)),
		attribute.Int("image_count", len(attachments)),
	)
	a.setPromptTraceCtx(turn, traceCtx)

	// Clear the loading flag before sending the prompt.
	// If we're resuming a session, history replay is complete by the time we send a new prompt.
	a.mu.Lock()
	wasLoading := a.isLoadingSession
	a.isLoadingSession = false
	a.loadingSessionID = ""
	trackCopilotInterruption := a.activateCopilotInterruptionPromptIfLoadedLocked(sessionID, promptGeneration)
	a.mu.Unlock()

	if wasLoading {
		a.logger.Info("cleared session load suppression flag before sending new prompt",
			zap.String("session_id", sessionID))
	}
	if trackCopilotInterruption {
		defer a.finishCopilotInterruptionPrompt(sessionID, promptGeneration)
	}

	a.logger.Info("sending prompt",
		zap.String("session_id", sessionID),
		zap.Int("content_blocks", len(contentBlocks)),
		zap.Int("image_attachments", len(attachments)))

	var antigravityBoundary *antigravityOutcomeBoundary
	if expectSession == "" && !isAntigravityNonModelCommand(finalMessage) {
		antigravityBoundary = a.captureAntigravityOutcomeBoundary(sessionID)
	}

	var resp acp.PromptResponse
	var err error
	monitorReaderPrompt := a.beginClaudeMonitorPrompt(sessionID)
	defer a.endClaudeMonitorPrompt(sessionID, monitorReaderPrompt)
	if started := streams.PromptStarted(ctx); started != nil && promptFrames != nil {
		promptFrames.notifyNextPrompt(started)
	}
	go func() {
		defer close(turn.rpcDone)
		resp, err = conn.Prompt(traceCtx, acp.PromptRequest{
			SessionId: acp.SessionId(sessionID),
			Prompt:    contentBlocks,
		})
		a.logPromptRequestError(sessionID, err)
	}()

	var nativeRetryTimeout *nativeRetryNotice
	onRetryTimeout := func(n nativeRetryNotice) error {
		var waitErr error
		nativeRetryTimeout, waitErr = a.settleNativeRetry(traceCtx, conn, sessionID, turn, n)
		return waitErr
	}
	if waitErr := a.waitForPromptRPCAfterUserCancel(turn, sessionID, onRetryTimeout); waitErr != nil {
		if errors.Is(waitErr, ErrTurnCancelNotAcknowledged) {
			a.fenceNativeRetrySession(conn, sessionID)
			a.markQuotaNoticeSessionAmbiguous(sessionID)
			turn.endTurn(waitErr)
		}
		var providerErr *providerPromptError
		if errors.As(waitErr, &providerErr) && providerErr.rpcSettled && a.claimPromptTurnCompletion(turn) {
			a.syncNotifQueue()
			providerErr.usage = a.promptUsageForTerminal(sessionID, nil, true)
			a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
			a.cancelPromptEndToolCalls(sessionID)
		} else {
			a.queueAbandonedPromptCleanup(turn, sessionID)
		}
		promptSpan.RecordError(waitErr)
		promptSpan.End()
		a.clearPromptTraceCtx(turn)
		return waitErr
	}

	ownsCompletion := a.claimPromptTurnCompletion(turn)
	// Clear prompt context and end span regardless of outcome. A transferred
	// predecessor cannot clear the successor's trace.
	a.clearPromptTraceCtx(turn)
	stopReason := ""
	if err != nil {
		promptSpan.RecordError(a.promptErrorForTrace(err))
	} else {
		stopReason = string(resp.StopReason)
		promptSpan.SetAttributes(attribute.String("stop_reason", stopReason))
	}
	promptSpan.End()

	if !ownsCompletion {
		a.logger.Debug("suppressing completion from handed-off prompt RPC",
			zap.String("session_id", sessionID),
			zap.Uint64("prompt_generation", promptGeneration),
			zap.Error(a.promptErrorForTrace(err)))
		return nil
	}
	if nativeRetryTimeout != nil && nativeRetryCancellationAcknowledged(err, stopReason) &&
		!turn.nativeRetryUserCancelled() {
		a.emitNativeRetryFailure(conn, sessionID, turn, *nativeRetryTimeout)
		return nil
	}
	if err != nil && errors.Is(context.Cause(traceCtx), ErrTurnCancelNotAcknowledged) {
		// Cancel can reach the join deadline before this waiter does.
		return a.abandonCancelledPrompt(turn, sessionID)
	}
	if err != nil {
		// The SDK guarantees that notifications received before this prompt RPC
		// settles reached enqueueACPUpdate, but our worker processes them
		// asynchronously. Drain it before returning the error so a diagnostic
		// agent_message_chunk cannot be overtaken by the terminal failure event.
		notificationsDrained := a.syncNotifQueue()
		a.flushPromptQuotaNotice(turn, false)
		var failureUsage *streams.PromptUsage
		if !errors.Is(err, errPromptAbandonedAfterCancel) {
			failureUsage = a.promptUsageForTerminal(sessionID, nil, true)
		}
		// Cleanup removes launches that this snapshot must still report.
		storageContinuation := a.storageContinuationForError(turn, err)
		capacityContinuation := a.capacityContinuationSnapshot(turn, notificationsDrained)
		a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
		a.cancelPromptEndToolCalls(sessionID)
		if a.dialect.continuationError != nil && a.dialect.continuationError(err) {
			if a.dialect.continuationSupportForError != nil {
				if support := a.dialect.continuationSupportForError(err); support != "" {
					turn.evidenceMu.Lock()
					turn.continuationSupportOverride = support
					turn.evidenceMu.Unlock()
				}
			}
			// Recognized interruptions follow queued output regardless of continuation eligibility.
			snapshot := a.continuationSafetySnapshot(turn)
			a.cancelAsyncTurnComplete(sessionID)
			failure := AgentEvent{Type: streams.EventTypeError, SessionID: sessionID,
				PromptGeneration: promptGeneration, Error: "peer disconnected before response", ContinuationSafety: snapshot,
				Data: promptTerminalEventData(syntheticReason, nil), Usage: failureUsage,
			}
			if snapshot != nil {
				failure.PromptFailureDisposition = a.promptFailureDisposition(
					conn, sessionID, turn, promptGeneration, notificationsDrained,
				)
			}
			a.sendUpdate(failure)
			return nil
		}
		normalizedErr := normalizePromptErrorAfterCancel(traceCtx, err)
		disposition := a.promptFailureDisposition(
			conn, sessionID, turn, promptGeneration, notificationsDrained,
		)
		if a.sendCursorPromptStreamClosedFailure(
			sessionID, promptGeneration, turn, disposition, normalizedErr, syntheticReason, failureUsage,
		) {
			return nil
		}
		if providerError, ok := a.antigravityPromptProviderError(normalizedErr); ok && disposition != "" {
			a.sendRetainedPromptError(
				sessionID, promptGeneration, capacityContinuation, nil, disposition, providerError, syntheticReason, failureUsage,
			)
			return nil
		}
		if a.agentID == codexAgentID &&
			!errors.Is(normalizedErr, errPromptAbandonedAfterCancel) &&
			isGenericCodexPromptError(err) {
			if providerError, ok := turn.codexUsageLimitFailure(); ok {
				// Retention requires the peer's response, not just quota stream
				// evidence: a local deadline or undecodable reply can follow the
				// same notifications. Preserve the richer quota diagnostic on
				// the conservative failure path when provenance is absent.
				_, remote := remotePromptRequestError(normalizedErr)
				if remote && disposition != "" {
					mergeAllowlistedProviderErrorMetadata(providerError, err, a.agentID, "")
					a.sendRetainedPromptError(
						sessionID, promptGeneration, capacityContinuation, nil, disposition, providerError, syntheticReason,
						failureUsage,
					)
					return nil
				}
				return &providerPromptError{ProviderError: *providerError, cause: normalizedErr, usage: failureUsage}
			}
		}
		if providerError, ok := a.retainedACPApplicationError(normalizedErr); ok && disposition != "" {
			a.sendRetainedPromptError(
				sessionID, promptGeneration, capacityContinuation, storageContinuation, disposition, providerError,
				syntheticReason, failureUsage,
			)
			return nil
		}
		if failureUsage != nil {
			return &promptUsageError{cause: normalizedErr, usage: failureUsage}
		}
		return normalizedErr
	}

	// Drain queued ACP notifications before running post-prompt cleanup and
	// the complete event. The worker (now async) may still hold final frames
	// the agent emitted right before its prompt response — the final text
	// chunk, the terminal monitor_end tool_call_update, the registration
	// frame for a Monitor whose events haven't yet been routed. Without this
	// barrier, cancelPromptEndToolCalls could race the worker for active tool
	// and Monitor state. A Monitor that has not registered yet cannot receive
	// later monitor_event text frames. The complete event could also outrun the final text chunk,
	//     so the downstream buffer flush yields empty and the turn persists as
	//     had_output=false even when the agent did produce text.
	notificationsDrained := a.syncNotifQueue()
	if notificationsDrained && stopReason == string(acp.StopReasonCancelled) {
		a.settleCursorShellWatchesForCancelledPrompt(sessionID, promptGeneration)
	}
	a.settleClaudeSubagents(sessionID, promptGeneration, stopReason, a.promptTurnWasHandedOff(turn))

	// Settle any tool calls still in-flight (e.g. a denied permission leaves the
	// tool_call without a terminal status update from the agent).
	continuationSafety := a.continuationSafetySnapshot(turn)
	capacityContinuation := a.capacityContinuationSnapshot(turn, notificationsDrained)
	// Retained launches whose provider ends delivery with this prompt become
	// unknown before the generic sweep: no later terminal frame can arrive, so
	// they must neither be reported as cancelled nor keep fencing new prompts.
	a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
	a.settlePromptEndToolCalls(sessionID, stopReason)

	// Drop any Cursor `cursor/task` metadata for this session that never matched
	// a subagent tool_call this turn.
	a.sweepCursorTaskMetaOnPromptEnd(sessionID, promptGeneration)

	if antigravityBoundary != nil {
		failure, unverified := a.checkAntigravityOutcome(antigravityBoundary, stopReason)
		if failure == nil && unverified != "" {
			failure = a.antigravityOutcomeUnverifiedFailure(unverified)
		}
		if failure != nil {
			if notificationsDrained && context.Cause(traceCtx) == nil {
				a.confirmAntigravityWarning(turn, failure)
			}
			a.logger.Info("antigravity prompt ended with a current-turn failure",
				zap.String("session_id", sessionID),
				zap.Uint64("prompt_generation", promptGeneration),
				zap.String("routing_code", string(failure.code)))
			a.cancelAsyncTurnComplete(sessionID)
			a.sendUpdate(AgentEvent{
				Type:               streams.EventTypeError,
				SessionID:          sessionID,
				PromptGeneration:   promptGeneration,
				Error:              failure.message,
				Data:               promptTerminalEventData(syntheticReason, nil),
				ContinuationSafety: continuationSafety,
				PromptFailureDisposition: a.promptFailureDisposition(
					conn, sessionID, turn, promptGeneration, notificationsDrained,
				),
				ProviderError: failure.providerError,
				Usage:         a.promptUsageForTerminal(sessionID, &resp, true),
			})
			return nil
		}
	}

	if cursorRetriable, safeMessage, occurredAt, identityComplete := turn.cursorRetriableFailureDetails(); cursorRetriable {
		a.logger.Info("cursor prompt ended with retriable provider-error evidence",
			zap.String("session_id", sessionID),
			zap.Uint64("prompt_generation", promptGeneration))
		disposition := a.promptFailureDisposition(conn, sessionID, turn, promptGeneration, notificationsDrained)
		a.sendCursorTransportFailure(
			sessionID, promptGeneration, continuationSafety, disposition, safeMessage, occurredAt, identityComplete,
			syntheticReason, a.promptUsageForTerminal(sessionID, &resp, true),
		)
		return nil
	}

	if a.agentID == codexAgentID && turn.codexCapacityFailure() {
		const safeMessage = codexModelCapacityErrorMessage
		a.logger.Info("codex prompt ended with model-capacity evidence",
			zap.String("session_id", sessionID),
			zap.Uint64("prompt_generation", promptGeneration))
		a.cancelAsyncTurnComplete(sessionID)
		a.sendUpdate(AgentEvent{
			Type:                 streams.EventTypeError,
			SessionID:            sessionID,
			PromptGeneration:     promptGeneration,
			Error:                safeMessage,
			Data:                 promptTerminalEventData(syntheticReason, nil),
			CapacityContinuation: capacityContinuation,
			PromptFailureDisposition: a.promptFailureDisposition(
				conn, sessionID, turn, promptGeneration, notificationsDrained,
			),
			ProviderError: &streams.ProviderError{
				Source:     streams.ProviderErrorSourceCodexACP,
				ProviderID: codexAgentID,
				Message:    safeMessage,
				OccurredAt: time.Now().UTC(),
			},
			Usage: a.promptUsageForTerminal(sessionID, &resp, true),
		})
		return nil
	}

	acceptQuotaNotice := notificationsDrained && stopReason == string(acp.StopReasonEndTurn) && context.Cause(traceCtx) == nil
	if diagnostic := a.flushPromptQuotaNotice(turn, acceptQuotaNotice); diagnostic != nil {
		return a.reportQuotaNotice(traceCtx, sessionID, promptGeneration, diagnostic, &resp)
	}

	// Emit complete event via the stream, including the StopReason from the agent.
	a.logger.Debug("emitting complete event after prompt",
		zap.String("session_id", sessionID),
		zap.String("stop_reason", stopReason))
	a.cancelAsyncTurnComplete(sessionID)
	usage := a.promptUsageForTerminal(sessionID, &resp, false)
	var configurationResult *streams.ConfigurationCommandResult
	if stopReason == string(acp.StopReasonEndTurn) {
		configurationResult = a.configurationCommandResult(turn, sessionID)
	}
	a.sendUpdate(AgentEvent{
		Type:                       streams.EventTypeComplete,
		SessionID:                  sessionID,
		PromptGeneration:           promptGeneration,
		Data:                       promptTerminalEventData(syntheticReason, map[string]any{"stop_reason": stopReason}),
		ConfigurationCommandResult: configurationResult,
		ReplyDisposition:           a.dialect.replyDispositionFor(stopReason, resp.Meta),
		Usage:                      usage,
	})

	return nil
}

func (a *Adapter) usageLifecycleEvidence() string {
	a.mu.RLock()
	loading := a.isLoadingSession
	a.mu.RUnlock()
	if loading {
		return "restore"
	}
	return "live"
}

// fallbackUsageForNilTypedUsage synthesizes a usage frame from
// context-window-occupancy growth for an adapter that reported no typed
// per-turn usage at all (extractUsage found nothing recognizable). It
// fires on nonnegative context growth or a provider-reported cost sample —
// whichever is present — matching the pre-existing contract other callers
// (e.g. the steering handoff path, which reports usage via cumulative
// context growth alone with no cost) already depend on. It only ever
// carries InputTokens: this adapter shape has no way to observe output
// tokens, so OutputTokens is left at its zero value and Estimated=true is
// the signal downstream must use to treat the whole row, including that
// zero, as approximate rather than measured (see streams.PromptUsage's
// doc comment).
func fallbackUsageForNilTypedUsage(delta, costSubcents int64, costPresent bool) *streams.PromptUsage {
	if delta <= 0 && !costPresent {
		return nil
	}
	return &streams.PromptUsage{
		InputTokens:                  delta,
		Estimated:                    true,
		ProviderReportedCostSubcents: costSubcents,
		ProviderReportedCostPresent:  costPresent,
	}
}

// supportsPromptHandoff reports whether this adapter's connected agent may have
// its in-flight prompt handed off to a human successor. Gated on the negotiated
// prompt-queueing advertisement rather than the agent's id, per ADR 0049's
// rejection of a central agent-name whitelist.
func (a *Adapter) supportsPromptHandoff() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.promptQueueing
}

func normalizePromptErrorAfterCancel(promptCtx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(context.Cause(promptCtx), ErrTurnCancelNotAcknowledged) {
		return errPromptAbandonedAfterCancel
	}
	return err
}

func isGenericCodexPromptError(err error) bool {
	var requestErr *acp.RequestError
	return errors.As(err, &requestErr) && requestErr != nil &&
		requestErr.Code == -32603 && requestErr.Message == "Internal error"
}

func (a *Adapter) buildPromptContentBlocks(message string, attachments []v1.MessageAttachment) ([]acp.ContentBlock, error) {
	contentBlocks := []acp.ContentBlock{acp.TextBlock(message)}

	for _, att := range attachments {
		if att.AttachmentID != "" && att.Data == "" {
			block, err := a.materializedAttachmentBlock(att)
			if err != nil {
				return nil, err
			}
			contentBlocks = append(contentBlocks, block)
			continue
		}
		if att.DeliveryMode == "path" {
			saved, saveErr := a.attachMgr.SaveAttachments([]v1.MessageAttachment{att})
			if saveErr != nil || len(saved) == 0 {
				a.logger.Warn("failed to save path-mode attachment to workspace",
					zap.String("name", att.Name), zap.Error(saveErr))
				contentBlocks = append(contentBlocks, buildAttachmentFallbackBlock(att))
				continue
			}
			contentBlocks = append(contentBlocks, acp.TextBlock(shared.BuildAttachmentPrompt(saved, true)))
			continue
		}
		switch att.Type {
		case contentTypeImage:
			contentBlocks = append(contentBlocks, acp.ImageBlock(att.Data, att.MimeType))
		case contentTypeAudio:
			contentBlocks = append(contentBlocks, acp.AudioBlock(att.Data, att.MimeType))
		case contentTypeResource:
			if a.capabilities.PromptCapabilities.EmbeddedContext {
				contentBlocks = append(contentBlocks, buildResourceBlock(att))
			} else {
				// Agent doesn't support embedded resources — save to workspace and reference in text.
				saved, saveErr := a.attachMgr.SaveAttachments([]v1.MessageAttachment{att})
				if saveErr != nil || len(saved) == 0 {
					a.logger.Warn("failed to save attachment to workspace, falling back to resource block",
						zap.String("name", att.Name), zap.Error(saveErr))
					contentBlocks = append(contentBlocks, buildResourceBlock(att))
				} else {
					contentBlocks = append(contentBlocks, acp.TextBlock(shared.BuildAttachmentPrompt(saved, false)))
				}
			}
		}
	}

	return contentBlocks, nil
}

func (a *Adapter) materializedAttachmentBlock(att v1.MessageAttachment) (acp.ContentBlock, error) {
	unavailable := fmt.Errorf("attachment %q could not be loaded for delivery", att.AttachmentID)
	if a.attachMgr == nil {
		return acp.ContentBlock{}, unavailable
	}
	saved, err := a.attachMgr.SaveAttachments([]v1.MessageAttachment{att})
	if err != nil || len(saved) == 0 {
		return acp.ContentBlock{}, unavailable
	}
	file, err := os.Open(saved[0].AbsPath)
	if err != nil {
		return acp.ContentBlock{}, unavailable
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return acp.ContentBlock{}, unavailable
	}
	if att.DeliveryMode == "path" || info.Size() > maxNativeAttachmentBytes ||
		(att.Type == contentTypeResource && !a.capabilities.PromptCapabilities.EmbeddedContext) {
		return acp.TextBlock(shared.BuildAttachmentPrompt(saved, att.DeliveryMode == "path")), nil
	}
	data, err := io.ReadAll(io.LimitReader(file, maxNativeAttachmentBytes+1))
	if err != nil {
		return acp.ContentBlock{}, unavailable
	}
	if int64(len(data)) != info.Size() {
		return acp.ContentBlock{}, unavailable
	}
	att.Data = base64.StdEncoding.EncodeToString(data)
	return buildNativeAttachmentBlock(att)
}

func buildNativeAttachmentBlock(att v1.MessageAttachment) (acp.ContentBlock, error) {
	switch att.Type {
	case contentTypeImage:
		return acp.ImageBlock(att.Data, att.MimeType), nil
	case contentTypeAudio:
		return acp.AudioBlock(att.Data, att.MimeType), nil
	case contentTypeResource:
		return buildResourceBlock(att), nil
	default:
		return acp.ContentBlock{}, fmt.Errorf("attachment %q has unsupported type %q", att.AttachmentID, att.Type)
	}
}

func buildAttachmentFallbackBlock(att v1.MessageAttachment) acp.ContentBlock {
	switch att.Type {
	case contentTypeImage:
		return acp.ImageBlock(att.Data, att.MimeType)
	case contentTypeAudio:
		return acp.AudioBlock(att.Data, att.MimeType)
	case contentTypeResource:
		return buildResourceBlock(att)
	default:
		return acp.TextBlock("The user attached a file, but Kandev could not save it to the workspace.")
	}
}

// fireWakeup is invoked by wakeupScheduler when a ScheduleWakeup timer
// elapses. It issues a synthetic session/prompt so the upstream
// @agentclientprotocol/claude-agent-acp bridge drains the SDK's queued wakeup
// turn and emits visible ACP frames. The session must still match (the user
// hasn't started a fresh session) and the adapter must not be closed.
//
// Prompt serialization: the synthetic prompt goes through sendPrompt, which
// gates on promptGate so only one session/prompt is in flight at a time. If a
// user prompt is already running the wakeup waits behind it rather than racing
// it — two concurrent conn.Prompt() calls would let the bridge return each
// prompt's stop_reason against the wrong turn, shifting chat turns one prompt
// behind. Because the wakeup can wait, the session is re-validated inside
// sendPrompt (via the pinned expectSession argument): if a NewSession/LoadSession
// changed the active session while the wakeup queued, it is dropped instead of
// being injected into the new session.
func (a *Adapter) fireWakeup(sessionID, prompt string) {
	a.mu.RLock()
	closed := a.closed
	currentSession := a.sessionID
	a.mu.RUnlock()

	if closed {
		a.logger.Debug("skipping wakeup fire: adapter closed",
			zap.String("session_id", sessionID))
		return
	}
	if currentSession != sessionID {
		a.logger.Info("skipping wakeup fire: session changed",
			zap.String("scheduled_for", sessionID),
			zap.String("current", currentSession))
		return
	}
	if a.wakeupHoldPausedForSession(sessionID) {
		a.reportNativeWakeupHoldBlocked(sessionID)
		return
	}

	a.logger.Info("injecting synthetic wakeup prompt",
		zap.String("session_id", sessionID),
		zap.Int("prompt_len", len(prompt)))

	go func() {
		// Derive from lifetimeCtx so a concurrent Close aborts the in-flight
		// prompt instead of letting it run against a dead subprocess.
		ctx, cancel := context.WithTimeout(a.lifetimeCtx, wakeupPromptTimeout)
		defer cancel()
		if a.wakeupHoldPausedForSession(sessionID) {
			a.reportNativeWakeupHoldBlocked(sessionID)
			return
		}
		// Pin to the scheduled session: if the active session changed while this
		// wakeup waited on the prompt gate, sendPrompt drops it.
		// Never a steer: a synthetic wakeup must stay serialized behind the owning
		// prompt and must not consume a handoff meant for a human successor.
		if err := a.sendPrompt(ctx, prompt, nil, sessionID, 0, false, streams.SyntheticReasonScheduleWakeup); err != nil {
			a.logger.Error("synthetic wakeup prompt failed",
				zap.String("session_id", sessionID),
				zap.Error(err))
		}
	}()
}

// handleWakeupEvent inspects a tool-call meta + rawInput pair, accumulates
// pending state per toolCallID, and schedules a wakeup once both the prompt
// and scheduledFor timestamp are known. terminal=true means the tool call has
// reached a terminal state, so any pending entry should be cleaned up.
func (a *Adapter) handleWakeupEvent(sessionID, toolCallID string, meta any, rawInput any, terminal bool) {
	if toolCallID == "" {
		return
	}

	scheduledForMs, isWakeup := extractScheduleWakeup(meta)

	a.mu.Lock()
	pw, tracked := a.pendingWakeups[toolCallID]
	if !tracked {
		if !isWakeup {
			a.mu.Unlock()
			return
		}
		pw = &pendingWakeup{}
		a.pendingWakeups[toolCallID] = pw
	}

	if scheduledForMs > 0 {
		pw.scheduledForMs = scheduledForMs
	}
	if prompt, ok := extractWakeupPrompt(rawInput); ok {
		pw.prompt = prompt
	}

	prompt := pw.prompt
	stamp := pw.scheduledForMs
	if (prompt != "" && stamp > 0) || terminal {
		delete(a.pendingWakeups, toolCallID)
	}
	a.mu.Unlock()

	if prompt != "" && stamp > 0 {
		a.wakeup.schedule(sessionID, prompt, stamp)
	}
}

// Cancel cancels the current operation.
// Per ACP spec, the client must immediately mark non-finished tool calls as cancelled.
func (a *Adapter) Cancel(ctx context.Context) error {
	_, err := a.CancelWithEvidence(ctx)
	return err
}

func (a *Adapter) CancelWithEvidence(ctx context.Context) (bool, error) {
	if b, ok := a.OpenCodePluginScheduledBinding(); ok && a.currentPromptTurn() == nil {
		if a.OpenCodePluginScheduledTurnActive() {
			if handled, err := a.InterruptAutomatic(ctx, b); handled {
				return err == nil, err
			}
		} else if handled, err := a.cancelUnpromptedOpenCode(ctx, b); handled {
			return err == nil, err
		}
	}
	a.mu.RLock()
	conn := a.acpConn
	sessionID := a.sessionID
	a.mu.RUnlock()

	if conn == nil {
		return false, fmt.Errorf("adapter not initialized")
	}

	ctx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.agentID, "cancel")
	defer span.End()
	span.SetAttributes(attribute.String("session_id", sessionID))

	a.logger.Info("cancelling session", zap.String("session_id", sessionID))

	if turn := a.currentPromptTurn(); turn != nil {
		turn.quotaNoticeCancelled.Store(true)
	}
	stopped := a.currentPromptTurn()
	cancelErr := conn.Cancel(ctx, acp.CancelNotification{
		SessionId: acp.SessionId(sessionID),
	})
	a.waitForCancelCleanup(ctx, sessionID, stopped)
	if cancelErr != nil {
		span.RecordError(cancelErr)
		// Still wake the in-flight prompt waiter so sendPrompt can exit within
		// promptCancelJoinTimeout rather than blocking the gate forever. The
		// timeout branch in waitForPromptRPCAfterUserCancel will cancel
		// promptCtx if the agent never acknowledges.
		a.signalPromptTurnAbort()
		return false, cancelErr
	}

	turn := a.signalPromptTurnAbort()
	if err := a.waitForPromptRPCAfterCancel(turn); err != nil {
		span.RecordError(err)
		a.logger.Warn("session/cancel sent but in-flight prompt did not end",
			zap.String("session_id", sessionID),
			zap.Error(err))
		return false, err
	}

	a.logger.Info("cancel acknowledged by in-flight prompt",
		zap.String("session_id", sessionID))
	return false, nil
}

func (a *Adapter) waitForCancelCleanup(ctx context.Context, sessionID string, stopped *promptTurnState) {
	drained := a.syncNotifQueueThenBounded(ctx, cancelQueueDrainTimeout, func() {
		keep := a.successorGeneration(stopped)
		a.retireAllUnverifiedOpenCodeBackgroundLaunches(sessionID, keep)
		a.settleActiveToolCalls(sessionID, false, keep, toolStatusCancelled)
	})
	if !drained {
		a.logger.Warn("cancellation cleanup remains queued behind ACP notifications",
			zap.String("session_id", sessionID))
	}
}

// successorGeneration returns the generation of a prompt that started after
// stopped, or zero. Delayed cleanup must not touch the calls of that prompt.
func (a *Adapter) successorGeneration(stopped *promptTurnState) uint64 {
	if current := a.currentPromptTurn(); current != nil && current != stopped {
		return current.promptGeneration
	}
	return 0
}

// prepareSessionCancel settles launches whose provider ends delivery with the
// session. It runs before the generic cancel sweep so an identified launch
// becomes unknown instead of a cancelled tool with running background work.
func (a *Adapter) prepareSessionCancel(sessionID string) {
	a.settleUnverifiedOpenCodeBackgroundWork(sessionID)
}

// cancelActiveToolCalls cancels ordinary in-flight calls and retains entries
// whose provider can still deliver authoritative terminal evidence.
//
// Monitor tool calls are intentionally skipped by prompt-end cleanup — their
// watches outlive foreground turns. Explicit terminal evidence or replay after
// process replacement owns their terminal transition. Without this skip a
// foreground boundary would cancel a still-running watch.
//
// Subagent (Task) tool calls are also preserved: the Claude Agent SDK can
// return session/prompt with stop_reason while the subagent is still running
// (anthropics/claude-code#47936). Cancelling the card here would mark it
// terminated even though the SDK keeps streaming its real tool_call_update
// when the subagent finishes seconds later. Leaving the entry in
// activeToolCalls lets that authoritative terminal update land naturally.
func (a *Adapter) cancelActiveToolCalls(sessionID string) {
	a.settleActiveToolCalls(sessionID, false, 0, toolStatusCancelled)
}

// cancelPromptEndToolCalls preserves background work inherited from a
// handed-off predecessor. Explicit cancellation also preserves work with an
// exact terminal binding while cancelling ordinary active calls.
func (a *Adapter) cancelPromptEndToolCalls(sessionID string) {
	a.settleActiveToolCalls(sessionID, true, 0, toolStatusCancelled)
}

// settlePromptEndToolCalls finishes the calls left open by a prompt that the
// agent answered. After end_turn the agent reports no failure, so they complete.
func (a *Adapter) settlePromptEndToolCalls(sessionID, stopReason string) {
	status := toolStatusCancelled
	if stopReason == string(acp.StopReasonEndTurn) {
		status = toolStatusComplete
	}
	a.settleActiveToolCalls(sessionID, true, 0, status)
}

// dropSettledPermissionToolNamesLocked keeps permission names only for the
// calls of this session that stay open. Callers hold a.mu.
func (a *Adapter) dropSettledPermissionToolNamesLocked(sessionID string, open map[string]*streams.NormalizedPayload) {
	for key := range a.antigravityPermissionToolNames {
		if key.sessionID != sessionID {
			continue
		}
		if _, preserve := open[key.toolCallID]; !preserve {
			delete(a.antigravityPermissionToolNames, key)
		}
	}
}

// toolCallOutlivesPromptLocked reports whether the work of a call can still
// deliver its own result. Callers hold a.mu.
func (a *Adapter) toolCallOutlivesPromptLocked(toolCallID string, payload *streams.NormalizedPayload) bool {
	// A completed detached shell keeps its exact binding so the qualified
	// bridge's later tool-scoped exit can settle the workload.
	if a.preservesVerifiedClaudeBackgroundShell(payload) && payload.BackgroundWork().WorkID == toolCallID {
		return true
	}
	if payload != nil && payload.Kind() == streams.ToolKindSubagentTask {
		return true
	}
	return a.toolCallHasActiveOpenCodeChildLocked(toolCallID)
}

func (a *Adapter) settleActiveToolCalls(
	sessionID string,
	preserveHandoff bool,
	successor uint64,
	status string,
) {
	a.mu.Lock()
	if !preserveHandoff {
		a.clearPromptHandoffToolTrackingLocked()
	}
	monitorToolCallIDs := make(map[string]bool)
	for _, tcID := range a.activeMonitors[sessionID] {
		monitorToolCallIDs[tcID] = true
	}
	type cancelledToolCall struct {
		payload        *streams.NormalizedPayload
		backgroundWork *streams.WorkloadRunObservation
	}
	toCancel := make(map[string]cancelledToolCall)
	preserved := make(map[string]*streams.NormalizedPayload)
	for tcID, payload := range a.activeToolCalls {
		kept := successor != 0 && a.toolCallGenerations[tcID] == successor ||
			preserveHandoff && a.isPromptHandoffToolProtectedLocked(tcID) ||
			monitorToolCallIDs[tcID] ||
			a.toolCallOutlivesPromptLocked(tcID, payload)
		if kept {
			preserved[tcID] = payload
			continue
		}
		backgroundWork := a.endUnconfirmedClaudeBackgroundShellLocked(payload, tcID)
		toCancel[tcID] = cancelledToolCall{payload: payload, backgroundWork: backgroundWork}
		a.retireCancelledToolCallLocked(sessionID, tcID, payload)
		a.forgetPromptHandoffToolLocked(tcID)
	}
	a.activeToolCalls = preserved
	var idleReader *claudeMonitorCompletionReader
	if state := a.claudeMonitorReaders[sessionID]; state != nil && len(toCancel) > 0 {
		for toolCallID := range toCancel {
			delete(state.launches, toolCallID)
		}
		idleReader = a.releaseIdleClaudeMonitorReaderLocked(sessionID, state)
	}
	a.dropSettledPermissionToolNamesLocked(sessionID, preserved)
	a.mu.Unlock()
	if idleReader != nil {
		_ = idleReader.Close()
	}

	for toolCallID, cancelled := range toCancel {
		a.logger.Debug("settling active tool call",
			zap.String("status", status),
			zap.String("session_id", sessionID),
			zap.String("tool_call_id", toolCallID))
		a.sendUpdate(AgentEvent{
			Type:              streams.EventTypeToolUpdate,
			SessionID:         sessionID,
			ToolCallID:        toolCallID,
			ToolStatus:        status,
			NormalizedPayload: cancelled.payload,
			BackgroundWork:    cancelled.backgroundWork,
		})
	}
}

func (a *Adapter) protectActiveBackgroundWorkForHandoff(sessionID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if sessionID != "" && a.sessionID == sessionID {
		a.quotaNoticeAmbiguousSessionID = sessionID
	}

	for toolCallID, payload := range a.activeToolCalls {
		if payload != nil && payload.IsActiveBackgroundWork() {
			a.handoffProtectedToolCalls[toolCallID] = struct{}{}
		}
	}
	for _, toolCallID := range a.activeMonitors[sessionID] {
		a.handoffProtectedToolCalls[toolCallID] = struct{}{}
	}

	// Include nested children that were already live at the handoff boundary.
	// Children arriving later inherit protection in trackToolCallLineage.
	for changed := true; changed; {
		changed = false
		for toolCallID, parentToolCallID := range a.toolCallParents {
			if _, parentProtected := a.handoffProtectedToolCalls[parentToolCallID]; !parentProtected {
				continue
			}
			if _, alreadyProtected := a.handoffProtectedToolCalls[toolCallID]; alreadyProtected {
				continue
			}
			a.handoffProtectedToolCalls[toolCallID] = struct{}{}
			changed = true
		}
	}
}

func (a *Adapter) trackToolCallLineage(toolCallID, parentToolCallID string) {
	if toolCallID == "" || parentToolCallID == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.toolCallParents[toolCallID] = parentToolCallID
	if _, protected := a.handoffProtectedToolCalls[parentToolCallID]; protected {
		a.handoffProtectedToolCalls[toolCallID] = struct{}{}
	}
}

func (a *Adapter) toolCallHasActiveOpenCodeChildLocked(toolCallID string) bool {
	if a.openCodeChildren == nil {
		return false
	}
	seen := make(map[string]struct{}, 4)
	current := toolCallID
	for current != "" {
		if _, cycle := seen[current]; cycle {
			return false
		}
		seen[current] = struct{}{}
		parent := a.toolCallParents[current]
		if parent == "" {
			return false
		}
		for _, child := range a.openCodeChildren.children {
			if child.cardID == parent && child.active && !child.terminal {
				return true
			}
		}
		current = parent
	}
	return false
}

func (a *Adapter) isPromptHandoffToolProtectedLocked(toolCallID string) bool {
	_, protected := a.handoffProtectedToolCalls[toolCallID]
	return protected
}

func (a *Adapter) forgetPromptHandoffToolLocked(toolCallID string) {
	delete(a.toolCallParents, toolCallID)
	delete(a.handoffProtectedToolCalls, toolCallID)
}

func (a *Adapter) clearPromptHandoffToolTrackingLocked() {
	clear(a.toolCallParents)
	clear(a.handoffProtectedToolCalls)
}
