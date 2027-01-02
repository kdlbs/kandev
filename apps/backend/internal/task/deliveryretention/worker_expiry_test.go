package deliveryretention

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/db"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type scriptedExpiryRepository struct {
	productivePhaseRepository
	results []models.AgentDeliveryRetentionBatchResult
	err     error
	errs    map[int]error
}

func (r *scriptedExpiryRepository) RunAgentDeliveryRetentionBatch(context.Context, models.AgentDeliveryRetentionBatchOptions) (models.AgentDeliveryRetentionBatchResult, error) {
	call := r.calls["retention"]
	r.calls["retention"]++
	if r.err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, r.err
	}
	if err := r.errs[call]; err != nil {
		return models.AgentDeliveryRetentionBatchResult{}, err
	}
	if call >= len(r.results) {
		return models.AgentDeliveryRetentionBatchResult{}, nil
	}
	return r.results[call], nil
}

func newScriptedExpiryWorker(t *testing.T, repo *scriptedExpiryRepository) (*Worker, *observer.ObservedLogs) {
	t.Helper()
	repo.calls = map[string]int{}
	core, logs := observer.New(zap.DebugLevel)
	log, err := logger.NewFromZap(zap.New(core))
	require.NoError(t, err)
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	return New(repo, db.NewPool(nil, nil), Options{Now: func() time.Time { return now }, Logger: log}), logs
}

// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.4
func TestDeliveryRetentionExpiryDiagnostics(t *testing.T) {
	t.Run("retained and removed counts stay separate", func(t *testing.T) {
		repo := &scriptedExpiryRepository{results: []models.AgentDeliveryRetentionBatchResult{
			{Candidates: BackgroundBatchRows, EventRowsRetained: models.AgentDeliveryRetainedReceipts{Terminal: 2, Oversize: 1}},
			{Candidates: 5, EventRowsRetired: 4, EventRowsRetained: models.AgentDeliveryRetainedReceipts{Permission: 1}},
		}}
		worker, logs := newScriptedExpiryWorker(t, repo)
		snapshot := worker.runPass(t.Context())
		worker.report(snapshot)
		require.Equal(t, 3, repo.calls["retention"], "a batch that only retains rows must continue the pass")
		require.Equal(t, 4, snapshot.EventRowsRetired)
		require.True(t, snapshot.SampleLimitReached)
		fields := logs.FilterMessage("agent_delivery.retention.snapshot").All()[0].ContextMap()
		for name, want := range map[string]int64{"event_rows_retired": 4, "event_rows_retained": 4, "retained_terminal": 2, "retained_oversize": 1, "retained_permission": 1, "retained_effect": 0} {
			require.Equal(t, want, fields[name], name)
		}
	})

	t.Run("a deadline names its source", func(t *testing.T) {
		repo := &scriptedExpiryRepository{err: &repoerrors.AgentDeliveryDiscoveryError{Source: "receipts", Err: context.DeadlineExceeded}}
		worker, logs := newScriptedExpiryWorker(t, repo)
		worker.report(worker.runPass(t.Context()))
		for _, message := range []string{"agent_delivery.retention.batch_failed", "agent_delivery.retention.snapshot"} {
			fields := logs.FilterMessage(message).All()[0].ContextMap()
			require.Equal(t, "receipts", fields["source"], message)
			require.Equal(t, failureDeadline, fields["reason"], message)
		}
	})

	t.Run("only a deadline that lowers the ceiling is routine", func(t *testing.T) {
		repo := &scriptedExpiryRepository{err: context.DeadlineExceeded}
		worker, logs := newScriptedExpiryWorker(t, repo)
		worker.recordBatchFailure(t.Context(), "retention", failureDeadline, context.DeadlineExceeded)
		worker.batchRows["retention"] = 1
		worker.recordBatchFailure(t.Context(), "retention", failureDeadline, context.DeadlineExceeded)
		worker.recordBatchFailure(t.Context(), "orphans", "error", errors.New("structural"))
		entries := logs.FilterMessage("agent_delivery.retention.batch_failed").All()
		require.Len(t, entries, 3)
		require.Equal(t, zap.DebugLevel, entries[0].Level)
		require.Equal(t, zap.WarnLevel, entries[1].Level, "a single row cannot shrink further")
		require.Equal(t, zap.WarnLevel, entries[2].Level)
	})

	t.Run("a pass that only lowered the ceiling is routine", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			err  error
			rows int
			want zapcore.Level
		}{
			{"lowered", context.DeadlineExceeded, 2, zap.InfoLevel},
			{"single row", context.DeadlineExceeded, 1, zap.WarnLevel},
			{"other error", errors.New("structural"), 2, zap.WarnLevel},
		} {
			worker, logs := newScriptedExpiryWorker(t, &scriptedExpiryRepository{errs: map[int]error{0: tc.err}})
			worker.batchRows = map[string]int{"retention": tc.rows}
			worker.report(worker.runPass(t.Context()))
			entry := logs.FilterMessage("agent_delivery.retention.snapshot").All()[0]
			require.Equal(t, tc.want, entry.Level, tc.name)
			require.EqualValues(t, 1, entry.ContextMap()["failed_batches"], tc.name)
		}
	})

	t.Run("a corrupt receipt logs no identity", func(t *testing.T) {
		repo := &scriptedExpiryRepository{err: fmt.Errorf("agent delivery event private-stream/7: %w", repoerrors.ErrAgentDeliveryReceiptCorrupt)}
		worker, logs := newScriptedExpiryWorker(t, repo)
		worker.report(worker.runPass(t.Context()))
		for _, entry := range logs.All() {
			require.NotContains(t, fmt.Sprint(entry.ContextMap()), "private-stream")
		}
	})
}

