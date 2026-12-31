package lifecycle

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"go.uber.org/zap"

	agentctl "github.com/kandev/kandev/internal/agent/runtime/agentctl"
	"github.com/kandev/kandev/internal/agentctl/journal"
	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
)

// AgentDeliveryRepository is the backend half of the retained agentctl
// stream. The lifecycle package depends on the narrow protocol, not the SQL
// implementation, so isolated runtimes and tests can provide another store.
type AgentDeliveryRepository interface {
	ReceiveAgentDeliveryEvent(ctx context.Context, event *models.AgentDeliveryEvent, remoteHighWater int64) (bool, error)
	GetAgentDeliveryCursor(ctx context.Context, streamID string) (*models.AgentDeliveryCursor, error)
	ProjectAgentDeliveryEvent(ctx context.Context, event *models.AgentDeliveryEvent, effect *models.AgentDeliveryEffect) (bool, error)
}

// canonicalAgentDeliveryProjector is implemented by the backend repository
// that owns task messages. It must persist the canonical message and advance
// the inbox cursor in one transaction before returning.
type canonicalAgentDeliveryProjector interface {
	ProjectCanonicalAgentDeliveryEvent(ctx context.Context, event *models.AgentDeliveryEvent, effect *models.AgentDeliveryEffect) (models.CanonicalAgentDeliveryProjectionResult, error)
}

type canonicalAgentDeliveryBatchProjector interface {
	ProjectCanonicalAgentDeliveryEvents(ctx context.Context, events []*models.AgentDeliveryEvent, effects []*models.AgentDeliveryEffect) ([]models.CanonicalAgentDeliveryProjectionResult, error)
}

// canonicalAgentDeliveryBatchReceiver is implemented by the repository that
// can admit and project one compatible output batch in one writer transaction.
type canonicalAgentDeliveryBatchReceiver interface {
	ReceiveAndProjectCanonicalAgentDeliveryEvents(ctx context.Context, events []*models.AgentDeliveryEvent, effects []*models.AgentDeliveryEffect, remoteHighWater int64) ([]models.CanonicalAgentDeliveryProjectionResult, error)
}

// copilotManagedPluginsWarningProjector is implemented by the backend
// repository that can report the first warning write from inside the delivery
// projection transaction.
type copilotManagedPluginsWarningProjector interface {
	ProjectCopilotManagedPluginsWarningEvent(ctx context.Context, event *models.AgentDeliveryEvent, effect *models.AgentDeliveryEffect) (models.CopilotManagedPluginsWarningProjection, error)
}

type agentDeliveryAcknowledger interface {
	AcknowledgeDelivery(ctx context.Context, streamID string, sequence uint64) error
}

type agentDeliveryEffectReader interface {
	GetAgentDeliveryEffect(ctx context.Context, effectKey string) (*models.AgentDeliveryEffect, error)
}

type agentDeliveryTerminalSettler interface {
	SettleAgentDeliveryTerminal(context.Context, string, int64, models.DeliverySubmissionState, time.Time) (bool, error)
}

type harnessGenerationReader interface {
	GetCurrentHarnessSessionGeneration(context.Context, string, string) (*models.HarnessSessionGeneration, error)
}

var errAgentDeliveryCursorUnavailable = errors.New("agent delivery cursor is unavailable")

const durableDeliveryReplayPageSize = 1000

// ReplayRecoveredDelivery drains the retained durable stream through the same
// inbox, canonical projection, lifecycle, and acknowledgement pipeline used
// by live WebSocket events. The descriptor's captured high-water mark is the
// completion boundary; a page of 1000 events is only one page and never means
// that replay is complete.
func (sm *StreamManager) ReplayRecoveredDelivery(ctx context.Context, execution *AgentExecution) error {
	return sm.replayRecoveredDelivery(ctx, execution, false, nil)
}

// ReplayRecoveredDeliveryWithoutLifecycleCallbacks projects authenticated
// retained evidence without applying in-memory execution state transitions.
// It is used when recovery has a proven durable owner but no live execution.
func (sm *StreamManager) ReplayRecoveredDeliveryWithoutLifecycleCallbacks(
	ctx context.Context,
	execution *AgentExecution,
) error {
	return sm.replayRecoveredDelivery(ctx, execution, true, nil)
}

