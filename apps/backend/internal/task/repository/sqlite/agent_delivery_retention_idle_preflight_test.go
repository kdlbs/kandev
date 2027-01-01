package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
)

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.1 AC-PLATFORM-DELIVERY-RETENTION-005.8 AC-PLATFORM-DELIVERY-RETENTION-006.1 AC-PLATFORM-DELIVERY-RETENTION-006.3
func TestDeliveryRetentionSkipsWriterForUnexpiredReceipts(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			t.Run("unexpired receipts", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-unexpired", 3, 0)
				pruneRetentionInboxPayloads(t, repo, events)
				repo.clockNow = func() time.Time { return events[0].ReceivedAt.Add(time.Hour) }
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				assertIdleRetentionBatch(t, result, begins, 0)
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", events[0].StreamID, 3)
			})

			t.Run("expired receipts behind a gap", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-gap", 3, 0)
				pruneRetentionInboxPayloads(t, repo, events[1:])
				if _, err := repo.db.Exec(repo.db.Rebind(`DELETE FROM agent_delivery_inbox WHERE stream_id = ? AND sequence = 1`), events[0].StreamID); err != nil {
					t.Fatal(err)
				}
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				assertIdleRetentionBatch(t, result, begins, 0)
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", events[0].StreamID, 2)

				if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_cursors SET retired_sequence = 1 WHERE stream_id = ?`), events[0].StreamID); err != nil {
					t.Fatal(err)
				}
				result, begins = runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				if begins != 1 || result.EventRowsRetired != 2 {
					t.Fatalf("resolved gap did not retire the prefix: begins=%d result=%+v", begins, result)
				}
			})

			t.Run("expired receipts after an unsettled terminal", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-terminal", 3, 1)
				pruneRetentionInboxPayloads(t, repo, events)
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				if begins != 1 || result.EventRowsRetired != 2 || result.EventRowsRetained.Terminal != 1 {
					t.Fatalf("terminal blocked later receipts: begins=%d result=%+v", begins, result)
				}
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ? AND terminal = 1", events[0].StreamID, 1)
				result, begins = runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				assertIdleRetentionBatch(t, result, begins, 0)
			})

			t.Run("age expiry", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-age", 3, 0)
				pruneRetentionInboxPayloads(t, repo, events)
				repo.clockNow = func() time.Time { return events[0].ReceivedAt.Add(time.Hour) }
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				assertIdleRetentionBatch(t, result, begins, 0)

				repo.clockNow = func() time.Time { return events[0].ReceivedAt.Add(26 * time.Hour) }
				result, begins = runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				if begins != 1 || result.EventRowsRetired != 3 {
					t.Fatalf("expired receipts were not retired: begins=%d result=%+v", begins, result)
				}
			})

			t.Run("event-count expiry", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-events", 3, 0)
				pruneRetentionInboxPayloads(t, repo, events)
				repo.clockNow = func() time.Time { return events[0].ReceivedAt.Add(time.Hour) }
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{ReplayEvents: 2})
				if begins != 1 || result.EventRowsRetired != 1 {
					t.Fatalf("count-expired prefix was not retired: begins=%d result=%+v", begins, result)
				}
			})
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionAdvancesPastFullPinnedReceiptPage(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			sessionID := "retention-page-starvation-session"
			incarnationID := "retention-page-starvation-incarnation"
			seedAgentDeliveryTestSession(t, repo, sessionID, incarnationID)
			pinnedStream := "stream-a-page-starvation"
			pinned := seedRetentionStreamEvents(t, repo, sessionID, incarnationID, pinnedStream, 4, base)
			retiringStream := "stream-b-page-starvation"
			retiring := seedRetentionStreamEvents(t, repo, sessionID, incarnationID, retiringStream, 1, base)
			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			all := append(append([]*models.AgentDeliveryEvent{}, pinned...), retiring...)
			pruneRetentionInboxPayloads(t, repo, all)
			// The first pinned receipt is missing, so the remaining pinned rows
			// cannot form a contiguous retired prefix.
			if _, err := repo.db.Exec(repo.db.Rebind(`DELETE FROM agent_delivery_inbox WHERE stream_id = ? AND sequence = 1`), pinnedStream); err != nil {
				t.Fatal(err)
			}
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", pinnedStream, 3)
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", retiringStream, 1)
			assertLaterStreamRetiredDespiteFullPinnedPage(t, repo)
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionWrapsPastProtectedReceiptTail(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			sessionID := "retention-protected-tail-session"
			incarnationID := "retention-protected-tail-incarnation"
			seedAgentDeliveryTestSession(t, repo, sessionID, incarnationID)
			earlierStream := "stream-a-late-expiry"
			earlier := seedRetentionStreamEvents(t, repo, sessionID, incarnationID, earlierStream, 2, base)
			protectedStream := "stream-b-protected-tail"
			protectedEvents := seedRetentionStreamEventsWithTerminal(
				t, repo, sessionID, incarnationID, protectedStream, 2, 1, base,
			)
			// The second earlier receipt is still inside the replay window until
			// time advances; the protected tail keeps the forward scan nonempty.
			if _, err := repo.db.Exec(repo.db.Rebind(`
				UPDATE agent_delivery_inbox SET projected_at = ?
				 WHERE stream_id = ? AND sequence = 2`), base.Add(3*time.Hour), earlierStream); err != nil {
				t.Fatal(err)
			}
			all := append(append([]*models.AgentDeliveryEvent{}, earlier...), protectedEvents...)
			pruneRetentionInboxPayloads(t, repo, all)

			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}
			first := drainRetentionExpiry(t, repo, options)
			if first.EventRowsRetired != 2 || first.EventRowsRetained.Terminal != 1 {
				t.Fatalf("first sweep did not expire both streams: %+v", first)
			}

			repo.clockNow = func() time.Time { return base.Add(30 * time.Hour) }
			retired := 0
			for pass := 0; pass < 4 && retired == 0; pass++ {
				result, _ := runRetentionBatchCountingWriterBegins(t, repo, options)
				retired += result.EventRowsRetired
			}
			if retired != 1 {
				t.Fatalf("earlier receipt stayed stranded behind the protected tail: retired=%d", retired)
			}
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", earlierStream, 0)
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ? AND terminal = 1", protectedStream, 1)
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RETENTION-005.5 AC-PLATFORM-DELIVERY-RETENTION-005.8
func TestDeliveryRetentionChecksReceiptPageWhenPrimaryFrontierIsUnchanged(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo := newRetentionTestRepo(t, engine)
			base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
			repo.clockNow = func() time.Time { return base }
			sessionID := "retention-unchanged-frontier-session"
			incarnationID := "retention-unchanged-frontier-incarnation"
			seedAgentDeliveryTestSession(t, repo, sessionID, incarnationID)
			compactA := "compact-a-unchanged-frontier"
			seedRetentionStreamEvents(t, repo, sessionID, incarnationID, compactA, 1, base)
			compactB := "compact-b-unchanged-frontier"
			seedRetentionStreamEvents(t, repo, sessionID, incarnationID, compactB, 1, base)
			pinnedStream := "stream-a-pinned-tail"
			pinned := seedRetentionStreamEventsWithTerminal(t, repo, sessionID, incarnationID, pinnedStream, 2, 1, base)
			eligibleStream := "stream-b-eligible-receipt"
			eligible := seedRetentionStreamEvents(t, repo, sessionID, incarnationID, eligibleStream, 1, base)
			pruneRetentionInboxPayloads(t, repo, append(pinned, eligible...))
			if _, err := repo.db.Exec(repo.db.Rebind(`
				UPDATE agent_delivery_effects SET state = 'pending', completed_at = NULL
				 WHERE stream_id IN (?, ?)`), compactA, compactB); err != nil {
				t.Fatal(err)
			}
			var compactAt time.Time
			if err := repo.db.QueryRow(repo.db.Rebind(`
				SELECT projected_at FROM agent_delivery_inbox
				 WHERE stream_id = ? AND sequence = 1`), compactB).Scan(&compactAt); err != nil {
				t.Fatal(err)
			}
			if _, err := repo.db.Exec(repo.db.Rebind(`
				UPDATE agent_delivery_retention_state
				   SET last_compaction_at = ?, last_compaction_stream_id = ?, last_compaction_sequence = 1
				 WHERE id = 1`), compactAt, compactB); err != nil {
				t.Fatal(err)
			}

			repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
			options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}
			retired := 0
			for pass := 0; pass < 8 && retired < 2; pass++ {
				result, _ := runRetentionBatchCountingWriterBegins(t, repo, options)
				retired += result.EventRowsRetired
			}
			if retired != 2 {
				t.Fatalf("receipt page was masked by the unchanged compaction page: retired=%d", retired)
			}
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", eligibleStream, 0)
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ? AND terminal = 1", pinnedStream, 1)
		})
	}
}

func assertLaterStreamRetiredDespiteFullPinnedPage(t *testing.T, repo *Repository) {
	t.Helper()
	options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: 2}
	retired := 0
	for pass := 0; pass < 4 && retired == 0; pass++ {
		result, _ := runRetentionBatchCountingWriterBegins(t, repo, options)
		retired += result.EventRowsRetired
	}
	if retired != 1 {
		t.Fatalf("later stream receipts were starved behind the full pinned page: retired=%d", retired)
	}
	assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", "stream-a-page-starvation", 3)
	assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", "stream-b-page-starvation", 0)
}

func seedRetentionStreamEvents(
	t testing.TB,
	repo *Repository,
	sessionID, incarnationID, streamID string,
	count int,
	receivedAt time.Time,
) []*models.AgentDeliveryEvent {
	t.Helper()
	return seedRetentionStreamEventsWithTerminal(
		t, repo, sessionID, incarnationID, streamID, count, 0, receivedAt,
	)
}

func seedRetentionStreamEventsWithTerminal(
	t testing.TB,
	repo *Repository,
	sessionID, incarnationID, streamID string,
	count, terminalSequence int,
	receivedAt time.Time,
) []*models.AgentDeliveryEvent {
	t.Helper()
	ctx := context.Background()
	events := make([]*models.AgentDeliveryEvent, 0, count)
	for sequence := 1; sequence <= count; sequence++ {
		eventType := streams.EventTypeMessageChunk
		if sequence == terminalSequence {
			eventType = streams.EventTypeComplete
		}
		payload, err := json.Marshal(streams.AgentEvent{
			Type: eventType, Text: fmt.Sprintf("%s-%d", streamID, sequence),
		})
		if err != nil {
			t.Fatalf("marshal retention stream event: %v", err)
		}
		event := &models.AgentDeliveryEvent{
			SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
			StreamID: streamID, Sequence: int64(sequence), EventType: eventType,
			Payload: payload, ReceivedAt: receivedAt, Terminal: sequence == terminalSequence,
		}
		inserted, err := repo.ReceiveAgentDeliveryEvent(ctx, event, int64(sequence))
		if err != nil || !inserted {
			t.Fatalf("receive retention stream event %s/%d = %v, err %v", streamID, sequence, inserted, err)
		}
		events = append(events, event)
	}
	effects := make([]*models.AgentDeliveryEffect, 0, len(events))
	for _, event := range events {
		effects = append(effects, completedRetentionEventEffect(event))
	}
	if _, err := repo.ProjectCanonicalAgentDeliveryEvents(ctx, events, effects); err != nil {
		t.Fatalf("project retention stream events: %v", err)
	}
	return events
}

func runRetentionBatchCountingWriterBegins(
	t *testing.T,
	repo *Repository,
	options models.AgentDeliveryRetentionBatchOptions,
) (models.AgentDeliveryRetentionBatchResult, int) {
	t.Helper()
	begins := 0
	repo.agentDeliveryRetentionBeginTxHook = func() { begins++ }
	t.Cleanup(func() { repo.agentDeliveryRetentionBeginTxHook = nil })
	result, err := repo.RunAgentDeliveryRetentionBatch(t.Context(), options)
	if err != nil {
		t.Fatalf("run retention batch: %v", err)
	}
	return result, begins
}

func assertIdleRetentionBatch(
	t *testing.T,
	result models.AgentDeliveryRetentionBatchResult,
	begins, wantCandidates int,
) {
	t.Helper()
	if begins != 0 {
		t.Fatalf("idle pass opened %d writer transactions", begins)
	}
	if result.Candidates != wantCandidates || result.EligibleCandidates != 0 || result.OldestEligibleAgeSeconds != -1 {
		t.Fatalf("idle backlog sample = %+v, want %d protected candidates", result, wantCandidates)
	}
	if result.DiscoveryBefore != result.DiscoveryAfter || result.DiscoveryAdvanced {
		t.Fatalf("idle pass moved discovery: %+v", result)
	}
	if result.EventPayloadsPruned+result.PromptPayloadsPruned+result.EventRowsRetired != 0 || result.PayloadBytesPruned != 0 {
		t.Fatalf("idle pass mutated retention evidence: %+v", result)
	}
}

func pruneRetentionInboxPayloads(
	t *testing.T,
	repo *Repository,
	events []*models.AgentDeliveryEvent,
) {
	t.Helper()
	for _, event := range events {
		hash := agentDeliveryEventHash(event)
		if _, err := repo.db.Exec(repo.db.Rebind(`
			UPDATE agent_delivery_inbox
			SET payload = ?, payload_pruned_at = ?, content_hash = ?, hash_version = 1, payload_bytes = ?
			WHERE stream_id = ? AND sequence = ?`),
			[]byte{}, repo.nowUTC(), hash, len(event.Payload), event.StreamID, event.Sequence,
		); err != nil {
			t.Fatalf("prune inbox payload %s/%d: %v", event.StreamID, event.Sequence, err)
		}
	}
}
