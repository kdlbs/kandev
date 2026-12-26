package usage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/task/models"
	sqliterepo "github.com/kandev/kandev/internal/task/repository/sqlite"
	"go.uber.org/zap"
)

// ContractVersion is AC-5's per-row contract version: it advances only when
// a column's meaning changes, never when a column is merely added.
const ContractVersion = 1

// eventQueueCapacity is AC-34's fixed bounded-channel size between the bus
// callback and the single worker goroutine.
const eventQueueCapacity = 1024

// drainDeadline is AC-34's bound on how long Stop waits for buffered events
// to finish draining before abandoning whatever remains.
const drainDeadline = 5 * time.Second

// Repository is the narrow persistence capability the writer needs.
// Implemented by *sqlite.Repository in production; AC-33's ownership check
// and AC-32's retry/backoff classification already live inside it (Task 7),
// so the writer only builds a complete row and classifies the error it
// gets back.
type Repository interface {
	CreateTaskUsageEvent(ctx context.Context, event *models.TaskUsageEvent) error
}

// AcceptanceRepository is the durable acceptance extension implemented by the
// production SQLite/PostgreSQL repository. Legacy test repositories that only
// implement Repository continue through CreateTaskUsageEvent.
type AcceptanceRepository interface {
	AcceptTaskUsageEvent(ctx context.Context, event *models.TaskUsageEvent) (*models.TaskUsageAcceptance, error)
}

// StagingRepository is the durable typed-work staging capability implemented
// by production task repositories. When available, the bounded channel is
// only a wakeup: validated payloads are persisted before admission and
// retried in bounded pages after overflow, write failure, or restart.
type StagingRepository interface {
	StageTaskUsageWrite(ctx context.Context, pendingID, dedupeKey, taskID string, payload []byte, expiresAt time.Time) error
	ListTaskUsagePendingWrites(ctx context.Context, limit int) ([]*models.TaskUsagePendingWrite, error)
	MarkTaskUsagePendingWriteAttempt(ctx context.Context, pendingID string) error
	DeleteTaskUsagePendingWrite(ctx context.Context, pendingID string) error
}

const (
	stagedUsageWriteTTL    = 24 * time.Hour
	stagedUsagePageSize    = 256
	stagedUsageDrainPages  = 16
	stagedUsageRetryPeriod = 100 * time.Millisecond
)

// Writer subscribes to the session-prompt-usage bus subject and records one
// task_usage_events row per observed event. The bus callback only decodes
// and hands off (AC-34); a single long-lived worker goroutine does the
// database work serially, off the publisher's own goroutine, so
// occurred_at acquisition stays monotonic with arrival order.
type Writer struct {
	repo     Repository
	pricing  PricingLookup
	log      *logger.Logger
	eventBus bus.EventBus

	events chan *usageEventPayload
	wake   chan struct{}

	// notices carries one (task, session) pair per committed row to the
	// observer consumer. Only the worker sends and only Stop closes it, after
	// the worker has been joined.
	notices        chan usageNotice
	observer       RecordedObserver
	obsCtx         context.Context
	obsCancel      context.CancelFunc
	obsWG          sync.WaitGroup
	observerFailed bool
	obsActiveDone  <-chan struct{}
	stopDone       chan struct{}

	mu       sync.Mutex
	started  bool
	draining bool

	workCtx    context.Context
	cancelWork context.CancelFunc
	wg         sync.WaitGroup
}

// NewWriter constructs a Writer. pricing may be nil, in which case every
// event resolves cost_source=unpriced (AC-8's no-lookup-wired degradation).
// log may be nil; metrics are still recorded, just not logged.
func NewWriter(repo Repository, pricing PricingLookup, log *logger.Logger) *Writer {
	workCtx, cancel := context.WithCancel(context.Background())
	obsCtx, obsCancel := context.WithCancel(context.Background())
	return &Writer{
		stopDone:   make(chan struct{}),
		notices:    make(chan usageNotice, observerQueueCapacity),
		obsCtx:     obsCtx,
		obsCancel:  obsCancel,
		repo:       repo,
		pricing:    pricing,
		log:        log,
		events:     make(chan *usageEventPayload, eventQueueCapacity),
		wake:       make(chan struct{}, 1),
		workCtx:    workCtx,
		cancelWork: cancel,
	}
}