func (sm *StreamManager) replayRecoveredDelivery(
	ctx context.Context,
	execution *AgentExecution,
	suppressLifecycleCallbacks bool,
	ownerCurrent func() error,
) error {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return nil
	}
	descriptor := execution.DeliveryDescriptor
	if descriptor == nil || descriptor.Stream == nil || descriptor.Stream.HighWater == 0 {
		return nil
	}
	streamID := execution.DeliveryStreamID
	if streamID == "" || descriptor.Stream.StreamID != streamID {
		return fmt.Errorf("durable recovery stream identity is missing or inconsistent")
	}
	delivery := sm.deliveryRepository()
	if delivery == nil {
		return errors.New("durable recovery repository is unavailable")
	}
	after := execution.DeliveryReplayCursor
	target := descriptor.Stream.HighWater
	if after > target {
		return fmt.Errorf("durable recovery cursor %d is ahead of captured high-water %d", after, target)
	}
	// Capture the client identity. Each synchronous replay request takes its
	// own lease so SQL operations and lifecycle callbacks can run without it.
	client, releaseClient := execution.AcquireAgentCtlClient()
	releaseClient()
	if client == nil {
		return errors.New("durable recovery agentctl client is unavailable")
	}
	if after > 0 && !suppressLifecycleCallbacks {
		sm.scheduleDurableDeliveryAck(execution, client, agentctl.AgentEvent{DeliveryStreamID: streamID, DeliverySequence: after})
	}

	startupGeneration := execution.startupAttemptSnapshot()
	sawTerminalProof := false
	for after < target {
		next, err := sm.replayRecoveredDeliveryPage(
			ctx, execution, client, delivery, streamID, after, target, startupGeneration,
			suppressLifecycleCallbacks, ownerCurrent, &sawTerminalProof,
		)
		if err != nil {
			return err
		}
		after = next
		execution.DeliveryReplayCursor = after
	}
	if !suppressLifecycleCallbacks && !sawTerminalProof {
		sm.logger.Info("durable delivery replay completed without terminal proof; keeping turn open",
			zap.String("execution_id", execution.ID),
			zap.String("session_id", execution.SessionID),
			zap.String("stream_id", streamID),
			zap.Uint64("high_water", target),
			zap.String("reason", "terminal_proof_missing"))
	}
	return nil
}

func (sm *StreamManager) replayRecoveredDeliveryPage(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	delivery AgentDeliveryRepository,
	streamID string,
	after, target, startupGeneration uint64,
	suppressLifecycleCallbacks bool,
	ownerCurrent func() error,
	sawTerminalProof *bool,
) (uint64, error) {
	remaining := target - after
	limit := durableDeliveryReplayPageSize
	if execution.DeliveryDescriptor != nil && execution.DeliveryDescriptor.ReplayBytes > 0 {
		limit = durableDeliveryReplayPageSize
	} else {
		limit = client.DeliveryReplayPageLimit(durableDeliveryReplayPageSize)
	}
	if remaining < uint64(limit) {
		limit = int(remaining)
	}
	peer := recoveredReplayClient{execution: execution, client: client}
	page, stream, err := peer.replayPage(ctx, streamID, after, limit)
	if err != nil {
		return after, fmt.Errorf("%w: replay durable delivery after sequence %d: %v",
			ErrDurableAdoptionEvidenceUnavailable, after, err)
	}
	if ownerCurrent != nil {
		if err := ownerCurrent(); err != nil {
			return after, err
		}
	}
	if err := validateRecoveredReplayStream(stream, execution, streamID, target); err != nil {
		return after, err
	}
	if stream.FirstRetained > 0 && stream.FirstRetained <= stream.HighWater+1 && after+1 < stream.FirstRetained {
		return after, fmt.Errorf("%w: %w: %s", ErrDurableAdoptionBlocked, ErrAgentDeliveryHistoryGap,
			models.AgentDeliveryHistoryGapDetails(streamID, int64(after)+1, int64(stream.FirstRetained)-1))
	}
	if len(page) == 0 {
		return after, fmt.Errorf("%w: durable replay has a gap after sequence %d before high-water %d",
			ErrAgentDeliveryHistoryGap, after, target)
	}
	start := after
	for _, committed := range page {
		if committed.Sequence > target {
			break
		}
		if committed.Sequence != after+1 {
			return after, fmt.Errorf("durable replay expected sequence %d, received %d", after+1, committed.Sequence)
		}
		if ownerCurrent != nil {
			if err := ownerCurrent(); err != nil {
				return after, err
			}
		}
		if err := sm.processRecoveredDeliveryEvent(
			ctx, execution, client, delivery, committed, startupGeneration, suppressLifecycleCallbacks,
		); err != nil {
			return after, err
		}
		if sawTerminalProof != nil && (committed.Terminal || committed.Type == streams.EventTypeComplete ||
			committed.Type == streams.EventTypeError) {
			*sawTerminalProof = true
		}
		after = committed.Sequence
	}
	if after == start {
		return after, fmt.Errorf("durable replay made no progress after sequence %d", after)
	}
	return after, nil
}

