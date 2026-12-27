package sqlite

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/task/models"
	"github.com/stretchr/testify/require"
)

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionProtectedPagePersistsProgressOnly(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			fixture := seedProtectedProgressFixture(t, engine, "progress-only", 4)
			result, begins := runRetentionBatchCountingWriterBegins(
				t, fixture.repo, models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2},
			)
			if begins != 1 {
				t.Fatalf("protected page opened %d writer transactions, want one", begins)
			}
			if _, err := fixture.repo.agentDeliveryReloadStatement(); err == nil {
				t.Fatal("protected-only page ran the full locked proof reload")
			}
			if !result.DiscoveryAdvanced || result.DiscoveryBefore == result.DiscoveryAfter {
				t.Fatalf("protected page did not persist discovery progress: %+v", result)
			}
			if result.Candidates != 2 {
				t.Fatalf("protected page candidates = %d, want 2", result.Candidates)
			}
			if result.EventPayloadsPruned+result.PromptPayloadsPruned+result.EventRowsRetired != 0 ||
				result.PayloadBytesPruned != 0 {
				t.Fatalf("protected page mutated retention evidence: %+v", result)
			}
			if persisted := readDiscoveryVector(t, fixture.repo); persisted != result.DiscoveryAfter {
				t.Fatalf("persisted discovery = %+v, want %+v", persisted, result.DiscoveryAfter)
			}
			assertRetentionRowCount(t, fixture.repo, "agent_delivery_inbox", "stream_id = ?", fixture.streamID, 3)
			var retired int64
			if err := fixture.repo.db.QueryRow(fixture.repo.db.Rebind(
				`SELECT retired_sequence FROM agent_delivery_cursors WHERE stream_id = ?`),
				fixture.streamID).Scan(&retired); err != nil {
				t.Fatal(err)
			}
			if retired != 0 {
				t.Fatalf("protected page retired sequence %d", retired)
			}
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-006.6
func TestDeliveryRetentionProgressOnlyFallsBackWhenStateChanges(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}
			runBatch := func(repo *Repository) (models.AgentDeliveryRetentionBatchResult, error) {
				if engine != "Postgres" {
					return repo.RunAgentDeliveryRetentionBatch(t.Context(), options)
				}
				// This test proves the stale observation fallback; the public
				// 250 ms worker budget has separate coverage and is too tight for
				// a PostgreSQL service under CI load.
				longOptions := normalizeAgentDeliveryRetentionOptions(options)
				longOptions.WorkTimeout = 5 * time.Second
				ctx, cancel := context.WithTimeout(t.Context(), longOptions.WorkTimeout)
				defer cancel()
				return repo.runAgentDeliveryRetentionBatch(ctx, longOptions)
			}
			changed := seedProtectedProgressFixture(t, engine, "fallback", 4)
			reference := seedProtectedProgressFixture(t, engine, "fallback", 4)

			var mutateOnce sync.Once
			begins := 0
			changed.repo.agentDeliveryRetentionBeginTxHook = func() {
				begins++
				mutateOnce.Do(func() {
					setRetentionSweepPhase(t, changed.repo, agentDeliveryRetentionPhasePrompts)
				})
			}
			t.Cleanup(func() { changed.repo.agentDeliveryRetentionBeginTxHook = nil })
			changedResult, err := runBatch(changed.repo)
			require.NoError(t, err)

			setRetentionSweepPhase(t, reference.repo, agentDeliveryRetentionPhasePrompts)
			referenceBegins := 0
			reference.repo.agentDeliveryRetentionBeginTxHook = func() { referenceBegins++ }
			t.Cleanup(func() { reference.repo.agentDeliveryRetentionBeginTxHook = nil })
			referenceResult, err := runBatch(reference.repo)
			require.NoError(t, err)

			if begins != 2 {
				t.Fatalf("changed observation opened %d writer transactions, want short plus full fallback", begins)
			}
			if referenceBegins != 1 {
				t.Fatalf("reference observation opened %d writer transactions, want one short commit", referenceBegins)
			}
			if _, err := changed.repo.agentDeliveryReloadStatement(); err != nil {
				t.Fatal("changed observation did not fall back to the full locked proof")
			}
			if _, err := reference.repo.agentDeliveryReloadStatement(); err == nil {
				t.Fatal("reference observation ran the full locked proof instead of progress-only")
			}
			require.Equal(t, referenceResult, changedResult)
			if changedResult.EventPayloadsPruned+changedResult.EventRowsRetired != 0 {
				t.Fatalf("fallback mutated protected evidence: %+v", changedResult)
			}
			require.Equal(t, readRetentionProgress(t, reference.repo), readRetentionProgress(t, changed.repo))
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-006.6
func TestDeliveryRetentionProgressOnlyRollbackPublishesNothing(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			fixture := seedProtectedProgressFixture(t, engine, "progress-rollback", 4)
			before := readDiscoveryVector(t, fixture.repo)
			injected := errors.New("rollback progress-only")
			fixture.repo.agentDeliveryRetentionFailpoint = func(point string) error {
				if point == "after_progress" {
					return injected
				}
				return nil
			}
			result, err := fixture.repo.RunAgentDeliveryRetentionBatch(
				t.Context(), models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2},
			)
			if !errors.Is(err, injected) || result != (models.AgentDeliveryRetentionBatchResult{}) {
				t.Fatalf("rollback published progress: %+v %v", result, err)
			}
			if after := readDiscoveryVector(t, fixture.repo); after != before {
				t.Fatalf("rollback changed discovery: %+v -> %+v", before, after)
			}

			fixture.repo.agentDeliveryRetentionFailpoint = nil
			ctx, cancel := context.WithCancel(t.Context())
			fixture.repo.agentDeliveryRetentionBeginTxHook = cancel
			t.Cleanup(func() { fixture.repo.agentDeliveryRetentionBeginTxHook = nil })
			result, err = fixture.repo.runAgentDeliveryRetentionBatch(
				ctx, normalizeAgentDeliveryRetentionOptions(models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}),
			)
			if !errors.Is(err, context.Canceled) || result != (models.AgentDeliveryRetentionBatchResult{}) {
				t.Fatalf("cancellation published progress: %+v %v", result, err)
			}
			if after := readDiscoveryVector(t, fixture.repo); after != before {
				t.Fatalf("cancellation changed discovery: %+v -> %+v", before, after)
			}
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.1 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionResetIdleProtectedPageSkipsWriter(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			fixture := seedProtectedProgressFixture(t, engine, "reset-idle", 4)
			result, begins := runRetentionBatchCountingWriterBegins(
				t, fixture.repo, models.AgentDeliveryRetentionBatchOptions{},
			)
			assertIdleRetentionBatch(t, result, begins, 3)
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionProtectedPageAdvancesToLaterEligible(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			fixture := seedProtectedProgressFixture(t, engine, "later-eligible", 4)
			base := time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC)
			laterStream := "zz-retention-progress-later-eligible-" + engine
			fixture.repo.clockNow = func() time.Time { return base }
			later := seedRetentionStreamEvents(
				t, fixture.repo, fixture.sessionID, fixture.incarnationID, laterStream, 3, base,
			)
			pruneRetentionInboxPayloads(t, fixture.repo, later)
			fixture.repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }

			options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}
			first, begins := runRetentionBatchCountingWriterBegins(t, fixture.repo, options)
			if begins != 1 || !first.DiscoveryAdvanced || first.EventRowsRetired != 0 {
				t.Fatalf("protected first page did not use progress-only commit: begins=%d %+v", begins, first)
			}
			if _, err := fixture.repo.agentDeliveryReloadStatement(); err == nil {
				t.Fatal("protected first page ran the full locked proof reload")
			}
			retired := 0
			for pass := 0; pass < 8 && retired < 3; pass++ {
				result, _ := runRetentionBatchCountingWriterBegins(t, fixture.repo, options)
				retired += result.EventRowsRetired
			}
			if retired != 3 {
				t.Fatalf("later eligible receipts retired = %d, want 3", retired)
			}
			assertRetentionRowCount(t, fixture.repo, "agent_delivery_inbox", "stream_id = ?", fixture.streamID, 3)
			assertRetentionRowCount(t, fixture.repo, "agent_delivery_inbox", "stream_id = ?", laterStream, 0)
		})
	}
}