// Start launches the single worker goroutine. Idempotent.
func (w *Writer) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started || w.draining {
		return
	}
	w.started = true
	w.wg.Add(1)
	go w.run()
	w.obsWG.Add(1)
	go w.runObserver()
}

// Stop stops accepting new events, drains whatever is already buffered, and
// returns once the buffer is empty or drainDeadline has elapsed, whichever
// comes first (AC-34). Anything still buffered at the deadline - including
// the event in flight, whose context is cancelled at that instant - is
// counted dropped:drain_timeout and never written. Idempotent.
func (w *Writer) Stop() {
	w.mu.Lock()
	if w.draining {
		done := w.stopDone
		w.mu.Unlock()
		<-done
		return
	}
	if !w.started {
		w.draining = true
		w.cancelWork()
		w.obsCancel()
		close(w.stopDone)
		w.mu.Unlock()
		return
	}
	w.draining = true
	close(w.events)
	w.mu.Unlock()
	defer close(w.stopDone)

	timer := time.AfterFunc(drainDeadline, w.cancelWork)
	defer timer.Stop()
	w.wg.Wait()

	close(w.notices)
	w.obsCancel()
	w.obsWG.Wait()
}

// Subscribe registers the writer's bus callback on the session-prompt-usage
// subject (AC-24). Call after Start.
func (w *Writer) Subscribe(eb bus.EventBus) error {
	_, err := eb.Subscribe(events.BuildSessionPromptUsageWildcardSubject(), w.handleBusEvent)
	if err == nil {
		w.mu.Lock()
		w.eventBus = eb
		w.mu.Unlock()
	}
	return err
}

// run is the single serial worker (AC-34): it drains w.events until the
// channel is closed and empty, or until workCtx is cancelled (only ever by
// Stop's drain-deadline timer), whichever comes first.
func (w *Writer) run() {
	defer w.wg.Done()
	staging := w.stagingRepo() != nil
	if staging {
		w.drainStagedWrites(w.workCtx)
	}
	ticker := time.NewTicker(stagedUsageRetryPeriod)
	defer ticker.Stop()
	for {
		select {
		case payload, ok := <-w.events:
			if !ok {
				if staging {
					w.drainStagedWrites(w.workCtx)
				}
				return
			}
			if w.workCtx.Err() != nil {
				if payload != nil && payload.stagedID != "" {
					continue
				}
				w.recordDroppedForPayload(dropReasonDrainTimeout, payload)
				continue
			}
			if staging {
				// Durable FIFO order is authoritative; channel payloads are wakeups.
				w.drainStagedWrites(w.workCtx)
				continue
			}
			w.processEvent(w.workCtx, payload)
		case <-w.wake:
			if staging && w.workCtx.Err() == nil {
				w.drainStagedWrites(w.workCtx)
			}
		case <-ticker.C:
			if staging && w.workCtx.Err() == nil {
				w.drainStagedWrites(w.workCtx)
			}
		case <-w.workCtx.Done():
			for payload := range w.events {
				if payload != nil && payload.stagedID != "" {
					continue
				}
				w.recordDroppedForPayload(dropReasonDrainTimeout, payload)
			}
			return
		}
	}
}

func (w *Writer) stagingRepo() StagingRepository {
	if w == nil || w.repo == nil {
		return nil
	}
	store, _ := w.repo.(StagingRepository)
	return store
}

func stagedWriteID(dedupeKey, taskID string, raw []byte) string {
	if dedupeKey == "" {
		sum := sha256.Sum256(raw)
		dedupeKey = hex.EncodeToString(sum[:])
	}
	sum := sha256.Sum256([]byte("task-usage-write:" + taskID + "|" + dedupeKey))
	return "write-" + hex.EncodeToString(sum[:16])
}