// recoveredReplayClient keeps synchronous requests on the client that started
// the replay. Each method takes a lease only for its request.
type recoveredReplayClient struct {
	execution *AgentExecution
	client    *agentctl.Client
}

func (p recoveredReplayClient) acquire() (func(), error) {
	current, release := p.execution.AcquireAgentCtlClient()
	if current == nil || current != p.client {
		release()
		return nil, errors.New("durable recovery agentctl client changed during replay")
	}
	if current.IsClosed() {
		release()
		return nil, errors.New("durable recovery agentctl client closed during replay")
	}
	return release, nil
}

func (p recoveredReplayClient) replayPage(
	ctx context.Context,
	streamID string,
	after uint64,
	limit int,
) ([]journal.Event, journal.Stream, error) {
	release, err := p.acquire()
	if err != nil {
		return nil, journal.Stream{}, err
	}
	defer release()
	return p.client.ReplayDelivery(ctx, streamID, after, limit)
}

func (p recoveredReplayClient) GetDeliveryStatus(ctx context.Context, streamID string) (*agentctl.DeliveryStatus, error) {
	release, err := p.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return p.client.GetDeliveryStatus(ctx, streamID)
}

func validateRecoveredReplayStream(
	stream journal.Stream,
	execution *AgentExecution,
	streamID string,
	target uint64,
) error {
	if stream.StreamID != streamID || stream.SessionID != execution.SessionID ||
		stream.IncarnationID != execution.DeliveryIncarnationID ||
		stream.HarnessGeneration != execution.DeliveryHarnessGeneration ||
		stream.HighWater < target {
		return fmt.Errorf("%w: durable replay returned an inconsistent stream owner or high-water mark",
			ErrDurableAdoptionIdentityMismatch)
	}
	return nil
}

func (sm *StreamManager) processRecoveredDeliveryEvent(
	ctx context.Context,
	execution *AgentExecution,
	client *agentctl.Client,
	delivery AgentDeliveryRepository,
	committed journal.Event,
	startupGeneration uint64,
	suppressLifecycleCallbacks bool,
) error {
	var event agentctl.AgentEvent
	if err := json.Unmarshal(committed.Payload, &event); err != nil {
		return fmt.Errorf("decode durable replay sequence %d: %w", committed.Sequence, err)
	}
	if event.Type == "" {
		event.Type = committed.Type
	}
	event.DeliveryStreamID = committed.StreamID
	event.DeliveryIncarnationID = committed.IncarnationID
	event.DeliveryHarnessGeneration = committed.HarnessGeneration
	event.DeliverySequence = committed.Sequence
	event.DeliverySubmissionID = committed.SubmissionID
	producedAt := committed.LocalCreatedAt
	if producedAt.IsZero() {
		producedAt = committed.CreatedAt
	}
	event.EventTime = recoveredDeliveryEventTime(producedAt, time.Now().UTC())
	event.Recovered = true
	event.RecoveredActivityAt = &committed.CreatedAt
	peer := recoveredReplayClient{execution: execution, client: client}
	prepared, err := sm.prepareAgentEvent(ctx, execution, peer, delivery, event)
	if err != nil {
		return fmt.Errorf("durable replay event ownership check: %w", err)
	}
	if suppressLifecycleCallbacks {
		prepared.skipCallback = true
		prepared.skipAcknowledgement = true
	}
	if err := sm.processPreparedAgentEvent(ctx, execution, client, delivery, prepared, startupGeneration); err != nil {
		return fmt.Errorf("process durable replay sequence %d: %w", committed.Sequence, err)
	}
	return nil
}

// reconcileDisconnectedSubmission runs the same bounded operation used by
// user-triggered retry. The old socket context has already ended, so this
// state-only query is detached from that context but still follows manager
// shutdown and per-execution Stop cancellation.
func (sm *StreamManager) reconcileDisconnectedSubmission(
	ctx context.Context,
	execution *AgentExecution,
) DeliveryReconciliationResult {
	return sm.ReconcileAgentDelivery(context.WithoutCancel(ctx), execution)
}