// A long stream gets one share for each sweep. The next sweep must follow at
// once while the last one expired rows, and must not follow otherwise.
// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.3
func TestDeliveryRetentionWorkerRepeatsProductiveSweep(t *testing.T) {
	visit := func(before, after string, retired int) models.AgentDeliveryRetentionBatchResult {
		return models.AgentDeliveryRetentionBatchResult{
			DiscoveryBefore:  models.AgentDeliveryRetentionDiscovery{ReceiptStreamID: before},
			DiscoveryAfter:   models.AgentDeliveryRetentionDiscovery{ReceiptStreamID: after},
			EventRowsRetired: retired,
		}
	}
	repo := &scriptedExpiryRepository{results: []models.AgentDeliveryRetentionBatchResult{
		visit("", "long", 50), visit("long", "middle", 0), visit("middle", "", 0),
		visit("", "long", 50), visit("long", "middle", 0), visit("middle", "", 0),
		visit("", "long", 0), visit("long", "middle", 0), visit("middle", "", 0),
		visit("", "long", 0),
	}}
	worker, _ := newScriptedExpiryWorker(t, repo)
	snapshot := worker.runPass(t.Context())
	require.Equal(t, 100, snapshot.EventRowsRetired)
	require.Equal(t, 10, repo.calls["retention"], "an idle sweep must end the phase after the payload source had its turn")
}

// A full protected payload page leaves the discovery vector unchanged, but the
// payload source has not exhausted the receipt backlog. It counts as one empty
// source so receipt cleanup continues in the same pass.
func TestDeliveryRetentionWorkerContinuesReceiptsAfterProtectedPayloadPage(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stable := models.AgentDeliveryRetentionDiscovery{
		CompactionValid: true, CompactionAt: at, CompactionStreamID: "protected",
		CompactionSequence: 2, ReceiptStreamID: "receipts", ReceiptSequence: 1,
	}
	removal := models.AgentDeliveryRetentionBatchResult{
		DiscoveryBefore: stable, DiscoveryAfter: stable, EventRowsRetired: 10,
	}
	protectedPage := models.AgentDeliveryRetentionBatchResult{
		DiscoveryBefore: stable, DiscoveryAfter: stable, Candidates: BackgroundBatchRows,
	}
	repo := &scriptedExpiryRepository{results: []models.AgentDeliveryRetentionBatchResult{
		removal,
		protectedPage,
		removal,
	}}
	worker, _ := newScriptedExpiryWorker(t, repo)
	snapshot := worker.runPass(t.Context())
	require.Equal(t, 20, snapshot.EventRowsRetired,
		"receipt cleanup must continue after a protected payload page")
	require.GreaterOrEqual(t, repo.calls["retention"], 4)
}