//nolint:cyclop,gocognit // Bounded staged pages enforce expiry, decode, retry, and progress in one drain loop.
func (w *Writer) drainStagedWrites(ctx context.Context) {
	store := w.stagingRepo()
	if store == nil {
		return
	}
	for page := 0; page < stagedUsageDrainPages; page++ {
		if ctx.Err() != nil {
			return
		}
		rows, err := store.ListTaskUsagePendingWrites(ctx, stagedUsagePageSize)
		if err != nil || len(rows) == 0 {
			return
		}
		progressed := false
		for _, row := range rows {
			if ctx.Err() != nil {
				return
			}
			if row == nil || row.PendingID == "" {
				continue
			}
			var payload usageEventPayload
			if err := json.Unmarshal([]byte(row.Payload), &payload); err != nil {
				_ = store.DeleteTaskUsagePendingWrite(ctx, row.PendingID)
				w.recordStageOutcome("staged_decode", "dropped", dropReasonDecodeError, "", "")
				w.recordDropped(dropReasonDecodeError, row.TaskID)
				progressed = true
				continue
			}
			payload.stagedID = row.PendingID
			if !row.ExpiresAt.IsZero() && !time.Now().UTC().Before(row.ExpiresAt) {
				_ = store.DeleteTaskUsagePendingWrite(ctx, row.PendingID)
				w.recordStageOutcome("staged_age", "dropped", dropReasonStagedExpired,
					payload.usageTransport(), correlationForPayload(&payload))
				w.recordDropped(dropReasonStagedExpired, payload.TaskID)
				progressed = true
				continue
			}
			if err := store.MarkTaskUsagePendingWriteAttempt(ctx, row.PendingID); err != nil {
				w.recordStageOutcome("staged_attempt", "failed", dropReasonStoreError,
					payload.usageTransport(), correlationForPayload(&payload))
				return
			}
			if !w.processEvent(ctx, &payload) {
				// Preserve FIFO/head-of-line order: a failed predecessor must
				// not be overtaken by later counter samples; the ticker retries.
				return
			}
			progressed = true
		}
		if len(rows) < stagedUsagePageSize || !progressed {
			return
		}
	}
}

// handleBusEvent is the bus callback (AC-34): decode only, then hand off to
// the worker for legacy publishers. Acknowledged producers have already staged
// their writes and publish only to notify the other subscribers.
func (w *Writer) handleBusEvent(ctx context.Context, event *bus.Event) error {
	if event.Source == events.SessionPromptUsageAdmittedSource && w.stagingRepo() != nil {
		return nil
	}
	payload, err := decodePayload(event)
	if err != nil {
		w.recordStageOutcome("decode", "dropped", dropReasonDecodeError, "", "")
		w.recordDropped(dropReasonDecodeError, "")
		return nil
	}
	if payload.TaskID == "" {
		return nil
	}
	return w.admitContext(ctx, payload)
}

// AdmitUsage acknowledges the durable write before downstream notifications
// are published. Publish alone cannot acknowledge a subscriber's admission.
func (w *Writer) AdmitUsage(ctx context.Context, event *bus.Event) error {
	payload, err := decodePayload(event)
	if err != nil {
		return err
	}
	if store := w.stagingRepo(); store != nil {
		return w.admitStaged(ctx, store, payload)
	}
	return errors.New("durable usage staging unavailable")
}

// admit hands payload to the worker over the bounded channel without
// blocking (AC-34): a full channel is abandoned as dropped:overflow; an
// event offered after Stop has begun draining is refused as
// dropped:shutdown. The send and the shutdown check share w.mu with Stop's
// close(w.events), so a send can never race a close.
func (w *Writer) admit(p *usageEventPayload) error {
	return w.admitContext(context.Background(), p)
}

func (w *Writer) admitContext(ctx context.Context, p *usageEventPayload) error {
	if store := w.stagingRepo(); store != nil {
		return w.admitStaged(ctx, store, p)
	}
	w.mu.Lock()
	if w.draining {
		w.mu.Unlock()
		w.recordDroppedForPayload(dropReasonShutdown, p)
		return nil
	}
	select {
	case w.events <- p:
		w.mu.Unlock()
	default:
		w.mu.Unlock()
		w.recordDroppedForPayload(dropReasonOverflow, p)
	}
	return nil
}