func (sm *StreamManager) setAgentDeliveryRepository(repository AgentDeliveryRepository) {
	sm.deliveryMu.Lock()
	sm.delivery = repository
	sm.deliverySubmissionSettler = nil
	if settler, ok := repository.(agentDeliveryTerminalSettler); ok {
		sm.deliverySubmissionSettler = func(
			ctx context.Context,
			_ *AgentExecution,
			identity DeliveryReconciliationIdentity,
			submission *journal.Submission,
		) (bool, error) {
			return settleProjectedDeliveryTerminal(ctx, repository, settler, identity, submission)
		}
	}
	sm.deliveryMu.Unlock()
}

func settleProjectedDeliveryTerminal(
	ctx context.Context,
	repository AgentDeliveryRepository,
	settler agentDeliveryTerminalSettler,
	identity DeliveryReconciliationIdentity,
	submission *journal.Submission,
) (bool, error) {
	if !submissionHasRetainedTerminal(submission) || submission.TerminalSequence == 0 {
		return false, nil
	}
	cursor, err := repository.GetAgentDeliveryCursor(ctx, identity.StreamID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if cursor == nil || cursor.ProjectedSequence < int64(submission.TerminalSequence) {
		return false, nil
	}
	return settler.SettleAgentDeliveryTerminal(
		ctx,
		identity.StreamID,
		int64(submission.TerminalSequence),
		models.DeliverySubmissionState(submission.State),
		time.Now().UTC(),
	)
}

func (sm *StreamManager) deliveryRepository() AgentDeliveryRepository {
	sm.deliveryMu.RLock()
	defer sm.deliveryMu.RUnlock()
	return sm.delivery
}

func (sm *StreamManager) deliveryReplayCursor(ctx context.Context, repository AgentDeliveryRepository, streamID string) (uint64, error) {
	if repository == nil || streamID == "" {
		return 0, nil
	}
	cursor, err := repository.GetAgentDeliveryCursor(ctx, streamID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("load agent delivery cursor: %w", err)
	}
	if cursor == nil {
		return 0, errAgentDeliveryCursorUnavailable
	}
	if cursor.ProjectedSequence <= 0 {
		return 0, nil
	}
	return uint64(cursor.ProjectedSequence), nil
}

func (sm *StreamManager) receiveDurableAgentDeliveryEvent(
	ctx context.Context,
	deliveryEvent *models.AgentDeliveryEvent,
	repository AgentDeliveryRepository,
) (bool, error) {
	if deliveryEvent == nil || deliveryEvent.StreamID == "" || deliveryEvent.Sequence == 0 {
		return true, nil
	}
	if deliveryEvent.Sequence < 0 {
		return false, fmt.Errorf("delivery sequence %d exceeds backend range", deliveryEvent.Sequence)
	}
	inserted, err := repository.ReceiveAgentDeliveryEvent(ctx, deliveryEvent, 0)
	if err != nil {
		return false, err
	}
	if inserted {
		return true, nil
	}
	cursor, err := repository.GetAgentDeliveryCursor(ctx, deliveryEvent.StreamID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return true, nil
		}
		return false, err
	}
	return cursor == nil || cursor.ProjectedSequence < deliveryEvent.Sequence, nil
}

func (sm *StreamManager) projectDurableAgentDeliveryEventWithEffect(
	ctx context.Context,
	deliveryEvent *models.AgentDeliveryEvent,
	repository AgentDeliveryRepository,
	effect *models.AgentDeliveryEffect,
) (bool, error) {
	if deliveryEvent == nil || deliveryEvent.StreamID == "" || deliveryEvent.Sequence == 0 {
		return false, nil
	}
	projected, returnError := repository.ProjectAgentDeliveryEvent(ctx, deliveryEvent, effect)
	if returnError != nil {
		return projected, returnError
	}
	if !deliveryEvent.Terminal || deliveryEvent.SubmissionID == "" {
		return projected, nil
	}
	outcome := projectedDeliveryTerminalOutcome(deliveryEvent)
	if outcome == "" {
		return projected, nil
	}
	settler, ok := repository.(agentDeliveryTerminalSettler)
	if !ok {
		return projected, nil
	}
	_, err := settler.SettleAgentDeliveryTerminal(ctx, deliveryEvent.StreamID, deliveryEvent.Sequence, outcome, time.Now().UTC())
	return projected, err
}

