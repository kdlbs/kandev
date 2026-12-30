package sqlite

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/task/models"
	"github.com/kandev/kandev/internal/task/repository/repoerrors"
	"github.com/stretchr/testify/require"
)

const retentionExpiryMaxBatches = 80

// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.1
func TestDeliveryRetentionExpiryPastProtected(t *testing.T) {
	guards := map[string]models.AgentDeliveryRetainedReceipts{
		"terminal":           {Terminal: 1},
		"permission":         {Permission: 1},
		"unknown":            {Unsupported: 1},
		"user_role":          {Unsupported: 1},
		"missing_submission": {Submission: 1},
		"pending":            {Effect: 1},
		"missing_effect":     {Effect: 1},
		"unknown_effect":     {Effect: 1},
	}
	for _, engine := range []string{"SQLite", "Postgres"} {
		for guard, want := range guards {
			t.Run(engine+"/"+guard, func(t *testing.T) {
				repo, events := seedRetentionControls(t, engine)
				if guard == "permission" {
					protectRetentionPermission(t, repo, events[0])
				} else {
					protectRetentionControl(t, repo, events[0], guard)
				}
				before := retentionEvidence(t, repo, events[0].StreamID, 1)
				total := drainRetentionExpiry(t, repo, models.AgentDeliveryRetentionBatchOptions{})
				require.Equal(t, len(events)-1, total.EventRowsRetired)
				require.Equal(t, want, total.EventRowsRetained)
				after := retentionEvidence(t, repo, events[0].StreamID, 1)
				if guard == "missing_submission" {
					// Canonical output can compact without submission proof. Its receipt stays.
					before, after = before[1:], after[1:]
				}
				require.Equal(t, before, after)
				assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id=?", events[0].StreamID, 1)
				require.Equal(t, int64(len(events)), retentionCheckpoint(t, repo, events[0].StreamID))
			})
		}
	}
}

// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.1 AC-PLATFORM-DELIVERY-RECLAMATION-001.3
func TestDeliveryRetentionExpiryStopsBeforeTransientPosition(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		for _, stop := range []string{"gap", "recent", "unprojected", "grace"} {
			t.Run(engine+"/"+stop, func(t *testing.T) {
				repo, streamID, base := seedRetentionExpiryStream(t, engine, 8)
				options := models.AgentDeliveryRetentionBatchOptions{}
				var query string
				args := []any{streamID}
				switch stop {
				case "gap":
					query = `DELETE FROM agent_delivery_inbox WHERE stream_id=? AND sequence=5`
				case "recent":
					query = `UPDATE agent_delivery_inbox SET projected_at=? WHERE stream_id=? AND sequence=5`
					args = []any{base.Add(25 * time.Hour), streamID}
				case "unprojected":
					query = `UPDATE agent_delivery_inbox SET projected_at=NULL WHERE stream_id=? AND sequence=5`
				case "grace":
					// The event count expired this position, but its effect may still settle.
					options.ReplayEvents = 1
					query = `UPDATE agent_delivery_inbox SET projected_at=? WHERE stream_id=? AND sequence=5`
					args = []any{base.Add(26*time.Hour - time.Minute), streamID}
					_, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_effects SET state='pending',completed_at=NULL WHERE stream_id=? AND sequence=5`), streamID)
					require.NoError(t, err)
				}
				_, err := repo.db.Exec(repo.db.Rebind(query), args...)
				require.NoError(t, err)
				total := drainRetentionExpiry(t, repo, options)
				require.Equal(t, 4, total.EventRowsRetired)
				require.Zero(t, total.EventRowsRetained.Total())
				require.Equal(t, int64(4), retentionCheckpoint(t, repo, streamID))
			})
		}
	}
}

// A payload that only waits for batch capacity must be removed later. A payload
// that can never fit one batch is retained instead of blocking its stream.
// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.1
func TestDeliveryRetentionExpiryPayloadCapacity(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo, streamID, _ := seedRetentionExpiryStream(t, engine, 8)
			var size int64
			require.NoError(t, repo.db.QueryRow(repo.db.Rebind(`SELECT LENGTH(payload) FROM agent_delivery_inbox WHERE stream_id=? AND sequence=1`), streamID).Scan(&size))
			options := models.AgentDeliveryRetentionBatchOptions{MaxPayloadBytes: size + 1}
			_, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_inbox SET payload=?,payload_bytes=?,content_hash='',hash_version=0 WHERE stream_id=? AND sequence=3`),
				[]byte(`{"type":"message_chunk","text":"`+strings.Repeat("y", int(size))+`"}`), 0, streamID)
			require.NoError(t, err)
			total := drainRetentionExpiry(t, repo, options)
			require.Equal(t, 7, total.EventRowsRetired)
			require.Equal(t, models.AgentDeliveryRetainedReceipts{Oversize: 1}, total.EventRowsRetained)
			assertRetentionRowCount(t, repo, "agent_delivery_inbox", "stream_id=?", streamID, 1)
			require.Equal(t, int64(8), retentionCheckpoint(t, repo, streamID))
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.2
func TestDeliveryRetentionExpiryReplay(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			ctx := t.Context()
			repo, terminal, advance := seedRetentionPromptOutcome(t, engine, "expiry-replay", models.DeliverySubmissionCompleted)
			_, err := repo.PutAgentDeliveryEffect(ctx, completedRetentionEventEffect(&terminal))
			require.NoError(t, err)
			events := []*models.AgentDeliveryEvent{&terminal}
			for sequence, kind := range []string{streams.EventTypePermissionRequest, streams.EventTypeMessageChunk, streams.EventTypeMessageChunk} {
				next := terminal
				next.Sequence, next.Terminal, next.SubmissionID, next.EventType = int64(sequence+2), false, "", kind
				next.ContentHash, next.HashVersion, next.PayloadBytes = "", 0, 0
				next.Payload, err = json.Marshal(streams.AgentEvent{Type: kind, Text: fmt.Sprintf("successor %d", sequence)})
				require.NoError(t, err)
				inserted, receiveErr := repo.ReceiveAgentDeliveryEvent(ctx, &next, next.Sequence)
				require.NoError(t, receiveErr)
				require.True(t, inserted)
				if kind == streams.EventTypeMessageChunk {
					_, err = repo.ProjectCanonicalAgentDeliveryEvent(ctx, &next, completedRetentionEventEffect(&next))
				} else {
					_, err = repo.ProjectAgentDeliveryEvent(ctx, &next, completedRetentionEventEffect(&next))
				}
				require.NoError(t, err)
				events = append(events, &next)
			}
			history := retentionCanonicalContent(t, repo, terminal.SessionID)
			advance(26 * time.Hour)
			total := drainRetentionExpiry(t, repo, models.AgentDeliveryRetentionBatchOptions{})
			require.Equal(t, 2, total.EventRowsRetired)
			require.Equal(t, models.AgentDeliveryRetainedReceipts{Terminal: 1, Permission: 1}, total.EventRowsRetained)

			reopened := NewWithInitializedDB(repo.db, repo.ro, repo.log)
			reopened.clockNow = repo.clockNow
			t.Cleanup(func() { _ = reopened.Close() })
			evidence := retentionEvidence(t, reopened, terminal.StreamID, 0)
			for _, event := range events {
				replay := *event
				inserted, replayErr := reopened.ReceiveAgentDeliveryEvent(ctx, &replay, 4)
				require.ErrorIs(t, replayErr, repoerrors.ErrAgentDeliveryReplayExpired)
				require.False(t, inserted)
			}
			require.Equal(t, evidence, retentionEvidence(t, reopened, terminal.StreamID, 0))

			putRetentionWorkflowOutcome(t, reopened, terminal, models.DeliveryWorkflowOutcomeNotRequired, retentionPromptTurnID(t, terminal))
			settled, err := reopened.CompleteAgentDeliveryTerminalSettlement(ctx, terminalRetentionEffectKey(terminal), time.Time{})
			require.NoError(t, err)
			require.True(t, settled)
			effect, err := reopened.GetAgentDeliveryEffect(ctx, terminalRetentionEffectKey(terminal))
			require.NoError(t, err)
			require.Equal(t, models.DeliveryEffectCompleted, effect.State)
			require.Equal(t, history, retentionCanonicalContent(t, reopened, terminal.SessionID))

			// New output continues after the retained evidence and drains normally.
			next := *events[3]
			next.Sequence, next.ContentHash, next.HashVersion, next.PayloadBytes = 5, "", 0, 0
			next.ProjectedAt, next.PayloadPrunedAt, next.ReceivedAt = nil, nil, reopened.nowUTC()
			inserted, err := reopened.ReceiveAgentDeliveryEvent(ctx, &next, 5)
			require.NoError(t, err)
			require.True(t, inserted)
			_, err = reopened.ProjectCanonicalAgentDeliveryEvent(ctx, &next, completedRetentionEventEffect(&next))
			require.NoError(t, err)
			advance(52 * time.Hour)
			require.Equal(t, 1, drainRetentionExpiry(t, reopened, models.AgentDeliveryRetentionBatchOptions{}).EventRowsRetired)
			require.Equal(t, int64(5), retentionCheckpoint(t, reopened, terminal.StreamID))
		})
	}
}

// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.3
func TestDeliveryRetentionExpiryBudget(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		for _, limit := range []int{1, 50} {
			t.Run(fmt.Sprintf("%s/%d", engine, limit), func(t *testing.T) {
				repo := newRetentionTestRepo(t, engine)
				base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
				repo.clockNow = func() time.Time { return base }
				seedAgentDeliveryTestSession(t, repo, "budget-session", "budget-incarnation")
				head := seedRetentionStreamEvents(t, repo, "budget-session", "budget-incarnation", "a-head", 9, base)
				later := seedRetentionStreamEvents(t, repo, "budget-session", "budget-incarnation", "z-later", 3, base)
				_, err := repo.db.Exec(`UPDATE agent_delivery_effects SET state='pending',completed_at=NULL WHERE stream_id='a-head' AND sequence=1`)
				require.NoError(t, err)
				for index := range 12 {
					_, err := repo.db.Exec(repo.db.Rebind(`INSERT INTO agent_delivery_cursors
						(stream_id,session_id,incarnation_id,harness_generation,updated_at) VALUES (?,?,?,1,?)`),
						fmt.Sprintf("m-empty-%02d", index), "budget-session", "budget-incarnation", base)
					require.NoError(t, err)
				}
				_, err = repo.db.Exec(`UPDATE agent_delivery_retention_state SET last_stream_id='a-head',last_sequence=4 WHERE id=1`)
				require.NoError(t, err)
				repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }

				options := models.AgentDeliveryRetentionBatchOptions{MaxCandidates: limit}
				total := drainRetentionExpiry(t, repo, options)
				require.Equal(t, len(head)+len(later)-1, total.EventRowsRetired)
				require.Equal(t, models.AgentDeliveryRetainedReceipts{Effect: 1}, total.EventRowsRetained)
				for batch := 0; batch < 6; batch++ {
					_, _ = runRetentionBatchCountingWriterBegins(t, repo, options)
				}
				if limit > 1 {
					_, begins := runRetentionBatchCountingWriterBegins(t, repo, options)
					require.Zero(t, begins, "an idle sweep at reset must not open a writer")
				}
			})
		}
	}
}