func (w *Writer) admitStaged(ctx context.Context, store StagingRepository, p *usageEventPayload) error {
	if p == nil {
		w.recordDroppedForPayload(dropReasonDecodeError, nil)
		return errors.New("usage payload is missing")
	}
	w.mu.Lock()
	if w.draining {
		w.mu.Unlock()
		w.recordDroppedForPayload(dropReasonShutdown, p)
		return errors.New("usage writer is draining")
	}
	w.mu.Unlock()
	if p.StagedOccurredAt.IsZero() {
		if occurred, err := time.Parse(time.RFC3339Nano, p.Timestamp); err == nil {
			p.StagedOccurredAt = occurred.UTC()
		} else {
			p.StagedOccurredAt = time.Now().UTC()
		}
	}
	raw, err := json.Marshal(p)
	if err != nil {
		w.recordDroppedForPayload(dropReasonDecodeError, p)
		return err
	}
	dedupeKey := p.UsageEventID
	if dedupeKey == "" {
		dedupeKey = p.CorrelationID
	}
	pendingID := stagedWriteID(dedupeKey, p.TaskID, raw)
	expiresAt := time.Now().UTC().Add(stagedUsageWriteTTL)
	if err := store.StageTaskUsageWrite(ctx, pendingID, dedupeKey, p.TaskID, raw, expiresAt); err != nil {
		reason := dropReasonStoreError
		if errors.Is(err, models.ErrTaskUsageWriteBackpressure) {
			reason = dropReasonStagedFull
		}
		w.recordStageOutcome("stage", "dropped", reason, p.usageTransport(), correlationForPayload(p))
		w.recordDroppedForPayload(reason, p)
		return err
	}
	staged := *p
	staged.stagedID = pendingID
	w.mu.Lock()
	if w.draining {
		w.mu.Unlock()
		return nil
	}
	select {
	case w.events <- &staged:
	default:
		// The bounded channel is only a wakeup; the durable row remains.
		w.recordStageOutcome("queue", "pending", dropReasonOverflow, p.usageTransport(), correlationForPayload(p))
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
	return nil
}

// processEvent implements AC-27's validate/ownership/insert stages for one
// dequeued event. occurred_at is acquired exactly once here, on the single
// serial worker, before the first (and only) repository call - the
// repository's own AC-32 retries never re-acquire it.
//
//nolint:cyclop // Durable acceptance classifies terminal, retry, and staged cleanup outcomes together.
func (w *Writer) processEvent(ctx context.Context, p *usageEventPayload) bool {
	if reason := validateStage(p); reason != "" {
		payload := &models.TaskUsageEvent{TaskID: p.TaskID, UsageEventID: p.UsageEventID, Transport: p.Transport}
		if p.Usage != nil {
			payload.CounterMode = p.Usage.CounterMode
		}
		w.recordStageOutcome("validation", "dropped", reason, p.usageTransport(), correlationForPayload(p))
		w.recordDropped(reason, payload.TaskID)
		w.finishStagedWrite(p)
		return true
	}

	occurredAt := p.StagedOccurredAt.UTC()
	if p.StagedOccurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	event := w.buildRow(ctx, p, occurredAt)
	if event == nil {
		w.recordStageOutcome("build", "dropped", dropReasonOverflow, p.usageTransport(), correlationForPayload(p))
		w.recordDroppedForPayload(dropReasonOverflow, p)
		w.finishStagedWrite(p)
		return true
	}

	var (
		err        error
		acceptance *models.TaskUsageAcceptance
	)
	if repo, ok := w.repo.(AcceptanceRepository); ok {
		acceptance, err = repo.AcceptTaskUsageEvent(ctx, event)
	} else {
		err = w.repo.CreateTaskUsageEvent(ctx, event)
	}
	if err != nil && errors.Is(err, sqliterepo.ErrDuplicateUsageEvent) {
		acceptance, err = &models.TaskUsageAcceptance{Status: models.UsageAcceptanceDuplicate, Reason: "duplicate"}, nil
	}
	switch {
	case err != nil && p.stagedID != "" && w.stagedOwnerDeleted(ctx, p.TaskID):
		w.recordStageOutcome("write", "dropped", "task_deleted", event.Transport, event.CorrelationID)
		w.finishStagedWrite(p)
	case err != nil:
		w.recordStageOutcome("write", "failed", dropReasonError, event.Transport, event.CorrelationID)
		if p != nil && p.stagedID != "" {
			return false
		}
		w.recordDroppedForPayload(dropReasonError, p)
	case acceptance != nil && acceptance.Status == models.UsageAcceptanceDuplicate:
		w.recordStageOutcome("receipt", "duplicate", dropReasonDuplicate, event.Transport, event.CorrelationID)
		w.recordDropped(dropReasonDuplicate, event.TaskID)
		w.finishStagedWrite(p)
	case acceptance != nil && acceptance.Status == models.UsageAcceptanceGap:
		w.recordAcceptedGap(ctx, p, event, acceptance)
	case acceptance != nil && !acceptance.WasWritten:
		w.recordStageOutcome("receipt", "duplicate", dropReasonDuplicate, event.Transport, event.CorrelationID)
		w.recordDropped(dropReasonDuplicate, event.TaskID)
		w.finishStagedWrite(p)
	default:
		w.recordStageOutcome("write", "accepted", "", event.Transport, event.CorrelationID)
		w.recordWritten(event.CostSource, event.Provider)
		w.publishUsageUpdated(ctx, event)
		w.offerNotice(event.TaskID, event.SessionID)
		w.finishStagedWrite(p)
	}
	return true
}

func (w *Writer) stagedOwnerDeleted(ctx context.Context, taskID string) bool {
	repo, ok := w.repo.(interface {
		GetTask(context.Context, string) (*models.Task, error)
	})
	if !ok {
		return false
	}
	_, err := repo.GetTask(ctx, taskID)
	return errors.Is(err, sqliterepo.ErrTaskNotFound)
}

func (w *Writer) recordAcceptedGap(ctx context.Context, p *usageEventPayload, event *models.TaskUsageEvent, acceptance *models.TaskUsageAcceptance) {
	w.recordStageOutcome("receipt", "gap", acceptance.Reason, event.Transport, event.CorrelationID)
	eventsGapTotal.Add(usageMetricLabel("reason", acceptance.Reason), 1)
	if acceptance.WasWritten {
		w.recordWritten(event.CostSource, event.Provider)
		w.publishUsageUpdated(ctx, event)
		w.offerNotice(event.TaskID, event.SessionID)
	}
	w.finishStagedWrite(p)
}

func (w *Writer) finishStagedWrite(p *usageEventPayload) {
	if p == nil || p.stagedID == "" {
		return
	}
	if store := w.stagingRepo(); store != nil {
		_ = store.DeleteTaskUsagePendingWrite(context.Background(), p.stagedID)
	}
}

func correlationForPayload(p *usageEventPayload) string {
	if p == nil {
		return ""
	}
	if p.CorrelationID != "" {
		return p.CorrelationID
	}
	if p.Usage != nil {
		return p.Usage.CorrelationID
	}
	return ""
}

func (p *usageEventPayload) usageTransport() string {
	if p == nil {
		return ""
	}
	if p.Transport != "" {
		return p.Transport
	}
	if p.Usage != nil && p.Usage.UsageTransport != "" {
		return p.Usage.UsageTransport
	}
	return ""
}

func (w *Writer) publishUsageUpdated(ctx context.Context, event *models.TaskUsageEvent) {
	if event == nil || event.SessionID == "" {
		return
	}
	w.mu.Lock()
	eb := w.eventBus
	w.mu.Unlock()
	if eb == nil {
		return
	}
	data := map[string]any{
		"task_id":        event.TaskID,
		"session_id":     event.SessionID,
		"turn_id":        event.TurnID,
		"usage_event_id": event.UsageEventID,
	}
	subject := events.BuildSessionUsageUpdatedSubject(event.SessionID)
	if err := eb.Publish(ctx, subject, bus.NewEvent(events.SessionUsageUpdated, "task-usage-writer", data)); err != nil && w.log != nil {
		w.log.Warn("failed to publish committed usage invalidation",
			zap.String("stage", "invalidation"),
			zap.String("correlation_id", event.CorrelationID),
			zap.Error(err))
	}
}