type protectedProgressFixture struct {
	repo          *Repository
	sessionID     string
	incarnationID string
	streamID      string
}

func seedProtectedProgressFixture(
	t *testing.T,
	engine, suffix string,
	count int,
) protectedProgressFixture {
	t.Helper()
	repo := newRetentionTestRepo(t, engine)
	base := time.Date(2025, 5, 6, 7, 8, 9, 0, time.UTC)
	repo.clockNow = func() time.Time { return base }
	sessionID := "retention-progress-only-session-" + suffix
	incarnationID := "retention-progress-only-incarnation-" + suffix
	seedAgentDeliveryTestSession(t, repo, sessionID, incarnationID)
	streamID := "retention-progress-only-stream-" + suffix
	events := seedRetentionStreamEvents(t, repo, sessionID, incarnationID, streamID, count, base)
	pruneRetentionInboxPayloads(t, repo, events)
	// The missing first receipt prevents the remaining page from forming a
	// contiguous retired prefix, so every discovered receipt stays protected.
	if _, err := repo.db.Exec(repo.db.Rebind(
		`DELETE FROM agent_delivery_inbox WHERE stream_id = ? AND sequence = 1`), streamID,
	); err != nil {
		t.Fatal(err)
	}
	repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
	return protectedProgressFixture{
		repo: repo, sessionID: sessionID, incarnationID: incarnationID, streamID: streamID,
	}
}

func setRetentionSweepPhase(t *testing.T, repo *Repository, phase string) {
	t.Helper()
	if _, err := repo.db.Exec(repo.db.Rebind(
		`UPDATE agent_delivery_retention_state SET sweep_phase = ? WHERE id = 1`), phase,
	); err != nil {
		t.Fatal(err)
	}
}

func readRetentionProgress(t *testing.T, repo *Repository) agentDeliveryRetentionProgress {
	t.Helper()
	tx, err := repo.db.BeginTxx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	progress, err := loadAgentDeliveryRetentionProgress(t.Context(), tx, repo.db.Rebind)
	if err != nil {
		t.Fatal(err)
	}
	return progress
}