// projectCopilotManagedPluginsWarningEventWithEffect keeps the warning's
// first-write evidence when the repository supports it and otherwise falls back
// to the generic projection without inventing publication.
func (sm *StreamManager) projectCopilotManagedPluginsWarningEventWithEffect(
	ctx context.Context,
	deliveryEvent *models.AgentDeliveryEvent,
	repository AgentDeliveryRepository,
	effect *models.AgentDeliveryEffect,
) (models.CopilotManagedPluginsWarningProjection, error) {
	var projection models.CopilotManagedPluginsWarningProjection
	if deliveryEvent == nil || deliveryEvent.StreamID == "" || deliveryEvent.Sequence == 0 {
		return projection, nil
	}
	if projector, ok := repository.(copilotManagedPluginsWarningProjector); ok {
		return projector.ProjectCopilotManagedPluginsWarningEvent(ctx, deliveryEvent, effect)
	}
	_, err := sm.projectDurableAgentDeliveryEventWithEffect(ctx, deliveryEvent, repository, effect)
	return projection, err
}

func projectedDeliveryTerminalOutcome(event *models.AgentDeliveryEvent) models.DeliverySubmissionState {
	switch event.EventType {
	case streams.EventTypeComplete:
		var payload streams.AgentEvent
		_ = json.Unmarshal(event.Payload, &payload)
		if payload.Data["stop_reason"] == string(models.DeliverySubmissionCancelled) {
			return models.DeliverySubmissionCancelled
		}
		return models.DeliverySubmissionCompleted
	case streams.EventTypeError:
		return models.DeliverySubmissionFailed
	case string(models.DeliverySubmissionCancelled), "canceled":
		return models.DeliverySubmissionCancelled
	default:
		return ""
	}
}

func deliveryEffectForEvent(event agentctl.AgentEvent) *models.AgentDeliveryEffect {
	if event.DeliveryStreamID == "" || event.DeliverySequence == 0 {
		return nil
	}
	effectKey := fmt.Sprintf("agent_delivery.event:%s:%d", event.DeliveryStreamID, event.DeliverySequence)
	effectType := "agent_delivery.event"
	// Event projection never claims the orchestrator's workflow transition key.
	now := time.Now().UTC()
	return &models.AgentDeliveryEffect{
		EffectKey:   effectKey,
		StreamID:    event.DeliveryStreamID,
		Sequence:    int64(event.DeliverySequence),
		EffectType:  effectType,
		State:       models.DeliveryEffectCompleted,
		CreatedAt:   now,
		CompletedAt: &now,
	}
}

func deliveryEffectForDeliveryEvent(event *models.AgentDeliveryEvent) *models.AgentDeliveryEffect {
	if event == nil || event.StreamID == "" || event.Sequence == 0 {
		return nil
	}
	effectKey := fmt.Sprintf("agent_delivery.event:%s:%d", event.StreamID, event.Sequence)
	effectType := "agent_delivery.event"
	// Event projection never claims the orchestrator's workflow transition key.
	now := time.Now().UTC()
	return &models.AgentDeliveryEffect{
		EffectKey:   effectKey,
		StreamID:    event.StreamID,
		Sequence:    event.Sequence,
		EffectType:  effectType,
		State:       models.DeliveryEffectCompleted,
		CreatedAt:   now,
		CompletedAt: &now,
	}
}

func (sm *StreamManager) deliveryEffectAlreadyApplied(
	ctx context.Context,
	repository AgentDeliveryRepository,
	effect *models.AgentDeliveryEffect,
) (bool, error) {
	if effect == nil {
		return false, nil
	}
	reader, ok := repository.(agentDeliveryEffectReader)
	if !ok {
		return false, nil
	}
	stored, err := reader.GetAgentDeliveryEffect(ctx, effect.EffectKey)
	if errors.Is(err, repoerrors.ErrAgentDeliveryEffectNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read durable delivery effect %q: %w", effect.EffectKey, err)
	}
	return stored != nil && stored.State == models.DeliveryEffectCompleted, nil
}