// Batches alternate between payloads and receipts. After the payload sweep wraps,
// its pages hold only protected rows and remove nothing. They must not end the
// phase before the receipt sweep finishes, and must not keep an idle phase running.
func TestDeliveryRetentionWorkerFinishesReceiptSweepAfterPayloadWrap(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	at := func(stream string, hour int) models.AgentDeliveryRetentionDiscovery {
		return models.AgentDeliveryRetentionDiscovery{
			ReceiptStreamID: stream, CompactionValid: true, CompactionStreamID: "protected",
			CompactionAt: base.Add(time.Duration(hour) * time.Hour),
		}
	}
	batch := func(before, after models.AgentDeliveryRetentionDiscovery, retired int) models.AgentDeliveryRetentionBatchResult {
		return models.AgentDeliveryRetentionBatchResult{DiscoveryBefore: before, DiscoveryAfter: after, EventRowsRetired: retired}
	}
	repo := &scriptedExpiryRepository{results: []models.AgentDeliveryRetentionBatchResult{
		batch(at("a", 90), at("b", 90), 50),
		batch(at("b", 90), at("b", 1), 0), // The payload sweep wraps.
		batch(at("b", 1), at("c", 1), 0),
		batch(at("c", 1), at("c", 2), 0),
		batch(at("c", 2), at("", 2), 0), // A productive receipt sweep wraps.
		batch(at("", 2), at("", 3), 0),
		batch(at("", 3), at("a", 3), 50),
		batch(at("a", 3), at("a", 4), 0),
		batch(at("a", 4), at("", 4), 0),
		batch(at("", 4), at("", 5), 0),
		batch(at("", 5), at("c", 5), 0),
		batch(at("c", 5), at("c", 6), 0),
		batch(at("c", 6), at("", 6), 0), // This sweep removed nothing.
	}}
	calls := len(repo.results)
	for hour := 6; hour < 20; hour++ {
		repo.results = append(repo.results, batch(at("", hour), at("", hour+1), 0))
	}
	worker, _ := newScriptedExpiryWorker(t, repo)
	snapshot := worker.runPass(t.Context())
	require.Equal(t, 100, snapshot.EventRowsRetired)
	require.Equal(t, calls, repo.calls["retention"])
}

// On a busy host most passes contain an expired batch. The backlog must still
// drain, so only passes without removals may raise the delay.
func TestDeliveryRetentionWorkerDeadlineBackoffFollowsCleanup(t *testing.T) {
	removal := models.AgentDeliveryRetentionBatchResult{EventRowsRetired: 50}
	retained := models.AgentDeliveryRetentionBatchResult{EventRowsRetained: models.AgentDeliveryRetainedReceipts{Terminal: 50}}
	for _, test := range []struct {
		name    string
		results []models.AgentDeliveryRetentionBatchResult
		errs    map[int]error
		want    []int
	}{
		{
			name:    "deadlines after removals",
			results: []models.AgentDeliveryRetentionBatchResult{removal, {}, removal, {}, removal, {}},
			errs:    map[int]error{1: context.DeadlineExceeded, 3: context.DeadlineExceeded, 5: context.DeadlineExceeded},
			want:    []int{1, 1, 1},
		},
		{
			name:    "deadlines after retained rows only",
			results: []models.AgentDeliveryRetentionBatchResult{retained, {}, retained, {}, retained, {}},
			errs:    map[int]error{1: context.DeadlineExceeded, 3: context.DeadlineExceeded, 5: context.DeadlineExceeded},
			want:    []int{1, 2, 3},
		},
		{
			name: "deadlines without removals",
			errs: map[int]error{0: context.DeadlineExceeded, 1: context.DeadlineExceeded, 2: context.DeadlineExceeded},
			want: []int{1, 2, 3},
		},
		{
			name:    "other errors after removals",
			results: []models.AgentDeliveryRetentionBatchResult{removal, {}, removal, {}},
			errs:    map[int]error{1: errors.New("storage unavailable"), 3: errors.New("storage unavailable")},
			want:    []int{1, 2},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo := &scriptedExpiryRepository{results: test.results, errs: test.errs}
			repo.calls = map[string]int{}
			clock := newFakeClock()
			worker := New(repo, db.NewPool(nil, nil), Options{
				After:      clock.After,
				RetryDelay: func(attempt int) time.Duration { return time.Duration(attempt) * time.Second },
			})
			require.NoError(t, worker.Start(t.Context()))
			defer worker.Stop()
			for _, attempt := range test.want {
				fireAfter(t, clock, time.Duration(attempt)*time.Second)
			}
		})
	}
}
