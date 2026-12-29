package acpv2

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"time"

	acp "github.com/coder/acp-go-sdk"
	wire "github.com/coder/acp-go-sdk/experimental/v2"
	legacy "github.com/kandev/kandev/internal/agentctl/server/adapter/transport/acp"
	"github.com/kandev/kandev/internal/agentctl/server/adapter/transport/shared"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	v1 "github.com/kandev/kandev/pkg/api/v1"
)

type promptTurn struct {
	foregroundTurn
	backgroundActivity   string
	session              wire.SessionID
	submissionID         string
	generation           uint64
	ctx                  context.Context
	cancel               context.CancelFunc
	started              chan struct{}
	done                 chan struct{}
	result               error
	contextTurnToken     uint64
	configurationCommand *configurationCommandTracker
	configurationResult  *streams.ConfigurationCommandResult
	providerError        *streams.ProviderError
	idleMeta             json.RawMessage
	codexModelConflict   bool
	codexModel           string
	openCalls            []openToolCall
	tokens               *turnTokenUsage
}

type admittedPrompt struct {
	adapter           *Adapter
	turn              *promptTurn
	blocks            []wire.ContentBlock
	releaseForeground func()
	started           atomic.Bool
	cleanupOnce       sync.Once
}

func (p *admittedPrompt) abort() {
	if p == nil {
		return
	}
	p.cleanup()
}

func (p *admittedPrompt) cleanup() {
	if p == nil || p.adapter == nil || p.turn == nil {
		return
	}
	p.cleanupOnce.Do(func() {
		p.turn.cancel()
		a := p.adapter
		a.mu.Lock()
		if a.turn == p.turn {
			a.turn = nil
		}
		a.mu.Unlock()
		if !p.started.Load() {
			select {
			case <-p.turn.done:
			default:
				close(p.turn.done)
			}
		}
		if p.releaseForeground != nil {
			p.releaseForeground()
		}
	})
}

func (p *admittedPrompt) run(ctx context.Context) error {
	if p == nil || p.adapter == nil || p.turn == nil {
		return errors.New("ACP v2 prompt admission is unavailable")
	}
	if !p.started.CompareAndSwap(false, true) {
		return errors.New("ACP v2 prompt admission was already started")
	}
	defer p.cleanup()
	a := p.adapter
	turn := p.turn
	if token := a.beginContextWindowTurn(string(turn.session), turn.generation); token != 0 {
		a.mu.Lock()
		turn.contextTurnToken = token
		a.mu.Unlock()
		defer a.endContextWindowTurn(token)
	}
	key := turn.submissionID
	if key == "" {
		key = rand.Text()
	}
	ctx, span := shared.TraceProtocolRequest(ctx, shared.ProtocolACP, a.cfg.AgentID, "prompt")
	defer span.End()
	a.recordTurnStarted(turn)
	reply, err := a.client.Prompt(ctx, wire.PromptRequest{
		SessionID: turn.session, Prompt: p.blocks, IdempotencyKey: &key,
	})
	if err != nil {
		return a.rejectPrompt(turn, err)
	}
	a.project(func(batch *eventBatch) {
		turn.acknowledge(string(reply.MessageID))
		a.signalTurnStarted(turn)
		a.settleTurn(turn, batch)
	})
	select {
	case <-turn.done:
		return turn.result
	case <-a.client.NotificationsDone():
		return a.loseAcceptedTurn(turn, "ACP v2 agent disconnected after accepting the prompt")
	case <-ctx.Done():
		return a.loseAcceptedTurn(turn, "ACP v2 stopped waiting for an accepted prompt")
	case <-a.ctx.Done():
		return a.loseAcceptedTurn(turn, "ACP v2 process stopped after accepting the prompt")
	}
}

// recordTurnStarted advances the per-turn liveness baseline and emits the
// ordered boundary consumed by background-parking attestation. Only an actual
// prompt dispatch starts a turn; an admitted-but-aborted request changes
// neither the baseline nor the event stream.
func (a *Adapter) recordTurnStarted(turn *promptTurn) {
	a.project(func(batch *eventBatch) {
		if a.turn != turn || a.session != turn.session {
			return
		}
		a.turnStartedAt = time.Now()
		batch.add(streams.AgentEvent{
			Type:      streams.EventTypeTurnStarted,
			SessionID: string(turn.session),
		})
	})
}