func deliveryEventIsStale(
	ctx context.Context,
	execution *AgentExecution,
	event *models.AgentDeliveryEvent,
	repository AgentDeliveryRepository,
	attempt *deliveryStartupAttempt,
) (bool, error) {
	if event == nil || event.HarnessGeneration == 0 || event.IncarnationID == "" {
		return false, nil
	}
	authenticated := event.TaskID != "" || event.ExecutionID != "" || event.OwnerGeneration != 0 || event.ExpectedStreamID != ""
	reader, ok := repository.(harnessGenerationReader)
	if !ok {
		return false, nil
	}
	sessionID := event.SessionID
	if execution != nil && execution.SessionID != "" {
		sessionID = execution.SessionID
	}
	current, err := deliveryHarnessGeneration(ctx, execution, attempt, reader, sessionID, event.IncarnationID)
	if errors.Is(err, models.ErrTaskSessionNotFound) {
		if authenticated {
			return false, ErrDurableAdoptionIdentityMismatch
		}
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if authenticated && (current == nil || current.Generation != event.HarnessGeneration || execution == nil ||
		execution.DeliveryMode != DurableDeliveryV1 || execution.DeliveryStreamID != event.ExpectedStreamID ||
		execution.DeliveryIncarnationID != event.IncarnationID || execution.DeliveryHarnessGeneration != uint64(event.HarnessGeneration)) {
		return false, ErrDurableAdoptionIdentityMismatch
	}
	return current != nil && current.Generation > event.HarnessGeneration, nil
}

func deliveryHarnessGeneration(
	ctx context.Context,
	execution *AgentExecution,
	attempt *deliveryStartupAttempt,
	reader harnessGenerationReader,
	sessionID, incarnationID string,
) (*models.HarnessSessionGeneration, error) {
	if execution == nil || !execution.deliveryBootstrap.Load() {
		return awaitSilentRestoreGeneration(ctx, execution, reader, sessionID, incarnationID)
	}
	if attempt == nil {
		attempt = execution.deliveryStartupSnapshot()
	}
	if attempt == nil {
		return awaitBootstrapGeneration(ctx, execution, nil, reader, sessionID, incarnationID, time.Time{})
	}
	// Native initialization must finish before a missing SQL generation means
	// anything. Its result owns the wait; no event timer can expire first.
	if err := attempt.awaitNative(ctx); err != nil {
		return nil, err
	}
	return awaitBootstrapGeneration(ctx, execution, attempt, reader, sessionID, incarnationID, attempt.nativeCompletedAt())
}

// bootstrapAuthorityContext bounds one authority query. Within the remaining
// native-anchored budget the query shares that deadline; an already-expired
// attempt gets a separate short probe so a late event can observe a commit
// without restarting the budget.
func bootstrapAuthorityContext(ctx context.Context, deadline time.Time) (context.Context, context.CancelFunc) {
	if time.Now().Before(deadline) {
		return context.WithDeadline(ctx, deadline)
	}
	return context.WithTimeout(ctx, deliveryStartupAuthorityProbe)
}

// awaitBootstrapGeneration waits for the generation-one SQL authority after
// native success. A captured attempt anchors the single budget at its native
// completion; later events cannot restart it. The connected stream owns the
// wait, so routine startup-context cleanup cannot cancel a commit.
func awaitBootstrapGeneration(
	ctx context.Context,
	execution *AgentExecution,
	attempt *deliveryStartupAttempt,
	reader harnessGenerationReader,
	sessionID, incarnationID string,
	anchoredAt time.Time,
) (*models.HarnessSessionGeneration, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	deadline := time.Now().Add(deliveryStartupAuthorityBudget)
	if !anchoredAt.IsZero() {
		deadline = anchoredAt.Add(deliveryStartupAuthorityBudget)
	}
	// An event can arrive after the budget ended with authority already
	// committed. Probe once with its own short bound instead of the stream
	// lifetime, and never restart the native-anchored budget.
	readCtx, cancelRead := bootstrapAuthorityContext(ctx, deadline)
	current, err := reader.GetCurrentHarnessSessionGeneration(readCtx, sessionID, incarnationID)
	cancelRead()
	if err == nil {
		execution.clearDeliveryBootstrapForAttempt(attempt)
		return current, nil
	}
	if !errors.Is(err, models.ErrTaskSessionNotFound) {
		// A transient read failure does not prove that authority is absent.
		// Keep bootstrap admission so a reattached stream can retry the wait.
		return nil, err
	}
	waitCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	for {
		timer := time.NewTimer(deliveryStartupPollInterval)
		select {
		case <-waitCtx.Done():
			timer.Stop()
			return finalBootstrapAuthorityRead(ctx, execution, attempt, reader, sessionID, incarnationID, waitCtx.Err())
		case <-timer.C:
		}
		if waitCtx.Err() != nil {
			return finalBootstrapAuthorityRead(ctx, execution, attempt, reader, sessionID, incarnationID, waitCtx.Err())
		}
		current, err = reader.GetCurrentHarnessSessionGeneration(waitCtx, sessionID, incarnationID)
		if err == nil {
			execution.clearDeliveryBootstrapForAttempt(attempt)
			return current, nil
		}
		if !errors.Is(err, models.ErrTaskSessionNotFound) {
			if waitCtx.Err() != nil {
				return finalBootstrapAuthorityRead(ctx, execution, attempt, reader, sessionID, incarnationID, waitCtx.Err())
			}
			return nil, err
		}
	}
}

// finalBootstrapAuthorityRead gives a commit that landed in the last poll
// interval one bounded chance before the expired wait is reported. The
// connected stream still owns the read; stream cancellation ends it promptly.
func finalBootstrapAuthorityRead(
	ctx context.Context,
	execution *AgentExecution,
	attempt *deliveryStartupAttempt,
	reader harnessGenerationReader,
	sessionID, incarnationID string,
	waitErr error,
) (*models.HarnessSessionGeneration, error) {
	readCtx, cancel := context.WithTimeout(ctx, deliveryStartupAuthorityProbe)
	defer cancel()
	current, err := reader.GetCurrentHarnessSessionGeneration(readCtx, sessionID, incarnationID)
	if err != nil {
		return nil, waitErr
	}
	execution.clearDeliveryBootstrapForAttempt(attempt)
	return current, nil
}

func recoveredDeliveryEventTime(createdAt, now time.Time) time.Time {
	now = now.UTC()
	if createdAt.IsZero() || createdAt.After(now) {
		return now
	}
	return createdAt.UTC()
}

func durableAgentEvent(execution *AgentExecution, event agentctl.AgentEvent) *models.AgentDeliveryEvent {
	sessionID := ""
	if execution != nil {
		sessionID = execution.SessionID
	}
	if sessionID == "" {
		sessionID = event.SessionID
	}
	incarnationID := event.DeliveryIncarnationID
	if incarnationID == "" && execution != nil {
		incarnationID = execution.DeliveryIncarnationID
	}
	if incarnationID == "" {
		incarnationID = event.DeliveryStreamID
	}
	harnessGeneration := event.DeliveryHarnessGeneration
	if harnessGeneration == 0 && execution != nil {
		harnessGeneration = execution.DeliveryHarnessGeneration
	}
	if harnessGeneration == 0 {
		harnessGeneration = 1
	}
	payloadEvent := event
	sessionNotice := streams.IsSessionNoticeEvent(event.Type)
	if payloadEvent.TurnID == "" && execution != nil && !sessionNotice && !event.SettledToolUpdate {
		if streams.CopilotInterruptionNoticeType(event.Data) != "" {
			payloadEvent.TurnID = execution.promptTurnIDForGeneration(event.PromptGeneration)
		} else {
			payloadEvent.TurnID = execution.promptTurnIDForEvent(event)
		}
	}
	if sessionNotice {
		payloadEvent.TurnID = ""
		payloadEvent.CanonicalMessageBaseID = ""
		payloadEvent.CanonicalMessageID = ""
	} else {
		payloadEvent.CanonicalMessageBaseID = canonicalAgentMessageID(execution, payloadEvent)
		payloadEvent.CanonicalMessageID = payloadEvent.CanonicalMessageBaseID
	}
	payloadEvent.CanonicalProjection = false
	payloadEvent.CanonicalMessageAppend = false
	payloadEvent.DeliveryStreamID = ""
	payloadEvent.DeliveryIncarnationID = ""
	payloadEvent.DeliveryHarnessGeneration = 0
	payloadEvent.DeliverySequence = 0
	payloadEvent.DeliverySubmissionID = ""
	payloadEvent.DeliveryAgeMS = 0
	payloadEvent.EventTime = time.Time{}
	payload, _ := json.Marshal(payloadEvent)
	submissionID := event.DeliverySubmissionID
	if sessionNotice {
		submissionID = ""
	}
	return &models.AgentDeliveryEvent{
		SessionID:         sessionID,
		IncarnationID:     incarnationID,
		HarnessGeneration: int64(harnessGeneration),
		TaskID:            durableEventTaskID(execution),
		ExecutionID:       durableEventExecutionID(execution),
		OwnerGeneration:   durableEventOwnerGeneration(execution, harnessGeneration),
		ExpectedStreamID:  durableEventExpectedStreamID(execution),
		StreamID:          event.DeliveryStreamID,
		Sequence:          int64(event.DeliverySequence),
		SubmissionID:      submissionID,
		EventType:         event.Type,
		Payload:           payload,
		EventTime:         event.EventTime,
		Terminal:          event.Type == streams.EventTypeComplete || event.Type == streams.EventTypeError,
	}
}

func durableEventTaskID(execution *AgentExecution) string {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return ""
	}
	return execution.TaskID
}

