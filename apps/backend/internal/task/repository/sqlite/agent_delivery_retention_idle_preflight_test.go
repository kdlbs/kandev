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
				assertIdleRetentionBatch(t, result, begins, 2)
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", events[0].StreamID, 2)

				if _, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_cursors SET retired_sequence = 1 WHERE stream_id = ?`), events[0].StreamID); err != nil {
					t.Fatal(err)
				}
				result, begins = runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				if begins != 1 || result.EventRowsRetired != 2 {
					t.Fatalf("resolved gap did not retire the prefix: begins=%d result=%+v", begins, result)
				}
			})

			t.Run("expired receipts behind an unsettled terminal", func(t *testing.T) {
				repo, events := seedRetentionBoundsStream(t, engine, "idle-terminal", 3, 1)
				pruneRetentionInboxPayloads(t, repo, events)
				result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				assertIdleRetentionBatch(t, result, begins, 3)
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id = ?", events[0].StreamID, 3)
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
	t *testing.T,
	repo *Repository,
	sessionID, incarnationID, streamID string,
	count int,
	receivedAt time.Time,
) []*models.AgentDeliveryEvent {
	t.Helper()
	ctx := context.Background()
	events := make([]*models.AgentDeliveryEvent, 0, count)
	for sequence := 1; sequence <= count; sequence++ {
		payload, err := json.Marshal(streams.AgentEvent{
			Type: streams.EventTypeMessageChunk, Text: fmt.Sprintf("%s-%d", streamID, sequence),
		})
		if err != nil {
			t.Fatalf("marshal retention stream event: %v", err)
		}
		event := &models.AgentDeliveryEvent{
			SessionID: sessionID, IncarnationID: incarnationID, HarnessGeneration: 1,
			StreamID: streamID, Sequence: int64(sequence), EventType: streams.EventTypeMessageChunk,
			Payload: payload, ReceivedAt: receivedAt,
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