// AdmitPrompt implements adapter.PromptAdmitter so agentctl can return a
// deferred admission before acknowledging the prompt request. The accepted
// turn stays reserved until run or abort releases it.
func (a *Adapter) AdmitPrompt(
	ctx context.Context,
	message string,
	attachments []v1.MessageAttachment,
	generation uint64,
) (func(context.Context) error, func(), error) {
	if a == nil {
		return nil, nil, errors.New("ACP v2 adapter is unavailable")
	}
	releaseForeground, err := a.scheduledOwnership.BeginForeground(ctx)
	if err != nil {
		return nil, nil, err
	}
	turn, blocks, err := a.beginPrompt(ctx, message, attachments, generation)
	if err != nil {
		releaseForeground()
		return nil, nil, err
	}
	admitted := &admittedPrompt{
		adapter: a, turn: turn, blocks: blocks, releaseForeground: releaseForeground,
	}
	if b, ok := a.OpenCodePluginScheduledBinding(); ok {
		if err := a.BeforeUserPrompt(ctx, b); err != nil {
			admitted.cleanup()
			return nil, nil, fmt.Errorf("%w: OpenCode wakeup resume: %v", streams.ErrPromptAdmissionDeferred, err)
		}
	}
	return admitted.run, admitted.abort, nil
}

func (a *Adapter) Prompt(ctx context.Context, message string, attachments []v1.MessageAttachment, generation uint64) error {
	run, _, err := a.AdmitPrompt(ctx, message, attachments, generation)
	if err != nil {
		return err
	}
	return run(ctx)
}

func (a *Adapter) beginPrompt(
	ctx context.Context, message string, attachments []v1.MessageAttachment, generation uint64,
) (*promptTurn, []wire.ContentBlock, error) {
	if err := a.acquire(ctx); err != nil {
		return nil, nil, err
	}
	defer a.release()
	a.mu.Lock()
	session := a.session
	if session == "" || a.blocked || a.turn != nil {
		a.mu.Unlock()
		return nil, nil, errors.New("ACP v2 session cannot accept a prompt")
	}
	if a.scopeBlocksPromptLocked() {
		a.mu.Unlock()
		return nil, nil, fmt.Errorf("%w: ACP v2 interaction scope is active", streams.ErrPromptAdmissionDeferred)
	}
	turnCtx, cancel := context.WithCancel(a.ctx)
	turn := &promptTurn{
		session: session, submissionID: streams.PromptSubmissionID(ctx), generation: generation,
		tokens: newTurnTokenUsage(),
		ctx:    turnCtx, cancel: cancel, started: make(chan struct{}), done: make(chan struct{}),
		configurationCommand: a.configurationCommandForPromptLocked(
			session, message, generation, len(attachments) == 0,
		),
	}
	a.mu.Unlock()
	blocks, err := a.promptContent(session, message, attachments)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	a.mu.Lock()
	if a.turn != nil || a.blocked || a.session != session || a.ctx.Err() != nil {
		a.mu.Unlock()
		cancel()
		return nil, nil, errors.New("ACP v2 session cannot accept a prompt")
	}
	if a.scopeBlocksPromptLocked() {
		a.mu.Unlock()
		cancel()
		return nil, nil, fmt.Errorf("%w: ACP v2 interaction scope became active during prompt preparation", streams.ErrPromptAdmissionDeferred)
	}
	a.retireInteractionScopeLocked("prompt_started")
	a.unblockChildScopesLocked()
	a.turn = turn
	a.state.unsolicitedRunning = false
	a.state.unsolicitedActivity = false
	a.state.unsolicitedOtherActivity = false
	a.mu.Unlock()
	return turn, blocks, nil
}