// Issue 6393: recent receipts must cost one lookup per stream, not one per row.
// @covers AC-PLATFORM-DELIVERY-RECLAMATION-001.3
func TestDeliveryRetentionExpiryRecentReceiptsReadOneRowPerStream(t *testing.T) {
	for _, engine := range []string{"SQLite", "Postgres"} {
		t.Run(engine, func(t *testing.T) {
			repo, events := seedRetentionBoundsStream(t, engine, "recent-window", 1, 0)
			seedRetentionStorageRows(t, repo, events[0], 6000, 64)
			recent := repo.nowUTC().Add(-2 * time.Hour)
			_, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_inbox SET projected_at=?,payload_pruned_at=?`), recent, recent)
			require.NoError(t, err)
			_, err = repo.db.Exec("ANALYZE")
			require.NoError(t, err)
			query, args := agentDeliveryReceiptFrontierQuery("", 200, repo.nowUTC().Add(-24*time.Hour), agentDeliveryRetentionCompactEventLimit)
			if engine == "SQLite" {
				plan := retentionSQLiteExplain(t, repo, query, args)
				require.NotContains(t, plan, "SCAN i")
				require.Contains(t, plan, "(stream_id=? AND sequence=?)")
			} else {
				plan := retentionExplainPostgres(t, repo, "(ANALYZE, BUFFERS, FORMAT JSON)", query, args)
				require.LessOrEqual(t, retentionPostgresInboxRows(plan), float64(1))
			}
			result, begins := runRetentionBatchCountingWriterBegins(t, repo, models.AgentDeliveryRetentionBatchOptions{})
			assertIdleRetentionBatch(t, result, begins, 0)
		})
	}
}

func retentionPostgresInboxRows(plan retentionPostgresPlan) float64 {
	var rows float64
	if plan.Relation == "agent_delivery_inbox" {
		rows = (plan.Rows + plan.Removed) * plan.Loops
	}
	for _, child := range plan.Plans {
		rows += retentionPostgresInboxRows(child)
	}
	return rows
}

func seedRetentionExpiryStream(t *testing.T, engine string, count int) (*Repository, string, time.Time) {
	t.Helper()
	repo := newRetentionTestRepo(t, engine)
	base := time.Date(2025, 4, 5, 6, 7, 8, 0, time.UTC)
	repo.clockNow = func() time.Time { return base }
	seedAgentDeliveryTestSession(t, repo, "expiry-session", "expiry-incarnation")
	seedRetentionStreamEvents(t, repo, "expiry-session", "expiry-incarnation", "expiry-stream", count, base)
	repo.clockNow = func() time.Time { return base.Add(26 * time.Hour) }
	return repo, "expiry-stream", base
}

func protectRetentionPermission(t *testing.T, repo *Repository, event *models.AgentDeliveryEvent) {
	t.Helper()
	changed := *event
	changed.EventType = streams.EventTypePermissionRequest
	changed.Payload = []byte(`{"type":"permission_request"}`)
	_, err := repo.db.Exec(repo.db.Rebind(`UPDATE agent_delivery_inbox
		SET event_type=?,payload=?,content_hash=?,payload_bytes=? WHERE stream_id=? AND sequence=?`),
		changed.EventType, changed.Payload, agentDeliveryEventHash(&changed), len(changed.Payload), event.StreamID, event.Sequence)
	require.NoError(t, err)
}

// drainRetentionExpiry runs batches until a whole sweep changes nothing.
func drainRetentionExpiry(t *testing.T, repo *Repository, options models.AgentDeliveryRetentionBatchOptions) models.AgentDeliveryRetentionBatchResult {
	t.Helper()
	var total models.AgentDeliveryRetentionBatchResult
	limit := normalizeAgentDeliveryRetentionOptions(options).MaxCandidates
	for range retentionExpiryMaxBatches {
		result, err := repo.RunAgentDeliveryRetentionBatch(t.Context(), options)
		require.NoError(t, err)
		require.LessOrEqual(t, result.Candidates, limit)
		total.EventRowsRetired += result.EventRowsRetired
		total.EventRowsRetained.Add(result.EventRowsRetained)
	}
	return total
}

func retentionCheckpoint(t *testing.T, repo *Repository, streamID string) int64 {
	t.Helper()
	cursor, err := repo.GetAgentDeliveryCursor(t.Context(), streamID)
	require.NoError(t, err)
	return cursor.RetiredSequence
}

// retentionEvidence renders stored rows and effects for exact comparison.
// Sequence zero selects the whole stream.
func retentionEvidence(t *testing.T, repo *Repository, streamID string, sequence int64) []string {
	t.Helper()
	var evidence []string
	for _, query := range []string{
		`SELECT CAST(sequence AS TEXT) || '|' || event_type || '|' || content_hash || '|' || CAST(LENGTH(payload) AS TEXT)
		 FROM agent_delivery_inbox WHERE stream_id=? AND (?=0 OR sequence=?) ORDER BY 1`,
		`SELECT effect_key || '|' || effect_type || '|' || state || '|' || outcome
		 FROM agent_delivery_effects WHERE stream_id=? AND (?=0 OR sequence=?) ORDER BY 1`,
	} {
		var rows []string
		require.NoError(t, repo.db.Select(&rows, repo.db.Rebind(query), streamID, sequence, sequence))
		evidence = append(evidence, rows...)
	}
	return evidence
}