func durableEventExecutionID(execution *AgentExecution) string {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return ""
	}
	return execution.ID
}

func durableEventOwnerGeneration(execution *AgentExecution, harnessGeneration uint64) int64 {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return 0
	}
	return int64(harnessGeneration)
}

func durableEventExpectedStreamID(execution *AgentExecution) string {
	if execution == nil || execution.DeliveryMode != DurableDeliveryV1 {
		return ""
	}
	return execution.DeliveryStreamID
}

func canonicalAgentDeliveryEvent(event agentctl.AgentEvent) bool {
	return event.Type == streams.EventTypeMessageChunk || event.Type == streams.EventTypeReasoning || event.Type == streams.EventTypeShellOutputUpdate || canonicalShellStartEvent(event) || event.Type == streams.EventTypeContextCompactionObservation
}

func canonicalMessageType(event agentctl.AgentEvent) string {
	if event.RichOutput != nil {
		return string(models.MessageTypeToolCall)
	}
	if event.TurnID != "" && streams.CopilotInterruptionNoticeType(event.Data) != "" {
		return string(models.MessageTypeStatus)
	}
	if event.Type == streams.EventTypeReasoning {
		return "thinking"
	}
	return "message"
}

func canonicalAgentMessageID(execution *AgentExecution, event agentctl.AgentEvent) string {
	noticeType := ""
	if event.TurnID != "" {
		noticeType = streams.CopilotInterruptionNoticeType(event.Data)
	}
	if event.CanonicalMessageBaseID != "" {
		if noticeType != "" {
			return copilotInterruptionCanonicalMessageID(event.CanonicalMessageBaseID, noticeType)
		}
		return event.CanonicalMessageBaseID
	}
	if event.CanonicalMessageID != "" {
		if noticeType != "" {
			return copilotInterruptionCanonicalMessageID(event.CanonicalMessageID, noticeType)
		}
		return event.CanonicalMessageID
	}
	streamID := event.DeliveryStreamID
	if streamID == "" && execution != nil {
		streamID = execution.DeliveryStreamID
	}
	if streamID == "" && execution != nil {
		streamID = execution.SessionID
	}
	turnID := event.TurnID
	if turnID == "" && execution != nil {
		turnID = execution.promptTurnIDForEvent(event)
	}
	scope := event.ProtocolMessageID
	if scope == "" {
		scope = turnID
	}
	if scope == "" {
		scope = event.DeliverySubmissionID
	}
	if scope == "" && event.PromptGeneration == 0 && execution != nil {
		// Older peers lack native message IDs. Keep separate dispatch eras as
		// an opaque message scope without assigning that old turn as owner.
		if precedingTurn := execution.promptTurnIDSnapshot(); precedingTurn != "" {
			scope = "native-after:" + precedingTurn
		}
	}
	if scope == "" {
		scope = "prompt:" + strconv.FormatUint(event.PromptGeneration, 10)
	}
	if scope == "prompt:0" {
		// With no grouping evidence, keep durable chunks distinct rather than
		// merging unrelated native replies into one stream-wide transcript row.
		scope = "sequence:" + strconv.FormatUint(event.DeliverySequence, 10)
	}
	eventKind := event.Type
	if noticeType := streams.CopilotInterruptionNoticeType(event.Data); event.TurnID != "" && noticeType != "" {
		eventKind += ":copilot-interruption:" + noticeType
	}
	digest := sha256.Sum256([]byte(streamID + ":" + eventKind + ":" + scope))
	return "agent-delivery-" + fmt.Sprintf("%x", digest[:16])
}

func copilotInterruptionCanonicalMessageID(baseID, classification string) string {
	digest := sha256.Sum256([]byte(baseID + ":copilot-interruption:" + classification))
	return "copilot-interruption-" + fmt.Sprintf("%x", digest[:16])
}