func (a *Adapter) rejectPrompt(turn *promptTurn, err error) error {
	var rpcErr *acp.RequestError
	remote := errors.As(err, &rpcErr) && rpcErr.IsRemoteResponse()
	if remote {
		providerID, modelID := a.ProviderErrorContext()
		providerError := legacy.ProviderErrorFromError(err, providerID, modelID)
		if providerError != nil && providerError.Valid() {
			a.project(func(batch *eventBatch) {
				if a.turn == turn {
					usage, model := a.terminalObservationLocked(turn)
					batch.add(streams.AgentEvent{
						Type: streams.EventTypeError, SessionID: string(turn.session),
						PromptGeneration: turn.generation, DeliverySubmissionID: turn.submissionID,
						Data:  map[string]any{"stop_reason": string(wire.StopReasonError)},
						Error: providerError.Message, ProviderError: providerError,
						Usage:                    usage,
						CurrentModelID:           model,
						PromptFailureDisposition: streams.PromptFailureDispositionRetainRuntime,
					})
				}
				batch.settled = turn
				turn.terminal = true
				turn.cancel()
			})
			return nil
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.turn == turn {
		a.turn = nil
	}
	close(turn.done)
	if remote {
		return safeRPCError("prompt", err)
	}
	a.blocked = true
	return errors.New("ACP v2 prompt acceptance is unknown")
}

func (a *Adapter) ProviderErrorContext() (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.providerErrorContextLocked()
}

func (a *Adapter) providerErrorContextLocked() (string, string) {
	if a.cfg == nil {
		return "", ""
	}
	model := ""
	if a.session != "" {
		model = optionForCategory(a.settings, modelOptionCategory).CurrentValue
	}
	return a.cfg.AgentID, model
}

func (a *Adapter) signalTurnStarted(turn *promptTurn) {
	select {
	case <-turn.started:
	default:
		close(turn.started)
	}
}

func (a *Adapter) loseAcceptedTurn(turn *promptTurn, message string) error {
	a.project(func(batch *eventBatch) {
		if a.turn == turn {
			a.blocked = true
			a.cancelOpenToolCalls(turn, batch)
			usage, model := a.terminalObservationLocked(turn)
			a.finishTurnWithUsage(turn, string(wire.StopReasonError), message, nil, false, batch, usage, model)
		}
	})
	return turn.result
}

func (a *Adapter) settleTurn(turn *promptTurn, batch *eventBatch) {
	if turn.userMessage != "" && turn.messageID != "" && turn.userMessage != turn.messageID {
		a.blocked = true
		a.cancelOpenToolCalls(turn, batch)
		usage, model := a.terminalObservationLocked(turn)
		a.finishTurnWithUsage(turn, string(wire.StopReasonError), "ACP v2 acknowledged a different user message", nil, false, batch, usage, model)
		return
	}
	if !turn.settled() {
		return
	}
	turn.backgroundActivity = a.backgroundActivity()
	if turn.backgroundActivity != "" {
		a.state.backgroundReported = turn.backgroundActivity
	}
	if wire.StopReason(turn.stopReason) != wire.StopReasonEndTurn {
		a.cancelOpenToolCalls(turn, batch)
	}
	switch wire.StopReason(turn.stopReason) {
	case wire.StopReasonError:
		usage, model := a.terminalObservationLocked(turn)
		a.finishTurnWithUsage(turn, turn.stopReason, streams.ACPForegroundFailureMessage, turn.providerError, true, batch, usage, model)
	case wire.StopReasonEndTurn:
		turn.configurationResult = a.configurationCommandResult(turn, turn.session)
		usage, model := a.terminalObservationLocked(turn)
		a.finishTurnWithUsage(turn, turn.stopReason, "", nil, false, batch, usage, model)
	case wire.StopReasonCancelled, wire.StopReasonRefusal, wire.StopReasonMaxTokens, wire.StopReasonMaxTurnRequests:
		usage, model := a.terminalObservationLocked(turn)
		a.finishTurnWithUsage(turn, turn.stopReason, "", nil, false, batch, usage, model)
	default:
		usage, model := a.terminalObservationLocked(turn)
		a.finishTurnWithUsage(turn, "unknown", "ACP v2 foreground stopped with an unknown outcome", nil, true, batch, usage, model)
	}
}

// terminalObservation combines reported-cost counter evidence with draft token
// counts for the settling turn. The caller must hold a.mu.
func (a *Adapter) terminalObservationLocked(turn *promptTurn) (*streams.PromptUsage, string) {
	usage := a.terminalUsageLocked(turn.session)
	model := ""
	if turn != nil {
		counts, countModel, priced := a.turnTokenUsageLocked(turn)
		if counts != nil {
			if usage == nil {
				usage = counts
			} else {
				usage.InputTokens = counts.InputTokens
				usage.OutputTokens = counts.OutputTokens
				usage.OutputTokensPresent = counts.OutputTokensPresent
				usage.CachedReadTokens = counts.CachedReadTokens
				usage.CachedWriteTokens = counts.CachedWriteTokens
				usage.ReasoningOutputTokens = counts.ReasoningOutputTokens
				usage.TotalTokens = counts.TotalTokens
				usage.PriceSuppressed = counts.PriceSuppressed
				if !usage.ProviderReportedCostCumulativePresent && !usage.ProviderReportedCostPresent {
					usage.Estimated = true
				}
			}
			if priced {
				model = countModel
			}
		}
	}
	if usage != nil && (usage.ProviderReportedCostCumulativePresent || usage.ProviderReportedCostPresent) {
		// Reported USD supersedes any overlapping catalog estimate while
		// preserving the observed token counts.
		usage.Estimated = false
	}
	return usage, model
}

// finishTurn ends callbacks while keeping the turn reserved until its terminal event is enqueued.
func finishTurn(turn *promptTurn, reason, message string, providerError *streams.ProviderError, retain bool, batch *eventBatch) {
	finishTurnWithUsage(turn, reason, message, providerError, retain, batch, nil, "")
}

func (a *Adapter) finishTurnWithUsage(
	turn *promptTurn, reason, message string, providerError *streams.ProviderError, retain bool,
	batch *eventBatch, usage *streams.PromptUsage, model string,
) {
	finishTurnWithUsage(turn, reason, message, providerError, retain, batch, usage, model)
}

func finishTurnWithUsage(turn *promptTurn, reason, message string, providerError *streams.ProviderError, retain bool, batch *eventBatch, usage *streams.PromptUsage, model string) {
	event := streams.AgentEvent{
		Type: streams.EventTypeComplete, SessionID: string(turn.session), OperationID: turn.messageID,
		PromptGeneration: turn.generation, DeliverySubmissionID: turn.submissionID,
		Data:                       map[string]any{"stop_reason": reason},
		ConfigurationCommandResult: turn.configurationResult,
		ReplyDisposition:           replyDispositionForStopReason(reason),
		Usage:                      usage,
		CurrentModelID:             model,
	}
	if turn.backgroundActivity != "" {
		event.Data[streams.BackgroundActivityMetadata] = turn.backgroundActivity
	}
	if message != "" {
		event.Type, event.Error, event.ProviderError = streams.EventTypeError, message, providerError
		if retain {
			event.PromptFailureDisposition = streams.PromptFailureDispositionRetainRuntime
		}
		turn.result = &streams.ReportedPromptFailure{Message: message}
	}
	batch.add(event)
	batch.settled = turn
	turn.terminal = true
	turn.cancel()
}

func (a *Adapter) Cancel(ctx context.Context) error {
	_, err := a.CancelWithEvidence(ctx)
	return err
}

func (a *Adapter) CancelWithEvidence(ctx context.Context) (bool, error) {
	a.mu.Lock()
	turn := a.turn
	scope := a.scope
	a.blockChildScopesLocked()
	a.mu.Unlock()
	if turn == nil {
		accepted, attempted, err := a.cancelScheduledPlugin(ctx, scope)
		if attempted {
			return accepted, err
		}
		return false, a.cancelInteractionScope(ctx, scope)
	}
	select {
	case <-turn.started:
	case <-turn.done:
		return false, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-a.ctx.Done():
		return false, a.ctx.Err()
	}
	if err := a.acquire(ctx); err != nil {
		return false, err
	}
	defer a.release()
	a.mu.Lock()
	current := a.turn == turn && !turn.terminal
	a.mu.Unlock()
	if !current {
		return false, nil
	}
	cancelCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return false, safeRPCError("cancel", a.client.Cancel(cancelCtx, wire.CancelSessionNotification{SessionID: turn.session}))
}

func (a *Adapter) cancelScheduledPlugin(ctx context.Context, scope *interactionScope) (bool, bool, error) {
	binding, ok := a.OpenCodePluginScheduledBinding()
	if !ok {
		return false, false, nil
	}
	if err := a.acquire(ctx); err != nil {
		return false, true, err
	}
	a.mu.Lock()
	same := a.turn == nil && a.scope == scope
	a.mu.Unlock()
	if !same {
		a.release()
		return false, true, errors.New("automatic turn changed before interrupt")
	}
	handled, err := a.InterruptAutomatic(ctx, binding)
	if handled && err == nil {
		a.mu.Lock()
		if a.scope == scope {
			a.retireInteractionScopeLocked("explicit_cancel")
		}
		a.mu.Unlock()
	}
	a.release()
	if !handled {
		return false, false, nil
	}
	return err == nil, true, err
}

// cancelInteractionScope forwards one explicit interrupt for a live root
// notification cycle without a foreground prompt, cancels its pending requests,
// and blocks new callbacks from that cycle until its terminal idle state.
func (a *Adapter) cancelInteractionScope(ctx context.Context, scope *interactionScope) error {
	if scope == nil {
		return nil
	}
	if err := a.acquire(ctx); err != nil {
		return err
	}
	defer a.release()
	a.mu.Lock()
	current := scope != nil && a.scope == scope && !scope.blocked
	var root wire.SessionID
	var client *wire.ClientSideConnection
	if current {
		scope.blocked = true
		root = scope.root
		client = a.client
	}
	if current {
		scope.cancel()
		a.logInteractionCancelled("scope", "explicit_cancel")
	}
	a.mu.Unlock()
	if !current || client == nil {
		return nil
	}
	cancelCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return safeRPCError("cancel", client.Cancel(cancelCtx, wire.CancelSessionNotification{SessionID: root}))
}

func (a *Adapter) scopeBlocksPromptLocked() bool {
	scope := a.scope
	return scope != nil && (scope.interaction || scope.blocked)
}

const (
	maxNativeAttachmentBytes   = 8 << 20
	attachmentDeliveryModePath = "path"
)

func (a *Adapter) promptContent(session wire.SessionID, message string, attachments []v1.MessageAttachment) ([]wire.ContentBlock, error) {
	blocks := []wire.ContentBlock{wire.TextBlock(message)}
	if len(attachments) == 0 {
		return blocks, nil
	}
	manager := shared.NewAttachmentManager(a.cfg.WorkDir, a.log.Zap())
	manager.SetSessionID(string(session))
	caps := a.promptCapabilities()
	for _, attachment := range attachments {
		block, err := a.promptAttachmentBlock(manager, caps, attachment)
		if err != nil {
			return nil, err
		}
		blocks = append(blocks, block)
	}
	return blocks, nil
}

func (a *Adapter) promptAttachmentBlock(
	manager *shared.AttachmentManager, caps *wire.PromptCapabilities, attachment v1.MessageAttachment,
) (wire.ContentBlock, error) {
	if attachment.DeliveryMode != attachmentDeliveryModePath && attachment.AttachmentID != "" && attachment.Data == "" {
		return a.materializedAttachmentBlock(manager, caps, attachment)
	}
	if attachment.DeliveryMode != attachmentDeliveryModePath && attachment.Data != "" {
		if block, ok := nativeAttachmentBlock(caps, attachment.Type, attachment.Data, attachment.MimeType); ok {
			return block, nil
		}
	}
	saved, err := manager.SaveAttachments([]v1.MessageAttachment{attachment})
	if err != nil || len(saved) == 0 {
		return wire.ContentBlock{}, errors.New("ACP v2 could not deliver a prompt attachment")
	}
	return wire.TextBlock(shared.BuildAttachmentPrompt(saved, attachment.DeliveryMode == attachmentDeliveryModePath)), nil
}

func (a *Adapter) materializedAttachmentBlock(
	manager *shared.AttachmentManager, caps *wire.PromptCapabilities, attachment v1.MessageAttachment,
) (wire.ContentBlock, error) {
	saved, err := manager.SaveAttachments([]v1.MessageAttachment{attachment})
	if err != nil || len(saved) == 0 {
		return wire.ContentBlock{}, errors.New("ACP v2 could not deliver a prompt attachment")
	}
	info, err := os.Stat(saved[0].AbsPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return wire.ContentBlock{}, errors.New("ACP v2 could not deliver a prompt attachment")
	}
	if block, ok := nativeSavedAttachmentBlock(caps, saved[0], attachment, info.Size()); ok {
		return block, nil
	}
	return wire.TextBlock(shared.BuildAttachmentPrompt(saved, attachment.DeliveryMode == attachmentDeliveryModePath)), nil
}

func nativeSavedAttachmentBlock(
	caps *wire.PromptCapabilities, saved shared.SavedAttachment, attachment v1.MessageAttachment, size int64,
) (wire.ContentBlock, bool) {
	if size > maxNativeAttachmentBytes {
		return wire.ContentBlock{}, false
	}
	data, err := os.ReadFile(saved.AbsPath)
	if err != nil {
		return wire.ContentBlock{}, false
	}
	mimeType := attachment.MimeType
	if mimeType == "" {
		mimeType = saved.MimeType
	}
	return nativeAttachmentBlock(caps, attachment.Type, base64.StdEncoding.EncodeToString(data), mimeType)
}

func nativeAttachmentBlock(
	caps *wire.PromptCapabilities, kind, data, mimeType string,
) (wire.ContentBlock, bool) {
	if caps == nil || data == "" || mimeType == "" {
		return wire.ContentBlock{}, false
	}
	switch kind {
	case "image":
		if caps.Image == nil {
			return wire.ContentBlock{}, false
		}
	case "audio":
		if caps.Audio == nil {
			return wire.ContentBlock{}, false
		}
	default:
		return wire.ContentBlock{}, false
	}
	return wire.ContentBlock{Type: kind, Data: &data, MIMEType: &mimeType}, true
}

func (a *Adapter) promptCapabilities() *wire.PromptCapabilities {
	if a.info.Capabilities == nil || a.info.Capabilities.Session == nil {
		return nil
	}
	return a.info.Capabilities.Session.Prompt
}
